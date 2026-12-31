package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// workspaceMoveLook marks the old server's question about a move as a look
// only: it doesn't wait for the workspace (workspace_move_awaited.go).
const workspaceMoveLook = "last"

// workspaceMoveHeard is what the new server answered about a move.
type workspaceMoveHeard struct {
	status workspaceMoveInStatus
	// gone says it holds no such move: nothing of it is there.
	gone bool
}

// here says the workspace is shown on the new server, its history maybe
// still coming in after its pages; done, that it is all there.
func (heard workspaceMoveHeard) here() bool { return heard.done() || heard.status.Shown }
func (heard workspaceMoveHeard) done() bool {
	return heard.status.JobStatus == workspaceImportStatusCompleted
}

// stopped says the move ended there with nothing kept, and why.
func (heard workspaceMoveHeard) stopped() (string, error) {
	switch {
	case heard.gone:
		return errorCodeWorkspaceMoveFailed, errors.New("the new server no longer holds the move")
	case heard.status.State != workspaceMoveInImporting:
		return errorCodeWorkspaceMoveFailed, errors.New("the new server didn't receive the move")
	// A cancelled import's job says "canceled" (workspace_move_undo.go).
	case workspaceMoveJobFailed(heard.status.JobStatus):
		// What stopped it there is what this side says, a server that has
		// the workspace's pages already among them.
		code := errorCodeWorkspaceMoveFailed
		if heard.status.ErrorCode != "" {
			code = heard.status.ErrorCode
		}
		return code, errors.New("the new server's import stopped: " + heard.status.ErrorCode)
	}
	return "", nil
}

// workspaceMoveHear asks the new server how a move goes, telling it what the
// marks say; an error is no answer from it.
func workspaceMoveHear(ctx context.Context, code serverMoveCode, origin string, timeout time.Duration, marks ...string) (workspaceMoveHeard, error) {
	path := "/status"
	query := url.Values{}
	for _, mark := range marks {
		query.Set(mark, "1")
	}
	if len(query) > 0 {
		path += "?" + query.Encode()
	}
	response, err := workspaceMoveAsk(ctx, code, origin, http.MethodGet, path, nil, "", timeout)
	if err != nil {
		return workspaceMoveHeard{}, err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusUnauthorized {
		// Its own words, not those of something answering in its place.
		if err := workspaceMoveError(response); !errors.Is(err, errWorkspaceMoveCodeRefused) {
			return workspaceMoveHeard{}, err
		}
		return workspaceMoveHeard{gone: true}, nil
	}
	if response.StatusCode != http.StatusOK {
		return workspaceMoveHeard{}, workspaceMoveError(response)
	}
	heard := workspaceMoveHeard{}
	err = json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&heard.status)
	return heard, err
}

// awaitBringIn waits for the new server to bring the workspace in, and ends
// the move moved or failed; a server stopping leaves it waiting, for its
// next start to ask again. Given no answer it waits on, looking only, and
// ends when the workspace's owner says where the workspace is
// (workspace_move_unheard.go).
func (out *workspaceMoveOut) awaitBringIn(ctx context.Context, workspaceID, actorID string, code serverMoveCode, origin string) {
	answered := time.Now()
	standing, err := readWorkspaceMoveStanding(out.app, workspaceID)
	// dropped read: when it last answered; unread, it is counted from now
	if err == nil && standing.Report.Unheard != nil {
		answered = time.UnixMilli(standing.Report.Unheard.Since)
	}
	asked := time.Time{}
	for {
		if !waitUnlessStopped(ctx, 2*workspaceMovePoll) {
			return
		}
		silent := time.Since(answered)
		looks := silent > workspaceMoveLookAfter
		var heard *workspaceMoveHeard
		if !looks || time.Since(asked) >= workspaceMoveLookEvery {
			marks := []string{}
			if looks {
				marks = append(marks, workspaceMoveLook)
			}
			asked = time.Now()
			if answer, err := workspaceMoveHear(ctx, code, origin, 30*time.Second, marks...); err == nil {
				heard, answered = &answer, time.Now()
			}
		}
		if ctx.Err() != nil || out.settleBringIn(ctx, workspaceID, actorID, code, origin, heard, answered) {
			return
		}
	}
}

// settleBringIn keeps what the new server answered, or that it doesn't, and
// says whether the move is no longer waited for: it ended, or its owner said
// where the workspace is.
func (out *workspaceMoveOut) settleBringIn(ctx context.Context, workspaceID, actorID string, code serverMoveCode, origin string,
	heard *workspaceMoveHeard, answered time.Time) bool {
	app := out.app
	defer acquireProductOperationLock(workspaceMoveSettling, workspaceID)()
	standing, err := readWorkspaceMoveStanding(app, workspaceID)
	// dropped read: read again on the next look, the move not yet told as ended
	if err != nil {
		return false
	}
	if standing.State != workspaceMoveSending {
		return true
	}
	if heard == nil {
		out.noteWorkspaceMoveUnheard(standing, answered)
		return false
	}
	if standing.Step != workspaceMoveStepBringIn {
		// It answers again: the move goes on.
		standing.Report.Unheard = nil
		_ = setWorkspaceMove(app, workspaceID, actorID, origin, workspaceMoveSending, workspaceMoveStepBringIn, "", standing.Report)
	}
	return out.endBringIn(ctx, standing, code, *heard)
}

// endBringIn ends a move as the new server answers it ended, false while it
// goes on there.
func (out *workspaceMoveOut) endBringIn(ctx context.Context, standing workspaceMoveStanding, code serverMoveCode, heard workspaceMoveHeard) bool {
	app := out.app
	failWith := func(code string, err error, report any) bool {
		app.Logger().Warn("workspace move: it stopped", "workspaceId", standing.WorkspaceID, "stage", "bring-in", "error", err)
		failWorkspaceMove(app, standing.WorkspaceID, standing.ActorID, standing.MovedTo, workspaceMoveStepBringIn, code, report)
		return true
	}
	if code, err := heard.stopped(); err != nil {
		return failWith(code, err, nil)
	}
	if !heard.done() {
		return false
	}
	if standing.Report.Apart != nil {
		standing.Report.Apart.There = heard.changed()
	}
	report, err := workspaceMoveReportOf(app, standing, heard.status)
	// dropped read: the counts are read again on the next look, not told as none
	if err != nil {
		return false
	}
	if short := workspaceMoveShort(standing.Report.Sent, heard.status.Arrived, &report); short != nil {
		out.tellWorkspaceMoveShort(ctx, code, standing.Origin)
		return failWith(errorCodeWorkspaceMoveIncomplete, short, report)
	}
	if err := setWorkspaceMove(app, standing.WorkspaceID, standing.ActorID, standing.MovedTo, workspaceMoveMoved, "", "", report); err != nil {
		return false
	}
	// The new server says until then that this one may not know; not told
	// now, it is told later (workspace_move_follow.go).
	out.tellWorkspaceMoveHeard(ctx, standing.WorkspaceID, code, standing.Origin)
	return true
}

// tellWorkspaceMoveShort tells the new server that less arrived there than
// went, and that the workspace goes on here. Not told, its owner there reads
// that this server may not know the workspace is there.
func (out *workspaceMoveOut) tellWorkspaceMoveShort(ctx context.Context, code serverMoveCode, origin string) {
	if _, err := workspaceMoveHear(ctx, code, origin, 10*time.Second, workspaceMoveLook, workspaceMoveKeptMark, workspaceMoveShortMark); err != nil {
		out.app.Logger().Warn("workspace move: the new server couldn't be told that not everything arrived", "error", err)
	}
}

// tellWorkspaceMoveHeard tells the new server that this one has heard the
// workspace is there and takes no changes.
func (out *workspaceMoveOut) tellWorkspaceMoveHeard(ctx context.Context, workspaceID string, code serverMoveCode, origin string) {
	if _, err := workspaceMoveHear(ctx, code, origin, 10*time.Second, workspaceMoveLook, workspaceMoveHeardMark); err != nil {
		return
	}
	noteWorkspaceMoveTold(out.app, workspaceID)
}

func noteWorkspaceMoveTold(app core.App, workspaceID string) {
	if err := patchWorkspaceMoveReport(app, workspaceID, func(report *workspaceMoveReport) { report.Told = true }); err != nil {
		app.Logger().Warn("workspace move: couldn't keep that the new server was told", "workspaceId", workspaceID, "error", err)
	}
}
