package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/datafiles"
	"leafen.org/leafen/internal/storedfiles"
)

// What a replica turned out to lack as it was put together. A restore stops
// at first and says what: how many files are neither there nor to be made out,
// their names and pages where the databases tell, and to when a database goes
// that doesn't go to its last change. Whoever restores it chooses: another
// backup, or this one without those. One stopped for good at the first file
// it lacked, though all the rest was there; one whose list had lost a piece
// said it went well without the files that piece named.

// replicaLacksNamed is how many of the files lacking are told by their names.
const replicaLacksNamed = 100

type replicaLacks struct {
	// files are those neither its place nor its databases bring back.
	files []replicaLackedFile
	// databases are those that don't go to their last change.
	databases []replicaReach
	// gap is that part of its list of files was gone: the databases told of
	// the files, and of one no record names nothing tells.
	gap bool
	// asOf is as of when each database is, whether it lacks anything or not, and
	// unsaid that the replica doesn't say what it was to hold.
	asOf   []replicaReach
	unsaid bool
}

// appsUntold is whether nothing tells which apps there were: a replica that
// doesn't say, without the platform's database.
func (lacks *replicaLacks) appsUntold() bool {
	return slices.ContainsFunc(lacks.databases, func(reach replicaReach) bool {
		file, known := datafiles.Named(reach.name)
		return reach.unsaid && reach.at.IsZero() && known && file.Names != nil
	})
}

// replicaLackedFile is a file that is lacking: its path in the data folder,
// and what people call it and the page it is on, where that is known.
type replicaLackedFile struct {
	Path  string `json:"path"`
	Name  string `json:"name,omitempty"`
	Page  string `json:"page,omitempty"`
	Title string `json:"title,omitempty"`
}

// any is whether the replica lacks something a restore stops for. What the
// storage keeps beside a file is its own, not a file someone put there.
func (lacks *replicaLacks) any() bool { return len(lacks.files) > 0 || len(lacks.databases) > 0 }

// restorable is whether the rest can be put back without it: without the
// documents' database there is nothing to put back.
func (lacks *replicaLacks) restorable() bool {
	return !slices.ContainsFunc(lacks.databases, func(reach replicaReach) bool { return reach.at.IsZero() && reach.name == dataDatabaseFile })
}

// reaches notes a database that goes only so far, nil for one that doesn't.
func (lacks *replicaLacks) reaches(reach *replicaReach) {
	if reach != nil {
		lacks.databases = append(lacks.databases, *reach)
	}
}

// asOfRestored notes as of when a database put together is: reach is where it
// ends for a gap, nil for one that goes to the last change there, which may not
// be its server's last.
func (lacks *replicaLacks) asOfRestored(ctx context.Context, client *replicaStoreClient, name string, contents *replicaContents, reach *replicaReach) error {
	if reach != nil {
		lacks.asOf = append(lacks.asOf, *reach)
		lacks.reaches(reach)
		return nil
	}
	asOf, short, err := replicaAsOf(ctx, client, name, contents)
	if err != nil {
		return err
	}
	lacks.asOf = append(lacks.asOf, asOf)
	lacks.reaches(short)
	return nil
}

// noteUnsent has each database say so whose server had, at its last beat, changes
// on their way that didn't get there. Up to replicaBehindSaid they are the last
// seconds a replica is without, which no restore stops for; that they are missing
// is known all the same, and said.
func (lacks *replicaLacks) noteUnsent(store scheduledBackupStore) error {
	lease := replicaLease{}
	if _, err := readReplicaJSON(store, replicaLeaseName, &lease); err != nil {
		return err
	}
	for at, reach := range lacks.asOf {
		lacks.asOf[at].unsent = reach.last > 0 && uint64(reach.last) < lease.Behind[reach.name]
	}
	return nil
}

// upTo is how the receipt of a restore says what may be missing after the last
// change of each database.
func (lacks *replicaLacks) upTo() string {
	unsent := []string{}
	for _, reach := range lacks.asOf {
		if reach.unsent {
			unsent = append(unsent, fmt.Sprintf("%s after %s", reach.name, reach.at.Format(time.RFC3339)))
		}
	}
	if len(unsent) == 0 {
		return replicaUpToNote
	}
	return "The server that wrote the replica still had changes on their way when it was last heard of, which aren't here: " + strings.Join(unsent, ", ") + "."
}

// lack notes a file's path as lacking: not what is kept beside a file, nor an
// import's own, which the import tells of (import_files_carried.go).
func (lacks *replicaLacks) lack(path string) {
	if !strings.HasSuffix(path, storedFileAttributesSuffix) && !importFilePath(path) {
		lacks.files = append(lacks.files, replicaLackedFile{Path: path})
	}
}

// errReplicaLacks is a restore that stopped for what its replica lacks.
type errReplicaLacks struct{ lacks *replicaLacks }

func (lacking errReplicaLacks) Error() string { return "the replica lacks " + lacking.lacks.String() }

// saidWhole is that its words are all of why (backupFailureReason).
func (lacking errReplicaLacks) saidWhole() bool { return true }

// message is how a restore asked for on a screen or by an agent says it, and
// what to do.
func (lacking errReplicaLacks) message() string {
	goOn := "restore a backup instead"
	if lacking.lacks.restorable() {
		goOn = "restore it again choosing to go without that, which brings everything else back, or restore a backup instead"
	}
	return "The replica isn't whole: it lacks " + lacking.lacks.String() + ". Nothing was restored yet; " + goOn + "."
}

// String says what is lacking in words, a few of the files by name.
func (lacks *replicaLacks) String() string {
	if lacks == nil {
		return ""
	}
	said := []string{}
	if count := len(lacks.files); count > 0 {
		names := []string{}
		for _, file := range lacks.files[:min(count, 5)] {
			name := file.Name
			if name == "" {
				name = file.Path
			}
			if file.Title != "" {
				name += " on the page " + file.Title
			}
			names = append(names, name)
		}
		more := ""
		if count > len(names) {
			more = fmt.Sprintf(" and %d more", count-len(names))
		}
		noun := "files"
		if count == 1 {
			noun = "file"
		}
		said = append(said, fmt.Sprintf("%d %s (%s%s)", count, noun, strings.Join(names, ", "), more))
	}
	for _, reach := range lacks.databases {
		if reach.own {
			said = append(said, "what this server held in "+reach.name+", which its primary never got")
			continue
		}
		if reach.at.IsZero() {
			all := "all of " + reach.name
			if reach.unsaid {
				all += " (an earlier version sent the replica and didn't say whether it had one)"
			}
			said = append(said, all)
			continue
		}
		said = append(said, fmt.Sprintf("the changes of %s after %s", reach.name, reach.at.Format(time.RFC3339)))
	}
	if lacks.appsUntold() {
		apps := 0
		for _, reach := range lacks.asOf {
			file, known := datafiles.Lookup(replicaDatabaseService(reach.name))
			if reach.name != dataDatabaseFile && (!known || file.App != nil) {
				apps++
			}
		}
		said = append(said, fmt.Sprintf("the list of installed apps, so which apps' data is missing can't be told (it holds the data of %d)", apps))
	}
	return strings.Join(said, ", and ")
}

// replicaListGapNote is said of a restore whose list of files had a gap,
// whether or not a file is known to be lacking.
const replicaListGapNote = "Part of the replica's list of files was gone, so the files were found by what the databases say of them. " +
	"A file no record names can't be told of."

// replicaUpToNote is said of a restore with nothing known to be missing: what a
// server took in its last seconds may not have gone.
const replicaUpToNote = "\"databases\" says the last change each of them holds. What the server that wrote the replica took in its last seconds may not have reached it."

// replicaUnsaidNote is said of a replica that doesn't say what it was to hold.
const replicaUnsaidNote = "An earlier version sent this replica, which doesn't say what it was to hold, so whether something else is missing can't be told: " +
	"\"databases\" says what is there, and the last change of each."

// replicaLacksListName is the list of what a restore went without, left in the
// data folder it put together.
const replicaLacksListName = "files-not-restored.txt"

// leave writes the whole list of what is lacking in the folder put together,
// a line each.
func (lacks *replicaLacks) leave(folder string) error {
	if !lacks.any() {
		return nil
	}
	list := strings.Builder{}
	for _, reach := range lacks.databases {
		if reach.at.IsZero() {
			fmt.Fprintf(&list, "%s\tnone of it\n", reach.name)
			continue
		}
		fmt.Fprintf(&list, "%s\tas of %s\n", reach.name, reach.at.Format(time.RFC3339))
	}
	for _, file := range lacks.files {
		fmt.Fprintf(&list, "%s\t%s\t%s\n", file.Path, file.Name, file.Title)
	}
	return os.WriteFile(filepath.Join(folder, replicaLacksListName), []byte(list.String()), 0o600)
}

// project is what the screens show of it.
func (lacks *replicaLacks) project() *administratorReplicaLacks {
	if lacks == nil || !lacks.any() && !lacks.gap && len(lacks.asOf) == 0 {
		return nil
	}
	projected := &administratorReplicaLacks{Files: len(lacks.files), Restorable: lacks.restorable(), ListGap: lacks.gap, Unsaid: lacks.unsaid,
		Named: []administratorReplicaLackedFile{}, AsOf: projectReplicaReaches(lacks.asOf), AppsUntold: lacks.appsUntold()}
	for _, file := range lacks.files[:min(len(lacks.files), replicaLacksNamed)] {
		projected.Named = append(projected.Named, administratorReplicaLackedFile(file))
	}
	projected.Databases = projectReplicaReaches(lacks.databases)
	return projected
}

func projectReplicaReaches(reaches []replicaReach) []administratorReplicaReach {
	projected := []administratorReplicaReach(nil)
	for _, reach := range reaches {
		database := administratorReplicaReach{Service: replicaDatabaseService(reach.name), Unsaid: reach.unsaid, Own: reach.own, Unsent: reach.unsent}
		if !reach.at.IsZero() {
			database.Until = reach.at.UTC().Format(time.RFC3339)
		}
		projected = append(projected, database)
	}
	return projected
}

// replicaDatabaseService is the service a replica's database is of.
func replicaDatabaseService(name string) string {
	for _, file := range datafiles.Services() {
		if file.Name == name {
			return file.Service
		}
	}
	if name == datafiles.DocumentsFile {
		return datafiles.Documents
	}
	return strings.TrimSuffix(name, ".db")
}

// documentsFilesFolder is the folder of the documents' files in a data folder
// whose data.db is documents.
func documentsFilesFolder(ctx context.Context, documents *sql.DB) (string, error) {
	collection := ""
	err := documents.QueryRowContext(ctx, `SELECT id FROM _collections WHERE name = ?`, filesCollection).Scan(&collection)
	return storedfiles.Folder + "/" + collection, err
}

// name finds what people call the files, and the pages they are on, in the
// databases put together in a folder. What can't be read leaves a file by its
// path alone.
func (lacks *replicaLacks) name(ctx context.Context, app core.App, folder string) {
	files := lacks.files[:min(len(lacks.files), replicaLacksNamed*10)]
	if len(files) == 0 {
		return
	}
	documents := datafiles.File{Service: datafiles.Documents, Name: datafiles.DocumentsFile}
	err := datafiles.OpenAt(folder, documents, func(db *sql.DB) error {
		own, err := documentsFilesFolder(ctx, db)
		if err != nil {
			return err
		}
		for at := range files {
			id, _, _ := strings.Cut(strings.TrimPrefix(files[at].Path, own+"/"), "/")
			if !strings.HasPrefix(files[at].Path, own+"/") {
				continue
			}
			if err := db.QueryRowContext(ctx, `SELECT f.original_name, COALESCE(p.id, ''), COALESCE(p.title, '') FROM leafen_files f
				LEFT JOIN leafen_file_references r ON r.file_id = f.id LEFT JOIN leafen_pages p ON p.id = r.page_id
				WHERE f.id = ? LIMIT 1`, id).Scan(&files[at].Name, &files[at].Page, &files[at].Title); err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
		}
		return nil
	})
	for _, area := range storedfiles.Areas() {
		file, found := datafiles.Lookup(area.Service())
		if !found || file.Called == nil {
			continue
		}
		err = errors.Join(err, datafiles.OpenAt(folder, file, func(db *sql.DB) error {
			for at := range files {
				key, own := strings.CutPrefix(files[at].Path, area.Place()+"/")
				if !own {
					continue
				}
				name, err := file.Called(ctx, db, key)
				if err != nil {
					return err
				}
				files[at].Name = name
			}
			return nil
		}))
	}
	if err != nil {
		app.Logger().Warn("replica: couldn't read the names of the files it lacks", "folder", filepath.Base(folder), "error", err)
	}
}
