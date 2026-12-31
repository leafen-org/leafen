// Package platformmount makes the platform layer (internal/platform) ready for
// a program that runs a Leafen server: the server alone (cmd/leafen) and the
// desktop app, its window's server and its command line's (desktop). It is
// on in both unless a build has no apps (leafen_noapps), and both start
// themselves again here as its engine child. What it makes is registered
// among the server's services with the others (internal/servicemount): like
// the platform, this package never imports internal/app.
package platformmount

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/agenttools"
	"leafen.org/leafen/internal/appfiles"
	"leafen.org/leafen/internal/appupdate"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/bugreport"
	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/internal/directory"
)

// Service is the platform as a program registers it (app.Service): its
// fields are that type's.
type Service struct {
	Name, Title, Prefix string
	// AppPasswordPaths are where programs log in with app passwords, and
	// Methods what they send there besides a browser's (the apps' endpoints).
	AppPasswordPaths []AppPasswordPath
	Methods          []string
	// OpenToAnyone says a request is to an app's public endpoint an administrator opened.
	OpenToAnyone func(*http.Request) bool
	// ShortAddress is where an app's short address leads (platform.Service's; app.Service's).
	ShortAddress func(ctx context.Context, name string) string
	Routes       func(account.Checks) http.Handler
	Answers      func(context.Context) bool
	Changes      func(*http.Request) bool
	AgentAsks    func(*http.Request) bool
	AgentNames   func(*http.Request) ([]string, error)
	AgentSends   func(*http.Request, string) ([]account.OutsidePlace, error)
	AppQuestion  func(*http.Request, string) (account.AppQuestion, error)
	ToolGroups   []agenttools.Group
	Delivery     func(*delivery.Server)
	Departure    account.Departure
	Lines        func(ctx context.Context, userID string) []Line
	// FrameRoutes are where an app's screen, with no origin of its own,
	// reads its files and opens its rooms (platform.FrameRoutes).
	FrameRoutes []string
	// BodyLimits are the routes that take a larger request than the server's
	// others, by the most bytes each holds (platform.BodyLimits).
	BodyLimits map[string]int64
	// BuildFiles is the folder its screens' build is answered from, and Guest names
	// the guest a request comes from (platform.BuildFiles, platform.Service's
	// Guest): the program hands both to the server's request limits.
	BuildFiles string
	Guest      func(request *http.Request) string
	// BringIn is what of the apps' goes to other Leafens by a link, and comes
	// from one (platform.Service's BringIn).
	BringIn bringin.Service
	// DriveApps are the installed apps the drive offers a person, or with
	// all every one that opens files in it or uses it, for its administrator
	// (platform.Service's DriveApps): the program hands them to the drive.
	DriveApps func(ctx context.Context, userID string, all bool) ([]DriveApp, error)
	// UseDrive hands the apps the drive they keep their files in, and UsesApp
	// and ManagesApp tell the drive who may use and who manages an app
	// (platform's app_files.go).
	UseDrive func(AppDrive)
	// LargestApps are the installed apps that take most of the server's disk
	// (platform.Service's): the notice of a disk almost full names them.
	LargestApps         func(ctx context.Context, userID string, most int) []AppUse
	UsesApp, ManagesApp func(ctx context.Context, appID, userID string) (bool, error)
	// HandedApps are the apps the administrators passed on to someone else, named for a reader (platform's managers.go).
	HandedApps func(ctx context.Context, reader string) (map[string]string, error)
	// AboutApp is an app as the drive tells a person of it (platform.Service's).
	AboutApp func(ctx context.Context, appID, userID string) (name, path, icon string)
	// TakesFiles says whether an app may take now what people sent it.
	TakesFiles func(appID string) bool
	// UseDirectory hands the apps' platform whom people here find, and whether
	// the drive is on (platform.Service's).
	UseDirectory func(shared *directory.Directory, driveOn func(context.Context) bool)
	// PagesApps are the installed apps that show in Leafen's pages: a
	// person's, or with all every one, for an organization's administrator
	// to turn off in its pages (platform.Service's PagesListed).
	PagesApps func(ctx context.Context, userID string, all bool) []PagesApp
	// AppsInstalled are the installed apps by their manifest id, at their
	// versions (platform.Service's): the program hands them to the server's
	// one list of apps (app.Service.AppsInstalled).
	AppsInstalled func(ctx context.Context) map[string]string
	// OpenToCompany counts the apps for every account but the server's
	// guests (account.Standings' Opens).
	OpenToCompany func(ctx context.Context) (int, error)
	// UpdateApp brings one of them to the version Leafen's list has, where it
	// may come by itself (platform.Service's): the server's look for new
	// versions asks it (app.Service.UpdateApp).
	UpdateApp func(ctx context.Context, listed appupdate.Listed) appupdate.Outcome
	// UpdateWaits says why that version waits for the administrator (platform.Service's; app.Service.UpdateWaits).
	UpdateWaits func(ctx context.Context, listed appupdate.Listed) appupdate.Wait
	// ServerSet answers who waited for something of the server's own as it is set (platform.Service's; app.Service.ServerSet).
	ServerSet func(ctx context.Context, by string)
	// AddressAtOutside is what of the apps' keeps the server's address at outside services, and
	// CalledFromOutside says a request is to a webhook of theirs (platform.Service's; app.Service's).
	AddressAtOutside  func(ctx context.Context) (account.AddressAtOutside, error)
	CalledFromOutside func(*http.Request) bool
	// AppNames are the installed apps by their manifest id, named in a
	// person's language (platform.Service's): the program hands them to the
	// person's list of apps working as them (app.Service.AppNames).
	AppNames func(ctx context.Context, userID string) map[string]string
	// AppOutgrown says an app could send what it sees further now than a
	// person was told as they let it (platform.Service's Outgrown): the server
	// lets it do nothing as them until they are asked again (app.Service.AppOutgrown).
	AppOutgrown func(ctx context.Context, appID, userID string) (bool, error)
	// AppPictures says why an app may not have people read pictures at addresses outside
	// (platform.Service's PicturesOutside): the server tells its other services (app.Service.AppPictures).
	AppPictures func(ctx context.Context, person account.Identity, addresses []string) (string, error)
	// AppsReported are the installed apps a report of a problem may be of,
	// with where its reports go (platform.Service's): the program hands them
	// to the server's bug report (app.Service.AppsReported).
	AppsReported func(ctx context.Context, userID string, all bool) []bugreport.InstalledApp
	// AppSlugs are the installed apps' slugs by their manifest id
	// (platform.Service's): the program hands them to the pages, whose
	// "Open app" on an app's own workspace goes to its screen
	// (app.Service.AppSlugs).
	AppSlugs func(ctx context.Context) map[string]string
	// StartApps are the installed apps a person may open, the first installed
	// first (platform.Service's): the program hands them to the server, which
	// keeps the order of the person's start screen (app.Service.StartApps).
	StartApps func(ctx context.Context, userID string) []StartApp
	// Shutdown is the platform's part of the server's stop: its requests and
	// scheduled runs under way end first (platform.Service's).
	Shutdown func(ctx context.Context) error
	// StoreTaken writes what the platform holds in memory of what it took (platform.Service's; app.Service's).
	StoreTaken func(ctx context.Context) error
}

// DriveApp is an installed app as the drive offers it (platform.DriveApp).
type DriveApp struct {
	ID, Slug, Name, Description, Icon, Open        string
	PrimaryMimeTypes, SecondaryMimeTypes           []string
	PrimaryFileExtensions, SecondaryFileExtensions []string
	Makes                                          []DriveAppMake
	SharedDrives                                   bool
	May                                            account.AppMay
	Allowed                                        bool
}

// PagesApp is an installed app that shows in Leafen's pages, by its manifest
// id; its icon's address is "" where its files don't open to the person
// (platform.PagesListing).
type PagesApp struct {
	ID, Slug, Name, Icon string
}

// StartApp is an installed app on a person's start screen (platform.StartApp).
type StartApp struct {
	ID, Name string
	Unread   int
}

// DriveAppMake is a kind of new file an app makes (platform.DriveAppMake).
type DriveAppMake struct {
	Key, Name, MimeType, FileExtension string
}

// Line is an installed app's line among the server's services
// (app.ServiceLine).
type Line struct {
	ID           string
	Name         string
	Path         string
	Icon         string
	People       int64
	StorageBytes int64
}

// AppPasswordPath is where a program logs in by a name and a password, and what it reaches there.
type AppPasswordPath struct {
	Path, Name string
	// Wanted says whether the person has anything to reach there now (app.AppPasswordPath's).
	Wanted func(ctx context.Context, userID string) bool
}

// AppDrive is the drive as the apps that keep files have it, DriveRun a run of
// an app that asks it, and DriveUse what an app's files take (platform's
// AppDrive, DriveRun and DriveUse).
type AppDrive struct {
	On      func(ctx context.Context) bool
	Route   func(request *http.Request, guest bool) bool
	Serve   func(response http.ResponseWriter, request *http.Request, run DriveRun)
	Keep    func(ctx context.Context, run DriveRun, sent DriveSent) (id string, err error)
	Uses    func(ctx context.Context) (map[string]DriveUse, error)
	Take    func(ctx context.Context, appID, userID string, since time.Time) ([]DriveFile, error)
	Clear   func(ctx context.Context, appID string) (kept int, err error)
	Restore func(ctx context.Context, appID string, since time.Time) (int, error)
	Files   appfiles.Drive
	// GuestBytes is what the files people with no account sent an app take.
	GuestBytes func(ctx context.Context, appID string) (int64, error)
	// ForgetGuests lets go of what of theirs no app took in a day.
	ForgetGuests func(ctx context.Context) error
}

// ErrDriveFull is Keep's where the server's disk hasn't the room (platform.ErrDriveFull).
var ErrDriveFull = errors.New("the server's disk hasn't the room for the file")

type DriveSent struct {
	Name, Type string
	Size       int64
	Content    io.Reader
}

type DriveRun struct {
	AppID, AppName string
	Person         string
	Guest          bool
	Visit, Open    string
}

type DriveUse struct{ Bytes, TrashBytes, Files int64 }

// DriveFile is one of an app's files as it is taken out with the rest of its
// data (platform's).
type DriveFile struct {
	ID, Path        string
	Folder          bool
	Size            int64
	Left            string
	Person, Visit   string
	Added, Modified time.Time
	Packed          bool
	Open            func(ctx context.Context) (io.ReadCloser, error)
}

// AppUse is an app and all it takes of the disk (platform's AppUse).
type AppUse struct {
	Name  string
	Bytes int64
}
