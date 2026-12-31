package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
	"github.com/reearth/ygo/crdt"
)

// A file preview has "페이지에 추가": the person picks a page and the
// file is added at that page's end as an embed that shows the document in
// the page, an embed block of the same file. The person
// reads the file where it is and edits the page it goes to; a file no page
// can show inline goes as a file row.

type pageFileAddInput struct {
	DestinationPageID string `json:"destinationPageId"`
	// RequestID is the person's request, the same each time it is sent: one
	// sent again adds nothing more (page_file_copy_again.go).
	RequestID string `json:"requestId"`
}

// pageFileAddRequestMax bounds a request's ID.
const pageFileAddRequestMax = 128

type pageFileAddResult struct {
	PageID  string `json:"pageId"`
	BlockID string `json:"blockId"`
}

func addPageBlockFileToPageRoute(event *core.RequestEvent) error {
	personID, block, content, ok, err := pageFileBlock(event, permissionWorkspaceRead)
	if !ok {
		return err
	}
	if held, answer := answerChangeUnderHold(event, personID, block.PageID); held {
		return answer
	}
	input := pageFileAddInput{}
	if err := event.BindBody(&input); err != nil || strings.TrimSpace(input.DestinationPageID) == "" || len(input.RequestID) > pageFileAddRequestMax {
		return apiError(event, http.StatusBadRequest, errorCodePageFileSaveInvalid, "Choose the page to add the file to.")
	}
	record, err := event.App.FindRecordById(filesCollection, content.FileID)
	if storageFailure(err) {
		return err
	}
	if err != nil || record.GetString("workspace") != block.WorkspaceID {
		return apiError(event, http.StatusNotFound, errorCodePageFileSaveInvalid, "No stored file in that block.")
	}
	return addStoredFileToPage(event, personID, block.PageID, input, record, content.Name)
}

// addStoredFileToPage adds a file the person reads to the end of a page they
// edit, under the name it is shown with where it is (name, or the file's own),
// and answers where it went.
func addStoredFileToPage(event *core.RequestEvent, personID, sourcePageID string, input pageFileAddInput, record *core.Record, name string) error {
	destination := strings.TrimSpace(input.DestinationPageID)
	embed := canonicalGraphFileContent(record)
	if name != "" {
		embed.Name = name
	}
	blockID, err := insertPageFileAtEnd(event.Request.Context(), event.App, personID, destination, record.GetString("workspace"), strings.TrimSpace(input.RequestID), sourcePageID, embed)
	// The window that asked says why that page takes no file (page_write_refusal.go).
	if answered, answer := answerPageWrite(event, personID, destination, err, false, "page-file-add"); answered {
		return answer
	}
	if err != nil {
		return apiError(event, http.StatusBadRequest, errorCodePageFileSaveInvalid, "The file couldn't be added to that page.")
	}
	return event.JSON(http.StatusOK, pageFileAddResult{PageID: destination, BlockID: blockID})
}

// previewAddedDocumentHeight is the frame of a document or PDF added to a page from its preview.
const previewAddedDocumentHeight = 480

// insertPageFileAtEnd adds a file to the end of a page of the file's
// workspace, as an embed where the page can show it inline, once for a
// request sent again. sourcePageID is the page it was on.
func insertPageFileAtEnd(
	ctx context.Context, app core.App, actorID, pageID, workspaceID, requestID, sourcePageID string, content graphFileBlockContent,
) (string, error) {
	persistence, ok := app.Store().Get(ygoPersistenceStoreKey).(*pocketBaseYgoPersistence)
	if !ok || persistence == nil {
		return "", errors.New(errorCodePageFileSaveInvalid)
	}
	blockType := graphBlockTypeEmbed
	mediaType := strings.TrimSpace(strings.SplitN(strings.ToLower(content.ContentType), ";", 2)[0])
	if !notionManagedFileContentCompatible(blockType, content) {
		blockType = graphBlockTypeFile
	} else if mediaType == "application/pdf" || officeDocumentPreviewable(mediaType, content.Name) {
		// A document or PDF added from its preview shows 480px of it, across
		// its column (320 for one uploaded into an embed).
		content.Height = previewAddedDocumentHeight
	}
	encoded, err := json.Marshal(content)
	if err != nil {
		return "", err
	}
	blockID := pageFileAddBlockID(actorID, pageID, content.FileID, requestID)
	_, err = persistence.applyContentGraphMutationContext(ctx, actorID, pageID,
		graphMutationInput{MutationID: "file-add:" + security.RandomString(20)},
		pageFileWrite(contentGraphMutationHooks{
			Authorize: func(txApp core.App) (pageAuthorization, error) {
				return authorizePageBody(txApp, actorID, pageID, permissionWorkspaceWrite)
			},
			Prepare: func(txApp core.App, authorization pageAuthorization, _ *crdt.Doc) (contentGraphMutationPreparation, error) {
				// A file stays in its workspace, as the picker lists that workspace's pages.
				if authorization.Workspace.WorkspaceID != workspaceID {
					return contentGraphMutationPreparation{}, errors.New(errorCodePageFileSaveInvalid)
				}
				if _, _, there, err := pageFileBlockThere(txApp, pageID, blockID); err != nil {
					return contentGraphMutationPreparation{}, err
				} else if there {
					return contentGraphMutationPreparation{}, errPageFileThere
				}
				if blockID, err = freePageFileBlockID(txApp, blockID); err != nil {
					return contentGraphMutationPreparation{}, err
				}
				last := ""
				if err := txApp.DB().NewQuery(`
					SELECT COALESCE(MAX([[position]]), '') FROM {{leafen_blocks}}
					WHERE [[page_id]] = {:page} AND COALESCE([[parent_id]], '') = ''
				`).Bind(dbx.Params{"page": pageID}).Row(&last); err != nil {
					return contentGraphMutationPreparation{}, err
				}
				position, err := databasePositionBetween(last, "")
				if err != nil {
					return contentGraphMutationPreparation{}, err
				}
				if err := carryBroughtIn(txApp, sourcePageID, pageID); err != nil {
					return contentGraphMutationPreparation{}, err
				}
				return contentGraphMutationPreparation{Operations: []graphOperation{{
					Kind:  graphOperationKindUpsertBlock,
					Block: &graphBlock{ID: blockID, Position: position, Type: blockType, Content: encoded},
				}}}, nil
			},
		}),
	)
	if errors.Is(err, errPageFileThere) {
		err = nil
	}
	return blockID, err
}
