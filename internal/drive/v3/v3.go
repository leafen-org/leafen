// Package v3 is Leafen Drive's API under /drive/v3/, in the shape of Google
// Drive API v3: its resources, their fields, the fields parameter and its
// errors. The drive's screens call it and the drive's agent tools wrap it;
// there is no other API to the drive. A method not yet built answers as the
// Drive API answers a path it doesn't know.
//
// Beside the API's resources it has a few of Leafen's own, in the same shape: a
// person's settings, workspaces (sets of files a person is working on), people
// (whom the share dialog suggests), the making of an access request (the API
// only reads and answers them), letters about an item, the link of a waiting
// share's invitation, and a person's spam and whom they blocked.
package v3

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/directory"
	"leafen.org/leafen/internal/drive/signing"
	"leafen.org/leafen/internal/drive/store"
	"leafen.org/leafen/internal/storedfiles"
)

// Root is the path the API answers under.
const Root = "/drive/v3/"

// UploadRoot is where content goes in, as the Drive API's upload path;
// UploadAlias is the same under the drive's own path, the one the drive's
// screens use.
const (
	UploadRoot  = "/upload/drive/v3/"
	UploadAlias = "/drive/upload/v3/"
)

// UploadMost is the most one request may carry into the drive: a file's
// content sent whole — by media, multipart, a resumable upload in one piece
// (a Drive client library's default) or a WebDAV PUT — up to the 5 TB the Drive
// API takes for a file. Its bytes go into the drive's area piece by piece as
// they arrive, each piece meeting the data disk's floor, so the floor, not
// this, is what bounds a server's disk. The server gives the upload routes it
// as their body limit, past its default 32 MiB.
const UploadMost = 5 << 40

// UploadRoutes are the routes under root (UploadRoot or UploadAlias) that
// take a file's content, as the server's body limits name them.
func UploadRoutes(root string) []string {
	return []string{"POST " + root + "files", "PATCH " + root + "files/{fileId}", "PUT " + root + "files", "PUT " + root + "files/{fileId}"}
}

// ActivityRoot is where the drive answers Google's Drive Activity API, under
// the drive's own path.
const ActivityRoot = "/drive/activity/v2/"

// Google's MIME types for the drive's own kinds of item.
const (
	FolderType   = "application/vnd.google-apps.folder"
	ShortcutType = "application/vnd.google-apps.shortcut"
)

// API answers the drive's API.
type API struct {
	store *store.Store
	// directory is the organization the drive's people and shared drives
	// are in, shared with the family's other services.
	directory *directory.Directory
	checks    account.Checks
	files     *storedfiles.Area
	mux       *routes
	tended    tending
	search    searching
	delivery  delivering
	archives  archiving
	requests  requests
	crowds    crowds
	consoles  consoles
	importing importing
	rewinds   rewinding
	outside   discoveries
	watched   watching
	owning    owning
	// protection is the data protection rules as they are now.
	protection protecting
	// trust is the trust rules as they are now.
	trust trusting
	// paper reads and writes PDFs, for what people sign (signature_finish.go).
	paper signing.Paper
	// outsideClient calls the addresses people give (channels.go).
	outsideClient *http.Client
	// within answers a call of a batch through all the server asks of one that comes alone (batch.go).
	within func(whole, call *http.Request, answer http.ResponseWriter)
	teller channelTeller
	// screens are people's open screens the drive tells of its changes (screens_tell.go).
	screens      Screens
	screenTeller screenTeller
	// hasEditors says whether a person has a package of editors (app_list.go).
	hasEditors func(ctx context.Context, userID, pack string) (bool, error)
	// appPeople says who may use and who manages an installed app, and placed which shared drives
	// are apps' places (place.go).
	appPeople AppPeople
	placed    appPlaces
	// placeUploads are the uploads to apps at work now (place_uploads.go).
	placeUploads sessionsUnder
	// installedApps lists the apps installed on the server that use the drive (installed_apps.go).
	installedApps func(ctx context.Context, userID string, all bool) ([]InstalledApp, error)
}

// New makes the API on the drive's data, given the organization it is in,
// the server's checks about a person and the drive's area of the server's
// stored files, where the content of files is kept (nil refuses content).
func New(data *store.Store, shared *directory.Directory, checks account.Checks, files *storedfiles.Area) *API {
	api := &API{store: data, directory: shared, checks: checks, files: files, mux: &routes{}, paper: pdfPaper{}, watched: watching{lately: map[string]time.Time{}},
		archives: archiving{walks: make(chan struct{}, anonymousWalks)}}
	handle := func(pattern string, method func(http.ResponseWriter, *http.Request, member)) {
		api.mux.HandleFunc(pattern, api.person(method))
	}
	handle(aboutGetHTTPMethod+" "+aboutGetPath, api.about)
	api.adminRoutes(handle)
	api.adminDriveRoutes(handle)
	api.adminStorageRoutes(handle)
	api.restoreRoutes(handle)
	handle(consoleOpenHTTPMethod+" "+ConsolePath, api.admin(api.console))
	handle(activitiesListHTTPMethod+" "+LogPath, api.admin(api.listLog(logOfFiles)))
	handle(activitiesListHTTPMethod+" "+RulesLogPath, api.admin(api.listLog(logOfRules)))
	api.protectionRoutes(handle)
	api.trustRoutes(handle)
	api.retentionRoutes(handle)
	api.vaultRoutes(handle)
	api.mux.HandleFunc("GET "+VaultExportPath+"{key}", api.exportByKey)
	api.mux.HandleFunc("GET "+VaultFoundPath+"{key}", api.foundByKey)
	api.rewindRoutes(handle)
	api.searchesRoutes(handle)
	api.commentRoutes(handle)
	api.captionRoutes(handle)
	api.audienceRoutes(handle)
	api.openRoutes()
	api.editRoutes(handle)
	api.signatureRoutes(handle)
	api.labelRoutes(handle)
	handle("GET "+TakeoutPath, api.takeout)
	handle(DavRoot, api.serveDav)
	api.importRoutes(handle)
	handle("POST "+TakeoutPath, api.prepareTakeout)
	api.mux.HandleFunc("GET "+TakeoutPath+"/{key}", api.takeoutByKey)
	api.mux.HandleFunc("GET "+ContentPath+"{key}", api.contentByKey)
	api.mux.HandleFunc("GET "+ThumbnailPath+"{key}", api.thumbnailByKey)
	api.mux.HandleFunc("GET "+ArchivePath+"{key}", api.archiveByKey)
	handle(filesCreateHTTPMethod+" "+filesCreatePath, api.createFile)
	handle(filesGenerateIDsHTTPMethod+" "+filesGenerateIDsPath, api.generateIDs)
	handle(filesUpdateHTTPMethod+" "+filesUpdatePath, api.updateFile)
	handle(filesDeleteHTTPMethod+" "+filesDeletePath, api.deleteFile)
	handle(filesEmptyTrashHTTPMethod+" "+filesEmptyTrashPath, api.emptyTrash)
	handle(revisionsListHTTPMethod+" "+revisionsListPath, api.listRevisions)
	handle(revisionsGetHTTPMethod+" "+revisionsGetPath, api.getRevision)
	handle(revisionsUpdateHTTPMethod+" "+revisionsUpdatePath, api.updateRevision)
	handle(revisionsDeleteHTTPMethod+" "+revisionsDeletePath, api.deleteRevision)
	handle(revisionsRestoreHTTPMethod+" "+revisionsRestorePath, api.restoreRevision)
	handle(activityQueryHTTPMethod+" "+activityQueryPath, api.queryActivity)
	handle(approvalsStartHTTPMethod+" "+approvalsStartPath, api.startApproval)
	handle(approvalsListHTTPMethod+" "+approvalsListPath, api.listApprovals)
	handle(approvalsGetHTTPMethod+" "+approvalsGetPath, api.approvalAction)
	// A step's segment is matched whole: …/{approvalId}:approve is …/{approvalId}.
	handle(approvalsApproveHTTPMethod+" "+strings.TrimSuffix(approvalsApprovePath, ":approve"), api.approvalAction)
	handle(filesCopyHTTPMethod+" "+filesCopyPath, api.copyFile)
	handle(filesExportHTTPMethod+" "+filesExportPath, api.exportFile)
	handle(filesDownloadHTTPMethod+" "+filesDownloadPath, api.downloadFile)
	handle(filesWatchHTTPMethod+" "+filesWatchPath, api.watchFile)
	handle(changesWatchHTTPMethod+" "+changesWatchPath, api.watchChanges)
	handle(channelsStopHTTPMethod+" "+channelsStopPath, api.stopChannel)
	handle(appsListHTTPMethod+" "+appsListPath, api.listApps)
	handle(appsGetHTTPMethod+" "+appsGetPath, api.getApp)
	handle(appsInstalledHTTPMethod+" "+appsInstalledPath, api.admin(api.listInstalledForAdmin))
	handle(appPlacesListHTTPMethod+" "+appPlacesListPath, api.listAppPlaces)
	handle(operationsGetHTTPMethod+" "+operationsGetPath, api.getOperation)
	api.mux.HandleFunc("POST "+BatchPath, api.batch)
	api.mux.HandleFunc("POST "+BatchAlias, api.batch)
	handle(archiveListHTTPMethod+" "+archiveListPath, api.listArchive)
	api.seenRoutes(handle)
	handle(permissionsListHTTPMethod+" "+permissionsListPath, api.listPermissions)
	handle(permissionsCreateHTTPMethod+" "+permissionsCreatePath, api.createPermission)
	handle(permissionsGetHTTPMethod+" "+permissionsGetPath, api.getPermission)
	handle(permissionsUpdateHTTPMethod+" "+permissionsUpdatePath, api.updatePermission)
	handle(permissionsDeleteHTTPMethod+" "+permissionsDeletePath, api.deletePermission)
	handle(permissionsWithoutAccessHTTPMethod+" "+permissionsWithoutAccessPath, api.listWithoutAccess)
	handle(viewHistoryGetHTTPMethod+" "+viewHistoryGetPath, api.getViewHistory)
	handle(viewHistorySetHTTPMethod+" "+viewHistorySetPath, api.setViewHistory)
	handle(accessProposalsListHTTPMethod+" "+accessProposalsListPath, api.listProposals)
	handle(accessProposalsGetHTTPMethod+" "+accessProposalsGetPath, api.getProposal)
	handle(accessProposalsCreateHTTPMethod+" "+accessProposalsCreatePath, api.requestAccess)
	handle(accessProposalsResolveHTTPMethod+" "+strings.TrimSuffix(accessProposalsResolvePath, ":resolve"), api.resolveProposal)
	handle(permissionsInvitationHTTPMethod+" "+permissionsInvitationPath, api.shareInvitation)
	handle(lettersSendHTTPMethod+" "+lettersSendPath, api.sendLetter)
	handle(filesReportHTTPMethod+" "+filesReportPath, api.reportFile)
	handle(spamDeleteAllHTTPMethod+" "+spamDeleteAllPath, api.deleteSpam)
	handle(spamDeleteHTTPMethod+" "+spamDeletePath, api.deleteSpam)
	handle(blockedListHTTPMethod+" "+blockedListPath, api.listBlocked)
	handle(blockedCreateHTTPMethod+" "+blockedCreatePath, api.blockPerson)
	handle(blockedDeleteHTTPMethod+" "+blockedDeletePath, api.unblockPerson)
	api.mux.HandleFunc("GET "+Root+"pictures/{mark}", api.servePicture)
	handle(peopleListHTTPMethod+" "+peopleListPath, api.people)
	handle(inboxListHTTPMethod+" "+inboxListPath, api.inbox)
	handle(editorOpenHTTPMethod+" "+editorOpenPath, api.openEditor)
	handle(editorGetHTTPMethod+" "+editorGetPath, api.editorState)
	handle(drivesListHTTPMethod+" "+drivesListPath, api.listDrives)
	handle(drivesCreateHTTPMethod+" "+drivesCreatePath, api.createDrive)
	handle(drivesGetHTTPMethod+" "+drivesGetPath, api.getDrive)
	handle(drivesUpdateHTTPMethod+" "+drivesUpdatePath, api.updateDrive)
	handle(drivesDeleteHTTPMethod+" "+drivesDeletePath, api.deleteDrive)
	handle(drivesHideHTTPMethod+" "+drivesHidePath, api.hideDrive(true))
	handle(drivesUnhideHTTPMethod+" "+drivesUnhidePath, api.hideDrive(false))
	api.teamDriveRoutes(handle)
	handle(changesGetStartPageTokenHTTPMethod+" "+changesGetStartPageTokenPath, api.startPageToken)
	handle(changesListHTTPMethod+" "+changesListPath, api.listChanges)
	handle(settingsGetHTTPMethod+" "+settingsGetPath, api.getSettings)
	handle(settingsUpdateHTTPMethod+" "+settingsUpdatePath, api.updateSettings)
	handle(templatesListHTTPMethod+" "+templatesListPath, api.listTemplates)
	handle(templatesSubmitHTTPMethod+" "+templatesSubmitPath, api.submitTemplate)
	handle(templatesUpdateHTTPMethod+" "+templatesUpdatePath, api.updateTemplate)
	handle(templatesRemoveHTTPMethod+" "+templatesRemovePath, api.removeTemplate)
	handle(templateCategoriesCreateHTTPMethod+" "+templateCategoriesCreatePath, api.admin(api.createCategory))
	handle(templateCategoriesRenameHTTPMethod+" "+templateCategoriesRenamePath, api.admin(api.renameCategory))
	handle(templateCategoriesDeleteHTTPMethod+" "+templateCategoriesDeletePath, api.admin(api.deleteCategory))
	handle(defaultTemplatesListHTTPMethod+" "+defaultTemplatesListPath, api.admin(api.listDefaultTemplates))
	handle(defaultTemplatesPublishHTTPMethod+" "+defaultTemplatesPublishPath, api.admin(api.publishDefaultTemplate))
	handle(defaultTemplatesSyncHTTPMethod+" "+defaultTemplatesSyncPath, api.admin(api.syncDefaultTemplate))
	handle(defaultTemplatesMineHTTPMethod+" "+defaultTemplatesMinePath, api.myDefaultTemplates)
	handle(outsideEditorsListHTTPMethod+" "+outsideEditorsListPath, api.listOutsideEditors)
	handle(outsideEditorsCreateHTTPMethod+" "+outsideEditorsCreatePath, api.admin(api.createOutsideEditor))
	handle(outsideEditorsUpdateHTTPMethod+" "+outsideEditorsUpdatePath, api.admin(api.updateOutsideEditor))
	handle(outsideEditorsDeleteHTTPMethod+" "+outsideEditorsDeletePath, api.admin(api.deleteOutsideEditor))
	handle(workspacesListHTTPMethod+" "+workspacesListPath, api.listWorkspaces)
	handle(workspacesCreateHTTPMethod+" "+workspacesCreatePath, api.createWorkspace)
	handle(workspacesUpdateHTTPMethod+" "+workspacesUpdatePath, api.updateWorkspace)
	handle(workspacesDeleteHTTPMethod+" "+workspacesDeletePath, api.deleteWorkspace)
	handle(workspacesListFilesHTTPMethod+" "+workspacesListFilesPath, api.listWorkspaceFiles)
	handle(workspacesAddFileHTTPMethod+" "+workspacesAddFilePath, api.addWorkspaceFile)
	handle(workspacesRemoveFileHTTPMethod+" "+workspacesRemoveFilePath, api.removeWorkspaceFile)
	for _, root := range []string{UploadRoot, UploadAlias} {
		for _, route := range UploadRoutes(root) {
			handle(route, api.upload)
		}
	}
	notFound := func(response http.ResponseWriter, _ *http.Request) {
		writeError(response, http.StatusNotFound, "notFound", "Not Found")
	}
	api.mux.HandleFunc(Root, notFound)
	api.mux.HandleFunc(UploadRoot, notFound)
	api.mux.HandleFunc(UploadAlias, notFound)
	return api
}

// ServeHTTP answers a request under Root, UploadRoot or UploadAlias.
func (api *API) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	api.mux.ServeHTTP(response, request)
}

// person runs a method for the person the request is, a member of the
// drive's organization from their first call: a request with no sign-in or
// key is refused as the Drive API refuses one, and so is an account that may no
// longer act.
func (api *API) person(method func(http.ResponseWriter, *http.Request, member)) http.HandlerFunc {
	return func(response http.ResponseWriter, request *http.Request) {
		// Counted from its start, its own checks of the person included, so
		// a long piece of work stands aside for all its asks (pace).
		defer api.Arrived()()
		request = request.WithContext(context.WithValue(request.Context(), inRequest{}, true))
		// An app's own request comes by ServeApp alone, on the routes that are its.
		if run := runOf(request.Context()); run != nil {
			person, err := api.appMember(request.Context(), run)
			if err != nil {
				writeBackendError(response, err)
				return
			}
			api.answered(method, response, request, person)
			return
		}
		identity, ok := account.FromRequest(request)
		if !ok {
			writeUnsigned(response)
			return
		}
		if api.checks.MayAct != nil {
			may, err := api.checks.MayAct(request.Context(), identity.UserID)
			if err != nil {
				writeBackendError(response, err)
				return
			}
			if !may {
				writeError(response, http.StatusForbidden, "forbidden", "The user does not have access to the drive.")
				return
			}
		}
		person, err := api.join(request.Context(), identity)
		if err != nil {
			writeBackendError(response, err)
			return
		}
		if api.checks.PublicOrigin != nil {
			origin, err := api.checks.PublicOrigin(request)
			if err != nil {
				writeError(response, http.StatusBadRequest, "badRequest", "The request names no address.")
				return
			}
			person.origin = origin
		}
		if request.URL.Query().Get("useDomainAdminAccess") == "true" {
			allowed, err := api.administers(request.Context(), person.UserID)
			if err != nil {
				writeBackendError(response, err)
				return
			}
			if !allowed {
				writeError(response, http.StatusForbidden, "forbidden", "The user is not an administrator of the domain.")
				return
			}
			// Open only: what can't be undone is the admin routes' own, each
			// letting its request in once (ConsoleLets).
			if !api.ConsoleOpen(response, request) {
				return
			}
			person.domainAdmin = true
		}
		// The admin console reaches its API whatever its own unit's settings;
		// everyone else's drive goes by their unit's.
		if !strings.HasPrefix(request.URL.Path, "/drive/admin/") && !strings.HasPrefix(request.URL.Path, "/drive/v1/") {
			if err := api.serviceAllows(request.Context(), person.UserID, identity.Key()); err != nil {
				writeFailure(response, err)
				return
			}
			if identity.App.ID != "" {
				if err := api.appAllows(request.Context(), person.UserID, identity.App.ID); err != nil {
					writeFailure(response, err)
					return
				}
			}
		}
		person.apps = doorOf(request, person)
		api.answered(method, response, request, person)
	}
}

// member is a person of the drive's organization.
type member struct {
	account.Identity
	organizationID string
	rootFolderID   string
	// origin is the server's public address for the request, which links in
	// the answer carry ("" where there is no request, and links stay paths).
	origin string
	// groups, domains and blocks are what is read of them once for a request:
	// the company's groups they are in, the domains whose permissions reach
	// them, and whom they, or who, blocked them; nil reads it each time.
	groups  *inGroups
	domains *inDomains
	blocks  *blocks
	// published is whose files may be open to anyone with the link, read once
	// of each for a request with no sign-in (publishedOnce).
	published *published
	// domainAdmin is the server's administrator asking with
	// useDomainAdminAccess, who manages every shared drive of the organization.
	domainAdmin bool
	// apps is the door the request shows installed apps' files by, nil for none,
	// and run the app's own run that asks, for the app itself (place.go).
	apps *appDoor
	run  *AppRun
}

// join is the person as a member of the drive's organization — the one the
// family's services share, made if there is none yet (directory.Organization)
// — adding them on their first call, and keeping the name and address the
// server gives for them, which the drive shows to the people their files are
// shared with. Which unit they are in is the directory's to keep.
func (api *API) join(ctx context.Context, identity account.Identity) (member, error) {
	if isAppAccount(identity.UserID) {
		return member{}, errors.New("v3: an app's account is no member")
	}
	person := member{Identity: identity, groups: &inGroups{}, domains: &inDomains{}, blocks: &blocks{}}
	db := api.store.DB()
	var name, email, seen string
	err := db.QueryRowContext(ctx, `SELECT organization_id, root_folder_id, display_name, email_address, seen_day FROM members WHERE user_id = ?`,
		identity.UserID).Scan(&person.organizationID, &person.rootFolderID, &name, &email, &seen)
	if err == nil {
		api.seenToday(ctx, identity.UserID, seen)
		if name == identity.Name && email == identity.Email {
			return person, nil
		}
		if _, err := db.ExecContext(ctx, `UPDATE members SET display_name = ?, email_address = ? WHERE user_id = ?`,
			identity.Name, identity.Email, identity.UserID); err != nil {
			return person, err
		}
		// A new address takes the shares waiting for it, once it is proven theirs.
		if email != identity.Email {
			return person, api.takeWaitingShares(ctx, db, identity, Now())
		}
		return person, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return person, err
	}
	organization, err := api.directory.Organization(ctx)
	if err != nil {
		return person, err
	}
	person.organizationID = organization.ID
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return person, err
	}
	defer tx.Rollback()
	// The drive's screens ask several things at once as someone first opens
	// it: whichever of the requests came first has made them a member by now.
	err = tx.QueryRowContext(ctx, `SELECT organization_id, root_folder_id FROM members WHERE user_id = ?`, identity.UserID).
		Scan(&person.organizationID, &person.rootFolderID)
	if err == nil || !errors.Is(err, sql.ErrNoRows) {
		return person, err
	}
	now := Now()
	if _, err = tx.ExecContext(ctx, `INSERT OR IGNORE INTO organizations (id) VALUES (?)`, person.organizationID); err != nil {
		return person, err
	}
	person.rootFolderID = NewID()
	if _, err = tx.ExecContext(ctx, `INSERT INTO files (id, organization_id, name, mime_type, owner_id,
		created_time, modified_time) VALUES (?, ?, 'My Drive', ?, ?, ?, ?)`,
		person.rootFolderID, person.organizationID, FolderType, identity.UserID, now, now); err != nil {
		return person, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO members (user_id, organization_id, root_folder_id,
		joined_time, display_name, email_address) VALUES (?, ?, ?, ?, ?, ?)`, identity.UserID,
		person.organizationID, person.rootFolderID, now, identity.Name, identity.Email); err != nil {
		return person, err
	}
	if err := api.takeWaitingShares(ctx, tx, identity, now); err != nil {
		return person, err
	}
	return person, tx.Commit()
}

// writeError answers an error as Google's APIs shape one.
func writeError(response http.ResponseWriter, status int, reason, message string) {
	writeJSON(response, status, errorBody(status, reason, message))
}

// writeBackendError answers what the drive couldn't do now. The answer says
// nothing of why, as it is anyone's to read; the server's log does
// (failures.go).
func writeBackendError(response http.ResponseWriter, err error) {
	noteFailure(err)
	writeError(response, http.StatusInternalServerError, "backendError", "Backend Error")
}

func writeNotFound(response http.ResponseWriter, id string) {
	writeError(response, http.StatusNotFound, "notFound", "File not found: "+id+".")
}

func writeInvalid(response http.ResponseWriter, message string) {
	writeError(response, http.StatusBadRequest, "invalid", message)
}

func writeForbidden(response http.ResponseWriter, reason, message string) {
	writeError(response, http.StatusForbidden, reason, message)
}

// writeFields answers a resource, or an answer of them, with only the fields asked for.
func writeFields(response http.ResponseWriter, fields string, resource any) {
	writeFieldsStatus(response, http.StatusOK, fields, resource)
}

func writeFieldsStatus(response http.ResponseWriter, status int, fields string, resource any) {
	selection, err := ParseFields(fields)
	if err != nil {
		writeError(response, http.StatusBadRequest, "invalidParameter", "Invalid field selection "+fields)
		return
	}
	writeJSON(response, status, selection.Apply(written(resource)))
}

func writeJSON(response http.ResponseWriter, status int, value any) {
	response.Header().Set("Content-Type", "application/json; charset=UTF-8")
	response.WriteHeader(status)
	encoder := json.NewEncoder(response)
	encoder.SetIndent("", "  ")
	_ = encoder.Encode(value)
}
