package app

import (
	"errors"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A form's uploaded cover and icon show to whoever the form opens to, as its
// title does, though most of them can't open the page its database is on: a
// visitor with the link of a form open to the web, and a workspace's member
// answering a members' form. The form gives them those two files and no other
// the page holds, while the form opens to them and shows them, by its view's
// reference to them (settings_file_references.go): closed, given to members
// only, moved to the trash or given another picture, the next read of one is
// refused.

// publicContentSourceForm is a form's own source among the public files'
// addresses, its key the form's link.
const publicContentSourceForm = "form"

// authorizePublicFormPicture reads a request for a web form's picture by the
// form's link, signed in or not: a browser reads a picture without its
// session. Its answers are authorizePublicContentFile's, a refusal the form's
// own (writeFormError).
func authorizePublicFormPicture(event *core.RequestEvent) (authorization publicVisibilityAuthorization, fileID string,
	dlpActions []string, ok bool, failure error) {
	fileID = strings.TrimSpace(event.Request.PathValue("fileId"))
	if !workspaceExportFileRecordIDPattern.MatchString(fileID) {
		return authorization, fileID, nil, false, publicContentFileNotFound(event)
	}
	link, err := loadStoredFormLinkByToken(event.App, strings.TrimSpace(event.Request.PathValue("key")))
	if err == nil {
		err = formShowsPicture(event.App, "", link, fileID)
	}
	if err != nil {
		return authorization, fileID, nil, false, writeFormError(event, err, "picture")
	}
	workspace, err := findRecordRemembered(event.App, workspacesCollection, link.WorkspaceID)
	if err != nil {
		return authorization, fileID, nil, false, refusalUnlessStorage(err, func() error { return publicContentFileNotFound(event) })
	}
	authorization = publicVisibilityAuthorization{Workspace: workspace, WorkspaceID: link.WorkspaceID, AuthorityID: link.ID}
	return authorization, fileID, publicContentFileActions(publicContentSourceForm), true, nil
}

// formShowsPicture refuses unless the form opens to the person — no one for a
// visitor — and its cover or icon now is this uploaded picture, placed there by
// someone who might give it.
func formShowsPicture(app core.App, principalID string, link storedFormLink, fileID string) error {
	if err := authorizeFormDefinition(app, principalID, link); err != nil {
		return err
	}
	_, config, err := loadStoredFormView(app, link.Owner, link.PageID, link.DataSourceID, link.ViewID)
	if err != nil {
		return err
	}
	form, err := storedFormOf(config)
	if err != nil {
		return err
	}
	cover, _ := productFilePresentationID(form.Cover)
	icon, _ := productFilePresentationID(form.Icon)
	if fileID == "" || cover != fileID && icon != fileID || config["leafenFormAudience"] != link.Audience {
		return errFormNotFound
	}
	held, err := settingsHeldFiles(app, link.WorkspaceID, link.PageID, productFileReferenceOwnerDatabaseView, link.ViewID)
	if err != nil {
		return err
	}
	if !slices.Contains(held, fileID) {
		return errFormNotFound
	}
	files, err := availableGraphFileRecords(app, link.WorkspaceID, []string{fileID})
	if err != nil {
		return err
	}
	if file, there := files[fileID]; !there || !strings.HasPrefix(strings.ToLower(file.ContentType), "image/") {
		return errFormNotFound
	}
	return nil
}

// memberFormPictureOpen is whether one of the workspace's forms that opens to
// the person shows the file (product_file_member_read.go).
func memberFormPictureOpen(app core.App, principalID, workspaceID, fileID string) (bool, error) {
	links := []storedFormLink{}
	if err := app.DB().NewQuery(`SELECT [[link]].[[id]], [[link]].[[owner]], [[link]].[[workspace_id]], [[link]].[[page_id]],
			[[link]].[[data_source_id]], [[link]].[[view_id]], [[link]].[[audience]], [[link]].[[enabled]]
		FROM {{leafen_file_references}} [[reference]]
		JOIN {{leafen_form_links}} [[link]] ON [[link]].[[view_id]] = [[reference]].[[owner_id]] AND [[link]].[[page_id]] = [[reference]].[[page_id]]
		WHERE [[reference]].[[file_id]] = {:file} AND [[reference]].[[workspace_id]] = {:workspace} AND [[reference]].[[owner_kind]] = {:view}
			AND [[link]].[[workspace_id]] = {:workspace} AND [[link]].[[enabled]] = 1`).
		Bind(dbx.Params{"workspace": workspaceID, "file": fileID, "view": productFileReferenceOwnerDatabaseView}).All(&links); err != nil {
		return false, err
	}
	for _, link := range links {
		err := formShowsPicture(app, principalID, link, fileID)
		switch {
		case err == nil:
			return true, nil
		case errors.Is(err, errFormNotFound), errors.Is(err, errFormConflict), errors.Is(err, errFormAuthenticationRequired):
		default:
			return false, err
		}
	}
	return false, nil
}

// respondentFormPicture is a form's cover or icon as its respondents are given
// it: none when it names an uploaded picture that is gone, or one the form may
// not show them, as the form then shows.
func respondentFormPicture(app core.App, link storedFormLink, picture string) (string, error) {
	fileID, uploaded := productFilePresentationID(picture)
	if !uploaded {
		return picture, nil
	}
	held, err := settingsHeldFiles(app, link.WorkspaceID, link.PageID, productFileReferenceOwnerDatabaseView, link.ViewID)
	if err != nil {
		return "", err
	}
	files, err := availableGraphFileRecords(app, link.WorkspaceID, []string{fileID})
	if err != nil {
		return "", err
	}
	if _, there := files[fileID]; !there && picture != fileID || there && !slices.Contains(held, fileID) {
		return "", nil
	}
	return picture, nil
}
