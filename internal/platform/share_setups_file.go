package platform

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"slices"
	"strconv"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/appfiles"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/datafiles"
	"leafen.org/leafen/internal/meant"
)

// A setup's part: a zip of setup.json, what the app gave and which of its
// files go along, and each of those by its number. All of it is stored as it
// is, so that whoever writes the file sees every letter that leaves.

const (
	setupEntry = "setup.json"
	setupFiles = "files/"
	// maxSetupFiles and maxSetupBytes bound the files that go along with one.
	maxSetupFiles = 200
	maxSetupBytes = 1 << 30
	// maxSetupHead is what setup.json may be: what the app gave, and the files' names.
	maxSetupHead = maxSetupOut + 256<<10
)

// setupHead is setup.json.
type setupHead struct {
	App     namedApp        `json:"app"`
	Key     string          `json:"key"`
	Version int             `json:"version"`
	Title   string          `json:"title"`
	Data    json.RawMessage `json:"data"`
	Files   []setupFile     `json:"files,omitempty"`
}

// setupFile is a file that goes along: the ID the app's data names it by.
type setupFile struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Type  string `json:"type"`
	Bytes int64  `json:"bytes"`
}

func (service *Service) packSetup(ctx context.Context, packing bringin.Packing) (bringin.Packed, error) {
	app, setup, given, _, err := service.setupOut(ctx, packing.By, packing.Thing.ID, packing.ShapeOnly, packing.Role)
	if err != nil {
		return bringin.Packed{}, err
	}
	head := setupHead{App: namedApp{ID: app.whole.ID, Name: app.whole.Name, Version: app.whole.Version}, Key: setup.Key, Version: setup.Version, Title: given.Title, Data: given.Data}
	run := service.appRun(app, packing.By.UserID)
	if len(given.Files) > 0 {
		if head.Files, err = service.setupFilesOf(ctx, app, run, given.Files); err != nil {
			return bringin.Packed{}, err
		}
	}
	raw, err := json.Marshal(head)
	if err != nil {
		return bringin.Packed{}, err
	}
	to := &partWriter{packing.Out}
	holds, out := setupHolds(len(head.Files)), zip.NewWriter(to)
	entry := func(name string) (io.Writer, error) {
		return out.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
	}
	writer, err := entry(setupEntry)
	if err == nil {
		_, err = writer.Write(raw)
	}
	for index, file := range head.Files {
		if err != nil {
			break
		}
		if writer, err = entry(setupFiles + strconv.Itoa(index+1)); err != nil {
			break
		}
		// What is inside a file someone put in isn't looked through for what may not leave: the words around it are.
		if err = out.Flush(); err == nil {
			to.Writer = bringin.Unwatched(packing.Out)
			err = errors.Join(service.copyOut(ctx, run, file, writer, &holds), out.Flush())
			to.Writer = packing.Out
		}
	}
	if err == nil {
		err = out.Close()
	}
	return bringin.Packed{Version: 1, NeedsLeafen: service.needsAtLeast(app.whole), Title: head.Title, Holds: holds, Needs: service.setupNeeds(ctx, packing.By, app, given)}, err
}

// partWriter is where a part's zip goes now.
type partWriter struct{ io.Writer }

// appRun is a run of an app as the drive hears of it, for one of its people.
func (service *Service) appRun(app *installed, userID string) appfiles.Run {
	return performance{app: app, person: account.Identity{UserID: userID}}.driveRun(actor(app, "en").Name).files()
}

// setupFilesOf are the files an app says go along, each there and free to leave.
func (service *Service) setupFilesOf(ctx context.Context, app *installed, run appfiles.Run, ids []string) ([]setupFile, error) {
	if err := service.doorOpen(ctx, app, "files"); err != nil {
		return nil, setupFailed(err, func(why meant.Value) meant.Line { return meant.ShareSetupNotGiven(why) })
	}
	found, err := service.drive.Files.AppFiles(ctx, run, ids)
	if err != nil {
		return nil, err
	}
	files, total := []setupFile{}, int64(0)
	for _, id := range ids {
		at := slices.IndexFunc(found, func(each appfiles.File) bool { return each.ID == id })
		if at < 0 {
			return nil, shareRefused("setup_not_given", meant.ShareSetupNotGiven(meant.Name("a file it names isn't there: "+id)))
		}
		files = append(files, setupFile{ID: id, Name: found[at].Name, Type: found[at].Type, Bytes: found[at].Size})
		total += found[at].Size
	}
	if total > maxSetupBytes {
		return nil, shareRefused("setup_too_much", meant.ShareSetupTooMuch)
	}
	return files, nil
}

// copyOut writes one of an app's files into the part, and tells one that could
// run on someone's computer by the bytes that go.
func (service *Service) copyOut(ctx context.Context, run appfiles.Run, file setupFile, to io.Writer, holds *bringin.Contents) error {
	_, content, err := service.drive.Files.OpenAppFile(ctx, run, file.ID)
	if errors.Is(err, appfiles.ErrKept) {
		return shareRefused("files_not_out", meant.ShareFilesNotOut)
	}
	if err != nil {
		return err
	}
	defer func() { _ = content.Close() }()
	scratch := datafiles.Scratch(service.folder, Name)
	if err := os.MkdirAll(scratch, 0o700); err != nil {
		return err
	}
	beside, err := os.CreateTemp(scratch, "share-*")
	if err != nil {
		return err
	}
	defer func() { _, _ = beside.Close(), os.Remove(beside.Name()) }()
	wrote, err := io.Copy(io.MultiWriter(to, beside), io.LimitReader(content, file.Bytes+1))
	if err == nil && wrote != file.Bytes {
		err = errors.New("the app's file " + file.ID + " changed as it was read")
	}
	if err == nil {
		err = tellRisky(holds, file, beside)
	}
	return err
}

// tellRisky adds a file to what a part holds that could run, where it could.
func tellRisky(holds *bringin.Contents, file setupFile, content io.ReaderAt) error {
	why, err := bringin.Risky(file.Name, content, file.Bytes)
	if err == nil && why != "" {
		holds.Risky = append(holds.Risky, bringin.RiskyFile{ID: file.ID, Name: bringin.ShownName(file.Name), Bytes: file.Bytes, Why: why})
	}
	return err
}

// openedSetup is a setup's part, open.
type openedSetup struct {
	head   setupHead
	files  []*zip.File
	opened bringin.Opened
}

func (part openedSetup) Close() error { return part.opened.Close() }

var errSetupUnread = errors.New("it isn't what an app shares")

// openSetup reads a setup's part: what it says holds only as far as its bytes do.
func openSetup(open func() (bringin.Opened, error)) (part openedSetup, err error) {
	if part.opened, err = open(); err != nil {
		return part, err
	}
	defer func() {
		if err != nil {
			_ = part.opened.Close()
		}
	}()
	archive, err := zip.NewReader(part.opened, part.opened.Size())
	if err != nil || len(archive.File) == 0 || len(archive.File) > maxSetupFiles+1 || archive.File[0].Name != setupEntry || archive.File[0].UncompressedSize64 > maxSetupHead {
		return part, errSetupUnread
	}
	reader, err := archive.File[0].Open()
	if err != nil {
		return part, errSetupUnread
	}
	raw, err := io.ReadAll(io.LimitReader(reader, maxSetupHead+1))
	_ = reader.Close()
	if err != nil || len(raw) > maxSetupHead || bringin.ReadJSON(raw, &part.head) != nil {
		return part, errSetupUnread
	}
	head := part.head
	part.files = archive.File[1:]
	if !idPattern.MatchString(head.App.ID) || !versionPattern.MatchString(head.App.Version) || checkNames("name", head.App.Name) != nil || !setupKeyPattern.MatchString(head.Key) ||
		head.Version < 1 || len(head.Data) == 0 || len(head.Data) > maxSetupOut || len(head.Files) != len(part.files) {
		return part, errSetupUnread
	}
	total, seen := int64(0), map[string]bool{}
	for index, file := range head.Files {
		at := part.files[index]
		// As it is, so that it can be looked into where it lies.
		if at.Method != zip.Store || at.CompressedSize64 != at.UncompressedSize64 {
			return part, errSetupUnread
		}
		if at.Name != setupFiles+strconv.Itoa(index+1) || file.Bytes < 0 || at.UncompressedSize64 != uint64(file.Bytes) || file.ID == "" || len(file.ID) > 200 || seen[file.ID] {
			return part, errSetupUnread
		}
		seen[file.ID] = true
		if total += file.Bytes; total > maxSetupBytes {
			return part, errSetupUnread
		}
	}
	return part, nil
}

// readSetup is openSetup, one that isn't one refused with what it is of.
func (service *Service) readSetup(ctx context.Context, open func() (bringin.Opened, error), userID, title string) (openedSetup, error) {
	part, err := openSetup(open)
	if !errors.Is(err, errSetupUnread) {
		return part, err
	}
	name := title
	if len(part.head.App.Name) > 0 {
		name = nameIn(part.head.App.Name, service.language(ctx, userID))
	}
	return part, shareRefused("setup_unread", meant.ShareSetupUnread(meant.Name(name)))
}

func (service *Service) lookAtSetup(ctx context.Context, looking bringin.Looking) (bringin.Contents, error) {
	part, err := service.readSetup(ctx, looking.Open, looking.By.UserID, looking.Part.Title)
	if err != nil {
		return bringin.Contents{}, err
	}
	defer func() { _ = part.Close() }()
	holds := setupHolds(len(part.head.Files))
	for index, file := range part.head.Files {
		content, err := part.at(index)
		if err == nil {
			err = tellRisky(&holds, file, content)
		}
		if err != nil {
			return bringin.Contents{}, err
		}
	}
	return holds, nil
}

// at is one of its files, where it lies in the part.
func (part openedSetup) at(index int) (*io.SectionReader, error) {
	from, err := part.files[index].DataOffset()
	return io.NewSectionReader(part.opened, from, part.head.Files[index].Bytes), err
}
