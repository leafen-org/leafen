package servicemount

import (
	"context"
	"net/http"
	"strings"
	"sync"

	"leafen.org/leafen/internal/app"
	"leafen.org/leafen/internal/datafiles"
	"leafen.org/leafen/internal/directory"
	"leafen.org/leafen/internal/platformmount"
	"leafen.org/leafen/internal/servicelinks"
	"leafen.org/leafen/internal/storedfiles"
	"leafen.org/leafen/leafen-drive/drive"
	"leafen.org/leafen/leafen-drive/drive/store"
	v3 "leafen.org/leafen/leafen-drive/drive/v3"
	"leafen.org/leafen/leafen-drive/drive/wopi"
	"leafen.org/leafen/leafen-messenger/messenger"
)

// driveOn says whether Leafen Drive and its office editors answer: while
// the server's administrators have it on (app.ServiceOn), which a server
// reads as it starts; off, its routes aren't mounted at all. The drive asks
// it of each request (drive.Config's Enabled).
func driveOn(context.Context) bool { return app.ServiceOn(drive.Name) }

// officeName is the office's name among the server's services.
const officeName = "office"

// officeOn says whether the office's editors answer beside the drive, as
// the server's administrators have it (drive.Config's Office).
func officeOn(context.Context) bool { return app.ServiceOn(officeName) }

// familyDirectory is the organization the family of services — drive, office,
// calendar, mail — shares on the server (internal/directory): one for them all,
// made, and its file registered with the server's data files, as the first
// service of the family is mounted. So its file, directory.db, opens before
// theirs, which don't open without it, and is in every backup, restore, replica
// and upgrade.
var familyDirectory = sync.OnceValue(func() *directory.Directory {
	shared := directory.New()
	file := shared.DataFile()
	// The messenger finds the server's people in it too, and so do the
	// installed apps, in a build that has them: it stays closed only while
	// all of these are off (datafiles.Rest).
	file.For = append([]string{drive.Name, messenger.Name}, platformmount.FindsPeople...)
	datafiles.Register(file)
	return shared
})

// officeSaveMost is the most an office editor's save may hold: a file's
// whole content goes in one request (WOPI's PutFile, and PutRelativeFile's
// new file), and a document full of pictures runs to a few hundred
// megabytes.
const officeSaveMost = 1 << 30

// platformDriveApps lists the platform's installed apps the drive offers
// (platformmount.Service's DriveApps), set when the platform is mounted;
// nil in a build without it (leafen_noapps).
var platformDriveApps func(ctx context.Context, userID string, all bool) ([]platformmount.DriveApp, error)

// driveInstalledApps hands the drive the platform's installed apps, field by
// field (v3.InstalledApp). It reads platformDriveApps at each call: the drive
// is mounted before the platform. With the platform off it offers none.
func driveInstalledApps(ctx context.Context, userID string, all bool) ([]v3.InstalledApp, error) {
	if platformDriveApps == nil {
		return nil, nil
	}
	found, err := platformDriveApps(ctx, userID, all)
	if err != nil {
		return nil, err
	}
	apps := make([]v3.InstalledApp, 0, len(found))
	for _, each := range found {
		makes := make([]v3.AppMake, 0, len(each.Makes))
		for _, made := range each.Makes {
			makes = append(makes, v3.AppMake(made))
		}
		apps = append(apps, v3.InstalledApp{ID: each.ID, Slug: each.Slug, Name: each.Name, Description: each.Description, Icon: each.Icon,
			Open: each.Open, PrimaryMimeTypes: each.PrimaryMimeTypes, SecondaryMimeTypes: each.SecondaryMimeTypes,
			PrimaryFileExtensions: each.PrimaryFileExtensions, SecondaryFileExtensions: each.SecondaryFileExtensions,
			Makes: makes, SharedDrives: each.SharedDrives, May: each.May, Allowed: each.Allowed})
	}
	return apps, nil
}

// driveScreens are the server's open screens that hear of the drive's
// changes, which the drive tells that something of a person's changed
// (app.TellScreens): its lists follow other people's changes by them. One
// that opens a moment after the drive changed, which it read before, looks
// too (app.MarkEveryScreen). A screen hears of them by the name the open
// socket's contract gives the drive (contracts/open-screen-wire.json).
var driveScreens = v3.Screens{
	Hearing: func() []string { return app.ScreensHearing(app.DriveScreensHear) },
	Tell:    func(userIDs []string) { app.TellScreens(app.DriveScreensHear, userIDs) },
	Changed: func() { app.MarkEveryScreen(app.DriveScreensHear) },
}

// driveReads are the drive's routes that only read though they are sent as a
// POST: what happened to files, and the addresses a file's content, several
// files as one zip and all a person keeps download from for a while. Opening
// a file in its editor isn't one of them: the token it answers writes.
var driveReads = []string{
	"POST " + v3.ActivityRoot + "activity:query",
	"POST " + v3.Root + "files/{fileId}/contentLink",
	"POST " + v3.Root + "files/archive",
	"POST " + v3.TakeoutPath,
	"POST " + v3.Root + "files/{fileId}/download",
	// Each call a batch holds is asked what it does by itself (app.ServeCallWithin).
	"POST " + v3.BatchAlias,
	// A legal matter's search and its export's address, and a detector tried on
	// words, keep nothing.
	"POST " + v3.MatterSearchPath, "POST " + v3.MatterDownloadPath,
	"POST " + v3.ProtectionRoot + "detectors:test",
}

// mountDrive mounts the drive under /drive/ (and the Drive API's upload path
// /upload/drive/) and its office editors under /office/. Its file, drive.db,
// joins the server's data files: opened as the server starts, and in every
// backup, restore, replica and upgrade; the content of its files is kept in its
// area of the server's stored files, which go with them; its notices go by the
// server's mail and push.
func mountDrive() {
	useOffice()
	// The organization's file opens before the drive's (familyDirectory).
	service := drive.New(drive.Config{Enabled: driveOn, Office: officeOn, Directory: familyDirectory(), Outside: app.ServiceOutsideClient(), Within: app.ServeCallWithin,
		InstalledApps: driveInstalledApps, AppPeople: drivePeople, Screens: driveScreens, Secrets: store.Keys{Seal: app.SealForService, Unseal: app.UnsealForService}})
	driveForApps = service
	datafiles.Register(service.DataFile())
	service.StoreFilesIn(storedfiles.Register(drive.Name, service.Holds))
	storedfiles.Releases(drive.Name, service.Released())
	// A link to its files put into another service reads through the server's links: the drive gives its
	// part whole (drive.Service's Links).
	servicelinks.Server().Register(service.Links())
	// The screens offer what leads to it, a copy saved into the drive.
	// Its WebDAV door (v3.DavRoot) takes the methods file programs send, a file
	// as large as an office save, and the person's password made for it; it
	// takes the WebDAV drive app's place, its files and its old address.
	app.RegisterService(app.Service{Name: drive.Name, Title: "Drive", Prefix: "/drive/", Routes: service.DriveRoutes, BuildFiles: "/drive/", Delivery: service.UseDelivery,
		SeenOutside: service.SeenOutside,
		Changes:     app.ChangesBesides(driveReads...), Apps: v3.AppRule, AgentAsks: v3.AgentAsks, AgentSends: service.AgentSends, AppQuestion: service.AppQuestion,
		AgentReads: v3.AgentReads, AgentNames: service.AgentNames,
		// A file or a folder goes to other Leafens by a link, and comes from one (bring_in.go).
		BringIn: service.BringIn(),
		// Its API's answers in JSON go compressed: a folder's list of two hundred items is over half a megabyte.
		JSONReads: []string{v3.Root},
		// The drive's stop, for its and the office's writing requests (drive.Service's Shutdown); once for the service.
		Shutdown:   service.Shutdown,
		StoreTaken: service.StoreTaken, ChangedSince: drive.ChangedSince,
		Invitations: service.Invitations(), Standings: service.Standings(), Departure: service.Departure(), LegalHolds: drive.HoldsInForce, Takeover: service.Takeover(), Uses: service.Uses,
		AccountChanged: service.AccountChanged,
		ToolGroups:     drive.ToolGroups(),
		Lines:          driveLines(service),
		Erasable:       service.Erasable,
		NoticesTool:    drive.NoticesTool,
		// Its search and the links to its files, an office editor's too (app.Service's SearchTool, Links).
		SearchTool: drive.SearchTool, Links: drive.Links(),
		Methods:          []string{"PROPFIND", "PROPPATCH", "MKCOL", "COPY", "MOVE", "LOCK", "UNLOCK"},
		AppPasswordPaths: []app.AppPasswordPath{{Path: v3.DavRoot, Name: "WebDAV"}},
		BodyLimits: append(uploadLimits(v3.UploadAlias), app.BodyLimit{Route: "PUT " + v3.DavRoot + "{path...}", Bytes: v3.UploadMost},
			// A file's pages an editor gives the drive: the drive reads as much of them as it takes, and
			// keeps larger ones as none to be had (v3.PagesBody).
			app.BodyLimit{Route: v3.PagesRoute, Bytes: v3.PagesBody})})
	// A server set up in a language has the fonts its files want read ahead, behind the setup (drive.Service's
	// ReadFontsAhead): the first such file opens with them at once.
	// It opens a page's Word, Excel, PowerPoint and Hangul files in its editors too (app.Service's FileOpeners), in
	// frames with no origin that read the engines' files at their address (FrameRoutes). It is called as the
	// service chooser calls it in each language (app.Service's Names), where those openers and its line say it.
	// It keeps its files in the drive, whose API its screens use: it is off while the drive is (app.Service's Needs).
	app.RegisterService(app.Service{Name: officeName, Title: "Office", Needs: drive.Name,
		Prefix: "/office/", Routes: service.OfficeRoutes, BuildFiles: "/office/",
		FileOpeners: officeFileOpeners(service), ServerLanguage: service.ReadFontsAhead, FrameRoutes: []string{drive.EngineFrameRoute},
		// Off, a file's address in it opens the drive's page of the file.
		WhenOff: drive.OfficePlaceWhenOff,
		// Its line among the server's services, as the drive's and the messenger's; its people are the drive's.
		Lines: officeLines(service), Uses: service.Uses,
		// An outside editor saves to the address its file was opened at, whatever the server's is since.
		CalledFromOutside: func(request *http.Request) bool { return strings.HasPrefix(request.URL.Path, wopi.Root) },
		BodyLimits: []app.BodyLimit{
			{Route: "POST " + wopi.Root + "files/{fileId}/contents", Bytes: officeSaveMost},
			{Route: "POST " + wopi.Root + "files/{fileId}", Bytes: officeSaveMost},
		}})
	// The Drive API's upload path, where a client of it sends content
	// (v3.UploadRoot).
	app.RegisterService(app.Service{Name: drive.Name, Prefix: "/upload/drive/", Routes: service.DriveRoutes, Apps: v3.AppRule, AgentAsks: v3.AgentAsks, AgentSends: service.AgentSends, AppQuestion: service.AppQuestion,
		AgentReads: v3.AgentReads, AgentNames: service.AgentNames,
		BodyLimits: uploadLimits(v3.UploadRoot)})
	// The Drive API's batch path, many calls in one request (v3.BatchPath). The batch itself changes
	// nothing; the server asks of each call in it what it asks of one that comes alone
	// (app.ServeCallWithin).
	app.RegisterService(app.Service{Name: drive.Name, Prefix: "/batch/drive/", Routes: service.DriveRoutes,
		Changes: app.ChangesBesides("POST " + v3.BatchPath), AgentReads: v3.AgentReads})
	// A messenger workflow adds rows to its office sheets.
	handSheets(service)
}

// officeLines is the office's line among the server's services on the
// server's page (drive.Service's OfficeLines).
func officeLines(service *drive.Service) func(context.Context, string) []app.ServiceLine {
	return func(ctx context.Context, userID string) []app.ServiceLine {
		var lines []app.ServiceLine
		for _, line := range service.OfficeLines(ctx, userID) {
			lines = append(lines, app.ServiceLine(line))
		}
		return lines
	}
}

// driveLines is the drive's line among the server's services on the
// server's page. Only the registration at /drive/ carries it: the office's
// and the upload path's are the same service, and its people and bytes
// would count again.
func driveLines(service *drive.Service) func(context.Context, string) []app.ServiceLine {
	return func(ctx context.Context, userID string) []app.ServiceLine {
		var lines []app.ServiceLine
		for _, line := range service.Lines(ctx, userID) {
			lines = append(lines, app.ServiceLine(line))
		}
		return lines
	}
}

// uploadLimits are the drive's routes under root that take a file's
// content, each as large as the drive takes one.
func uploadLimits(root string) []app.BodyLimit {
	var limits []app.BodyLimit
	for _, route := range v3.UploadRoutes(root) {
		limits = append(limits, app.BodyLimit{Route: route, Bytes: v3.UploadMost})
	}
	if root == v3.UploadAlias {
		// What comes into an import by its own address: ZIPs, files and lists.
		for _, route := range v3.DoorRoutes {
			limits = append(limits, app.BodyLimit{Route: route, Bytes: v3.UploadMost})
		}
	}
	return limits
}

// officeFileOpeners hands the documents the kinds of a page's files the
// office opens (drive.Service's FileOpeners), field by field.
func officeFileOpeners(service *drive.Service) []app.ServiceFileOpener {
	openers := []app.ServiceFileOpener{}
	for _, one := range service.FileOpeners() {
		opener := app.ServiceFileOpener{Key: one.Key, Slug: one.Slug, Home: one.Home, Types: one.Types, Edit: one.Edit, Alpha: one.Alpha, Screen: one.Screen}
		for _, made := range one.NewFiles {
			opener.NewFiles = append(opener.NewFiles, app.ServiceNewFile(made))
		}
		openers = append(openers, opener)
	}
	return openers
}
