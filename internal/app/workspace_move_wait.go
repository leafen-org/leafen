package app

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A workspace's move begins once what goes on in the workspace is done: an
// import, a copy, a move of many blocks or pages, a file still being
// uploaded. Moved in the middle of an import of 400 files the workspace went
// with 48 of them, and the import, its workspace taking no changes any more,
// stopped there: the rest was in neither place.
//
// Until then the move stands at the step "wait", which fences nothing: the
// workspace takes changes as before, and what it waits for is told, read
// anew each time. The new server hears that the move is coming and keeps its
// code open for it. Work that ended another way — failed, canceled — is done
// too. The move doesn't wait for what only reads, for a way back that is
// stuck (undo_hold_reading.go), for work set for later, nor for files that
// stopped coming, and nothing keeps it waiting for more than a day: it stops
// then, saying what it waited for. Its owner may cancel it meanwhile.

const (
	workspaceMoveStepExport = "export"
	workspaceMoveStepWait   = "wait"
)

// errorCodeWorkspaceMoveWaited is a move that waited its day in vain.
const errorCodeWorkspaceMoveWaited = "LEAFEN_WORKSPACE_MOVE_WAITED"

var (
	workspaceMoveWaitsAtMost = 24 * time.Hour
	workspaceMoveWaitLook    = 2 * time.Second
	// workspaceMoveWaitSaid is how often the new server hears that the move
	// still comes.
	workspaceMoveWaitSaid = time.Minute
	// workspaceMoveWaitAnswer is how long a new server that doesn't answer is
	// asked again once the work is done.
	workspaceMoveWaitAnswer = 10 * time.Minute
	// Files that stopped coming aren't waited for: one being uploaded, whose
	// parts come one after another, and an import's, of which none is made
	// into a page before all are here.
	workspaceMoveUploadIdle = 2 * time.Minute
	workspaceMoveBatchIdle  = 10 * time.Minute
	// workspaceMoveWaitAhead leaves out work set for later than a job that is
	// tried again rests.
	workspaceMoveWaitAhead = 10 * time.Minute
)

// workspaceMoveWaitKinds are the kinds of work a move waits for, by their
// jobs. Those left out only read, or keep no page of the workspace.
var workspaceMoveWaitKinds = map[string]string{
	workspaceImportJobKind:                  "import",
	notionImportJobKind:                     "import",
	bringInJobKind:                          "import",
	pageDuplicationJobKind:                  "copy",
	pagesToComeJobKind:                      "copy",
	rowPageDatabaseCopyJobKind:              "copy",
	blockMoveJobKind:                        "move",
	pageWorkspaceMoveJobKind:                "move",
	wikiMutationJobKind:                     "change",
	workspaceMembershipRevocationJobKind:    "change",
	workspaceOwnerTransferJobKind:           "change",
	databaseAutomationEventJobKind:          "automation",
	databaseTemplateRepeatJobKind:           "automation",
	interactiveAutomationOtherPageJobKind:   "automation",
	interactiveAutomationTemplateRowJobKind: "automation",
}

// workspaceMoveWait is work a move waits for: how many of a kind, and how far
// they are where they count. What they are named is their person's.
type workspaceMoveWait struct {
	Kind  string `json:"kind" db:"kind"`
	Count int    `json:"count" db:"count"`
	Done  int    `json:"done,omitzero" db:"done"`
	Total int    `json:"total,omitzero" db:"total"`
}

// workspaceMoveWaitsOf reads what goes on in a workspace that a move waits for.
func workspaceMoveWaitsOf(app core.App, workspaceID string) ([]workspaceMoveWait, error) {
	return moveWaitsOf(app, workspaceID, math.MaxInt64)
}

// serverMoveWaitsOf reads what goes on in the whole server that began by a
// moment, which its move waits for (server_move_wait.go).
func serverMoveWaitsOf(app core.App, begun int64) ([]workspaceMoveWait, error) {
	return moveWaitsOf(app, "", begun)
}

// moveWaitsOf reads them of one workspace, or of the whole server for "".
func moveWaitsOf(app core.App, workspaceID string, begun int64) ([]workspaceMoveWait, error) {
	kinds, err := json.Marshal(workspaceMoveWaitKinds)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	waits := []workspaceMoveWait{}
	// A batch's documents are imports of their own, told by the batch alone;
	// a move between workspaces is kept by one of the two.
	err = app.DB().NewQuery(`SELECT [[kind]].[[value]] AS [[kind]], COUNT(*) AS [[count]],
			SUM([[job]].[[processed_items]]) AS [[done]], SUM([[job]].[[total_items]]) AS [[total]]
		FROM {{leafen_jobs}} AS [[job]] JOIN json_each({:kinds}) AS [[kind]] ON [[kind]].[[key]] = [[job]].[[kind]]
		WHERE [[job]].[[status]] = 'queued' AND [[job]].[[created]] <= {:begun} AND ({:workspace} = '' OR [[job]].[[id]] IN (
				SELECT [[id]] FROM {{leafen_jobs}} WHERE [[workspace_id]] = {:workspace} AND [[status]] = 'queued'
				UNION SELECT [[job_id]] FROM {{leafen_page_workspace_moves}}
					WHERE [[phase]] IN ('moving','rolling_back') AND {:workspace} IN ([[source_workspace_id]], [[target_workspace_id]])
				UNION SELECT [[job_id]] FROM {{leafen_block_move_jobs}}
					WHERE [[phase]] IN ('discovering','moving','rolling_back') AND [[source_workspace_id]] = {:workspace}))
			AND CASE WHEN [[job]].[[kind]] = {:import} AND json_extract([[job]].[[payload_json]], '$.phase') = {:uploading}
				THEN [[job]].[[updated]] >= {:batchIdle} ELSE [[job]].[[not_before]] <= {:soon} END
			AND NOT EXISTS (SELECT 1 FROM {{leafen_workspace_import_batch_items}} AS [[item]] WHERE [[item]].[[child_job_id]] = [[job]].[[id]])
			AND NOT ` + undoHeldSQL("[[job]].[[id]]") + `
		GROUP BY [[kind]].[[value]]
		UNION ALL SELECT 'upload', COUNT(*), 0, 0 FROM {{leafen_file_uploads}}
			WHERE ({:workspace} = '' OR [[workspace_id]] = {:workspace}) AND [[created_at]] <= {:begun} AND [[status]] IN ('pending','settling') AND [[updated_at]] >= {:uploadIdle} HAVING COUNT(*) > 0
		ORDER BY 1`).Bind(dbx.Params{
		"kinds": string(kinds), "workspace": workspaceID, "begun": begun, "import": workspaceImportJobKind, "uploading": workspaceImportPhaseBatchUpload,
		"soon": now.Add(workspaceMoveWaitAhead).UnixMilli(), "batchIdle": now.Add(-workspaceMoveBatchIdle).UnixMilli(), "uploadIdle": now.Add(-workspaceMoveUploadIdle).UnixMilli(),
	}).All(&waits)
	return waits, err
}

// workspaceMovePlan is what a move that waits was asked, for this server's
// next start to go on with, kept in its report.
type workspaceMovePlan struct {
	Pairs map[string]string `json:"pairs"`
	From  string            `json:"from"`
}

// beginWorkspaceMove fences a workspace for its move, or, while there is work
// to wait for, keeps that it waits; false says it waits. It looks and fences
// at once: no work is taken in between.
func beginWorkspaceMove(app core.App, workspaceID, actorID, movedTo string, plan workspaceMovePlan, onlyWaiting bool) (bool, error) {
	began := false
	err := app.RunInTransaction(func(txApp core.App) error {
		if onlyWaiting && !workspaceMoveWaits(txApp, workspaceID) {
			return errWorkspaceMoveCanceled
		}
		waits, err := workspaceMoveWaitsOf(txApp, workspaceID)
		if err != nil {
			return err
		}
		if began = len(waits) == 0; began {
			return setWorkspaceMove(txApp, workspaceID, actorID, movedTo, workspaceMoveSending, workspaceMoveStepExport, "", nil)
		}
		if onlyWaiting {
			return nil
		}
		return setWorkspaceMove(txApp, workspaceID, actorID, movedTo, workspaceMoveSending, workspaceMoveStepWait, "", workspaceMoveReport{Plan: &plan})
	})
	if err != nil {
		rereadWorkspaceMoveFences()
		return false, err
	}
	return began, nil
}

var errWorkspaceMoveCanceled = errors.New("the move was canceled")

// workspaceMoveWaits says whether a workspace's move stands waiting.
func workspaceMoveWaits(app core.App, workspaceID string) bool {
	waits := false
	// dropped read: unread, the move is looked at again
	_ = app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_workspace_moves_out}}
		WHERE [[workspace_id]] = {:id} AND [[state]] = {:sending} AND [[step]] = {:wait})`).
		Bind(dbx.Params{"id": workspaceID, "sending": workspaceMoveSending, "wait": workspaceMoveStepWait}).Row(&waits)
	return waits
}

// run moves a workspace, waiting first where it began waiting. Work taken in
// the moment the fence went up is waited for as well, the fence lifted.
func (out *workspaceMoveOut) run(ctx context.Context, move workspaceMoveAsked, plan workspaceMovePlan, began bool) {
	workspaceID := move.authorization.WorkspaceID
	ctx, letGo := context.WithCancel(ctx)
	defer letGo()
	defer out.done(workspaceID)
	out.mu.Lock()
	out.letGo[workspaceID] = letGo
	out.mu.Unlock()
	for {
		if !began {
			if move, began = out.waitToMove(ctx, move, plan); !began {
				return
			}
		}
		// What was typed before the screens heard comes in (workspace_move_gather.go);
		// the fence shut, the open pages' rooms close, each storing what it took,
		// and the writes under way land before the bundle.
		if !waitUnlessStopped(ctx, workspaceMoveGather) {
			return
		}
		if rooms := out.jobs.rooms; rooms != nil {
			// dropped read: a room not closed is logged there, and its sockets cut
			_ = rooms.InvalidateWorkspace(workspaceID)
		}
		if !waitUnlessStopped(ctx, serverMoveSettle) {
			return
		}
		waits, err := workspaceMoveWaitsOf(out.app, workspaceID)
		// dropped read: unread, the move goes on; both servers count at its end
		if err != nil || len(waits) == 0 {
			break
		}
		if err := setWorkspaceMove(out.app, workspaceID, move.authorization.PrincipalID, move.reached, workspaceMoveSending, workspaceMoveStepWait, "",
			workspaceMoveReport{Plan: &plan}); err != nil {
			break
		}
		began = false
	}
	out.move(ctx, move)
}

// waitToMove waits until nothing goes on in the workspace, and fences it.
// Its people, and whether the one who asked is still its owner, are read
// anew then. False says the move ended, or this server is stopping: its next
// start waits on (workspace_move_resume.go).
func (out *workspaceMoveOut) waitToMove(ctx context.Context, move workspaceMoveAsked, plan workspaceMovePlan) (workspaceMoveAsked, bool) {
	app := out.app
	workspaceID, actorID := move.authorization.WorkspaceID, move.authorization.PrincipalID
	if err := keepWorkspaceMoveOutCode(app, workspaceID, move.code, move.reached); err != nil {
		app.Logger().Warn("workspace move: its code couldn't be kept while it waits", "workspaceId", workspaceID, "error", err)
	}
	standing, err := readWorkspaceMoveStanding(app, workspaceID)
	since := time.Now()
	// dropped read: when it began; unread, its day is counted from now
	if err == nil && standing.StartedAt > 0 {
		since = time.UnixMilli(standing.StartedAt)
	}
	stop := func(code string, err error, report any) (workspaceMoveAsked, bool) {
		if ctx.Err() == nil && workspaceMoveWaits(app, workspaceID) {
			app.Logger().Warn("workspace move: it stopped", "workspaceId", workspaceID, "stage", workspaceMoveStepWait, "error", err)
			failWorkspaceMove(app, workspaceID, actorID, move.reached, workspaceMoveStepWait, code, report)
		}
		return move, false
	}
	said, unanswered := time.Time{}, time.Time{}
	for {
		if !workspaceMoveWaits(app, workspaceID) {
			_ = forgetWorkspaceMoveOutCode(app, workspaceID)
			return move, false
		}
		waits, err := workspaceMoveWaitsOf(app, workspaceID)
		if err == nil && len(waits) == 0 {
			ready, err := out.askedAgain(ctx, move, plan)
			if err != nil {
				// A new server that doesn't answer just now is asked again for a while.
				if unanswered.IsZero() {
					unanswered = time.Now()
				}
				if errors.Is(err, errWorkspaceMoveNoAnswer) && time.Since(unanswered) < workspaceMoveWaitAnswer {
					waitUnlessStopped(ctx, workspaceMoveWaitLook)
					continue
				}
				return stop(workspaceMoveCheckCode(err), err, nil)
			}
			if began, err := beginWorkspaceMove(app, workspaceID, actorID, move.reached, plan, true); errors.Is(err, errWorkspaceMoveCanceled) {
				continue
			} else if began {
				return ready, true
			}
		}
		if time.Since(since) > workspaceMoveWaitsAtMost {
			return stop(errorCodeWorkspaceMoveWaited, errors.New("it waited its day"), workspaceMoveReport{Waits: waits})
		}
		if time.Since(said) >= workspaceMoveWaitSaid {
			said = time.Now()
			// Not reached, it is told again; it is asked for real once the move begins.
			if heard, err := workspaceMoveHear(ctx, move.code, move.reached, 30*time.Second, workspaceMoveWaitMark); err == nil && heard.gone {
				return stop(errorCodeWorkspaceMoveCodeInvalid, errWorkspaceMoveCodeRefused, nil)
			}
		}
		if !waitUnlessStopped(ctx, workspaceMoveWaitLook) {
			return move, false
		}
	}
}

// askedAgain is the move as it was asked, of the workspace's owner and its
// people of now: joined while it waited, they go too.
func (out *workspaceMoveOut) askedAgain(ctx context.Context, move workspaceMoveAsked, plan workspaceMovePlan) (workspaceMoveAsked, error) {
	authorization, err := authorizeWorkspace(out.app, move.authorization.PrincipalID, move.authorization.WorkspaceID, permissionWorkspaceOwner)
	if err != nil {
		return move, err
	}
	check, reached, err := workspaceMoveCheckOf(ctx, out.app, authorization, move.code)
	if err != nil {
		return move, err
	}
	return workspaceMoveAskedOf(out.app, authorization, move.code, reached, check, plan)
}

// workspaceMoveCheckCode is the error a move that waited ends with when the
// new server can't take it any more.
func workspaceMoveCheckCode(err error) string {
	switch {
	case errors.Is(err, errWorkspaceMoveCodeRefused):
		return errorCodeWorkspaceMoveCodeInvalid
	case errors.Is(err, errWorkspaceMoveOlder):
		return errorCodeWorkspaceMoveVersionOlder
	case errors.Is(err, errWorkspaceMoveNotPublic):
		return errorCodeWorkspaceMoveNotPublic
	}
	return errorCodeWorkspaceMoveFailed
}

// cancel ends a move that still waits, at its owner's word: nothing went
// yet, and the code stays good on the new server for as long as it says.
func (out *workspaceMoveOut) cancel(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	authorization, err := authorizeWorkspace(event.App, user.Id, strings.TrimSpace(event.Request.PathValue("workspaceId")), permissionWorkspaceOwner)
	if storageFailure(err) {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeWorkspaceMoveFailed, "Couldn't read the workspace.", err)
	} else if err != nil {
		return apiError(event, http.StatusForbidden, errorCodePermissionDenied, "Only the workspace's owner moves a workspace.")
	}
	result, err := event.App.DB().NewQuery(`DELETE FROM {{leafen_workspace_moves_out}}
		WHERE [[workspace_id]] = {:id} AND [[state]] = {:sending} AND [[step]] = {:wait}`).
		Bind(dbx.Params{"id": authorization.WorkspaceID, "sending": workspaceMoveSending, "wait": workspaceMoveStepWait}).Execute()
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeWorkspaceMoveFailed, "Couldn't cancel the move.", err)
	}
	if ended, err := result.RowsAffected(); err != nil || ended == 0 {
		return apiError(event, http.StatusConflict, errorCodeWorkspaceMoveFailed, "No move of this workspace waits to begin.")
	}
	_ = forgetWorkspaceMoveOutCode(event.App, authorization.WorkspaceID)
	noteWorkspaceLookChangedAfterCommit(event.App)
	// Let go before the answer, so it can be asked for again at once.
	out.mu.Lock()
	letGo := out.letGo[authorization.WorkspaceID]
	out.mu.Unlock()
	if letGo != nil {
		letGo()
	}
	for turn := 0; turn < 100 && !out.claim(authorization.WorkspaceID, true); turn++ {
		waitUnlessStopped(event.Request.Context(), 20*time.Millisecond)
	}
	return event.JSON(http.StatusOK, readWorkspaceMoveOut(event.App, authorization.WorkspaceID))
}
