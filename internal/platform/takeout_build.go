package platform

import (
	"cmp"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/datafiles"
)

// Making the bundle of an app's data (takeout.go). All of it is of one moment:
// the app's file is copied as it was then, by a connection of its own that
// keeps none of the app's writes waiting, and its files are listed after the
// copy with what the app deleted since the moment, so each file a row names is
// among them. One that came in between is there too, named by no row yet.
//
// What isn't the app's stays out: the platform's own tables in its file
// (appdata_hidden.go) are dropped from the copy once the rooms' documents are
// read from them (takeout_rooms.go), and the copy is then written anew, so that
// nothing of them is left in its unused bytes; and the app's secrets, its
// accounts and who let it do what are in the platform's own file, which isn't
// read for this but for who used the app.

// takeoutWork is a bundle as it is made.
type takeoutWork struct {
	service *Service
	held    *heldTakeout
	taken   takenApp
	parts   *takeoutParts
	made    takeoutHolds
	// missed are what couldn't be read, by their places in the bundle, and why.
	missed []string
	people *takenPeople
	korean bool
}

// did says how much of the work is done.
func (work *takeoutWork) did(bytes int64) { work.held.done.Add(bytes) }

// makeTakeout makes a bundle's parts in its folder.
func (service *Service) makeTakeout(ctx context.Context, held *heldTakeout) (takeoutHolds, []takeoutPart, time.Time, error) {
	taken, found, err := service.takenApp(ctx, held.Slug)
	if err == nil && (!found || taken.id != held.AppID) {
		err = errors.New("the app's data went meanwhile")
	}
	if err != nil {
		return takeoutHolds{}, nil, time.Time{}, err
	}
	work := &takeoutWork{service: service, held: held, taken: taken, korean: strings.HasPrefix(service.language(ctx, held.UserID), "ko")}
	size := service.dataBytes(taken.slug)
	// The copy and the clean one, then the file and the tables written into the bundle.
	held.total.Store(4 * size)
	service.roomsWritten(taken.id)
	moment := time.Now().UTC()
	whole := filepath.Join(held.folder, "whole.db")
	if err := datafiles.Copy(ctx, service.appFile(taken.slug), whole); err != nil {
		return work.made, nil, moment, err
	}
	work.did(size)
	work.parts = &takeoutParts{ctx: ctx, folder: held.folder, top: taken.slug + "-data/", modified: moment, room: service.takeoutRoom}
	defer work.parts.end()
	if err := work.putRooms(ctx, whole); err != nil {
		return work.made, nil, moment, err
	}
	data, err := work.cleanCopy(ctx, whole, size)
	if err != nil {
		return work.made, nil, moment, err
	}
	files := []DriveFile{}
	if taken.files {
		if work.made.FilesOff = !service.keepsFiles(ctx); !work.made.FilesOff {
			if files, err = service.drive.Take(ctx, actorID(taken.id), held.UserID, moment); err != nil {
				return work.made, nil, moment, err
			}
		}
	}
	for _, file := range files {
		switch file.Left {
		case "":
			held.total.Add(file.Size)
		case leftProtected:
			work.made.Kept++
		}
	}
	if work.people, err = service.takenPeople(ctx, taken, files); err != nil {
		return work.made, nil, moment, err
	}
	for _, put := range []func(context.Context) error{
		func(ctx context.Context) error { return work.putData(ctx, data) },
		func(ctx context.Context) error { return work.putTables(ctx, data) },
		func(ctx context.Context) error { return work.putPeople(ctx) },
		func(ctx context.Context) error { return work.putFiles(ctx, files) },
		func(ctx context.Context) error { return work.putMissed() },
	} {
		if err := put(ctx); err != nil {
			return work.made, nil, moment, err
		}
	}
	if err := work.parts.finish(); err != nil {
		return work.made, nil, moment, err
	}
	work.made.Missed = len(work.missed)
	return work.made, work.parts.made, moment, os.Remove(data)
}

// errTakeoutDisk is the disk running short as a bundle is made: others wrote meanwhile.
var errTakeoutDisk = errors.New("the server ran short of disk space")

// takeoutRoom says whether the disk still has room for people's own writes.
func (service *Service) takeoutRoom() error {
	if service.checks.DiskRoom == nil {
		return nil
	}
	if room, known := service.checks.DiskRoom(); known && room <= 0 {
		return errTakeoutDisk
	}
	return nil
}

// cleanCopy writes the copy whole of the app's file, which goes, without the
// platform's own tables, and answers where.
func (work *takeoutWork) cleanCopy(ctx context.Context, whole string, size int64) (string, error) {
	clean := filepath.Join(work.held.folder, "data.db")
	if err := work.service.takeoutRoom(); err != nil {
		return "", err
	}
	db, err := datafiles.OpenDatabase("file:" + whole + "?_pragma=busy_timeout(5000)&_pragma=foreign_keys(0)")
	if err != nil {
		return "", err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	// A file without the platform's own list has none of its tables: one of
	// such a name there is the app's, from before the platform kept them.
	hidden, err := readNames(ctx, db, `SELECT name FROM sqlite_schema WHERE type = 'table' AND substr(lower(name), 1, ?) = ?
		AND EXISTS (SELECT 1 FROM sqlite_schema WHERE name = '_leafen_kept') ORDER BY name`, len(hiddenPrefix), hiddenPrefix)
	if err != nil {
		return "", err
	}
	for _, name := range hidden {
		if _, err := db.ExecContext(ctx, `DROP TABLE `+quotedName(name)); err != nil {
			return "", err
		}
	}
	if len(hidden) == 0 {
		if err := db.Close(); err != nil {
			return "", err
		}
		work.did(size)
		return clean, os.Rename(whole, clean)
	}
	if _, err := db.ExecContext(ctx, `VACUUM INTO ?`, clean); err != nil {
		return "", err
	}
	work.did(size)
	return clean, errors.Join(db.Close(), os.Remove(whole))
}

// quotedName is a name as SQL has it.
func quotedName(name string) string { return `"` + strings.ReplaceAll(name, `"`, `""`) + `"` }

// putData puts the app's data in as the SQLite file it is.
func (work *takeoutWork) putData(_ context.Context, data string) error {
	file, err := os.Open(data)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	return work.parts.put(takeoutEntry{name: "data.sqlite", size: info.Size()}, &workReader{from: file, did: work.did})
}

// Why files.csv has a file that isn't in the bundle: a data protection rule of
// the drive keeps it from whoever asks or from being downloaded; someone sent it
// to the app, which hasn't put it in a folder yet; or its content couldn't be read.
const (
	leftProtected  = "protected"
	leftWaiting    = "waiting"
	leftUnreadable = "unreadable"
)

// putFiles puts the app's files in, each in its folder, and files.csv after
// them: which each is by the ID the app's data names it by, where it stands
// here, who sent it to the app and when, and why one isn't here.
func (work *takeoutWork) putFiles(ctx context.Context, files []DriveFile) error {
	if work.made.FilesOff || !work.taken.files {
		return nil
	}
	folders, plain := []DriveFile{}, []DriveFile{}
	for _, file := range files {
		if file.Folder {
			folders = append(folders, file)
		} else {
			plain = append(plain, file)
		}
	}
	byPath := func(a, b DriveFile) int { return cmp.Or(strings.Compare(a.Path, b.Path), strings.Compare(a.ID, b.ID)) }
	slices.SortFunc(folders, byPath)
	slices.SortFunc(plain, byPath)
	// A folder with nothing in it is there too.
	for _, folder := range folders {
		if err := work.parts.put(takeoutEntry{name: "files/" + folder.Path + "/", modified: folder.Modified}, nil); err != nil {
			return err
		}
	}
	for at := range plain {
		if plain[at].Left != "" {
			continue
		}
		if err := work.putFile(ctx, &plain[at]); err != nil {
			return err
		}
	}
	return work.parts.spooled("files.csv", func(out *csvOut) error {
		out.header("id", "path", "bytes", "added_by", "added_at", "left_out")
		for _, file := range plain {
			out.text(file.ID)
			if file.Path == "" {
				out.cell("")
			} else {
				out.text("files/" + file.Path)
			}
			if file.Added.IsZero() {
				// All the drive says of it to whoever asks is nothing.
				out.cell("")
			} else {
				out.number(file.Size)
			}
			out.known(cmp.Or(file.Person, file.Visit))
			out.known(takenTime(file.Added))
			out.known(file.Left)
			if err := out.end(); err != nil {
				return err
			}
		}
		return nil
	})
}

// putFile puts one of the app's files in, or says that it couldn't be read.
func (work *takeoutWork) putFile(ctx context.Context, file *DriveFile) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	content, err := file.Open(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		file.Left = leftUnreadable
		work.missed = append(work.missed, "files/"+file.Path)
		work.did(file.Size)
		return nil
	}
	err = work.parts.put(takeoutEntry{name: "files/" + file.Path, size: file.Size, modified: file.Modified, packed: file.Packed},
		&workReader{from: content, did: work.did})
	if err = errors.Join(err, content.Close()); err != nil {
		return err
	}
	work.made.Files++
	return nil
}

// takenTime is a time as the bundle's lists have it, "" for none.
func takenTime(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	return at.UTC().Format(time.RFC3339)
}

// putMissed names what couldn't be read, in a list at the bundle's end.
func (work *takeoutWork) putMissed() error {
	if len(work.missed) == 0 {
		return nil
	}
	name, list := "Not taken out.txt", strings.Join(work.missed, "\n")+"\n"
	if work.korean {
		name = "꺼내지 못한 것.txt"
	}
	return work.parts.put(takeoutEntry{name: name, size: int64(len(list))}, strings.NewReader(list))
}

// workReader says how much of the work is done as it is read.
type workReader struct {
	from io.Reader
	did  func(int64)
}

func (reader *workReader) Read(into []byte) (int, error) {
	count, err := reader.from.Read(into)
	reader.did(int64(count))
	return count, err
}
