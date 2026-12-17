package app

import (
	"errors"
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The server's administrators' part of a held way back (undo_holds.go): the
// ones they were told of, still held, on the server's data page — what,
// where, why, since when and where its data would split if let go — and
// their choice for each: keep waiting, which changes nothing but says one of
// them saw it, or let it go where it stands (undo_hold_let_go.go).

type undoHoldItem struct {
	JobID     string        `json:"jobId"`
	Kind      string        `json:"kind"`
	Page      undoHoldPlace `json:"page"`
	HeldSince int64         `json:"heldSince"`
	ToldAt    int64         `json:"toldAt"`
	Failures  int           `json:"failures"`
	WaitingAt int64         `json:"waitingAt,omitzero"`
	WaitingBy string        `json:"waitingBy,omitempty"`
	Reason    string        `json:"reason"`
	Reference string        `json:"reference"`
	Split     undoHoldSplit `json:"split"`
	// SplitUnread: the page or what stays where couldn't be read, and Split
	// says nothing; the move is held all the same, so it is listed.
	SplitUnread bool `json:"splitUnread,omitzero"`
}

type undoHoldList struct {
	Items []undoHoldItem `json:"items"`
}

func registerUndoHoldRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+"/admin/held-undos", listUndoHolds)
	event.Router.POST(apiRoot+"/admin/held-undos/{jobId}/wait", waitUndoHold)
	event.Router.POST(apiRoot+"/admin/held-undos/{jobId}/let-go", letGoUndoHoldRequest)
}

func listUndoHolds(event *core.RequestEvent) error {
	if !authorizeAdministratorRequest(event) {
		return nil
	}
	rows := []struct {
		JobID     string `db:"job_id"`
		Kind      string `db:"kind"`
		HeldSince int64  `db:"held_since"`
		ToldAt    int64  `db:"told_at"`
		Failures  int    `db:"failures"`
		WaitingAt int64  `db:"waiting_at"`
		WaitingBy string `db:"waiting_by"`
		Reference string `db:"diagnostic_reference"`
	}{}
	if err := event.App.DB().NewQuery(`
		SELECT [[hold]].[[job_id]],[[hold]].[[kind]],[[hold]].[[held_since]],[[hold]].[[told_at]],[[hold]].[[failures]],
			[[hold]].[[waiting_at]],COALESCE([[person]].[[name]],'') AS [[waiting_by]],[[job]].[[diagnostic_reference]]
		FROM {{leafen_undo_holds}} [[hold]]
		JOIN {{leafen_jobs}} [[job]] ON [[job]].[[id]]=[[hold]].[[job_id]]
		LEFT JOIN {{users}} [[person]] ON [[person]].[[id]]=[[hold]].[[waiting_by]]
		WHERE [[hold]].[[told_at]]>0 AND [[hold]].[[let_go_at]]=0 AND [[job]].[[status]]='queued'
		ORDER BY [[hold]].[[held_since]],[[hold]].[[job_id]]
	`).All(&rows); err != nil {
		return undoHoldError(event, err, "list")
	}
	list := undoHoldList{Items: []undoHoldItem{}}
	for _, row := range rows {
		// Each is read on its own: one that can't be is listed with what the
		// hold itself says, the others as they are (a move whose state went
		// unread was once left out, its page closed with no one told).
		kind, err := heldUndoKind(event.App, row.JobID)
		if errors.Is(err, errUndoHoldNotHeld) || err == nil && kind != row.Kind {
			continue
		}
		item := undoHoldItem{
			JobID: row.JobID, Kind: row.Kind,
			HeldSince: row.HeldSince, ToldAt: row.ToldAt, Failures: row.Failures,
			WaitingAt: row.WaitingAt, WaitingBy: row.WaitingBy,
			Reason: undoHoldReason(event.App, row.JobID, row.Kind), Reference: row.Reference,
		}
		if err == nil {
			item.Split, err = undoHoldSplitOf(event.App, row.JobID, row.Kind)
		}
		pageID, pageErr := undoHoldPageOf(event.App, row.JobID, row.Kind)
		item.Page = undoHoldPage(event.App, pageID)
		if err = errors.Join(err, pageErr); err != nil {
			event.App.Logger().Warn("where a held move's data would split couldn't be read", "job", row.JobID, "error", err)
			item.Split, item.SplitUnread = undoHoldSplitUnread, true
		}
		list.Items = append(list.Items, item)
	}
	return event.JSON(http.StatusOK, list)
}

// undoHoldSplitUnread is the split of a hold whose own couldn't be read:
// nothing on either side.
var undoHoldSplitUnread = undoHoldSplit{
	Back: undoHoldPlace{Kind: "page"}, Away: undoHoldPlace{Kind: "page"},
	BackParts: []undoHoldPart{}, AwayParts: []undoHoldPart{},
}

// undoHoldReason is why the move went back: the code it failed with.
func undoHoldReason(app core.App, jobID, kind string) string {
	query := `SELECT [[error_code]] FROM {{leafen_block_move_jobs}} WHERE [[job_id]]={:jobId}`
	if kind == undoHoldWorkspaceMove {
		query = `SELECT [[error_code]] FROM {{leafen_page_workspace_moves}} WHERE [[job_id]]={:jobId}`
	}
	code := ""
	// dropped read: the reason's code only; unread, the screen says the way back keeps failing
	_ = app.DB().NewQuery(query).Bind(dbx.Params{"jobId": jobID}).Row(&code)
	return code
}

// waitUndoHold keeps a held way back as it is, noting who chose so and when.
func waitUndoHold(event *core.RequestEvent) error {
	administrator, ok := administratorOfRequest(event)
	if !ok {
		return nil
	}
	jobID := event.Request.PathValue("jobId")
	if _, err := heldUndoKind(event.App, jobID); err != nil {
		return undoHoldError(event, err, "wait-held")
	}
	now := time.Now().UTC().UnixMilli()
	if _, err := event.App.DB().NewQuery(`
		UPDATE {{leafen_undo_holds}} SET [[waiting_at]]={:now},[[waiting_by]]={:by},[[updated_at]]={:now}
		WHERE [[job_id]]={:jobId} AND [[let_go_at]]=0
	`).Bind(dbx.Params{"now": now, "by": administrator.Id, "jobId": jobID}).Execute(); err != nil {
		return undoHoldError(event, err, "wait")
	}
	return event.JSON(http.StatusOK, map[string]any{"jobId": jobID, "waitingAt": now})
}

func letGoUndoHoldRequest(event *core.RequestEvent) error {
	administrator, ok := administratorOfRequest(event)
	if !ok {
		return nil
	}
	jobID := event.Request.PathValue("jobId")
	if _, err := heldUndoKind(event.App, jobID); err != nil {
		return undoHoldError(event, err, "let-go-held")
	}
	// A key's call asks its person here, once it is known there is one to let go.
	if asked, err := askBeforeActing(event); asked {
		return err
	}
	if err := letGoUndoHold(event.App, jobID, administrator.Id); err != nil {
		return undoHoldError(event, err, "let-go")
	}
	return event.JSON(http.StatusOK, map[string]any{"jobId": jobID})
}

func undoHoldError(event *core.RequestEvent, err error, stage string) error {
	if errors.Is(err, errUndoHoldNotHeld) {
		return apiError(event, http.StatusNotFound, errorCodeNotFound, "No held move found: it ended or was let go.")
	}
	return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeRequestFailed,
		"Couldn't read or change the held ways back.", "undo-holds", stage, errorCodeRequestFailed, err)
}
