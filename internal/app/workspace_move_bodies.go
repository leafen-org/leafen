package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A move ends as moved only when the bodies its bundle carries arrived: until
// then the old workspace says nothing of deleting it. The old server counts
// them as its bundle is made (workspace_export_whole.go) and keeps the counts
// with the move, the new server counts what came in once its import is done,
// and fewer there ends the move failed, the old workspace taking changes
// again with everything still in it. An import that says what it had to leave
// out isn't held to the counts: the new workspace's owner reads there which
// places those are.

// errorCodeWorkspaceMoveIncomplete is a move whose bodies didn't all arrive.
const errorCodeWorkspaceMoveIncomplete = "LEAFEN_WORKSPACE_MOVE_INCOMPLETE"

// workspaceMoveBodies are the bodies a move carries, or that arrived: their
// blocks but databases, which each server may leave out or put back, and the
// pages with words in them.
type workspaceMoveBodies struct {
	Blocks int `json:"blocks"`
	Pages  int `json:"pages"`
}

// takeBodies counts the bodies among the items that go into a move's bundle.
func (taken *workspaceExportTaken) takeBodies(app core.App, items []workspaceExportInventoryItem) error {
	for _, item := range items {
		switch item.Kind {
		case workspaceExportItemBlock, workspaceExportItemRowPageBlock:
			if item.Value["type"] != graphBlockTypeInlineDatabase {
				taken.Bodies.Blocks++
			}
			content, _ := item.Value["content"].(map[string]any)
			text, _ := content["text"].(string)
			rowID, _ := item.Value["rowId"].(string)
			if text != "" && rowID != "" && rowID != taken.TextRow {
				taken.Bodies.Pages++
				taken.TextRow = rowID
			}
		case workspaceExportItemYgo:
			if words, err := pageHoldsWords(app, mapString(item.Value, "pageId")); err != nil {
				return err
			} else if words {
				taken.Bodies.Pages++
			}
		}
	}
	return nil
}

// pageHoldsWords says whether any block of a page has text.
func pageHoldsWords(app core.App, pageID string) (bool, error) {
	blockIDs := []string{}
	if err := app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_blocks}} WHERE [[page_id]] = {:pageId}`).
		Bind(dbx.Params{"pageId": pageID}).Column(&blockIDs); err != nil {
		return false, err
	}
	document, err := loadRowPageTextDocument(app, pageID)
	if err != nil {
		return false, err
	}
	return docHasText(document, blockIDs), nil
}

// countWorkspaceMoveBodies are the bodies of a workspace that arrived in a
// move: all but the server's own pages, as countWorkspaceMoveContents counts
// them, and its templates', which the bundle carries apart.
func countWorkspaceMoveBodies(app core.App, workspaceID string) (workspaceMoveBodies, error) {
	bodies := workspaceMoveBodies{}
	arrived := `[[page]].[[workspace]] = {:id} AND [[page]].[[database_template]] = FALSE AND ` + workspaceArchiveTargetPageSQL("[[page]]")
	_, err := queryRow(app.DB().NewQuery(`SELECT
		(SELECT COUNT(*) FROM {{leafen_blocks}} AS [[block]] JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = [[block]].[[page_id]]
			WHERE [[block]].[[workspace_id]] = {:id} AND [[block]].[[type]] <> {:database} AND `+arrived+`),
		(SELECT COUNT(*) FROM {{leafen_pages}} AS [[page]]
			WHERE `+arrived+` AND EXISTS (SELECT 1 FROM {{leafen_ygo_documents}} WHERE [[room]] = [[page]].[[id]]))`).
		Bind(dbx.Params{"id": workspaceID, "database": graphBlockTypeInlineDatabase}), &bodies.Blocks, &bodies.Pages)
	return bodies, err
}

// workspaceMoveArrived is what the new server says came in, once it has.
type workspaceMoveArrived struct {
	workspaceMoveBodies
	// LeftOut are the places its import had to leave out, which it names there.
	LeftOut int `json:"leftOut,omitzero"`
}

// status tells the old server how bringing the workspace in goes.
func (in *workspaceMoveIn) status(event *core.RequestEvent) error {
	in.mu.Lock()
	slot := in.held(event)
	marks := event.Request.URL.Query()
	if slot != nil {
		slot.asked(event)
		in.marked(slot, marks)
	}
	in.mu.Unlock()
	if slot == nil {
		return workspaceMoveRefused(event)
	}
	status := in.project(event.App, slot.ownerID, slot.workspaceID, slot)
	if status.JobStatus == durableJobStatusCompleted {
		slot.toldDone.Store(true)
		var err error
		if status.Arrived, err = workspaceMoveArrivedOf(event.App, slot); err != nil {
			return err
		}
	}
	if status.Shown && marks.Has(workspaceMoveChangesMark) {
		changed, err := slot.changedHere(event.App)
		if err != nil {
			return err
		}
		status.Changed = &changed
	}
	return event.JSON(http.StatusOK, status)
}

// workspaceMoveArrivedOf counts what a move brought in.
func workspaceMoveArrivedOf(app core.App, slot *workspaceMoveInSlot) (*workspaceMoveArrived, error) {
	job, err := loadStoredJob(app, slot.jobID, slot.ownerID)
	if err != nil {
		return nil, err
	}
	payload, err := decodeWorkspaceImportPayload(job)
	if err != nil {
		return nil, err
	}
	bodies, err := countWorkspaceMoveBodies(app, slot.workspaceID)
	return &workspaceMoveArrived{workspaceMoveBodies: bodies, LeftOut: payload.ArchiveLeftOut.Count}, err
}

// workspaceMoveShort is what is missing where a move arrived, or nil.
func workspaceMoveShort(sent *workspaceMoveBodies, arrived *workspaceMoveArrived) error {
	if sent == nil || arrived == nil || arrived.LeftOut > 0 || arrived.Blocks >= sent.Blocks && arrived.Pages >= sent.Pages {
		return nil
	}
	return fmt.Errorf("%d of %d blocks and %d of %d pages with words arrived", arrived.Blocks, sent.Blocks, arrived.Pages, sent.Pages)
}

// workspaceMoveSentBodies are the bodies in a move's bundle, as its export
// counted them.
func workspaceMoveSentBodies(app core.App, jobID, actorID string) (*workspaceMoveBodies, error) {
	job, err := loadStoredJob(app, jobID, actorID)
	if err != nil {
		return nil, err
	}
	payload := workspaceExportJobPayload{}
	if err := json.Unmarshal([]byte(job.PayloadJSON), &payload); err != nil {
		return nil, err
	}
	if payload.Taken == nil {
		return nil, errors.New("the bundle has no counts")
	}
	return &payload.Taken.Bodies, nil
}

// keptWorkspaceMoveSent are the counts kept with a move handed over.
func keptWorkspaceMoveSent(app core.App, workspaceID string) (*workspaceMoveBodies, error) {
	stored := ""
	if err := app.DB().NewQuery(`SELECT [[report_json]] FROM {{leafen_workspace_moves_out}} WHERE [[workspace_id]] = {:id}`).
		Bind(dbx.Params{"id": workspaceID}).Row(&stored); err != nil {
		return nil, err
	}
	report := workspaceMoveReport{}
	err := json.Unmarshal([]byte(stored), &report)
	return report.Sent, err
}
