package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
	"github.com/reearth/ygo/crdt"
)

// An upload an empty file block asked for lands in that block though no
// screen shows the block when it ends (2026-11-07: a file sent while the
// person went to another page reached the server, and the block — which only
// the page showing it filled — stayed empty for everyone, and for good once
// that tab was read again). The block must still be the empty one the upload
// was for; one that holds a file or a link by then keeps it. One moved to
// another page of its workspace meanwhile is filled where it is now, if the
// person writes there. So are the blocks that wait for the same file
// (content_graph_coming_file.go): copies made of the block while it waited,
// and the one it was cut and pasted as, the block itself then gone.
type pageFileAttachInput struct {
	FileID string `json:"fileId"`
	// ComingID is what the blocks that wait for the file name it by; empty
	// for an upload no block says it waits for.
	ComingID string `json:"comingId,omitempty"`
}

var (
	errPageFileAttachTaken = errors.New("the block holds a file or a link now")
	errPageFileAttachHeld  = errors.New("the block holds this file already")
)

// emptyFileBlockContent says whether a file block's content holds no file
// and no link.
func emptyFileBlockContent(raw string) bool {
	content := map[string]any{}
	if strings.TrimSpace(raw) == "" {
		return true
	}
	if json.Unmarshal([]byte(raw), &content) != nil {
		return false
	}
	for _, key := range []string{"fileId", "url"} {
		if value, ok := content[key].(string); ok && strings.TrimSpace(value) != "" {
			return false
		}
	}
	return true
}

// pageOfBlockMovedAway is the page a block is in now, for a person who writes
// there, and the page it was asked for in for anyone else, who is answered as
// if the block were gone. A key is held to the page it named (user_key_policy.go).
func pageOfBlockMovedAway(event *core.RequestEvent, personID string, block storedNotionBlock, asked string) string {
	if _, keyed := userKeyOf(event); keyed {
		return asked
	}
	if _, err := authorizePageBody(event.App, personID, block.PageID, permissionWorkspaceWrite); err != nil {
		return asked
	}
	return block.PageID
}

func attachPageBlockFileRoute(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	pageID, blockID := strings.TrimSpace(event.Request.PathValue("pageId")), strings.TrimSpace(event.Request.PathValue("blockId"))
	block, found, err := loadStoredNotionBlock(event.App, blockID)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodePageFileSaveInvalid, "The block couldn't be read.", err)
	}
	if found && block.PageID != pageID {
		pageID = pageOfBlockMovedAway(event, user.Id, block, pageID)
	}
	authorization, err := authorizePageBody(event.App, user.Id, pageID, permissionWorkspaceWrite)
	if err != nil {
		if answered, answer := answerPageWrite(event, user.Id, pageID, err, false, "page-file-attach"); answered {
			return answer
		}
		return refusalUnlessStorage(err, func() error { return apiError(event, http.StatusNotFound, errorCodePageNotFound, "Page not found.") })
	}
	input := pageFileAttachInput{}
	if err := event.BindBody(&input); err != nil || strings.TrimSpace(input.FileID) == "" {
		return apiError(event, http.StatusBadRequest, errorCodePageFileSaveInvalid, "Give the uploaded file to put in the block.")
	}
	_, managed := graphManagedFileBlockTypes[block.Type]
	here := found && block.PageID == pageID && managed
	if !here && strings.TrimSpace(input.ComingID) == "" {
		return apiError(event, http.StatusNotFound, errorCodePageFileSaveInvalid, "No file block there.")
	}
	record, ok, err := pageFileUploaded(event, user.Id, authorization.Workspace.WorkspaceID, input.FileID)
	if !ok {
		return err
	}
	content := canonicalGraphFileContent(record)
	filled := ""
	if here {
		err := attachUploadedFile(event, user.Id, block, content)
		if answered, answer := answerPageWrite(event, user.Id, block.PageID, err, false, "page-file-attach"); answered {
			return answer
		}
		if err != nil && !errors.Is(err, errPageFileAttachTaken) {
			return apiError(event, http.StatusBadRequest, errorCodePageFileSaveInvalid, "The file couldn't be put in the block.")
		}
		if err == nil {
			filled = block.ID
		}
	}
	waiting, err := blocksWaitingForFile(event, user.Id, authorization.Workspace.WorkspaceID, pageID, input.ComingID)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodePageFileSaveInvalid, "The blocks that wait for the file couldn't be read.", err)
	}
	for _, other := range waiting {
		err := attachUploadedFile(event, user.Id, other, content)
		if storageFailure(err) {
			return err
		}
		if err == nil && filled == "" {
			filled = other.ID
		}
	}
	if filled != "" {
		return event.JSON(http.StatusOK, pageFileVersionOf(filled, content))
	}
	if !here {
		return apiError(event, http.StatusNotFound, errorCodePageFileSaveInvalid, "No file block there.")
	}
	return apiError(event, http.StatusConflict, errorCodePageFileSaveInvalid, "The block holds another file or link now.")
}

// maxBlocksWaitingForFile is how many copies of a waiting block one upload fills.
const maxBlocksWaitingForFile = 50

// blocksWaitingForFile are the blocks of the workspace that say they wait for
// the file, on pages the person writes; a key's, on the page it named alone
// (user_key_policy.go).
func blocksWaitingForFile(event *core.RequestEvent, personID, workspaceID, asked, comingID string) ([]storedNotionBlock, error) {
	comingID = strings.TrimSpace(comingID)
	if comingID == "" {
		return nil, nil
	}
	found := []storedNotionBlock{}
	if err := event.App.DB().NewQuery(`
		SELECT [[id]],[[workspace_id]],[[page_id]],[[parent_id]],[[position]],[[type]],[[content]]
		FROM {{leafen_blocks}} WHERE [[workspace_id]] = {:workspace} AND [[type]] IN ('` + strings.Join(workspaceFileHolders, "', '") + `')
			AND json_extract([[content]], '$.` + graphComingFileKey + `.id') = {:id}
		LIMIT {:most}
	`).Bind(dbx.Params{"workspace": workspaceID, "id": comingID, "most": maxBlocksWaitingForFile}).All(&found); err != nil {
		return nil, err
	}
	_, keyed := userKeyOf(event)
	written := map[string]bool{}
	waiting := found[:0]
	for _, block := range found {
		if _, known := written[block.PageID]; !known {
			_, err := authorizePageBody(event.App, personID, block.PageID, permissionWorkspaceWrite)
			if storageFailure(err) {
				return nil, err
			}
			written[block.PageID] = err == nil
		}
		if written[block.PageID] && (!keyed || block.PageID == asked) {
			waiting = append(waiting, block)
		}
	}
	return waiting, nil
}

// attachUploadedFile puts the file in the block, still an empty one of its
// kind; done as well where the block holds this very file already.
func attachUploadedFile(event *core.RequestEvent, personID string, block storedNotionBlock, content graphFileBlockContent) error {
	err := writeWaitingBlock(event, personID, block, func(current storedNotionBlock) (json.RawMessage, error) {
		switch {
		case fileOfBlockContent(current.Content) == content.FileID:
			return nil, errPageFileAttachHeld
		case current.Type != block.Type || !emptyFileBlockContent(current.Content):
			return nil, errPageFileAttachTaken
		case !notionManagedFileContentCompatible(current.Type, content):
			return nil, errors.New(errorCodePageFileSaveInvalid)
		}
		return json.Marshal(content)
	})
	if errors.Is(err, errPageFileAttachHeld) {
		return nil
	}
	return err
}

// writeWaitingBlock writes what contentOf gives of a file block as it is now,
// on the page it was found on.
func writeWaitingBlock(
	event *core.RequestEvent, personID string, block storedNotionBlock, contentOf func(storedNotionBlock) (json.RawMessage, error),
) error {
	persistence, ok := event.App.Store().Get(ygoPersistenceStoreKey).(*pocketBaseYgoPersistence)
	if !ok || persistence == nil {
		return errors.New(errorCodePageFileSaveInvalid)
	}
	_, err := persistence.applyContentGraphMutationContext(
		event.Request.Context(), personID, block.PageID,
		graphMutationInput{MutationID: "file-attach:" + security.RandomString(20)},
		pageFileWrite(contentGraphMutationHooks{
			Authorize: func(txApp core.App) (pageAuthorization, error) {
				return authorizePageBody(txApp, personID, block.PageID, permissionWorkspaceWrite)
			},
			Prepare: func(txApp core.App, _ pageAuthorization, _ *crdt.Doc) (contentGraphMutationPreparation, error) {
				current, found, err := loadStoredNotionBlock(txApp, block.ID)
				if err != nil {
					return contentGraphMutationPreparation{}, err
				}
				if !found || current.PageID != block.PageID {
					return contentGraphMutationPreparation{}, errPageFileAttachTaken
				}
				encoded, err := contentOf(current)
				if err != nil {
					return contentGraphMutationPreparation{}, err
				}
				var parent *string
				if current.ParentID != "" {
					parent = &current.ParentID
				}
				return contentGraphMutationPreparation{Operations: []graphOperation{{
					Kind:  graphOperationKindUpsertBlock,
					Block: &graphBlock{ID: current.ID, ParentID: parent, Position: current.Position, Type: current.Type, Content: encoded},
				}}}, nil
			},
		}),
	)
	return err
}

// fileOfBlockContent is the ID of the uploaded file a block's content names, or nothing.
func fileOfBlockContent(raw string) string {
	content := struct {
		FileID string `json:"fileId"`
	}{}
	if json.Unmarshal([]byte(raw), &content) != nil {
		return ""
	}
	return content.FileID
}
