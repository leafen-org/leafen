package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An administrator lets a held way back go where it stands (undo_holds.go):
// the job ends failed as it is, its pages are let go, and its data stays
// split as the window before showed (undo_hold_split.go). The split is kept
// with the hold, and its pages are named for whoever opens them
// (undo_hold_pages.go). A block move ends as one given up ends
// (giveUpBlockMoveRollback): its lines whose parent went back stand on the
// page they are on first, and its pages' histories keep them, each in its
// own step, so a step that fails — the one the way back kept failing in,
// say — never keeps the move from ending.

var errUndoHoldNotHeld = errors.New("the way back isn't held any more")

func letGoUndoHold(app core.App, jobID, administratorID string) error {
	kind, err := heldUndoKind(app, jobID)
	if err != nil {
		return err
	}
	split, err := undoHoldSplitOf(app, jobID, kind)
	if err != nil {
		return err
	}
	if kind == undoHoldBlockMove {
		letGoBlockMoveSteps(app, jobID)
	}
	return app.RunInTransaction(func(txApp core.App) error {
		if again, err := heldUndoKind(txApp, jobID); err != nil || again != kind {
			if err == nil {
				err = errUndoHoldNotHeld
			}
			return err
		}
		if kind == undoHoldWorkspaceMove {
			move, err := loadPageWorkspaceMove(txApp, jobID)
			if err != nil {
				return err
			}
			if err := letGoPageWorkspaceMove(txApp, move); err != nil {
				return err
			}
		} else {
			job, err := givingUpBlockMove(txApp, jobID)
			if err != nil {
				return err
			}
			if job == nil {
				return errUndoHoldNotHeld
			}
			if err := failBlockMove(txApp, *job); err != nil {
				return err
			}
		}
		return keepUndoSplit(txApp, jobID, kind, administratorID, split)
	})
}

// keepUndoSplit keeps what a way back that ended where it stood left split,
// and names its pages, for whoever opens them (undo_hold_pages.go) and for
// whoever asked for the move (blockMoveSplitAnswer): one let go by an
// administrator, or one the server gave up by itself (administratorID empty).
func keepUndoSplit(app core.App, jobID, kind, administratorID string, split undoHoldSplit) error {
	encoded, err := json.Marshal(split)
	if err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_undo_holds}}
			([[job_id]],[[kind]],[[held_since]],[[let_go_at]],[[let_go_by]],[[split_json]],[[updated_at]])
		VALUES ({:jobId},{:kind},{:now},{:now},{:by},{:split},{:now})
		ON CONFLICT([[job_id]]) DO UPDATE SET
			[[let_go_at]]={:now},[[let_go_by]]={:by},[[split_json]]={:split},[[updated_at]]={:now}
	`).Bind(dbx.Params{
		"jobId": jobID, "kind": kind, "by": administratorID, "split": string(encoded),
		"now": time.Now().UTC().UnixMilli(),
	}).Execute(); err != nil {
		return err
	}
	if err := resettleHeldDatabaseShares(app, jobID); err != nil {
		return err
	}
	return nameUndoSplitPages(app, jobID, kind)
}

// heldUndoKind is the kind of a way back its administrators were told of,
// not let go and still going back; errUndoHoldNotHeld otherwise.
func heldUndoKind(app core.App, jobID string) (string, error) {
	kind := ""
	err := app.DB().NewQuery(`
		SELECT [[hold]].[[kind]] FROM {{leafen_undo_holds}} [[hold]]
		JOIN {{leafen_jobs}} [[job]] ON [[job]].[[id]]=[[hold]].[[job_id]]
		WHERE [[hold]].[[job_id]]={:jobId} AND [[hold]].[[told_at]]>0 AND [[hold]].[[let_go_at]]=0
			AND [[job]].[[status]]='queued'
			AND (EXISTS (SELECT 1 FROM {{leafen_block_move_jobs}} WHERE [[job_id]]=[[hold]].[[job_id]] AND [[phase]]='rolling_back')
				OR EXISTS (SELECT 1 FROM {{leafen_page_workspace_moves}} WHERE [[job_id]]=[[hold]].[[job_id]] AND [[phase]]='rolling_back'))
	`).Bind(dbx.Params{"jobId": jobID}).Row(&kind)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errUndoHoldNotHeld
	}
	return kind, err
}

// letGoBlockMoveSteps does what a block move let go does before it ends,
// each step alone, its failure logged and passed.
func letGoBlockMoveSteps(app core.App, jobID string) {
	for _, step := range []struct {
		stage string
		work  func(core.App, storedBlockMoveJob) error
	}{{"let-go-in-sight", keepGivenUpBlockMoveInSight}, {"let-go-history", recordBlockMoveHistory}} {
		err := guardedError(app, "block move let-go", func() error {
			return app.RunInTransaction(func(txApp core.App) error {
				job, err := givingUpBlockMove(txApp, jobID)
				if err != nil || job == nil {
					return err
				}
				return step.work(txApp, *job)
			})
		})
		if err != nil {
			logDurableJobDiagnostic(app, errorCodeBlockMoveUnavailable, newDiagnosticReference(), jobID,
				"block-move.rollback", step.stage, err)
		}
	}
}

// letGoPageWorkspaceMove ends a workspace move going back where it stands:
// each of its pages is listed and indexed for search again in the workspace
// it is in now, and the move fails, its pages let go.
func letGoPageWorkspaceMove(app core.App, move storedPageWorkspaceMove) error {
	if err := listPageWorkspaceMovePagesWhereTheyAre(app, move); err != nil {
		return err
	}
	now := time.Now().UTC().UnixMilli()
	errorCode := move.ErrorCode
	if errorCode == "" {
		errorCode = errorCodePageWorkspaceMoveUnavailable
	}
	if _, err := app.DB().NewQuery(`
		UPDATE {{leafen_page_workspace_moves}}
		SET [[phase]] = 'failed', [[error_code]] = {:errorCode}, [[revision]] = [[revision]] + 1,
			[[updated_at]] = {:now}, [[completed_at]] = {:now}
		WHERE [[job_id]] = {:jobId} AND [[phase]] = 'rolling_back'
	`).Bind(dbx.Params{"errorCode": errorCode, "now": now, "jobId": move.JobID}).Execute(); err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(`
		UPDATE {{leafen_jobs}}
		SET [[status]]='failed',[[error_code]]={:errorCode},[[updated]]={:now},[[chunk_count]]=[[chunk_count]]+1
		WHERE [[id]]={:jobId} AND [[status]]='queued'
	`).Bind(dbx.Params{"errorCode": errorCode, "now": now, "jobId": move.JobID}).Execute(); err != nil {
		return err
	}
	recheckCollaborationAccessAfterCommit(app)
	return nil
}

// listPageWorkspaceMovePagesWhereTheyAre has a move's pages listed and indexed
// for search again, each in the workspace it is in now.
func listPageWorkspaceMovePagesWhereTheyAre(app core.App, move storedPageWorkspaceMove) error {
	targets := []searchDirtyTarget{}
	if err := app.DB().NewQuery(`
		SELECT [[page]].[[id]] AS [[page_id]], [[page]].[[workspace]] AS [[workspace_id]]
		FROM {{leafen_page_workspace_move_items}} [[item]]
		JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]]=[[item]].[[item_id]]
		WHERE [[item]].[[job_id]]={:jobId} AND [[item]].[[kind]]='page'
		ORDER BY [[page]].[[id]]
	`).Bind(dbx.Params{"jobId": move.JobID}).All(&targets); err != nil {
		return err
	}
	for start := 0; start < len(targets); start += 500 {
		if err := markSearchDirtyTargets(context.Background(), app, targets[start:min(start+500, len(targets))]); err != nil {
			return err
		}
	}
	for _, workspaceID := range []string{move.SourceWorkspaceID, move.TargetWorkspaceID} {
		if err := notePageWorkspaceMoveListed(app, move, workspaceID); err != nil {
			return err
		}
	}
	return nil
}

// nameUndoSplitPages names the pages a way back left split: a block move's
// two, a copy's one it went to, a workspace move's every page.
func nameUndoSplitPages(app core.App, jobID, kind string) error {
	query := `
		INSERT OR IGNORE INTO {{leafen_undo_split_pages}} ([[page_id]],[[job_id]])
		SELECT [[source_page_id]],[[job_id]] FROM {{leafen_block_move_jobs}} WHERE [[job_id]]={:jobId} AND [[operation]]<>'copy'
		UNION SELECT [[destination_page_id]],[[job_id]] FROM {{leafen_block_move_jobs}} WHERE [[job_id]]={:jobId}`
	if kind == undoHoldWorkspaceMove {
		query = `
		INSERT OR IGNORE INTO {{leafen_undo_split_pages}} ([[page_id]],[[job_id]])
		SELECT [[item_id]],[[job_id]] FROM {{leafen_page_workspace_move_items}}
		WHERE [[job_id]]={:jobId} AND [[kind]]='page'`
	}
	_, err := app.DB().NewQuery(query).Bind(dbx.Params{"jobId": jobID}).Execute()
	return err
}
