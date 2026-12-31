// Package storedfiles is the server's large-file folder as every service
// reaches it: the bytes of the files people put in, written, read back and
// let go of, and the bytes no record points to any more cleared away. The
// folder is the one the documents have always kept their attachments in,
// "storage" in the server's data folder, and the bytes go in, are kept and
// are read back by the documents' own store, which the server hands to this
// package as it starts serving (Install): one implementation for every
// service, so a service's bytes are backed up, restored, replicated and
// counted against the data disk's room as the documents' are.
//
// Each service has an area of its own in the folder (Register), and reaches
// no other's. A key names bytes within an area; Put makes it, so bytes once
// written never change under their key. What a file is — its name, its type,
// who may see it, whether it is in the trash — is the service's to keep in
// its own records; this package knows bytes only. A service says, through
// the Holds it registers, whether its records still point to bytes, and the
// clean-up (Sweep) lets go of the bytes no record points to once they are a
// day old, so a file put in a moment before its record is written is never
// cleared in between.
//
// It keeps to the standard library, so a service built on it carries
// nothing of the documents' code or their framework.
package storedfiles

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"sync"
	"time"
)

const (
	// Folder is the large-file folder in the server's data folder. The
	// documents keep their files at its top as they always have; the
	// services' areas are in its services folder.
	Folder = "storage"
	// RestoreFolder, in the large-file folder where that is a disk of its
	// own, holds the files a restore of the whole server switches with the
	// data (internal/app's restore_storage_disk.go).
	RestoreFolder = ".leafen-restore"
	// ServicesFolder, in the large-file folder, holds each service's area.
	ServicesFolder = "services"
	// Grace is how long bytes are kept after they were written whatever
	// points to them.
	Grace = 24 * time.Hour
)

// Errors a service tells apart.
var (
	// ErrNotServing is a call before the server has started serving.
	ErrNotServing = errors.New("stored files: the server isn't serving yet")
	// ErrKey is a key no Put of this area made.
	ErrKey = errors.New("stored files: no such key in this area")
	// ErrSize is a body that held more or fewer bytes than it was said to.
	ErrSize = errors.New("stored files: the bytes read weren't the size given")
	// ErrNoRoom is bytes the data disk hasn't the room for.
	ErrNoRoom = errors.New("stored files: the server's data disk hasn't the room")
)

// Backend is the server's store of bytes in the large-file folder, as the
// server hands it over when it starts serving. A key is a path in the
// folder, "/" between its parts.
type Backend struct {
	// Write writes body whole at key, or leaves nothing there when it fails
	// or ctx ends first.
	Write func(ctx context.Context, key string, body io.Reader) error
	// Open opens the bytes at key, with an error wrapping fs.ErrNotExist
	// when there are none.
	Open func(ctx context.Context, key string) (Reader, error)
	// Delete lets go of the bytes at key; none there is no error.
	Delete func(ctx context.Context, key string) error
	// List names the bytes kept under prefix, a path ending in "/", with
	// their size and the time they were written.
	List func(ctx context.Context, prefix string) ([]Info, error)
	// Room refuses size more bytes when the data disk hasn't the room for
	// them above the floor the server keeps free.
	Room func(size int64) error
	// Clearing takes the folder alone, for letting go of bytes at once (LetGo),
	// until release; not alone while a backup reads it, which would miss them.
	Clearing func() (release func(), alone bool, err error)
}

// Reader is bytes opened for reading from any point: a service answers them
// through internal/servedfiles, which says how they go out and answers a
// range from it.
type Reader interface {
	io.ReadSeekCloser
	// Size is how many bytes there are.
	Size() int64
	// ModTime is when they were written.
	ModTime() time.Time
}

// Info is bytes kept: their key, size and the time they were written.
type Info struct {
	Key      string
	Size     int64
	Modified time.Time
}

var installed struct {
	sync.RWMutex
	backend *Backend
}

// Install hands the package the server's store of bytes; the server calls
// it as it starts serving.
func Install(backend Backend) {
	if backend.Write == nil || backend.Open == nil || backend.Delete == nil || backend.List == nil || backend.Room == nil || backend.Clearing == nil {
		panic("storedfiles: the server's store needs a way to write, open, delete and list bytes, to check the disk's room and to be cleared alone")
	}
	installed.Lock()
	defer installed.Unlock()
	installed.backend = &backend
}

func current() (*Backend, error) {
	installed.RLock()
	defer installed.RUnlock()
	if installed.backend == nil {
		return nil, ErrNotServing
	}
	return installed.backend, nil
}

// Holds says whether the service's records still point to the bytes at a
// key Put gave it. An error keeps the bytes.
type Holds func(ctx context.Context, key string) (bool, error)

// Area is a service's room in the large-file folder.
type Area struct {
	service string
	holds   Holds
	// released, when the service hands them over, are the keys its records
	// let go of (Releases).
	released *Released
}

var (
	areas       []Area
	areasMu     sync.Mutex
	servicePart = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)
)

// Register gives a service its area in the large-file folder; the
// program's entry calls it before the server starts, and the service keeps
// the Area it returns. holds is how the clean-up asks the service whether
// its records still point to bytes: a service that points a new record to
// bytes it already keeps — a copy that shares them — does so while the
// record it copies still points to them. A name that couldn't be a folder's,
// the documents', one registered already, or no holds is refused.
func Register(service string, holds Holds) Area {
	areasMu.Lock()
	defer areasMu.Unlock()
	switch {
	case !servicePart.MatchString(service) || service == "documents":
		panic(fmt.Sprintf("storedfiles: a service's area needs a name of its own, lower-case letters, digits and dashes, not %q", service))
	case holds == nil:
		panic(fmt.Sprintf("storedfiles: service %q's area needs a way to say which of its bytes its records point to", service))
	}
	for _, held := range areas {
		if held.service == service {
			panic(fmt.Sprintf("storedfiles: service %q registered its area twice", service))
		}
	}
	area := Area{service: service, holds: holds}
	areas = append(areas, area)
	return area
}

// Areas are the services' areas, in the order they were registered.
func Areas() []Area {
	areasMu.Lock()
	defer areasMu.Unlock()
	return slices.Clone(areas)
}

// Lookup is a service's area, false for a service that registered none.
func Lookup(service string) (Area, bool) {
	for _, area := range Areas() {
		if area.service == service {
			return area, true
		}
	}
	return Area{}, false
}

// Service names the service the area is.
func (area Area) Service() string {
	return area.service
}

// Held says whether the service's records point to the bytes at key now.
func (area Area) Held(ctx context.Context, key string) (bool, error) {
	if !validKey(key) {
		return false, nil
	}
	return area.holds(ctx, key)
}

// Place is the area as a path in the server's data folder, "/" between its
// parts: what a backup holds of it.
func (area Area) Place() string {
	return Folder + "/" + ServicesFolder + "/" + area.service
}

// prefix is the area's keys' start in the large-file folder.
func (area Area) prefix() string {
	return ServicesFolder + "/" + area.service + "/"
}
