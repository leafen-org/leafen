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
	"net/http"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/agenttools"
	"leafen.org/leafen/internal/delivery"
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
	Routes       func(account.Checks) http.Handler
	Answers      func(context.Context) bool
	Changes      func(*http.Request) bool
	AgentAsks    func(*http.Request) bool
	AppQuestion  func(*http.Request, string) (account.AppQuestion, error)
	ToolGroups   []agenttools.Group
	Delivery     func(*delivery.Server)
	Departure    account.Departure
	Lines        func(ctx context.Context, userID string) []Line
	// FrameRoutes are where an app's screen, with no origin of its own,
	// reads its files and opens its rooms (platform.FrameRoutes).
	FrameRoutes []string
	// BuildFiles is the folder its screens' build is answered from, and Guest names
	// the guest a request comes from (platform.BuildFiles, platform.Service's
	// Guest): the program hands both to the server's request limits.
	BuildFiles string
	Guest      func(request *http.Request) string
	// DriveApps are the installed apps the drive offers a person, or with
	// all every one that opens files in it or uses it, for its administrator
	// (platform.Service's DriveApps): the program hands them to the drive.
	DriveApps func(ctx context.Context, userID string, all bool) ([]DriveApp, error)
	// PagesApps are the installed apps that show in Leafen's pages: a
	// person's, or with all every one, for an organization's administrator
	// to turn off in its pages (platform.Service's PagesListed).
	PagesApps func(ctx context.Context, userID string, all bool) []PagesApp
	// AppsInstalled are the installed apps by their manifest id, at their
	// versions (platform.Service's): the program hands them to the server's
	// one list of apps (app.Service.AppsInstalled).
	AppsInstalled func(ctx context.Context) map[string]string
	// AppNames are the installed apps by their manifest id, named in a
	// person's language (platform.Service's): the program hands them to the
	// person's list of apps working as them (app.Service.AppNames).
	AppNames func(ctx context.Context, userID string) map[string]string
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
}
