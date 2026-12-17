//go:build !leafen_noapps

package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/appframe"
	"leafen.org/leafen/internal/webscreens"
)

// A person's app routes: the apps they may use, and opening one, which gives
// the host page a ticket for the app's files and a token for its calls. The
// files themselves load in a frame with no origin of its own, under a policy
// that lets their scripts come only from the app's own files and reach only
// the addresses an administrator approved (docs/app-platform.md 4, T1·T5·T7).

const appFramePrefix = "/apps-frame/"

// appFrameFilesPath is where an app's frame reads its files, under its
// ticket, and appRoomSocketPath where it opens its rooms, by their tickets
// (app_platform_rooms.go).
const (
	appFrameFilesPath = appFramePrefix + "{ticket}/{path...}"
	appRoomSocketPath = apiRoot + appRoomsPath + "/{room}"
)

// appFrameRoutes are an app's frame's routes, which a frame with no origin
// of its own reaches (frame_routes.go); a build without apps has none.
func appFrameRoutes() []string {
	return []string{"GET " + appFrameFilesPath, "GET " + appRoomSocketPath}
}

func registerAppFrameRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+installedAppsListPath, listUsableAppsRoute)
	event.Router.POST(apiRoot+installedAppSessionPath, openAppSessionRoute).Bind(requestBodyLimit(appPlatformInputMaxBytes))
	event.Router.GET(appFrameFilesPath, serveAppFrameFile)
}

func listUsableAppsRoute(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	apps, err := usableApps(event.App, user.Id)
	if err != nil {
		return appPlatformFailure(event, err)
	}
	response := usableAppListResponse{Apps: []usableAppWire{}}
	for _, usable := range apps {
		// The blocks a page can hold and whether a page can open the app beside it.
		blocks := []usableAppBlockWire{}
		for _, block := range usable.Manifest.Surfaces.Blocks {
			blocks = append(blocks, usableAppBlockWire{Key: block.Key, Name: block.Name, DefaultHeight: block.DefaultHeight})
		}
		// And the lines it adds to Leafen's menus.
		slashItems := []usableAppSlashItemWire{}
		for _, item := range usable.Manifest.SlashItems {
			slashItems = append(slashItems, usableAppSlashItemWire{Key: item.Key, Name: item.Name, Keywords: item.Keywords, Action: item.Action, Block: item.Block})
		}
		menuActions := []usableAppMenuActionWire{}
		for _, line := range usable.Manifest.MenuActions {
			menuActions = append(menuActions, usableAppMenuActionWire{Key: line.Key, Name: line.Name, On: line.On, Action: line.Action})
		}
		openers := []usableAppFileOpenerWire{}
		for _, opener := range usable.Manifest.Surfaces.FileOpeners {
			// And the blank files it starts, for the library's "새 문서".
			var made []usableAppNewFileWire
			for _, newFile := range opener.NewFiles {
				made = append(made, usableAppNewFileWire{Type: newFile.Type, Name: newFile.Name})
			}
			openers = append(openers, usableAppFileOpenerWire{Key: opener.Key, Name: opener.Name, Types: opener.Types, Edit: opener.Edit, NewFiles: made})
		}
		// And the tools it moves content from, for the import screen.
		var importSources []usableAppImportSourceWire
		for _, source := range usable.Manifest.Surfaces.ImportSources {
			importSources = append(importSources, usableAppImportSourceWire{Key: source.Key, Name: source.Name, Description: source.Description})
		}
		editors := []usableAppPropertyEditorWire{}
		for _, editor := range usable.Manifest.PropertyEditors {
			editors = append(editors, usableAppPropertyEditorWire{Key: editor.Key, Name: editor.Name, Types: editor.Types, Height: editor.Height})
		}
		response.Apps = append(response.Apps, usableAppWire{
			InstallID: usable.Install.ID, AppID: usable.Install.AppID, Slug: usable.Install.Slug, Name: usable.Manifest.Name,
			IconURL:     appIconURL(event.App, usable.Install, usable.Manifest),
			Description: appTextOrEmpty(usable.Manifest.Description), TenancyKey: usable.TenancyKey, TenancyName: usable.TenancyName,
			// The package installed, which an open frame of the app compares with the one it opened with.
			Digest: usable.Install.PackageHash,
			Blocks: blocks, FullPage: usable.Manifest.Surfaces.FullPage != nil, SidePanel: usable.Manifest.Surfaces.SidePanel != nil, SlashItems: slashItems, MenuActions: menuActions,
			PropertyEditors: editors, FileOpeners: openers, ImportSources: importSources, Automations: usableAppAutomations(usable.Manifest),
		})
	}
	return event.JSON(http.StatusOK, response)
}

func openAppSessionRoute(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	input := appSessionInput{}
	if err := json.NewDecoder(event.Request.Body).Decode(&input); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeAppPlatformInputInvalid,
			refusalMessage("Choose where to open the app.", bodyRefusalReason("app session request", err)))
	}
	// Someone who added the app themselves agrees again once what it may do changed.
	if install, err := loadAppInstall(event.App, event.Request.PathValue("installId")); storageFailure(err) {
		return appPlatformFailure(event, err)
	} else if err == nil {
		needed, err := appConsentNeeded(event.App, install, user.Id)
		if err != nil {
			return appPlatformFailure(event, err)
		}
		if needed != nil {
			return apiError(event, http.StatusConflict, errorCodeAppConsentNeeded, "Agree to what the app may do now.")
		}
	}
	// Only a screen opened on a file, from its block or a database page's
	// files property, is held to that file.
	opened := appOpenedFile{}
	if input.Surface == "fileOpener" {
		opened = appOpenedFile{PageID: strings.TrimSpace(input.PageID), BlockID: strings.TrimSpace(input.FileBlockID),
			PropertyID: strings.TrimSpace(input.FileProperty), FileID: strings.TrimSpace(input.FileID)}
	}
	// A session a key opens stays that connection's (app_platform_session_opener.go).
	openedBy := ""
	if authority, keyed := userKeyOf(event); keyed {
		openedBy = authority.ConnectionID
		if handled, failure := refuseUnchosenApp(event, openedBy, event.Request.PathValue("installId")); handled {
			return failure
		}
	}
	// Their first opening makes the app's pages and databases, and their own in it.
	giveTurnsBack(event.Request)
	session, err := mintAppSession(event.App, user.Id, event.Request.PathValue("installId"), input.TenancyKey, opened, openedBy)
	if errors.Is(err, errAppNotUsable) {
		if appStoppedFor(event.App, user.Id, event.Request.PathValue("installId")) {
			return apiError(event, http.StatusForbidden, errorCodeAppStopped, appStoppedMessage)
		}
		return apiError(event, http.StatusNotFound, errorCodeAppInstallNotFound, "App not found.")
	}
	if err != nil {
		return appPlatformFailure(event, err)
	}
	entry, found := appSurfaceEntry(session.App.Manifest, input.Surface, input.Block, input.Editor, input.Opener, input.ImportSource)
	if !found {
		return apiError(event, http.StatusNotFound, errorCodeAppInstallNotFound, "The app has no such place to open.")
	}
	// The app's own address for the links and addresses it gives people and
	// their programs (a Bitwarden app, Windows Explorer, a clipper): the
	// outward one — written, else the way from outside the administrator
	// chose, else the request's — as its endpoints are told and listed, not
	// the 127.0.0.1 the person happens to have opened Leafen at (2026-11-13:
	// with Tailscale on, the vault still gave its http address).
	origin, err := outwardServerOrigin(event.Request)
	if err != nil {
		return appPlatformFailure(event, err)
	}
	// Leafen's own apps learn whether the person administers the server, so
	// a note about what only they turn on (an outside address) gives them the
	// way there and tells anyone else who can; an app of someone else's never
	// learns it.
	builtin := appInstallBuiltin(event.App, session.App.Install)
	administrator := false
	if builtin {
		if administrator, err = isAdministrator(event.App, user.Id); err != nil {
			return appPlatformFailure(event, err)
		}
	}
	manifestURL, err := appHomeScreenManifestURL(event.App, session.App.Install)
	if err != nil {
		return appPlatformFailure(event, err)
	}
	drawIcon, err := appHomeScreenIconToDraw(event.App, user.Id, manifestURL, session.App.Install, session.App.Manifest)
	if err != nil {
		return appPlatformFailure(event, err)
	}
	// An app that keeps no shared data has nothing to see in its workspace.
	workspaceID := ""
	for _, data := range session.App.Manifest.Data {
		if !data.PerPerson && !data.Hidden {
			workspaceID = session.Workspace.WorkspaceID
		}
	}
	return event.JSON(http.StatusOK, appSessionWire{
		InstallID: session.App.Install.ID, Slug: session.App.Install.Slug, Version: session.App.Manifest.Version, Digest: session.App.Install.PackageHash,
		Name: session.App.Manifest.Name, Developer: appDeveloper(session.App.Manifest, ""), Builtin: builtin,
		TenancyKey: session.App.TenancyKey,
		FrameURL:   appFramePrefix + session.Ticket + "/" + entry, Device: append([]string{}, session.App.Manifest.Device...),
		Token: session.Token, ExpiresAt: session.ExpiresAt, WorkspaceID: workspaceID,
		HomeURL: origin + pagesAddress("/apps/"+session.App.Install.Slug), ManifestURL: manifestURL, Administrator: administrator,
		DrawHomeScreenIcon: drawIcon,
	})
}

// appSurfaceEntry is the file an app opens with in a place: its own page,
// one of its blocks in a page, beside a page, in a database cell, on a file
// or in the import screen's window for one of its tools.
func appSurfaceEntry(manifest appManifest, surface, block, editor, opener, source string) (string, bool) {
	switch surface {
	case "", "page":
		if manifest.Surfaces.FullPage != nil {
			return manifest.Surfaces.FullPage.Entry, true
		}
		return "ui/index.html", true
	case "sidePanel":
		if manifest.Surfaces.SidePanel != nil {
			return manifest.Surfaces.SidePanel.Entry, true
		}
	case "block":
		for _, declared := range manifest.Surfaces.Blocks {
			if declared.Key == block {
				return declared.Entry, true
			}
		}
	case "propertyEditor":
		for _, declared := range manifest.PropertyEditors {
			if declared.Key == editor {
				return declared.Entry, true
			}
		}
	case "fileOpener":
		for _, declared := range manifest.Surfaces.FileOpeners {
			if declared.Key == opener {
				return declared.Entry, true
			}
		}
	case "importSource":
		for _, declared := range manifest.Surfaces.ImportSources {
			if declared.Key == source {
				return declared.Entry, true
			}
		}
	}
	return "", false
}

// serveAppFrameFile serves one of an installed version's ui/ files under a
// valid ticket, never as the server's own origin.
func serveAppFrameFile(event *core.RequestEvent) error {
	ticket := event.Request.PathValue("ticket")
	filePath := event.Request.PathValue("path")
	install, strict, err := readAppFrameTicketStrict(event.App, ticket)
	if err != nil || !strings.HasPrefix(filePath, appPackageTopFolderUI) {
		return event.NoContent(http.StatusNotFound)
	}
	if filePath == appFrameSizesPath {
		return serveAppFrameSizes(event, ticket, install)
	}
	_, manifest, err := loadAppPackage(event.App, install.PackageHash)
	if err != nil {
		return refusalUnlessStorage(err, func() error { return event.NoContent(http.StatusNotFound) })
	}
	webrtc := manifest.Realtime != nil && manifest.Realtime.WebRTC
	file := storedAppPackageFile{}
	kept := false
	// A large file streams from the file storage, ranges and all.
	var stream io.ReadSeekCloser
	if own := appFrameOwnScript(filePath); own != nil {
		file.ContentType, file.Data = "text/javascript; charset=utf-8", own
	} else {
		file, err = findAppPackageFile(event.App, install.PackageHash, filePath)
		if errors.Is(err, sql.ErrNoRows) {
			// One the package keeps compressed beside its name (app_platform_frame_zstd.go).
			file, kept, err = findAppKeptFile(event.App, install.PackageHash, filePath)
		}
		if errors.Is(err, sql.ErrNoRows) {
			return event.NoContent(http.StatusNotFound)
		}
		if err != nil {
			return event.NoContent(failedStatus(event, http.StatusInternalServerError, errorCodeAppPlatformFailed, err))
		}
		if appFrameHTML(file.ContentType) {
			if file.Data, err = loadAppPackageFile(event.App, install.PackageHash, filePath); err != nil {
				return event.NoContent(failedStatus(event, http.StatusInternalServerError, errorCodeAppPlatformFailed, err))
			}
			file.Data = appframe.WithFirstScript(file.Data, appFramePrefix+ticket+"/"+appFrameFirstScriptPath(webrtc))
		} else if !file.inRow() && !kept {
			fsys, reader, err := openAppPackageFile(event.App, file)
			if err != nil {
				return event.NoContent(failedStatus(event, http.StatusInternalServerError, errorCodeAppPlatformFailed, err))
			}
			defer fsys.Close()
			defer reader.Close()
			stream = reader
		}
	}
	origins, err := framingOrigins(event.Request)
	if err != nil {
		return event.NoContent(failedStatus(event, http.StatusInternalServerError, errorCodeAppPlatformFailed, err))
	}
	header := event.Response.Header()
	header.Set("Content-Type", file.ContentType)
	// Strict mode — the server's, or the organization's the ticket carries —
	// sends every outside call through the relay.
	// dropped read: unread, every outside call of the app goes through the relay, the strict side
	if settings, err := loadAppPlatformSettings(event.App); err != nil || settings.StrictNetwork || strict {
		manifest.Network.Direct = nil
	}
	inner := appFrameHTML(file.ContentType) && !appScreenEntry(manifest, filePath)
	header.Set("Content-Security-Policy", appFramePolicy(origins, ticket, manifest, inner))
	// The policy says who frames it (frameAncestorsDirective, or anyone for an
	// inner page); the server's SAMEORIGIN would refuse the app's page.
	header.Del("X-Frame-Options")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Referrer-Policy", "no-referrer")
	// The frame has no origin, so its module scripts and fonts load as
	// cross-origin requests; the ticket, not the origin, guards the files,
	// which are alike to whoever asks (app_platform_frame_sizes.go).
	webscreens.AnswerEveryOrigin(header)
	header.Set("Cross-Origin-Resource-Policy", "cross-origin")
	// The address names the version, so its files never change there; a page
	// is asked for again each time, as its policy follows the strict mode of
	// the moment, and so are Leafen's own scripts, which change with Leafen.
	if appFrameHTML(file.ContentType) || appFrameOwnScript(filePath) != nil {
		header.Set("Cache-Control", "no-cache")
	} else {
		header.Set("Cache-Control", "private, max-age=31536000, immutable")
	}
	if kept {
		return sendAppFrameKept(event, file, filePath)
	}
	if stream != nil {
		return sendAppFrameStream(event, file, filePath, stream)
	}
	return writeFrameBody(event.Response, event.Request, file.ContentType, filePath, file.Data, gzipNow(file.Data))
}

// appFramePolicy is the frame's content security policy: no origin of its
// own (sandbox), scripts and other files only from this version's ticket,
// and outside addresses only of the kinds the administrator approved; only
// Leafen frames it. A page the screen frames itself (inner) has a parent with
// no origin, which no policy can name, so it says nothing of who frames it;
// it has no origin either, and nothing of Leafen's. Origins are the server's
// addresses its pages are opened at (framingOrigins).
func appFramePolicy(origins []string, ticket string, manifest appManifest, inner bool) string {
	ticketed := []string{}
	rooms := []string{}
	for _, origin := range origins {
		ticketed = append(ticketed, origin+appFramePrefix+ticket+"/")
		rooms = append(rooms, appRoomsSource(origin, manifest)...)
	}
	own := strings.Join(ticketed, " ")
	// The screen reads its own files too — a WebAssembly module, an engine's
	// data, blobs and data: addresses it made — which reach no one but Leafen,
	// as its scripts already do.
	connect := append(rooms, own, "blob:", "data:")
	direct := map[string][]string{}
	for _, entry := range manifest.Network.Direct {
		source := appframe.CSPSource(entry.URL)
		if source == "" {
			continue
		}
		for _, kind := range entry.Kinds {
			direct[kind] = append(direct[kind], source)
		}
	}
	sources := func(kind string, base ...string) string {
		list := append(base, direct[kind]...)
		if len(list) == 0 {
			return "'none'"
		}
		return strings.Join(list, " ")
	}
	directives := []string{
		"sandbox allow-scripts allow-forms",
		"default-src 'none'",
		"script-src " + own + map[bool]string{true: " 'wasm-unsafe-eval'"}[manifest.WebAssembly] +
			// Scripts the screen makes, when the app declares it.
			map[bool]string{true: " 'unsafe-eval' 'unsafe-inline'"}[manifest.ScriptEval],
		"style-src " + own + " 'unsafe-inline'",
		"img-src " + sources("img", own, "data:", "blob:"),
		"font-src " + sources("font", own, "data:"),
		"media-src " + sources("media", own, "blob:"),
		"connect-src " + sources("connect", connect...),
		"frame-src " + sources("frame", own),
		// A frame with no origin starts workers only from its own blob: copies
		// (classic ones; browsers refuse it module workers).
		"worker-src " + own + " blob:",
		"manifest-src 'none'",
		"object-src 'none'",
		"form-action 'none'",
		"base-uri 'none'",
	}
	if !inner {
		directives = append(directives, frameAncestorsDirective(origins))
	}
	return strings.Join(directives, "; ")
}

// appScreenEntry says a file is a page Leafen opens one of the app's screens
// at, rather than one the screen frames itself.
func appScreenEntry(manifest appManifest, path string) bool {
	surfaces := manifest.Surfaces
	entries := []string{"ui/index.html"}
	if surfaces.FullPage != nil {
		entries = append(entries, surfaces.FullPage.Entry)
	}
	if surfaces.SidePanel != nil {
		entries = append(entries, surfaces.SidePanel.Entry)
	}
	for _, block := range surfaces.Blocks {
		entries = append(entries, block.Entry)
	}
	for _, opener := range surfaces.FileOpeners {
		entries = append(entries, opener.Entry)
	}
	for _, source := range surfaces.ImportSources {
		entries = append(entries, source.Entry)
	}
	for _, editor := range manifest.PropertyEditors {
		entries = append(entries, editor.Entry)
	}
	return slices.Contains(entries, path)
}

// appRoomsSource opens the frame's connections to the rooms socket, for an
// app that declares realtime rooms.
func appRoomsSource(origin string, manifest appManifest) []string {
	if manifest.Realtime == nil {
		return nil
	}
	socket := strings.Replace(strings.Replace(origin, "https://", "wss://", 1), "http://", "ws://", 1)
	return []string{socket + apiRoot + "/app-rooms/"}
}
