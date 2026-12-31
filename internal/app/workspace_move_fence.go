package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A workspace moving to another Leafen server (workspace_move_out.go) takes
// no more changes from the moment it starts to be sent, so the copy holds
// everything, and keeps none once it has moved: it stays, reading only,
// pointing to its new place, until its owner deletes it. Its owner may still
// do what owners do — delete it, export it, move it again if sending
// failed, or say where it is when the new server doesn't answer
// (workspace_move_unheard.go). The fence is checked where every change is allowed
// (decideWorkspaceAccess), from what is kept in memory.

const (
	workspaceMoveSending = "sending"
	workspaceMoveMoved   = "moved"
	workspaceMoveFailed  = "failed"
)

// workspaceMoveFences are the workspaces sending or moved, by their new place,
// and until when one that just began still takes what was on its way
// (workspace_move_gather.go).
var workspaceMoveFences = struct {
	sync.RWMutex
	loaded  bool
	to      map[string]string
	gathers map[string]time.Time
}{to: map[string]string{}, gathers: map[string]time.Time{}}

// workspaceMovedTo is where a workspace that takes no changes went, or false.
func workspaceMovedTo(app core.App, workspaceID string) (string, bool) {
	workspaceMoveFences.RLock()
	if workspaceMoveFences.loaded {
		to, moved := workspaceMoveFences.to[workspaceID]
		workspaceMoveFences.RUnlock()
		return to, moved
	}
	workspaceMoveFences.RUnlock()
	workspaceMoveFences.Lock()
	defer workspaceMoveFences.Unlock()
	if !workspaceMoveFences.loaded {
		rows := []struct {
			WorkspaceID string `db:"workspace_id"`
			MovedTo     string `db:"moved_to"`
		}{}
		// Before the table is made (an old data folder starting), nothing is fenced.
		// dropped read: unread, it isn't kept as loaded and the next call reads again; a move put under way is fenced as it starts
		if err := app.DB().NewQuery(`SELECT [[workspace_id]], [[moved_to]] FROM {{leafen_workspace_moves_out}}
			WHERE ` + workspaceMoveFencesSQL("[[state]]", "[[step]]")).All(&rows); err != nil {
			return "", false
		}
		for _, row := range rows {
			workspaceMoveFences.to[row.WorkspaceID] = row.MovedTo
		}
		workspaceMoveFences.loaded = true
	}
	to, moved := workspaceMoveFences.to[workspaceID]
	return to, moved
}

// workspaceMoveFencesSQL says a move of this state and step fences its
// workspace: one being sent, past waiting for what goes on in it
// (workspace_move_wait.go), or moved.
func workspaceMoveFencesSQL(state, step string) string {
	return `(` + state + ` = '` + workspaceMoveMoved + `' OR ` + state + ` = '` + workspaceMoveSending + `' AND ` + step + ` != '` + workspaceMoveStepWait + `')`
}

// rereadWorkspaceMoveFences reads what is fenced anew, where a change of it
// may not have been kept.
func rereadWorkspaceMoveFences() {
	workspaceMoveFences.Lock()
	workspaceMoveFences.loaded, workspaceMoveFences.to = false, map[string]string{}
	clear(workspaceMoveFences.gathers)
	workspaceMoveFences.Unlock()
}

// refuseMovedWorkspaceMove refuses to move a workspace that moved already,
// before anything of the move begins: the new server has its pages and would
// refuse them, and a move that failed for it would take the fence off here
// and forget where the workspace went.
func refuseMovedWorkspaceMove(event *core.RequestEvent, workspaceID string) bool {
	move := struct {
		State   string `db:"state"`
		MovedTo string `db:"moved_to"`
	}{}
	err := event.App.DB().NewQuery(`SELECT [[state]], [[moved_to]] FROM {{leafen_workspace_moves_out}} WHERE [[workspace_id]] = {:id}`).
		Bind(dbx.Params{"id": workspaceID}).One(&move)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		_ = apiErrorFrom(event, http.StatusInternalServerError, errorCodeWorkspaceMoveFailed, "Couldn't read the workspace's move.", err)
		return true
	}
	if move.State != workspaceMoveMoved {
		return false
	}
	_ = apiError(event, http.StatusConflict, errorCodeWorkspaceMoveAlreadyMoved,
		"This workspace moved to "+move.MovedTo+" already and stays here only to be read.")
	return true
}

// workspaceMoveFence refuses more than reading a page of a workspace that is
// moving or moved to another server, whatever the page grants: a workspace's
// writes, its pages' (comments and edits) and its rows' are decided here.
func workspaceMoveFence(app core.App, workspaceID string, minimum pageAccessRole) error {
	if minimum <= pageAccessRoleView {
		return nil
	}
	if _, moved := workspaceMovedTo(app, workspaceID); moved && !workspaceMoveGathering(workspaceID) {
		return &permissionError{code: errorCodePermissionDenied, reason: permissionReasonWorkspaceMoved}
	}
	return nil
}

// setWorkspaceMove keeps a move's state, fencing the workspace while it is
// being sent and once it has moved, and lifting the fence when sending failed
// or waits.
func setWorkspaceMove(app core.App, workspaceID, actorID, movedTo, state, step, errorCode string, report any) error {
	encoded := "{}"
	if report != nil {
		raw, err := json.Marshal(report)
		if err != nil {
			return err
		}
		encoded = string(raw)
	}
	before := readWorkspaceMoveOut(app, workspaceID)
	now := time.Now().UnixMilli()
	if _, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_workspace_moves_out}} ([[workspace_id]], [[actor_id]], [[moved_to]], [[state]], [[step]], [[error_code]],
			[[report_json]], [[started_at]], [[updated_at]])
		VALUES ({:workspaceId}, {:actorId}, {:movedTo}, {:state}, {:step}, {:errorCode}, {:report}, {:now}, {:now})
		ON CONFLICT ([[workspace_id]]) DO UPDATE SET [[actor_id]] = excluded.[[actor_id]], [[moved_to]] = excluded.[[moved_to]],
			[[state]] = excluded.[[state]], [[step]] = excluded.[[step]], [[error_code]] = excluded.[[error_code]],
			[[report_json]] = excluded.[[report_json]],
			[[started_at]] = CASE WHEN excluded.[[state]] = 'sending' AND [[leafen_workspace_moves_out]].[[state]] != 'sending'
				THEN excluded.[[started_at]] ELSE [[leafen_workspace_moves_out]].[[started_at]] END,
			[[updated_at]] = excluded.[[updated_at]]
	`).Bind(dbx.Params{
		"workspaceId": workspaceID, "actorId": actorID, "movedTo": movedTo, "state": state, "step": step,
		"errorCode": errorCode, "report": encoded, "now": now,
	}).Execute(); err != nil {
		return err
	}
	// A failed move needs its code no more (workspace_move_resume.go), but
	// one whose end this server hasn't heard, or has yet to tell
	// (workspace_move_unheard.go); a moved one keeps it to ask what is
	// public there (workspace_move_follow.go).
	if state == workspaceMoveFailed && step != workspaceMoveStepUnheard && step != workspaceMoveStepApart && step != workspaceMoveStepKept {
		_ = forgetWorkspaceMoveOutCode(app, workspaceID)
	}
	workspaceMovedTo(app, workspaceID)
	workspaceMoveFences.Lock()
	waited := before.State != workspaceMoveSending || before.Step == workspaceMoveStepWait
	if state == workspaceMoveFailed || state == workspaceMoveSending && step == workspaceMoveStepWait {
		delete(workspaceMoveFences.to, workspaceID)
		delete(workspaceMoveFences.gathers, workspaceID)
	} else {
		workspaceMoveFences.to[workspaceID] = movedTo
		if state == workspaceMoveSending && waited {
			workspaceMoveFences.gathers[workspaceID] = time.Now().Add(workspaceMoveGather)
		} else if state != workspaceMoveSending {
			delete(workspaceMoveFences.gathers, workspaceID)
		}
	}
	workspaceMoveFences.Unlock()
	// Open editors of the workspace reopen reading only, or writing again.
	recheckCollaborationAccessAfterCommit(app)
	// And every open screen reads its workspaces' standing again, as the move
	// waits, begins, ends or fails, or asks its owner something, not at each of its steps.
	if before.State != state || workspaceMoveStepStands(before.Step) != workspaceMoveStepStands(step) {
		noteWorkspaceLookChangedAfterCommit(app)
	}
	return nil
}

// workspaceMoveStepStands is a step a move stands at till something else
// happens, or "" for one it passes: a screen follows those by itself.
func workspaceMoveStepStands(step string) string {
	switch step {
	case workspaceMoveStepWait, workspaceMoveStepUnheard, workspaceMoveStepApart, workspaceMoveStepKept:
		return step
	}
	return ""
}
