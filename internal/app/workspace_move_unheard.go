package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A move handed over whose end this server doesn't hear: the new server
// doesn't answer, and may have the workspace already — it was in, and the
// line between the two went, or its address changed. No server can tell
// which, so this one doesn't guess: the workspace stays reading only here,
// and its owner, told where it may be, opens the new server and says. It is
// there: it moved. It isn't: it takes changes here again. Neither takes
// anything away.
//
// Whatever they said, this server looks now and then whether the new one
// answers after all (workspace_move_follow.go). One said to be there and
// isn't takes changes here again. One said not to be there and is took
// changes in both places meanwhile: its owner is told what changed in each,
// and says where it goes on; the other place keeps all it has.

const (
	// The steps a move's state has beside those of its sending.
	workspaceMoveStepBringIn = "bring-in"
	// workspaceMoveStepUnheard, sending, waits for an answer or its owner's
	// word; failed, its owner said it isn't there and it isn't known yet.
	workspaceMoveStepUnheard = "unheard"
	// workspaceMoveStepSaid, moved, is by its owner's word alone.
	workspaceMoveStepSaid = "said"
	// workspaceMoveStepApart, failed, is a workspace found in both places.
	workspaceMoveStepApart = "apart"
	// workspaceMoveStepKept, failed, goes on here by its owner's word, the
	// one there left as it is.
	workspaceMoveStepKept = "kept"

	// errorCodeWorkspaceMoveUnheard is a move whose end isn't known.
	errorCodeWorkspaceMoveUnheard = "LEAFEN_WORKSPACE_MOVE_UNHEARD"
	// errorCodeWorkspaceMoveApart is a workspace in both places.
	errorCodeWorkspaceMoveApart = "LEAFEN_WORKSPACE_MOVE_APART"

	workspaceMoveSettling = "workspace-move-settling"
)

var (
	// workspaceMoveLookEvery is how often a server that doesn't answer is
	// looked at while the move waits for it.
	workspaceMoveLookEvery = 20 * time.Second
	// workspaceMoveUnheardAfter is how long without an answer the workspace's
	// owner may say where it is, long after the new server was last asked.
	workspaceMoveUnheardAfter = 10 * time.Minute
	// workspaceMoveNoticeAfter is how long without an answer they are told so.
	workspaceMoveNoticeAfter = 4 * time.Hour
)

type workspaceMoveUnheard struct {
	// Since is when the new server last answered.
	Since int64 `json:"since"`
	// Noticed says the workspace's owner was told in their inbox.
	Noticed bool `json:"noticed,omitzero"`
	// Resumed is when the workspace took changes here again.
	Resumed int64 `json:"resumed,omitzero"`
}

// workspaceMoveApart is what changed in each place of a workspace that was
// in both, since it took changes in both.
type workspaceMoveApart struct {
	Since string               `json:"since"`
	Here  workspaceMoveChanged `json:"here"`
	There workspaceMoveChanged `json:"there"`
}

// workspaceMoveStanding is a move this server sends as it stands.
type workspaceMoveStanding struct {
	WorkspaceID string `db:"workspace_id"`
	ActorID     string `db:"actor_id"`
	MovedTo     string `db:"moved_to"`
	State       string `db:"state"`
	Step        string `db:"step"`
	Stored      string `db:"report_json"`
	CodeJSON    string `db:"code_json"`
	Origin      string `db:"origin"`
	StartedAt   int64  `db:"started_at"`
	Report      workspaceMoveReport
}

const workspaceMoveStandingSelect = `SELECT [[move]].[[workspace_id]], [[move]].[[actor_id]], [[move]].[[moved_to]], [[move]].[[state]], [[move]].[[step]],
		[[move]].[[started_at]], [[move]].[[report_json]], COALESCE([[code]].[[code_json]], '') AS [[code_json]], COALESCE([[code]].[[origin]], '') AS [[origin]]
	FROM {{leafen_workspace_moves_out}} [[move]]
	LEFT JOIN {{leafen_workspace_move_out_codes}} [[code]] ON [[code]].[[workspace_id]] = [[move]].[[workspace_id]] `

func readWorkspaceMoveStanding(app core.App, workspaceID string) (workspaceMoveStanding, error) {
	standing := workspaceMoveStanding{}
	if err := app.DB().NewQuery(workspaceMoveStandingSelect + `WHERE [[move]].[[workspace_id]] = {:id}`).
		Bind(dbx.Params{"id": workspaceID}).One(&standing); err != nil {
		return standing, err
	}
	return standing, json.Unmarshal([]byte(standing.Stored), &standing.Report)
}

// code is the code kept with a move handed over, false for one without.
func (standing workspaceMoveStanding) code() (serverMoveCode, bool) {
	code := serverMoveCode{}
	return code, standing.CodeJSON != "" && json.Unmarshal([]byte(standing.CodeJSON), &code) == nil
}

// unknown says it isn't known where the workspace is, or it is known to be
// in both places: what its owner's word settles.
func (standing workspaceMoveStanding) unknown() bool {
	switch standing.State {
	case workspaceMoveSending:
		return standing.Step == workspaceMoveStepUnheard
	case workspaceMoveMoved:
		return standing.Step == workspaceMoveStepSaid
	}
	return standing.Step == workspaceMoveStepUnheard || standing.Step == workspaceMoveStepApart
}

func (standing workspaceMoveStanding) set(app core.App, state, step, errorCode string) error {
	return setWorkspaceMove(app, standing.WorkspaceID, standing.ActorID, standing.MovedTo, state, step, errorCode, standing.Report)
}

// patchWorkspaceMoveReport changes a move's report alone, its state as it is.
func patchWorkspaceMoveReport(app core.App, workspaceID string, change func(*workspaceMoveReport)) error {
	return app.RunInTransaction(func(txApp core.App) error {
		standing, err := readWorkspaceMoveStanding(txApp, workspaceID)
		if err != nil {
			return refusedUnlessStorage(nil, err)
		}
		change(&standing.Report)
		encoded, err := json.Marshal(standing.Report)
		if err != nil {
			return err
		}
		_, err = txApp.DB().NewQuery(`UPDATE {{leafen_workspace_moves_out}} SET [[report_json]] = {:report} WHERE [[workspace_id]] = {:id}`).
			Bind(dbx.Params{"report": string(encoded), "id": workspaceID}).Execute()
		return err
	})
}

// noteWorkspaceMoveUnheard keeps that the new server hasn't answered since
// answered, once its owner may say where the workspace is, and tells them
// once it has lasted.
func (out *workspaceMoveOut) noteWorkspaceMoveUnheard(standing workspaceMoveStanding, answered time.Time) {
	silent := time.Since(answered)
	if silent < workspaceMoveUnheardAfter {
		return
	}
	notice := silent >= workspaceMoveNoticeAfter && (standing.Report.Unheard == nil || !standing.Report.Unheard.Noticed)
	if standing.Step == workspaceMoveStepUnheard && !notice {
		return
	}
	standing.Report.Unheard = &workspaceMoveUnheard{Since: answered.UnixMilli(), Noticed: notice}
	if err := standing.set(out.app, workspaceMoveSending, workspaceMoveStepUnheard, errorCodeWorkspaceMoveUnheard); err != nil {
		out.app.Logger().Warn("workspace move: couldn't keep that the new server doesn't answer", "workspaceId", standing.WorkspaceID, "error", err)
		return
	}
	if notice {
		noticeWorkspaceMove(out.app, standing.WorkspaceID, standing.ActorID, "unheard", saysMoveUnheard, saysMoveUnheardLine)
	}
}

type workspaceMoveWhereInput struct {
	// There says the workspace is on the new server; false, that it isn't,
	// or, one in both places, that it goes on here.
	There *bool `json:"there"`
}

// where takes the owner's word for where the workspace is, once the new
// server, looked at a last time, doesn't say it itself.
func (out *workspaceMoveOut) where(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	authorization, err := authorizeWorkspace(event.App, user.Id, strings.TrimSpace(event.Request.PathValue("workspaceId")), permissionWorkspaceOwner)
	if storageFailure(err) {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeWorkspaceMoveFailed, "Couldn't read the workspace.", err)
	} else if err != nil {
		return apiError(event, http.StatusForbidden, errorCodePermissionDenied, "Only the workspace's owner says where a moved workspace is.")
	}
	input := workspaceMoveWhereInput{}
	if event.BindBody(&input) != nil || input.There == nil {
		return refuseMissingInput(event, errorCodeWorkspaceMoveFailed, "there", "true when the workspace is on the new server, false when it isn't.")
	}
	settled := func() error {
		return apiError(event, http.StatusConflict, errorCodeWorkspaceMoveFailed, "Where this workspace is, is known; read its move again.")
	}
	workspaceID := authorization.WorkspaceID
	// Whether there is anything to say, before a key's call asks its person.
	standing, err := readWorkspaceMoveStanding(event.App, workspaceID)
	if errors.Is(err, sql.ErrNoRows) || err == nil && !standing.unknown() {
		return settled()
	} else if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeWorkspaceMoveFailed, "Couldn't read the workspace's move.", err)
	}
	if asked, err := askBeforeActing(event); asked {
		return err
	}
	defer acquireProductOperationLock(workspaceMoveSettling, workspaceID)()
	if standing, err = readWorkspaceMoveStanding(event.App, workspaceID); err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeWorkspaceMoveFailed, "Couldn't read the workspace's move.", err)
	} else if !standing.unknown() {
		return settled()
	}
	if err := out.settleWhere(event.Request.Context(), standing, *input.There); err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeWorkspaceMoveFailed, "Couldn't keep where the workspace is.", err)
	}
	return event.JSON(http.StatusOK, readWorkspaceMoveOut(event.App, workspaceID).withPublic(event.App, workspaceID))
}

func (out *workspaceMoveOut) settleWhere(ctx context.Context, standing workspaceMoveStanding, there bool) error {
	app := out.app
	code, held := standing.code()
	apart := standing.State == workspaceMoveFailed && standing.Step == workspaceMoveStepApart
	if held {
		// dropped read: no answer is what the owner's word stands for
		if heard, err := workspaceMoveHear(ctx, code, standing.Origin, 10*time.Second, workspaceMoveLook, workspaceMoveChangesMark); err == nil {
			// In both places it is known to be; which goes on is the owner's word.
			if !apart || !heard.here() {
				return out.settleHeard(ctx, standing, code, heard)
			}
			standing.Report.Apart.There = heard.changed()
		}
	}
	switch {
	case apart && there:
		// What changed here meanwhile stays here to read, and is still told.
		standing.Report.Unheard = nil
		if err := standing.set(app, workspaceMoveMoved, "", ""); err != nil {
			return err
		}
		if held {
			out.tellWorkspaceMoveHeard(ctx, standing.WorkspaceID, code, standing.Origin)
		}
		return nil
	case apart:
		standing.Report = workspaceMoveReport{}
		if err := standing.set(app, workspaceMoveFailed, workspaceMoveStepKept, ""); err != nil {
			return err
		}
		if held {
			out.tellWorkspaceMoveKept(ctx, standing, code)
		}
		return nil
	case there:
		if resumed := standing.Report.Unheard.resumed(); standing.State == workspaceMoveFailed {
			// It took changes here meanwhile: those stay to be read.
			changed, err := workspaceChangedSince(app, standing.WorkspaceID, resumed)
			if err != nil {
				return err
			}
			standing.Report.Apart = &workspaceMoveApart{Since: time.UnixMilli(resumed).UTC().Format(time.RFC3339), Here: changed}
		}
		return standing.set(app, workspaceMoveMoved, workspaceMoveStepSaid, "")
	}
	if standing.State == workspaceMoveFailed {
		return nil
	}
	if standing.Report.Unheard == nil {
		standing.Report.Unheard = &workspaceMoveUnheard{Since: time.Now().UnixMilli()}
	}
	standing.Report.Unheard.Resumed = time.Now().UnixMilli()
	return standing.set(app, workspaceMoveFailed, workspaceMoveStepUnheard, errorCodeWorkspaceMoveUnheard)
}

// settleHeard settles a move its owner's word stands for, or would, by what
// the new server says after all.
func (out *workspaceMoveOut) settleHeard(ctx context.Context, standing workspaceMoveStanding, code serverMoveCode, heard workspaceMoveHeard) error {
	app := out.app
	_, stopped := heard.stopped()
	if standing.State == workspaceMoveFailed {
		if stopped == nil && heard.here() {
			return out.foundWorkspaceMoveApart(standing, heard)
		}
		// Nothing of it is shown there, as its owner said. What it holds
		// unseen, waiting to be asked for, it is told no one will ask for.
		if stopped == nil && !out.tellWorkspaceMoveKept(ctx, standing, code) {
			return nil
		}
		standing.Report = workspaceMoveReport{}
		return standing.set(app, workspaceMoveFailed, workspaceMoveStepBringIn, errorCodeWorkspaceMoveFailed)
	}
	if out.endBringIn(ctx, standing, code, heard) {
		return nil
	}
	// It is still bringing it in: the move goes on as before.
	standing.Report.Unheard = nil
	if err := standing.set(app, workspaceMoveSending, workspaceMoveStepBringIn, ""); err != nil {
		return err
	}
	out.goOnBringIn(standing.WorkspaceID, standing.ActorID, code, standing.Origin)
	return nil
}

// foundWorkspaceMoveApart keeps, and tells the workspace's owner, that it is
// in both places and what changed in each since.
func (out *workspaceMoveOut) foundWorkspaceMoveApart(standing workspaceMoveStanding, heard workspaceMoveHeard) error {
	since := standing.Report.Unheard.resumed()
	changed, err := workspaceChangedSince(out.app, standing.WorkspaceID, since)
	if err != nil {
		return err
	}
	found := standing.Step != workspaceMoveStepApart
	standing.Report.Apart = &workspaceMoveApart{Since: time.UnixMilli(since).UTC().Format(time.RFC3339), Here: changed, There: heard.changed()}
	if !found {
		return patchWorkspaceMoveReport(out.app, standing.WorkspaceID, func(report *workspaceMoveReport) { report.Apart = standing.Report.Apart })
	}
	if err := standing.set(out.app, workspaceMoveFailed, workspaceMoveStepApart, errorCodeWorkspaceMoveApart); err != nil {
		return err
	}
	noticeWorkspaceMove(out.app, standing.WorkspaceID, standing.ActorID, "apart", saysMoveApart, saysMoveApartLine)
	return nil
}

func (unheard *workspaceMoveUnheard) resumed() int64 {
	if unheard == nil {
		return time.Now().UnixMilli()
	}
	return max(unheard.Resumed, unheard.Since)
}

// tellWorkspaceMoveKept tells the new server that the workspace goes on
// here, which its owner reads there, and lets the move go; false when it
// doesn't answer, to be told when it is looked at next.
func (out *workspaceMoveOut) tellWorkspaceMoveKept(ctx context.Context, standing workspaceMoveStanding, code serverMoveCode) bool {
	if _, err := workspaceMoveHear(ctx, code, standing.Origin, 10*time.Second, workspaceMoveLook, workspaceMoveKeptMark); err != nil {
		return false
	}
	_ = forgetWorkspaceMoveOutCode(out.app, standing.WorkspaceID)
	return true
}

// goOnBringIn waits for the new server again, unless a wait is under way.
func (out *workspaceMoveOut) goOnBringIn(workspaceID, actorID string, code serverMoveCode, origin string) {
	if !out.claim(workspaceID, false) {
		return
	}
	if !serverBackgroundOf(out.app).run("workspace move", func(ctx context.Context) {
		defer out.done(workspaceID)
		out.awaitBringIn(ctx, workspaceID, actorID, code, origin)
	}) {
		out.done(workspaceID)
	}
}

// lookAtUnheard looks at the new server again for a move whose end this one
// hasn't heard, whatever its owner said of it; an error is no answer.
func (out *workspaceMoveOut) lookAtUnheard(ctx context.Context, workspaceID string) error {
	standing, err := readWorkspaceMoveStanding(out.app, workspaceID)
	if err != nil {
		return err
	}
	code, held := standing.code()
	if !held {
		return nil
	}
	marks := []string{workspaceMoveLook, workspaceMoveChangesMark}
	if standing.State == workspaceMoveFailed && standing.Step == workspaceMoveStepKept {
		marks = append(marks, workspaceMoveKeptMark)
	}
	heard, err := workspaceMoveHear(ctx, code, standing.Origin, 30*time.Second, marks...)
	if err != nil {
		return err
	}
	defer acquireProductOperationLock(workspaceMoveSettling, workspaceID)()
	now, err := readWorkspaceMoveStanding(out.app, workspaceID)
	if err != nil || now.State != standing.State || now.Step != standing.Step {
		// Its owner said where it is meanwhile.
		return err
	}
	if now.State == workspaceMoveFailed && now.Step == workspaceMoveStepKept {
		return forgetWorkspaceMoveOutCode(out.app, workspaceID)
	}
	return out.settleHeard(ctx, now, code, heard)
}
