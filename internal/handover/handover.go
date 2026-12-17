// Package handover is an app's files handed to the service that takes the
// app's place. When a service beside the documents comes to do what an app
// did — Leafen Drive, the documents' WebDAV drive app — the server takes the
// app down once the service holds what people kept in it: the service reads
// the app's files here, keeps them as its own, and answers the app's old
// address from then on.
//
// The documents fill a Source for the app as the service's routes are made
// (Takeover.Take); the service takes each place of files in and says when
// it holds all of an install's (Source.Taken), and only then do the
// documents take the app down. A place it couldn't take keeps the app and
// its data as they are, and is taken again at the next start, giving the
// same result however often it runs.
//
// The app runs while its files are taken, and people go on keeping files in
// it. The documents take it down only while its files are still those the
// service read; where they changed since, they hand the service a Source
// once more, while the server runs, for what is new and changed.
//
// The package keeps to the standard library, so a service built on it
// carries nothing of the documents' code or of PocketBase.
package handover

import (
	"context"
	"io"
	"time"
)

// Takeover is a service taking an app's place, as the service is mounted.
type Takeover struct {
	// AppID is the app whose place the service takes, as its manifest
	// names it; Slug and Endpoint name the app's address a program outside
	// Leafen reached it at, /app-endpoints/<slug>/<endpoint>/.
	AppID, Slug, Endpoint string
	// Take is handed the documents' side of the app as the service's routes
	// are made, while the server starts, and takes the app's files in
	// without holding the start up; it is handed it again later when the
	// app's files changed while it took them.
	Take func(Source)
	// Moved answers a request to the app's old address once the app is
	// down, while the service answers: the path on the server it goes to
	// now, or gone for one whose place is no more. path is the names below the address, in Unicode's
	// composed form; userID is the person the request's credentials named,
	// "" for none.
	Moved func(ctx context.Context, userID string, path []string) (location string, gone bool)
}

// Source is the documents' side of an app whose files a service takes in.
// Each reads the server's own record at the moment it is asked; an error is
// a read that failed.
type Source struct {
	// Places are the app's places of files on every install of it that is
	// not taken down yet: each person's own, and each organization's shared
	// one.
	Places func(ctx context.Context) ([]Place, error)
	// Items are what a place holds: folders before what is in them, in the
	// order the app listed each folder, each named as the app showed it.
	Items func(ctx context.Context, place Place) ([]Item, error)
	// Open opens a file's bytes, checked against what the server recorded
	// of them.
	Open func(ctx context.Context, fileID string) (io.ReadCloser, error)
	// Taken tells the documents that the service holds every place of an
	// install, as this Source gave them: the people's passwords for the app
	// go on to the service, and the app is taken down, its data kept for the
	// time an administrator may bring an app back. Where the app's files
	// changed since Places read them, the app stays and Take is handed them
	// again.
	Taken func(ctx context.Context, install string) error
	// Failed tells the documents a place couldn't be taken this time, for
	// the server's log; the app stays as it is.
	Failed func(ctx context.Context, place Place, err error)
}

// Place is one of an app's places of files.
type Place struct {
	// Install is the app's install it belongs to.
	Install string
	// Key is the app's name for it: "mine" for a person's own, "shared"
	// for an organization's.
	Key string
	// PageID is the place's top page, which names it for good.
	PageID string
	// Title is the place's name as it was made.
	Title string
	// Path is the place's path as the app's address showed it ("Files/My
	// files"), in the place's language.
	Path string
	// Owner is the person a place of their own is, nil for a shared one.
	Owner *Person
	// Members are the people of the organization a shared place was for.
	Members []Person
	// Made and Changed are when the place's top was made and last changed.
	Made, Changed time.Time
	// Maker is the account that made the place's top.
	Maker string
}

// Person is someone a place is for.
type Person struct {
	UserID, Name, Email string
	// Manages is true for one who manages the organization: an owner or an
	// administrator.
	Manages bool
}

// Item is a folder or a file in a place.
type Item struct {
	// ID is its page's, for a folder, or its block's, for a file: it names
	// the item for good, however it is renamed or moved.
	ID string
	// Parent is the ID of the folder it is in: the place's PageID at its top.
	Parent string
	// Name is its name as the app showed it, two alike in a folder told
	// apart as the app told them; Path is its path from the app's address.
	Name, Path string
	Folder     bool
	// Made and Changed are when it was made and last changed.
	Made, Changed time.Time
	// Maker is the account that made it.
	Maker string
	// FileID, Size, SHA256 and ContentType are a file's stored file, as the
	// server recorded it.
	FileID      string
	Size        int64
	SHA256      string
	ContentType string
}
