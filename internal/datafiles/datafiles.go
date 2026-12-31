// Package datafiles is the server's SQLite files as one set: the documents'
// data.db — accounts, logins, the server's settings and every page — and
// one file for each service beside the documents, all in the server's data
// folder. A service registers its file before the server starts, or as it
// makes one while the server runs (Register, Watch); from then on its file
// is in every backup, every restore, the standby server's replica and the
// upgrades a start runs, because the server's code for those reads the set
// from here and names no file of its own beyond the documents'. One way of
// doing each runs for every file: a copy at one moment (Copy), the list a
// backup carries of what it holds (Manifest), the order and isolation of
// upgrades (Upgrade, Maintenance, Guard), and putting one service's file
// back from a backup (StageRestore).
//
// What the set promises: a backup holds a copy of each file as it was at one
// moment, though not the same moment for all — a service names a person only
// by their account's ID and another service only by its address, so a file
// a little behind another reads as a deleted user or a link that doesn't
// open, never as broken data. A restore puts every file back, or one
// service's alone; the documents' file goes back only with all of them,
// since accounts and logins go back with it. At a start the documents'
// file upgrades first and a failure there stops the server, as it always
// has; a service's file upgrades after, copied aside just before, and one
// that fails leaves only that service under maintenance.
//
// It keeps to the standard library and the SQLite driver the server already
// uses, so a service built on it carries nothing of the documents' code.
package datafiles

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
)

const (
	// Documents is the service the documents' file belongs to.
	Documents = "documents"
	// DocumentsFile is the documents' file in the data folder.
	DocumentsFile = "data.db"
	// logFile is the server's log database, which no backup carries.
	logFile = "auxiliary.db"
)

// File is a service's SQLite file, as the service registers it.
type File struct {
	// Service names the service, as the server mounts its routes under it:
	// while the file can't be upgraded, the routes of the service by this
	// name answer that it is under maintenance (Guard).
	Service string
	// Name is the file's name in the server's data folder: lower-case
	// letters, digits and dashes, ending in ".db".
	Name string
	// Newest is the newest upgrade step this program knows for the file.
	Newest int
	// Version reads the upgrade step the file holds, 0 for one with none,
	// over a connection opened to it.
	Version func(ctx context.Context, db *sql.DB) (int, error)
	// Open brings the file at path up to Newest — making it when it isn't
	// there — and opens it for the service, with OpenDatabase. The server
	// calls it as it starts, after the documents' file is upgraded; an error
	// puts the service under maintenance while the rest of the server serves.
	Open func(ctx context.Context, path string) error
	// Close closes the file Open opened: every service that keeps its file
	// open sets it, or leaves its last changes in SQLite's log beside the file
	// (the package's Close). The server calls it as it stops, once the
	// service's requests have ended (its Shutdown) and the server's own work on
	// it has, and Open again where it starts again in the same program: what the
	// service made of its file and runs beside its requests ends with the file
	// open this once (Opening). What of it still runs finds its file closed, and
	// is refused by it. ctx ends when the server no longer waits. It is called
	// of one Open didn't open as well. Nil for a file its service closes with
	// another, as the platform does its apps'.
	Close func(ctx context.Context) error
	// Itself is a file its service brings up to its steps itself, whenever
	// they come — an app's, as a version of the app is installed — so the
	// server's start neither copies it nor takes its step for one behind
	// Newest. The service keeps the copy from before (KeepBefore).
	Itself bool
	// App, when set, is the app whose data the file is, which the service's
	// name says by its address's word alone. It is read of the data folder, so
	// that a command run beside a stopped server knows it too.
	App func(ctx context.Context, dataDir string) (App, error)
	// Stored, when set, names some of the files the service's records say it
	// keeps in its area of the large-file folder, most at the most, by their
	// keys: a copy of the data folder looks for them, so files that went with
	// their disk aren't taken for deleted ones.
	Stored func(ctx context.Context, db *sql.DB, most int) ([]string, error)
	// Kept, when set, hands over every file Stored names some of, and Called
	// is what people call the one a key is of, "" where nobody named it: a
	// restore that lacks some of them says which, and finds those whose
	// content the records tell though the backup's own list doesn't.
	Kept   func(ctx context.Context, db *sql.DB, each func(KeptFile) error) error
	Called func(ctx context.Context, db *sql.DB, key string) (string, error)
	// Names, when set, names the other files of the set its records say there
	// are, as the platform's its apps': a copy that lacks one can tell, and a
	// backup copies the file after them (EachToCopy).
	Names func(ctx context.Context, db *sql.DB) ([]string, error)
	// Holds is what people keep in the file, by the words they count it in: what
	// the server says it holds (Holding). An empty list, not nil, for a file with
	// nothing people count, or whose things another file's service counts: one that
	// says nothing here is told of as holding something unknown, never as empty.
	Holds []Counted
	// Whole, when set, counts what is in the file where two copies of it are held
	// against each other (Whole), for one whose things Holds leaves to another's.
	Whole func(ctx context.Context, db *sql.DB) ([]Held, error)
	// Made, when set, tells this making of the file from another: what it
	// answers is the same in every copy of it, however either went on, and new
	// in one made afresh. Used is whether anyone's is in it.
	Made func(ctx context.Context, db *sql.DB) (made string, used bool, err error)
	// Sealed, when set, says whether the file holds a secret sealed with the
	// server's settings key that nobody can have again without it: while it
	// does, the server makes no new key in the place of a lost one. It is
	// asked over a connection of its own, whatever step the file is at.
	Sealed func(ctx context.Context, db *sql.DB) (bool, error)
	// Unopened, when set, names the secrets the file keeps sealed with the
	// server's settings key that opens says no key at hand opens, and with
	// forget lets go of them — as the server does when an administrator
	// starts it anew without a key lost for good (LetGoUnopened).
	Unopened Unopened
	// For, when set, names the services whose data the file holds when it
	// is not its Service's own alone — the organization the drive and the
	// messenger share: it stays closed only while every one of them is off
	// (Rest).
	For []string
	// Stays, when set, writes into the copy of the file at coming, which is
	// about to take the file's place in a restore, what of the file at now a
	// restore doesn't take back (Stay).
	Stays func(ctx context.Context, now, coming string, staying Staying) error
	// CopiedLast is a file others' records name what is in, as an app's name
	// its files in the drive: a backup copies it after them, so that what they
	// name in the copy is in its copy too.
	CopiedLast bool
	// Unavailable, when set, writes the answer a request gets while the
	// service is under maintenance — any but a browser's page (Guard) — or
	// one the server refuses before the service sees it (Refuse): a
	// change while the server takes no changes of its own, one whose key or
	// app's token is refused, one past the server's request limit, while it
	// stops or while its memory is near its limit. It writes it in the shape
	// the service's API answers its errors in, given the status, the reason's
	// code and the sentence that says why: 503; 429 for too many requests now; 401 for a
	// key that has ended or never was, 403 for one that doesn't reach what it
	// asks, such as a change by a key that only reads, and for one passing on
	// a yes nobody waits for (ApprovalRefused); 413 for an answer to
	// an app's own call too long to hand over; 500 when the server failed.
	// Retry-After, when there is one, is set before.
	// Without it the answer is {"ok":false,"error":"under_maintenance",
	// "message":…}, its error the reason's code.
	Unavailable func(response http.ResponseWriter, status int, code, message string)
}

// App is an installed app, or one removed whose data is kept, whose data a
// file is: its ID, its names by language, and its version, "" for one removed.
type App struct {
	ID      string
	Names   map[string]string
	Version string
}

// ApprovalRefused is the reason's code of a call that passes its person's yes
// on by the ID of a request that isn't waiting: nothing the caller lacks, only
// to be asked again without it.
const ApprovalRefused = "user_key_approval_refused"

var (
	registered   []File
	registeredMu sync.Mutex
	namePattern  = regexp.MustCompile(`^[a-z][a-z0-9-]*\.db$`)
)

// Register adds a service's file to the set; the program's entry calls it
// before the server starts — or, for files that come and go with what a
// service holds (each app the platform runs keeps one), the service calls it
// as it opens or makes one, once: such a file joins backups and the replica
// at once, the replica told of it (Watch). A name the documents or the log
// use, one another service holds, a second file for one service, or one with
// no way to read its version or open it is refused.
func Register(file File) {
	add(file)
	announce(file)
}

// add puts a file in the set, refusing one Register refuses.
func add(file File) {
	registeredMu.Lock()
	defer registeredMu.Unlock()
	switch {
	case file.Service == "" || file.Service == Documents:
		panic(fmt.Sprintf("datafiles: a service's file needs a service of its own, not %q", file.Service))
	case !namePattern.MatchString(file.Name) || file.Name == DocumentsFile || file.Name == logFile:
		panic(fmt.Sprintf("datafiles: service %q can't keep its data in %q: a file of its own, lower-case letters, "+
			"digits and dashes ending in .db", file.Service, file.Name))
	case file.Version == nil || file.Open == nil || file.Newest < 1:
		panic(fmt.Sprintf("datafiles: service %q's file needs its newest step, a way to read its step and a way to open it", file.Service))
	}
	for _, held := range registered {
		if held.Service == file.Service || held.Name == file.Name {
			panic(fmt.Sprintf("datafiles: services %q and %q both name %q", held.Service, file.Service, file.Name))
		}
	}
	registered = append(registered, file)
}

// discoverers find, in a data folder, the files that come and go with what
// a service holds (Discover).
var (
	discoverers   []func(dataDir string)
	discoveredIn  = map[string]bool{}
	discoverersMu sync.Mutex
)

// Discover is how a service whose files come and go with what it holds —
// each app the platform runs keeps one — finds them in a data folder: the
// server asks each such service as it learns its data folder (Found), in a
// process that serves before its upgrades and in a command run beside it
// (a backup, a restore of one service) before it reads the set, and the
// service registers each file it finds (Register). The program's entry
// calls it as it mounts the service.
func Discover(find func(dataDir string)) {
	discoverersMu.Lock()
	defer discoverersMu.Unlock()
	discoverers = append(discoverers, find)
}

// Found tells the services that find their files (Discover) the data folder,
// once for each folder.
func Found(dataDir string) {
	discoverersMu.Lock()
	finds := slices.Clone(discoverers)
	seen := discoveredIn[dataDir]
	discoveredIn[dataDir] = true
	discoverersMu.Unlock()
	if seen {
		return
	}
	for _, find := range finds {
		find(dataDir)
	}
}

// FindNamed registers the file of a service the others' records name (Names)
// where the folder has none of it, as an app's whose data didn't come with the
// platform's: it makes the file, empty, for its service to find (Discover).
// Undo takes it away again.
func FindNamed(ctx context.Context, dataDir, service string) (file File, undo func(), err error) {
	path, named := filepath.Join(dataDir, service+".db"), false
	for _, other := range Services() {
		if other.Names == nil {
			continue
		}
		if err := OpenAt(dataDir, other, func(db *sql.DB) error {
			names, err := other.Names(ctx, db)
			named = named || slices.Contains(names, filepath.Base(path))
			return err
		}); err != nil {
			return File{}, nil, err
		}
	}
	if !named {
		return File{}, nil, nil
	}
	made, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return File{}, nil, err
	}
	if err := made.Close(); err != nil {
		return File{}, nil, err
	}
	discoverersMu.Lock()
	finds := slices.Clone(discoverers)
	discoverersMu.Unlock()
	for _, find := range finds {
		find(dataDir)
	}
	file, _ = Lookup(service)
	return file, func() { _ = os.Remove(path) }, nil
}

// Services are the services' files, in the order they were registered.
func Services() []File {
	registeredMu.Lock()
	defer registeredMu.Unlock()
	return slices.Clone(registered)
}

// toCopy are the services' files in the order a backup copies them, one after
// another: as they were registered, but for those whose records name others of
// the set after those, and those copied last.
//
// An app's version is in two files, its own data's steps and the platform's
// record of it. Copied before the platform's, the app's is at the version the
// record says or at one before it, which its server brings up to it as it
// opens; the other way about, a version installed between the two left the app
// restored with data its version couldn't open (2026-12-29).
func toCopy() []File {
	turn := func(file File) int {
		switch {
		case file.CopiedLast:
			return 2
		case file.Names != nil:
			return 1
		}
		return 0
	}
	files := Services()
	slices.SortStableFunc(files, func(a, b File) int { return turn(a) - turn(b) })
	return files
}

// EachToCopy has each of the services' files copied for a backup, in their
// order (toCopy), those registered meanwhile too: an app installed as the
// others are copied is named in the platform's copy, so its file goes along.
// each says whether there was a file to copy; one its service hadn't made yet
// is looked for once more after the others.
func EachToCopy(each func(File) (made bool, err error)) error {
	copied, again := map[string]bool{}, []File{}
	for {
		files := toCopy()
		at := slices.IndexFunc(files, func(file File) bool { return !copied[file.Service] })
		if at < 0 {
			break
		}
		copied[files[at].Service] = true
		if made, err := each(files[at]); err != nil {
			return err
		} else if !made {
			again = append(again, files[at])
		}
	}
	for _, file := range again {
		if _, err := each(file); err != nil {
			return err
		}
	}
	return nil
}

// Lookup is a service's file, false for a service that registered none.
func Lookup(service string) (File, bool) {
	for _, file := range Services() {
		if file.Service == service {
			return file, true
		}
	}
	return File{}, false
}

// Named is the service whose file a name is, false for a name no service
// registered.
func Named(name string) (File, bool) {
	for _, file := range Services() {
		if file.Name == name {
			return file, true
		}
	}
	return File{}, false
}

// Names are the files of the set, the documents' first.
func Names() []string {
	names := []string{DocumentsFile}
	for _, file := range Services() {
		names = append(names, file.Name)
	}
	return names
}

// sidecars are what SQLite keeps beside a file while it is open.
var sidecars = []string{"-wal", "-shm", "-journal"}

// Sidecars are a file's own name and the names SQLite and the replica keep
// beside it in the data folder: its write-ahead log, its shared memory, its
// journal, and the replica's working state of it.
func Sidecars(name string) []string {
	names := []string{name}
	for _, suffix := range sidecars {
		names = append(names, name+suffix)
	}
	return append(names, ReplicaState(name))
}

// ReplicaState is the folder the replica keeps its working state of a file
// in, beside it in the data folder.
func ReplicaState(name string) string {
	return "." + name + "-litestream"
}

// LeftOut says whether a top-level entry of the data folder is a file of the
// set or one kept beside it: what a walk through the data folder's files
// leaves out, each file of the set going into a backup as its copy at one
// moment (Copy) and never as it is on disk.
func LeftOut(entry string) bool {
	for _, name := range Names() {
		if slices.Contains(Sidecars(name), entry) {
			return true
		}
	}
	return false
}

// ValidName says whether a name could be a service's file.
func ValidName(name string) bool {
	return namePattern.MatchString(name) && !strings.Contains(name, "..")
}
