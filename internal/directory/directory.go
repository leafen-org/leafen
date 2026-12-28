// Package directory is Drive and Office's organization: the one the family of
// services — drive, office, and calendar and mail should they come — shares on
// a server: its name, its organizational units, which unit each person is in,
// the admin console's settings on each unit, and the mail domains it trusts. It
// isn't the server's own: whom the server knows is its accounts and its company
// groups, and this lays units and settings over them for these services alone;
// what names it to a person says so. It takes the shape of Google's Admin SDK
// Directory API and Cloud Identity policies, which internal/directory/v1
// answers from it.
//
// Each service of the family is handed the one Directory as the program's
// entry makes it, and reads and changes the organization only through it:
// its tables are the directory's alone (internal/directory/store), in a file
// of their own, and no service joins its own to them. A service keeps a
// unit's ID in its own tables as plain text — a shared drive's unit — and a
// unit the directory doesn't know reads as the top one.
//
// People are the server's accounts (account.Checks.Accounts), named by
// their ID; the directory keeps beside them only what is the family's: which
// unit one is in — the top one for one it keeps nothing of —, what they say
// of themselves (profile.go), and whether others find them. Whom a person
// finds of the others is decided in one place, Visible (visible.go), which
// every service of the family shows people by. Who is asking, and whether
// they may, is otherwise decided before a call reaches here
// (internal/directory/v1, the services): nothing else here checks it.
//
// Reads are answered from memory and may be asked on every request; a
// change is written first and read by the next call.
//
// A service may read the directory inside its own database transaction, but
// never change it there: removing a unit asks each service what it still
// holds there (Service.Holds), which waits for that transaction.
package directory

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/datafiles"
	"leafen.org/leafen/internal/directory/store"
)

// Name is the directory's name among the server's data files.
const Name = "directory"

// Directory is the organization on one server.
type Directory struct {
	// opening guards the open file against one that replaces it.
	opening sync.RWMutex
	data    *store.Store
	// changing lets one change through at a time, from what it checks to
	// what it writes. A read never waits for it.
	changing sync.Mutex
	// held is what the directory holds, as its file does; nil until it is
	// read, and after each change. reading keeps a read of the file and a
	// write to it apart, so that what is kept here is never older than the file.
	held    atomic.Pointer[held]
	reading sync.Mutex
	// said is whom the server said are guests (outsiders.go).
	said said

	serving  sync.RWMutex
	services []Service
	settings map[string]Setting
	checks   account.Checks
}

// New makes a server's directory. Its file opens as the server starts
// (DataFile), before any service of the family opens its own.
func New() *Directory {
	directory := &Directory{settings: map[string]Setting{}}
	directory.Serve(Service{Name: Name, Settings: directory.ownSettings()})
	return directory
}

// UseAccounts takes the server's checks, which read its accounts: each
// service of the family hands them as its routes are wired.
func (directory *Directory) UseAccounts(checks account.Checks) {
	directory.serving.Lock()
	directory.checks = checks
	directory.serving.Unlock()
}

func (directory *Directory) server() account.Checks {
	directory.serving.RLock()
	defer directory.serving.RUnlock()
	return directory.checks
}

// DataFile is the directory's file for the server's set of data files
// (datafiles.Register): directory.db. The program's entry registers it
// before the files of the services that use it, which the server opens in
// the order they were registered: a service's file doesn't open while this
// one isn't (Ready).
func (directory *Directory) DataFile() datafiles.File {
	return datafiles.File{
		Service: Name,
		Name:    store.FileName,
		Newest:  store.Newest(),
		Version: func(ctx context.Context, db *sql.DB) (int, error) { return store.ReadVersion(ctx, db) },
		Open:    directory.open,
		Close:   directory.close,
		// Who is in the organization and its settings: nothing people count.
		Holds: []datafiles.Counted{},
		Made:  datafiles.QueryMade(`SELECT applied_time, EXISTS (SELECT 1 FROM people) FROM directory_migrations ORDER BY version LIMIT 1`),
	}
}

func (directory *Directory) open(ctx context.Context, path string) error {
	data, err := store.Open(ctx, path)
	if err != nil {
		return err
	}
	directory.changing.Lock()
	defer directory.changing.Unlock()
	directory.reading.Lock()
	defer directory.reading.Unlock()
	directory.opening.Lock()
	defer directory.opening.Unlock()
	if directory.data != nil {
		directory.data.Close()
	}
	directory.data = data
	directory.held.Store(nil)
	return nil
}

// close closes the directory's file as the server stops, a change under way
// ended. Nothing is read from memory either until it opens again, in a server
// started again in this program: that file may be another one.
func (directory *Directory) close(context.Context) error {
	directory.changing.Lock()
	defer directory.changing.Unlock()
	directory.reading.Lock()
	defer directory.reading.Unlock()
	directory.opening.Lock()
	defer directory.opening.Unlock()
	data := directory.data
	directory.data = nil
	directory.held.Store(nil)
	if data == nil {
		return nil
	}
	return data.Close()
}

// errNotOpen is a call while the directory's file isn't open.
var errNotOpen = errors.New("directory: its file, " + store.FileName + ", isn't open")

// Ready is nil once the directory's file is open; a service of the family
// opens its own only then, and is under maintenance otherwise.
func (directory *Directory) Ready() error {
	if directory == nil {
		return errors.New("directory: the service was given none")
	}
	_, err := directory.file()
	return err
}

func (directory *Directory) file() (*store.Store, error) {
	directory.opening.RLock()
	defer directory.opening.RUnlock()
	if directory.data == nil {
		return nil, errNotOpen
	}
	return directory.data, nil
}

// now is what the directory holds, read from its file when memory doesn't
// have it.
func (directory *Directory) now(ctx context.Context) (*held, error) {
	if current := directory.held.Load(); current != nil {
		return current, nil
	}
	directory.reading.Lock()
	defer directory.reading.Unlock()
	if current := directory.held.Load(); current != nil {
		return current, nil
	}
	data, err := directory.file()
	if err != nil {
		return nil, err
	}
	contents, err := data.Read(ctx)
	if err != nil {
		return nil, err
	}
	directory.serving.RLock()
	current := hold(contents, directory.settings)
	directory.serving.RUnlock()
	directory.held.Store(current)
	return current, nil
}

// Organization is Drive and Office's organization, the one these services
// share on the server.
type Organization struct {
	// ID is the one ID every service of the family keeps its records under.
	ID string
	// Name is what its administrators call it, "" until they name it.
	Name string
	// Created is when it was made, in RFC 3339.
	Created string
}

// Organization is the services' one organization, made with its top unit the
// first time a service of the family asks for it.
func (directory *Directory) Organization(ctx context.Context) (Organization, error) {
	return directory.OrganizationAs(ctx, "")
}

// OrganizationAs is Organization for a service whose records already name
// the organization by an ID: should the directory hold none — its file
// gone, or put back from a backup older than it — the one it makes keeps
// that ID, so the family's services go on naming the same one.
func (directory *Directory) OrganizationAs(ctx context.Context, id string) (Organization, error) {
	current, err := directory.now(ctx)
	if err != nil {
		return Organization{}, err
	}
	if current.organization.ID != "" {
		return current.named(), nil
	}
	directory.changing.Lock()
	defer directory.changing.Unlock()
	if current, err = directory.now(ctx); err != nil {
		return Organization{}, err
	}
	if current.organization.ID != "" {
		return current.named(), nil
	}
	if id == "" {
		id = newID()
	}
	made := store.Contents{Organization: store.Organization{ID: id, Created: stamp(), Changes: 1}}
	made.Units = []store.Unit{{ID: newID(), Created: made.Organization.Created}}
	err = directory.keep(func(data *store.Store) error { return data.Write(ctx, made) })
	if err != nil {
		return Organization{}, err
	}
	if current, err = directory.now(ctx); err != nil {
		return Organization{}, err
	}
	return current.named(), nil
}

// RenameOrganization names the organization: the server, where the server
// takes it (organization_name.go).
func (directory *Directory) RenameOrganization(ctx context.Context, name string) (Organization, error) {
	if renamed, err := directory.renameServer(ctx, name); renamed || err != nil {
		if err != nil {
			return Organization{}, err
		}
		return directory.Organization(ctx)
	}
	if err := directory.change(ctx, func(current *held) error {
		ctx := telling(ctx, Did(domainSettings, "CHANGE_ORGANIZATION_NAME", "OLD_VALUE", current.organization.Name, "NEW_VALUE", name))
		return directory.write(ctx, func(data *store.Store) error { return data.Rename(ctx, current.organization.ID, name) })
	}); err != nil {
		return Organization{}, err
	}
	return directory.Organization(ctx)
}

// change runs one change alone, with what the directory holds as it starts,
// the organization made.
func (directory *Directory) change(ctx context.Context, run func(*held) error) error {
	if _, err := directory.Organization(ctx); err != nil {
		return err
	}
	directory.changing.Lock()
	defer directory.changing.Unlock()
	current, err := directory.now(ctx)
	if err != nil {
		return err
	}
	return run(current)
}

// trying marks a change that is only tried (Trying).
type trying struct{}

// Trying is a context whose changes are only tried: each goes as far as
// its own rules let it, answering what would refuse it, and writes nothing.
// What asks a person before a change tries it first, so no one is asked for
// a yes that leads nowhere, and the two can never judge apart.
func Trying(ctx context.Context) context.Context {
	return context.WithValue(ctx, trying{}, true)
}

// write makes a change for one who holds changing, or makes none of one
// only tried.
func (directory *Directory) write(ctx context.Context, change func(*store.Store) error) error {
	if ctx.Value(trying{}) != nil {
		return nil
	}
	return directory.keep(change)
}

// keep writes to the file, for one who holds changing; what memory
// held goes, whether the change went through or not, so the next read is
// the file's.
func (directory *Directory) keep(change func(*store.Store) error) error {
	data, err := directory.file()
	if err != nil {
		return err
	}
	directory.reading.Lock()
	defer directory.reading.Unlock()
	defer directory.held.Store(nil)
	return change(data)
}

// newID is a new ID: random, URL-safe and of the length the Directory API's
// clients know.
func newID() string {
	bytes := make([]byte, 24)
	if _, err := rand.Read(bytes); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(bytes)
}

// stamp is the time as the directory writes times, in UTC to the millisecond.
func stamp() string {
	return time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
}
