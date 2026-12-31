package app

import (
	"encoding/json"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A file put in a page waits on the device it was put in on till it can be
// sent, and its person may let go of it there: they log out and keep nothing.
// The blocks that say they wait for it (content_graph_coming_file.go) are
// empty ones again then, to put another file in, rather than for the day after
// which nobody waits for it any more.

// letGoOfPageBlockFileRoute takes the word of a file (comingId) off the blocks
// that wait for it on pages the person writes, the block named among them or
// gone. One that waits for another file, or holds one or a link by now, is
// left as it is. A block moved since is told where it is now, as one the file
// comes to is filled there: its person may write on that page alone.
func letGoOfPageBlockFileRoute(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	pageID := strings.TrimSpace(event.Request.PathValue("pageId"))
	block, found, err := loadStoredNotionBlock(event.App, strings.TrimSpace(event.Request.PathValue("blockId")))
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodePageFileSaveInvalid, "The block couldn't be read.", err)
	}
	if found && block.PageID != pageID {
		pageID = pageOfBlockMovedAway(event, user.Id, block, pageID)
	}
	authorization, err := authorizePageBody(event.App, user.Id, pageID, permissionWorkspaceWrite)
	if err != nil {
		if answered, answer := answerPageWrite(event, user.Id, pageID, err, false, "page-file-let-go"); answered {
			return answer
		}
		return refusalUnlessStorage(err, func() error { return apiError(event, http.StatusNotFound, errorCodePageNotFound, "Page not found.") })
	}
	comingID := strings.TrimSpace(event.Request.URL.Query().Get("comingId"))
	if comingID == "" {
		return apiError(event, http.StatusBadRequest, errorCodePageFileSaveInvalid, "Name the file that isn't coming in comingId.")
	}
	waiting, err := blocksWaitingForFile(event, user.Id, authorization.Workspace.WorkspaceID, pageID, comingID)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodePageFileSaveInvalid, "The blocks that wait for the file couldn't be read.", err)
	}
	for _, block := range waiting {
		err := writeWaitingBlock(event, user.Id, block, func(current storedNotionBlock) (json.RawMessage, error) {
			return contentWaitingForNothing(current.Content, comingID)
		})
		if storageFailure(err) {
			return err
		}
	}
	return event.NoContent(http.StatusNoContent)
}

// contentWaitingForNothing is an empty file block's content with no word of
// the file it waits for.
func contentWaitingForNothing(raw, comingID string) (json.RawMessage, error) {
	fields, coming := map[string]json.RawMessage{}, graphComingFile{}
	if json.Unmarshal([]byte(raw), &fields) != nil || !emptyFileBlockContent(raw) ||
		json.Unmarshal(fields[graphComingFileKey], &coming) != nil || coming.ID != comingID {
		return nil, errPageFileAttachTaken
	}
	delete(fields, graphComingFileKey)
	return json.Marshal(fields)
}
