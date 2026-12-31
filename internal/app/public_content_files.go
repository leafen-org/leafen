package app

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Published pages show their images, covers, icons and files to visitors,
// and a file is served without a session only
// while what the share link, site or view link shows displays it
// (public_content_shown_files.go), only while the link is on and unexpired,
// and only while the workspace's organization allows public sharing and file
// downloads. A site's own preview image and favicon are served by the same
// owner, and the pictures of a form open to the web at the same address
// (form_picture_files.go).

var publicContentFileOwnerKinds = []string{
	productFileReferenceOwnerBlock, productFileReferenceOwnerRow,
	productFileReferenceOwnerPageIcon, productFileReferenceOwnerPageCover,
	productFileReferenceOwnerDatabaseRowPageIcon, productFileReferenceOwnerDataSourceIcon,
	productFileReferenceOwnerDataSourceCover, productFileReferenceOwnerDatabaseView,
}

func registerPublicContentFileRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+"/public-content/{source}/{key}/files/{fileId}", servePublicContentFile)
	event.Router.GET(apiRoot+publicContentLinkedPdfPath, servePublicLinkedPdf)
}

// publicContentFileActions are the outbound actions a public page's file
// reads must be allowed: a view link isn't publishing to the web, so only
// file downloads decide.
func publicContentFileActions(source string) []string {
	if source == publicContentSourceView {
		return []string{dlpOutboundFileDownloads}
	}
	return []string{dlpOutboundPublicSharing, dlpOutboundFileDownloads}
}

func publicContentFileNotFound(event *core.RequestEvent) error {
	return apiError(event, http.StatusNotFound, errorCodePublicContentNotFound, "Public page not found.")
}

func servePublicContentFile(event *core.RequestEvent) error {
	authorize := authorizePublicContentFile
	if event.Request.PathValue("source") == publicContentSourceForm {
		authorize = authorizePublicFormPicture
	}
	authorization, fileID, dlpActions, ok, failure := authorize(event)
	if !ok {
		return failure
	}
	if err := servePublicProductFile(event, authorization.Workspace, fileID, nil, dlpActions, "private, max-age=300"); err != nil ||
		event.Status() >= http.StatusBadRequest {
		return err
	}
	recordContentReads(event.App, authorization.WorkspaceID, contentReader{Via: contentReadViaShare, Client: event.Request.PathValue("source") + ":" + authorization.AuthorityID},
		[]contentRead{{Kind: "file", ID: fileID, How: contentReadOpen}})
	return nil
}

// authorizePublicContentFile reads a public page's file request: which
// page's authorization shows the file, and which outbound rules decide its
// reading. When ok is false the answer was written and failure is returned.
func authorizePublicContentFile(event *core.RequestEvent) (authorization publicVisibilityAuthorization, fileID string,
	dlpActions []string, ok bool, failure error) {
	key := strings.TrimSpace(event.Request.PathValue("key"))
	fileID = strings.TrimSpace(event.Request.PathValue("fileId"))
	if key == "" || len(key) > maxPublicContentTokenCharacters || !workspaceExportFileRecordIDPattern.MatchString(fileID) {
		return authorization, fileID, nil, false, publicContentFileNotFound(event)
	}
	now := time.Now().UTC()
	authorization, err := authorizePublicContentLink(event.App, event.Request.PathValue("source"), key, now)
	if errors.Is(err, errPublicVisibilityNotFound) {
		return authorization, fileID, nil, false, publicContentFileNotFound(event)
	}
	if err != nil {
		return authorization, fileID, nil, false, apiErrorWithCause(event, http.StatusInternalServerError, errorCodePublicContentFailed,
			"Couldn't load the public page.", "public_content.file", "authorize", errorCodePublicContentFailed, err)
	}
	visible, err := publicContentFileVisible(event.App, authorization, fileID, now)
	if err != nil {
		return authorization, fileID, nil, false, apiErrorWithCause(event, http.StatusInternalServerError, errorCodePublicContentFailed,
			"Couldn't load the public page.", "public_content.file", "reference", errorCodePublicContentFailed, err)
	}
	if !visible {
		return authorization, fileID, nil, false, publicContentFileNotFound(event)
	}
	return authorization, fileID, publicContentFileActions(event.Request.PathValue("source")), true, nil
}

// authorizePublicContentLink reads the share link, site or view link a
// public request comes through; a view link's page names its files and
// pictures with the key its open gave it.
func authorizePublicContentLink(app core.App, source, key string, now time.Time) (publicVisibilityAuthorization, error) {
	switch source {
	case publicContentSourceShare:
		return authorizePublicSharePages(app, key, nil, now)
	case publicContentSourceSite:
		return authorizePublicSitePages(app, key, nil, now)
	case publicContentSourceView:
		return authorizeViewLinkFiles(app, key, now)
	}
	return publicVisibilityAuthorization{}, errPublicVisibilityNotFound
}

// servePublicProductFile serves a workspace file to a visitor: never for a
// workspace being deleted, a file being uploaded or deleted, a disallowed
// content type, or an organization whose policy blocks the actions. It goes
// out as every stored file does (product_file_served_type.go), a text file
// shown as in the app.
func servePublicProductFile(
	event *core.RequestEvent,
	workspace *core.Record,
	fileID string,
	contentTypes map[string]struct{},
	dlpActions []string,
	cacheControl string,
) error {
	countFileReader(event)
	if workspace == nil || workspace.GetString("deletion_job_id") != "" || workspace.GetString("organization") == "" {
		return publicContentFileNotFound(event)
	}
	for _, action := range dlpActions {
		if err := enforceOrganizationDLPOutbound(event.App, workspace.GetString("organization"), action); err != nil {
			return publicContentFileNotFound(event)
		}
	}
	files, err := loadGraphFileAuthorityRecords(event.App, workspace.Id, []string{fileID})
	if err != nil {
		return refusalUnlessStorage(err, func() error { return publicContentFileNotFound(event) })
	}
	if contentTypes != nil {
		if _, allowed := contentTypes[strings.ToLower(files[fileID].ContentType)]; !allowed {
			return publicContentFileNotFound(event)
		}
	}
	record, err := event.App.FindRecordById(filesCollection, fileID)
	if err != nil {
		return refusalUnlessStorage(err, func() error { return publicContentFileNotFound(event) })
	}
	fsys, err := event.App.NewFilesystem()
	if err != nil {
		return err
	}
	defer fsys.Close()
	if err := verifyProductFileStorageIdentity(event.App, fsys, record); err != nil {
		return publicContentFileNotFound(event)
	}
	serving := setStoredFileServing(event.Response.Header(), event.Request, record.GetString("original_name"), record.GetString("content_type"))
	event.Response.Header().Set("Cache-Control", cacheControl)
	event.Response.Header().Set("Referrer-Policy", "no-referrer")
	fileKey := record.BaseFilesPath() + "/" + record.GetString("blob")
	if productFilePosterAsked(event.Request.URL.Query()) {
		return serveProductFilePoster(event, fsys, record)
	}
	preview, outcome := productFilePreviewKey(event.Request.Context(), fsys, record, event.Request.URL.Query().Get("w"))
	switch {
	case preview != "":
		fileKey = preview
	case outcome == productFilePreviewBusy:
		event.Response.Header().Set("Cache-Control", "no-store")
	case outcome == productFilePreviewRefused:
		return refuseProductFilePreview(event)
	}
	// A text or Markdown file shows its text to a visitor as to a member
	// who opens its address (showProductTextFileInline).
	showProductTextFileInline(event.Request, event.Response.Header())
	return serveStoredFile(fsys, event.Response, event.Request, fileKey, productFileResponseName(event.Request, record.GetString("original_name")), serving)
}
