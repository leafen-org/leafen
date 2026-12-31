package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Two ways back never stop part way (undo_retry.go): a page's move to
// another workspace going back, and a block move going back whose database
// is still on the page it went to — let go, their rows would be left split
// between the two workspaces, or the database between the two pages. They
// hold their pages and try again at the longest rest for as long as it
// takes, which a fix in the next update ends by itself. So that a page isn't
// held for days with no one knowing, once one has failed for about a day
// without getting further the server's administrators are told
// (undoHoldTellAfter): what is held, where, why, and where its data would
// split if let go. One of them chooses on the server's data page to keep
// waiting, which changes nothing, or to let it go where it stands, split,
// after a window that shows where (undo_hold_let_go.go); the people who open
// a page it left split are told so there (undo_hold_pages.go).

const (
	undoHoldBlockMove     = "block-move"
	undoHoldWorkspaceMove = "page-workspace-move"

	undoHoldTellAfter = 24 * time.Hour

	// undoHeldActivityPrefix is the administrators' notice of one.
	undoHeldActivityPrefix = "undo-held:"
	// undoHeldNoticeTarget is where the notice opens, the move's job after
	// it: once that move is no longer held, the page says so there
	// (AdministratorHeldUndos.tsx).
	undoHeldNoticeTarget = "/server/data?part=held-undos&move="
)

// noteUndoHeld notes another failure of a held way back at where it stands
// (progress, the job's own words for how far it got): where that is where
// the last failure was, the hold goes on since then; anywhere else it got
// further, and a new one begins now. Held for undoHoldTellAfter and not yet
// told, its administrators are told.
func noteUndoHeld(app core.App, jobID, kind, progress string) error {
	now, begun := time.Now().UTC().UnixMilli(), false
	if err := app.DB().NewQuery(`SELECT NOT EXISTS (SELECT 1 FROM {{leafen_undo_holds}} WHERE [[job_id]]={:jobId})`).
		Bind(dbx.Params{"jobId": jobID}).Row(&begun); err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_undo_holds}}
			([[job_id]],[[kind]],[[held_since]],[[progress]],[[failures]],[[updated_at]])
		VALUES ({:jobId},{:kind},{:now},{:progress},1,{:now})
		ON CONFLICT([[job_id]]) DO UPDATE SET
			[[held_since]]=CASE WHEN [[progress]]={:progress} THEN [[held_since]] ELSE {:now} END,
			[[failures]]=CASE WHEN [[progress]]={:progress} THEN [[failures]]+1 ELSE 1 END,
			[[told_at]]=CASE WHEN [[progress]]={:progress} THEN [[told_at]] ELSE 0 END,
			[[waiting_at]]=CASE WHEN [[progress]]={:progress} THEN [[waiting_at]] ELSE 0 END,
			[[waiting_by]]=CASE WHEN [[progress]]={:progress} THEN [[waiting_by]] ELSE '' END,
			[[progress]]={:progress},[[updated_at]]={:now}
		WHERE [[let_go_at]]=0
	`).Bind(dbx.Params{"jobId": jobID, "kind": kind, "now": now, "progress": progress}).Execute(); err != nil {
		return err
	}
	if begun {
		if err := resettleHeldDatabaseShares(app, jobID); err != nil {
			return err
		}
	}
	var since, told int64
	if err := app.DB().NewQuery(`
		SELECT [[held_since]],[[told_at]] FROM {{leafen_undo_holds}} WHERE [[job_id]]={:jobId}
	`).Bind(dbx.Params{"jobId": jobID}).Row(&since, &told); err != nil {
		return err
	}
	if told > 0 || time.Duration(now-since)*time.Millisecond < undoHoldTellAfter {
		return nil
	}
	if err := tellUndoHeld(app, jobID, kind, now); err != nil {
		return err
	}
	_, err := app.DB().NewQuery(`
		UPDATE {{leafen_undo_holds}} SET [[told_at]]={:now},[[updated_at]]={:now} WHERE [[job_id]]={:jobId}
	`).Bind(dbx.Params{"jobId": jobID, "now": now}).Execute()
	return err
}

// forgetUndoHeld drops a way back's hold once it ends by itself.
func forgetUndoHeld(app core.App, jobID string) error {
	_, err := app.DB().NewQuery(`DELETE FROM {{leafen_undo_holds}} WHERE [[job_id]]={:jobId} AND [[let_go_at]]=0`).
		Bind(dbx.Params{"jobId": jobID}).Execute()
	return err
}

// tellUndoHeld puts the hold in each administrator's inbox, named by the page
// it is about, with what is held, why, and what to do under it; pressed, it
// opens the server's data page at the holds.
func tellUndoHeld(app core.App, jobID, kind string, now int64) error {
	pageID, err := undoHoldPageOf(app, jobID, kind)
	if err != nil {
		return err
	}
	title := ""
	// dropped read: a notice's name only; unread, the notice names no page
	_ = app.DB().NewQuery(`SELECT [[title]] FROM {{leafen_pages}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": pageID}).Row(&title)
	administrators, err := serverAdministrators(app)
	if err != nil {
		return err
	}
	key := undoHeldActivityPrefix + appNoticeID("undo-held", jobID)
	line, projections := undoHeldNoticeLine(app, jobID, kind), []productNotificationProjection{}
	for _, administrator := range administrators {
		workspaceID, err := personNoticeInbox(app, administrator, "")
		// dropped read: a notice only; unread, that administrator's notice is left out
		if err != nil || workspaceID == "" {
			continue
		}
		// dropped read: the line's language only; unread, it is said in English
		language, _ := serverTextLanguage(app, administrator, nil)
		projections = append(projections, productNotificationProjection{
			ID: appNoticeID("undo-held", jobID, administrator), EventID: appNoticeID("undo-held-event", jobID),
			WorkspaceID: workspaceID, UserID: administrator, ActivityKey: key, Kind: "system",
			PageID: agentNoticePagePrefix + "undo-held", Title: title,
			Target: undoHeldNoticeTarget + url.QueryEscape(jobID), OccurredAt: now,
			// What, why, meanwhile and what to do, under its line (undo_hold_notice_line.go).
		}.saying(language, saidWords{}, line, moveSource{}))
	}
	if len(projections) == 0 {
		return nil
	}
	_, err = upsertProductNotifications(context.Background(), app, projections, now)
	return err
}

// undoHoldPageOf is the page a hold is about: the page a workspace move
// moves, or the page a block move took its blocks from.
func undoHoldPageOf(app core.App, jobID, kind string) (string, error) {
	query := `SELECT [[source_page_id]] FROM {{leafen_block_move_jobs}} WHERE [[job_id]]={:jobId}`
	if kind == undoHoldWorkspaceMove {
		query = `SELECT [[root_page_id]] FROM {{leafen_page_workspace_moves}} WHERE [[job_id]]={:jobId}`
	}
	pageID := ""
	err := app.DB().NewQuery(query).Bind(dbx.Params{"jobId": jobID}).Row(&pageID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return pageID, err
}

// blockMoveUndoProgress is how far a block move going back got: its windows
// and the parts of its databases still away.
func blockMoveUndoProgress(app core.App, job storedBlockMoveJob) (string, error) {
	var away int
	err := app.DB().NewQuery(`
		SELECT COUNT(*) FROM {{leafen_block_move_database_items}} WHERE [[job_id]]={:jobId} AND [[moved]]=1
	`).Bind(dbx.Params{"jobId": job.ID}).Row(&away)
	return fmt.Sprintf("%d:%d:%d", job.Revision, job.MovedCount, away), err
}

// pageWorkspaceMoveUndoProgress is how far a workspace move going back got.
func pageWorkspaceMoveUndoProgress(move storedPageWorkspaceMove) string {
	return fmt.Sprintf("%d:%d:%s:%d", move.Revision, move.Lane, move.Cursor, move.MovedRows)
}

// noteBlockMoveUndoHeld notes a block move's held way back failing again;
// a failure to note it is logged and the way back goes on as before.
func noteBlockMoveUndoHeld(app core.App, job storedBlockMoveJob, reference string) {
	progress, err := blockMoveUndoProgress(app, job)
	if err == nil {
		err = noteUndoHeld(app, job.ID, undoHoldBlockMove, progress)
	}
	if err != nil {
		logDurableJobDiagnostic(app, errorCodeBlockMoveUnavailable, reference, job.ID, "block-move.rollback", "held-note", err)
	}
}

// notePageWorkspaceMoveUndoHeld is the same for a workspace move.
func notePageWorkspaceMoveUndoHeld(app core.App, move storedPageWorkspaceMove, reference string) {
	if err := noteUndoHeld(app, move.JobID, undoHoldWorkspaceMove, pageWorkspaceMoveUndoProgress(move)); err != nil {
		logDurableJobDiagnostic(app, errorCodePageWorkspaceMoveUnavailable, reference, move.JobID,
			"page-workspace-move.rollback", "held-note", err)
	}
}
