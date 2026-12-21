package app

import (
	"encoding/json"
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The answers of the Notion-compatible API's writes, once each was kept
// (notion_kept_write.go): the steps that follow it, then the object as it
// reads now, or as its write tells it.

// answerNotionDatabaseRowPage answers a kept write of a row's page with the
// page as it now is.
func answerNotionDatabaseRowPage(
	event *core.RequestEvent, admission notionDatabaseRowPageAuthorization, written notionWrittenPageFacts,
) error {
	return answerKeptNotionWrite(event, func() map[string]any {
		written.ID = notionWrittenPublicID(event.App, notionObjectIdentityRowPage, admission.Authority.WorkspaceID, admission.Authority.RowID)
		if written.Parent == nil && admission.Container.DataSource != "" {
			written.Parent = notionWrittenDataSourceParent(event.App, admission.Container)
		}
		return notionWrittenPage(event, admission.Identity, written)
	}, func() error {
		response, err := loadNotionDatabaseRowPageResponse(
			event, admission.Identity, admission.Authority.RowID, permissionWorkspaceRead,
		)
		if err != nil {
			return notionDatabaseRowPageReadError(event, err)
		}
		event.Response.Header().Set("Cache-Control", "no-store")
		return event.JSON(http.StatusOK, response)
	})
}

// answerNotionEditedRowPage notes the connection that changed a row's page
// and answers with the page.
func answerNotionEditedRowPage(
	event *core.RequestEvent, admission notionDatabaseRowPageAuthorization, written notionWrittenPageFacts,
) error {
	followNotionWrite(event, "authorship", func() error {
		return recordConnectionStoredMark(event.App, admission.Identity, connectionAuthoredRow,
			admission.Authority.RowID, false, notionBlockEditMark(admission.Authority.UpdatedAt))
	})
	return answerNotionDatabaseRowPage(event, admission, written)
}

// answerNotionWrittenPage answers a kept write of a page with the page as it
// now is, a database's page as one, noting the connection that made it, or
// that changed it when its edit mark moved from before.
func answerNotionWrittenPage(
	event *core.RequestEvent, identity notionOAuthBearerIdentity, pageID, before string, written notionWrittenPageFacts,
) error {
	return answerKeptNotionWrite(event, func() map[string]any {
		written.ID, _ = pageOwnPublicID(pageID)
		return notionWrittenPage(event, identity, written)
	}, func() error {
		response, err := readNotionWrittenPage(event, identity, pageID, before, written.Made)
		if err != nil {
			return notionDatabaseRowPageReadError(event, err)
		}
		event.Response.Header().Set("Cache-Control", "no-store")
		return event.JSON(http.StatusOK, response)
	})
}

// readNotionWrittenPage notes the connection that wrote a page and reads the
// page as the API answers it.
func readNotionWrittenPage(
	event *core.RequestEvent, identity notionOAuthBearerIdentity, pageID, before string, made bool,
) (map[string]any, error) {
	page, err := event.App.FindRecordById(pagesCollection, pageID)
	if err != nil {
		return nil, err
	}
	followNotionWrite(event, "authorship", func() error {
		return recordConnectionWrittenPage(event.App, identity, page, made, before)
	})
	return notionWrittenPageObject(event, identity, page)
}

// notionWrittenDatabase is what a write tells of its database without
// reading it back.
type notionWrittenDatabase struct {
	ID, WorkspaceID string
	// Title is its name as sent, in an answer's form; nil when none was.
	Title []map[string]any
	// Parent, Inline and DataSourceID are a new database's.
	Parent       map[string]any
	Inline       bool
	DataSourceID string
}

// answerNotionWrittenDatabase answers a kept write of a database with the
// database as it now is.
func answerNotionWrittenDatabase(event *core.RequestEvent, identity notionOAuthBearerIdentity, written notionWrittenDatabase) error {
	return answerKeptNotionWrite(event, func() map[string]any {
		id := notionWrittenPublicID(event.App, notionObjectIdentityDatabase, written.WorkspaceID, written.ID)
		object := map[string]any{"object": "database", "id": id, "last_edited_time": notionMinuteTimestamp(time.Now())}
		if origin, err := outwardServerOrigin(event.Request); err == nil {
			object["url"] = notionDatabasePublicURL(origin, id)
		}
		if written.Title != nil {
			object["title"] = written.Title
		}
		if written.DataSourceID != "" {
			object["created_time"], object["parent"] = object["last_edited_time"], written.Parent
			object["is_inline"], object["in_trash"], object["is_locked"] = written.Inline, false, false
			object["data_sources"] = []map[string]any{{
				"id":   notionWrittenPublicID(event.App, notionObjectIdentityDataSource, written.WorkspaceID, written.DataSourceID),
				"name": notionRichTextPlain(written.Title),
			}}
		}
		return object
	}, func() error {
		return serveNotionDatabaseObject(event, identity, written.ID)
	})
}

// answerNotionWrittenDataSource answers a kept write of a data source with
// the source as it now is; written is what the write tells of it besides its
// ID, its "warnings" said with the source too.
func answerNotionWrittenDataSource(
	event *core.RequestEvent, identity notionOAuthBearerIdentity, dataSourceID string, written map[string]any,
) error {
	return answerKeptNotionWrite(event, func() map[string]any {
		object := map[string]any{
			"object": "data_source", "last_edited_time": notionMinuteTimestamp(time.Now()),
			"id": notionWrittenPublicID(event.App, notionObjectIdentityDataSource, identity.WorkspaceID, dataSourceID),
		}
		for field, value := range written {
			object[field] = value
		}
		return object
	}, func() error {
		response, err := loadNotionDataSourceResponse(event.App, event.Request, identity, dataSourceID, permissionWorkspaceRead)
		if err != nil {
			return notionDataSourceReadError(event, err)
		}
		if said, found := written["warnings"]; found {
			response["warnings"] = said
		}
		event.Response.Header().Set("Cache-Control", "no-store")
		return event.JSON(http.StatusOK, response)
	})
}

// answerNotionWrittenView answers a kept write of a view with the view as it
// now is.
func answerNotionWrittenView(event *core.RequestEvent, view notionViewLocation) error {
	return answerKeptNotionWrite(event, func() map[string]any {
		return map[string]any{
			"object": "view", "id": notionWrittenPublicID(event.App, notionObjectIdentityView, view.WorkspaceID, view.ID),
			"name": view.Name, "type": view.Type,
		}
	}, func() error {
		publicID, err := ensureNotionObjectIdentity(event.App, notionObjectIdentityView, view.WorkspaceID, view.ID)
		if err != nil {
			return notionViewReadError(event, err)
		}
		return serveNotionViewRetrieve(event, publicID)
	})
}

// answerNotionWrittenComment answers a kept comment as it now reads, or, to
// a connection that may not read comments, by its ID alone.
func answerNotionWrittenComment(event *core.RequestEvent, target notionCommentTarget, workspaceID, commentID string) error {
	partial := func() map[string]any {
		return map[string]any{"object": "comment", "id": notionWrittenPublicID(event.App, notionObjectIdentityComment, workspaceID, commentID)}
	}
	return answerKeptNotionWrite(event, partial, func() error {
		// Its public identity is stored before anything names it.
		if _, err := notionObjectIdentityPublicID(event.App, notionObjectIdentityComment, workspaceID, commentID); err != nil {
			return notionCommentInternalError(event, err)
		}
		if !notionOAuthHasScope(target.Identity, "comments:read") {
			return event.JSON(http.StatusOK, partial())
		}
		row, err := loadCommentForTarget(event.App, target.nativeTarget(), commentID)
		if err != nil {
			return notionCommentAPIError(event, err)
		}
		projected, err := notionCommentObject(
			event.App, row, newNotionBlockFileCapabilityIssuer(event.Request, target.Identity), target.Identity,
			&notionCommentOriginals{},
		)
		if err != nil {
			return notionCommentAPIError(event, err)
		}
		return event.JSON(http.StatusOK, projected)
	})
}

// answerNotionWrittenFileUpload answers a kept upload, or a kept part of
// one, as it stands.
func answerNotionWrittenFileUpload(
	event *core.RequestEvent, identity notionOAuthBearerIdentity, upload storedProductFileUpload,
) error {
	return answerKeptNotionWrite(event, func() map[string]any {
		object := map[string]any{
			"object": "file_upload", "in_trash": false,
			"id":               notionWrittenPublicID(event.App, notionObjectIdentityFileUpload, upload.WorkspaceID, upload.UploadID),
			"created_time":     notionFileUploadTimestamp(upload.CreatedAt),
			"last_edited_time": notionFileUploadTimestamp(upload.UpdatedAt),
			"status":           notionFileUploadPublicStatus(upload, time.Now().UTC().UnixMilli()),
			"filename":         nil, "content_type": nil, "content_length": nil,
		}
		if upload.OriginalName != "" {
			object["filename"] = upload.OriginalName
		}
		if upload.ContentType != "" {
			object["content_type"] = upload.ContentType
		}
		if upload.TotalSize > 0 {
			object["content_length"] = upload.TotalSize
		}
		return object
	}, func() error { return writeNotionFileUpload(event, identity, upload) })
}

// answerNotionEditedDatabase notes the connection that changed a database
// and answers with the database, title as the request sent it.
func answerNotionEditedDatabase(
	event *core.RequestEvent, identity notionOAuthBearerIdentity, container notionDatabaseContainer, title json.RawMessage,
) error {
	followNotionWrite(event, "authorship", func() error {
		return recordConnectionStoredMark(event.App, identity, connectionAuthoredDatabase, container.ID, false, notionBlockEditMark(container.Updated))
	})
	written := notionWrittenDatabase{ID: container.ID, WorkspaceID: container.WorkspaceID}
	if title != nil {
		written.Title = notionWrittenTitle(title)
	}
	return answerNotionWrittenDatabase(event, identity, written)
}
