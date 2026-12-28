package app

import (
	"errors"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
)

// A file of a database page's "Files & media" property is saved from the app
// that opened it as a block's file is (page_file_save.go): whoever may change
// the page edits it, Leafen tells each of them who else has it open, and a
// save puts the new file in the file's place among the property's files
// only while the property still holds the file that person opened. A
// property's files have no place of their own that outlives a save, so one
// someone replaced or took out since has no newer version to name: the save
// is refused as over a newer version without one, and the person keeps
// theirs as a copy, which goes right after the file, or at the property's
// end once the file is gone. The file a save replaces stays in the page's
// history, as a block's does.

const pageRowFilePath = "/pages/{pageId}/properties/{propertyId}/files/{fileId}"

func registerPageRowFileSaveRoutes(event *core.ServeEvent) {
	limit := requestBodyLimit(4096)
	event.Router.PUT(apiRoot+pageRowFilePath+"/file", savePageRowFileRoute).Bind(limit)
	event.Router.POST(apiRoot+pageRowFilePath+"/file-copy", copyPageRowFileRoute).Bind(limit)
	event.Router.PUT(apiRoot+pageRowFilePath+"/file-open", openPageRowFileRoute).Bind(limit)
	event.Router.DELETE(apiRoot+pageRowFilePath+"/file-open", closePageRowFileRoute).Bind(limit)
}

// pageRowFile is the stored file the path names in a database page's files
// property, for a person who may do what requirement asks of the page; a
// property that no longer holds it answers its files and gone. ok false
// when it answered instead.
func pageRowFile(event *core.RequestEvent, requirement permissionRequirement) (personID string, target rowFileTarget, gone, ok bool, err error) {
	user, signedIn := authenticatedUser(event)
	if !signedIn {
		return "", rowFileTarget{}, false, false, apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	rowID := strings.TrimSpace(event.Request.PathValue("pageId"))
	row, err := authorizeDatabaseRowPage(event.App, user.Id, rowID, requirement)
	if err != nil {
		return "", rowFileTarget{}, false, false, pageRowFileRefused(event, user.Id, rowID, err)
	}
	target, err = rowFileIn(event.App, user.Id, row, strings.TrimSpace(event.Request.PathValue("propertyId")),
		strings.TrimSpace(event.Request.PathValue("fileId")))
	var missing rowFileMissing
	if errors.As(err, &missing) && !missing.NoProperty {
		return user.Id, target, true, true, nil
	}
	if missing.NoProperty {
		return "", rowFileTarget{}, false, false, pageRowFilePropertyMissing(event)
	}
	if err != nil {
		return "", rowFileTarget{}, false, false, refusalUnlessStorage(err, func() error {
			return apiError(event, http.StatusNotFound, errorCodePageFileSaveInvalid, "No stored file there.")
		})
	}
	return user.Id, target, false, true, nil
}

// pageRowFileRefused answers a page the path names that the person can't
// reach as a database page to do what the route asks, as every write to a
// page says why (page_write_refusal.go): an item they may only view is
// refused for that, one in the trash says to restore it, and a page they
// read that is no database's page holds no files property, so the property
// is what wasn't found. Only a page out of their reach is the page not found.
func pageRowFileRefused(event *core.RequestEvent, personID, pageID string, err error) error {
	if answered, answer := answerPageWrite(event, personID, pageID, err, true, "page-row-file"); answered {
		return answer
	}
	return refusalUnlessStorage(err, func() error {
		return apiError(event, http.StatusNotFound, errorCodePageNotFound, "Page not found.")
	})
}

// pageRowFilePropertyMissing answers a page with no files property the path
// names: the property, by the ID sent, is what wasn't found.
func pageRowFilePropertyMissing(event *core.RequestEvent) error {
	return apiError(event, http.StatusNotFound, errorCodePropertyNotFound, "Property not found.")
}

// pageRowFileOpenerKey names a files property's file among the files people
// have open.
func pageRowFileOpenerKey(target rowFileTarget, fileID string) string {
	return "files:" + target.Row.RowID + ":" + target.PropertyID + ":" + fileID
}

// openPageRowFileRoute says a person has a files property's file open, as
// openPageBlockFileRoute does a block's.
func openPageRowFileRoute(event *core.RequestEvent) error {
	personID, target, gone, ok, err := pageRowFile(event, permissionWorkspaceRead)
	if !ok {
		return err
	}
	if gone {
		return apiError(event, http.StatusNotFound, errorCodePageFileSaveInvalid, "No stored file there.")
	}
	name := ""
	// dropped read: the name only tells the file's other openers who has it
	// open; unread, they are told without it.
	_, _ = queryRow(event.App.DB().NewQuery(`SELECT [[name]] FROM {{users}} WHERE [[id]] = {:id}`).Bind(dbx.Params{"id": personID}), &name)
	content := target.content()
	return event.JSON(http.StatusOK, map[string]any{
		"others": pageFileOpenedBy(pageRowFileOpenerKey(target, content.FileID), personID, name), "current": pageFileVersionOf("", content),
	})
}

// closePageRowFileRoute says a person closed a files property's file.
func closePageRowFileRoute(event *core.RequestEvent) error {
	personID, target, _, ok, err := pageRowFile(event, permissionWorkspaceRead)
	if !ok {
		return err
	}
	pageFileClosedBy(pageRowFileOpenerKey(target, strings.TrimSpace(event.Request.PathValue("fileId"))), personID)
	return event.NoContent(http.StatusNoContent)
}

// pageRowFileGone answers a save to a file the property no longer holds:
// over a newer version that can't be named.
func pageRowFileGone(event *core.RequestEvent) error {
	return event.JSON(http.StatusConflict, map[string]any{
		"error": map[string]string{"code": errorCodePageFileVersionStale, "message": "Someone replaced or took out the file since you opened it."},
	})
}

// pageRowFilePut writes a save or a copy of a files property's file as the
// person, checked again inside the change.
func pageRowFilePut(event *core.RequestEvent, personID string, target rowFileTarget, put rowFilePut) (graphFileBlockContent, error) {
	fileID := strings.TrimSpace(event.Request.PathValue("fileId"))
	identity := notionOAuthBearerIdentity{PrincipalID: personID, WorkspaceID: target.Row.WorkspaceID}
	put.Authorize = func(txApp core.App) (pageAuthorization, error) {
		current, err := authorizeNotionDatabaseRowPageCurrent(txApp, identity, target.Row.RowID, permissionWorkspaceWrite)
		if err == nil && current.Authority.ContainerPageID != target.Row.ContainerPageID {
			err = errors.New(errorCodePageFileSaveInvalid)
		}
		return current.Page, err
	}
	put.Again = func(txApp core.App) (rowFileTarget, error) {
		row, err := authorizeDatabaseRowPage(txApp, personID, target.Row.RowID, permissionWorkspaceWrite)
		if err != nil {
			return rowFileTarget{}, err
		}
		return rowFileIn(txApp, personID, row, target.PropertyID, fileID)
	}
	return putRowFile(event.Request.Context(), event.App, personID, target, put)
}

// savePageRowFileRoute puts an uploaded file in place of a files property's
// file, unless someone replaced or took it out since.
func savePageRowFileRoute(event *core.RequestEvent) error {
	personID, target, gone, ok, err := pageRowFile(event, permissionWorkspaceWrite)
	if !ok {
		return err
	}
	input := pageFileSaveInput{}
	if err := event.BindBody(&input); err != nil || strings.TrimSpace(input.FileID) == "" || strings.TrimSpace(input.BaseVersion) == "" {
		return apiError(event, http.StatusBadRequest, errorCodePageFileSaveInvalid, "Give the new file and the version you opened.")
	}
	if gone {
		return pageRowFileGone(event)
	}
	record, ok, err := pageFileUploaded(event, personID, target.Row.WorkspaceID, input.FileID)
	if !ok {
		return err
	}
	namePageFileService(event, personID, input.Service)
	saved, err := pageRowFilePut(event, personID, target, rowFilePut{
		Record: record, BaseVersion: strings.TrimSpace(input.BaseVersion), MutationID: "file-save:" + security.RandomString(20),
	})
	var conflict mcpFileVersionConflict
	if errors.As(err, &conflict) {
		current := pageFileVersionOf("", conflict.current)
		current.SavedBy = conflict.savedBy
		return event.JSON(http.StatusConflict, map[string]any{
			"error":   map[string]string{"code": errorCodePageFileVersionStale, "message": "Someone saved the file since you opened it."},
			"current": current,
		})
	}
	if errors.As(err, new(rowFileMissing)) {
		return pageRowFileGone(event)
	}
	if answered, answer := answerPageWrite(event, personID, target.Row.RowID, err, true, "page-row-file-save"); answered {
		return answer
	}
	if err != nil {
		return refusalUnlessStorage(err, func() error {
			return apiError(event, http.StatusBadRequest, errorCodePageFileSaveInvalid, "The file couldn't be saved here.")
		})
	}
	// An opened-file app keeps saving to the file now in its place.
	if authority, ok := userKeyOf(event); ok {
		from := appOpenedRowFileEntry(target.PropertyID, strings.TrimSpace(event.Request.PathValue("fileId")))
		if err := appOpenedFileFollow(event.App, authority, from, appOpenedRowFileEntry(target.PropertyID, saved.FileID)); err != nil {
			return apiErrorFrom(event, http.StatusInternalServerError, errorCodePageFileSaveInvalid, "The file was saved but can't be saved to again yet.", err)
		}
	}
	return event.JSON(http.StatusOK, pageFileVersionOf("", saved))
}

// copyPageRowFileRoute keeps an uploaded file in a files property right
// after the file, or at its end once the file is gone, as a person's copy
// when someone saved first.
func copyPageRowFileRoute(event *core.RequestEvent) error {
	personID, target, _, ok, err := pageRowFile(event, permissionWorkspaceWrite)
	if !ok {
		return err
	}
	input := pageFileCopyInput{}
	if err := event.BindBody(&input); err != nil || strings.TrimSpace(input.FileID) == "" || len(input.Name) > 1024 || len(input.NumberedName) > 1024 {
		return apiError(event, http.StatusBadRequest, errorCodePageFileSaveInvalid, "Give the uploaded file to keep.")
	}
	record, ok, err := pageFileUploaded(event, personID, target.Row.WorkspaceID, input.FileID)
	if !ok {
		return err
	}
	namePageFileService(event, personID, input.Service)
	earlier, err := pageFilesAskedBefore(event.App, personID, target.Row.WorkspaceID, input.Earlier)
	if err != nil {
		return err
	}
	copied, err := pageRowFilePut(event, personID, target, rowFilePut{
		Record: record, AsCopy: true, Name: strings.TrimSpace(input.Name), Numbered: strings.TrimSpace(input.NumberedName), Earlier: earlier,
		Reaches:    pageFileCopyReaches(event, func(fileID string) string { return appOpenedRowFileEntry(target.PropertyID, fileID) }),
		MutationID: "file-copy:" + security.RandomString(20),
	})
	if answered, answer := answerPageWrite(event, personID, target.Row.RowID, err, true, "page-row-file-copy"); answered {
		return answer
	}
	if err != nil {
		return refusalUnlessStorage(err, func() error {
			return apiError(event, http.StatusBadRequest, errorCodePageFileSaveInvalid, "The copy couldn't be kept here.")
		})
	}
	// An opened-file app keeps saving to the copy it kept.
	if authority, ok := userKeyOf(event); ok {
		if err := appOpenedFileKeep(event.App, authority, appOpenedRowFileEntry(target.PropertyID, copied.FileID)); err != nil {
			return apiErrorFrom(event, http.StatusInternalServerError, errorCodePageFileSaveInvalid, "The copy was kept but can't be saved to yet.", err)
		}
	}
	return event.JSON(http.StatusOK, pageFileVersionOf("", copied))
}
