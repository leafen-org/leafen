// Package appfiles is what the app platform and the drive say to each other of
// the files installed apps keep: whose run asks, what a file is, and why one
// isn't given or kept. The drive keeps the files (leafen-drive/drive's
// app_places.go) and the platform asks for them (internal/platform), neither
// importing the other; the program hands the one to the other as a Drive.
package appfiles

import (
	"context"
	"errors"
	"io"
	"net/http"

	"leafen.org/leafen/internal/account"
)

// Run is a run of an installed app, as the drive hears of it.
type Run struct {
	// AppID is the app's account's ID there, and AppName what it is called.
	AppID, AppName string
	// Person is whose run it is, "" for the app's own.
	Person string
	// Guest is set for a run of someone with no account: Visit is the visit
	// they are on, and Open what the link they came by opens.
	Guest       bool
	Visit, Open string
}

// File is one of an app's files as the platform tells of it.
type File struct {
	ID, Name, Type string
	Size           int64
}

// Sent is a file on its way into an app's place: Size is below zero where it
// isn't known, and Content nil for one that comes in pieces.
type Sent struct {
	Name, Type string
	Size       int64
	Content    io.Reader
}

// Why the drive doesn't do it.
var (
	// ErrOff is the drive off.
	ErrOff = errors.New("appfiles: the drive is off")
	// ErrGone is a file, a folder or an upload that isn't there for who asks.
	ErrGone = errors.New("appfiles: not there")
	// ErrFull is no room for it: the server's disk, or whose drive it goes to.
	ErrFull = errors.New("appfiles: no room")
	// ErrSize is a content larger than was asked for, or than it said.
	ErrSize = errors.New("appfiles: too large")
	// ErrKept is what a rule of the drive's keeps from them: a file that may
	// not be downloaded, a folder they add nothing to, a drive turned off for them.
	ErrKept = errors.New("appfiles: not let")
	// ErrAsked is a request the drive can't read.
	ErrAsked = errors.New("appfiles: not a request of the drive's")
)

// Drive is the drive as the platform asks it for an app's files. What a run
// finds there is the drive's to say (its place.go): a file that isn't there for
// it is ErrGone, whatever else it is.
type Drive interface {
	// AppFiles are those of some IDs that are files there for a run, in the
	// order given; one that isn't there, in the trash or a folder is left out.
	AppFiles(ctx context.Context, run Run, ids []string) ([]File, error)
	// AppFileSeen says whether a file is in an app's place, and then the file
	// as a person sees it at the app's screen, ErrGone where they don't.
	AppFileSeen(ctx context.Context, appID, userID, fileID string) (file File, in bool, err error)
	// ServeAppFile answers a file's bytes to a person who sees it, and
	// ServeAppPass to whom the app gave a pass for it, which the platform has
	// checked; with width in its address, the file's small picture, and with a
	// name to save it as, to be saved under it.
	ServeAppFile(response http.ResponseWriter, request *http.Request, appID, userID, fileID, saveAs string)
	ServeAppPass(response http.ResponseWriter, request *http.Request, run Run, fileID, saveAs string)
	// ServeAppFileOut answers a file's bytes to whoever asks the app at an
	// address it answers itself: ErrKept for one that may not leave, as for a
	// mail (Mailer), to a person's run's person or, for the app's own, to
	// anyone. An error is told before anything is written.
	ServeAppFileOut(response http.ResponseWriter, request *http.Request, run Run, fileID, saveAs string) error

	// StartAppUpload begins a file someone sends an app at its screen, which
	// comes in pieces, and answers its session. TakeAppUpload takes one as the
	// Drive API's resumable upload does: it writes the answer itself, 308 with
	// what it has, till the file is whole, and gives the file then, nil before.
	// DropAppUpload lets go of what came.
	StartAppUpload(ctx context.Context, run Run, sent Sent) (session string, err error)
	TakeAppUpload(response http.ResponseWriter, request *http.Request, run Run, session string) *File
	DropAppUpload(ctx context.Context, run Run, session string) error

	// SendAppFile keeps a file someone sends an app whole. Like one that came
	// in pieces, and a copy of CopyIntoApp's, it waits in the app's place for a
	// run of theirs to put it in a folder, and goes in a day.
	SendAppFile(ctx context.Context, run Run, sent Sent) (File, error)
	// CopyIntoApp makes a copy of a file of a person's drive for an app, and
	// CopyOutOfApp one of an app's file in the person's drive; each as the
	// person may.
	CopyIntoApp(ctx context.Context, run Run, person account.Identity, fileID string) (File, error)
	CopyOutOfApp(ctx context.Context, run Run, person account.Identity, fileID string, to Kept) (File, error)

	// PutAppFile keeps a content as a file of the app's, in a folder of its
	// place, "" for its top, and OpenAppFile opens one's to send it outside:
	// ErrKept for one that may not leave, as for a mail (Mailer).
	PutAppFile(ctx context.Context, run Run, sent Sent, folder string) (File, error)
	OpenAppFile(ctx context.Context, run Run, fileID string) (File, io.ReadCloser, error)

	Mailer
}

// Kept is where a copy of an app's file goes in a person's drive: its name, ""
// for the file's own, and its folder, "" for the drive's top. With Seen the
// person has it by what they see of the app's files in the drive, not by a pass.
type Kept struct {
	Name, Folder string
	Seen         bool
}
