package app

import (
	"database/sql"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What is kept of a comment for legal holds (held_comments.go) goes as what a
// person deletes for good does once no hold keeps it: 30 days after the
// comment was deleted or changed (pageDeletionHoldPeriod), or at once where
// the last hold is released after that.
//
// The lines of a hold in force aren't read at all: they are found by the
// holds they name, few however many lines there are. A line whose holds are
// all released is asked of again as its days end, since a hold made
// meanwhile may cover it; it is then kept for that one. Its files go with it
// (heldCommentNamesFileSQL).

const heldCommentsPurgeSize = 64

// releasedHeldCommentsSQL picks the lines, [[kept]] each, none of whose holds
// is active.
const releasedHeldCommentsSQL = `[[kept]].[[holds_json]] IN (SELECT [[named]].[[holds_json]] FROM (
		SELECT DISTINCT [[holds_json]] FROM {{leafen_held_comments}} INDEXED BY [[idx_leafen_held_comments_holds]]) AS [[named]]
	WHERE NOT `

// purgeHeldCommentsSlice lets go of the next lines past their days that no
// active hold covers, and how many it went through: heldCommentsPurgeSize
// while more may be due.
func purgeHeldCommentsSlice(app core.App, now int64) (int, error) {
	if due, err := heldCommentsNextDue(app); err != nil || !due.Valid || due.Int64 > now {
		return 0, err
	}
	went := 0
	err := runGuardedTransaction(app, "held comments", func(txApp core.App) error {
		lines, err := dueHeldComments(txApp, now)
		if err != nil {
			return err
		}
		went = len(lines)
		released := map[string][]string{}
		for _, line := range lines {
			params := dbx.Params{"line": line.ID, "holds": line.Holds}
			if line.Holds != "[]" {
				if _, err := txApp.DB().NewQuery(`UPDATE {{leafen_held_comments}} SET [[holds_json]] = {:holds}
					WHERE [[id]] = {:line}`).Bind(params).Execute(); err != nil {
					return err
				}
				continue
			}
			files := []string{}
			if err := txApp.DB().NewQuery(`SELECT [[file_id]] FROM {{leafen_held_comment_files}}
				WHERE [[line_id]] = {:line}`).Bind(params).Column(&files); err != nil {
				return err
			}
			if _, err := txApp.DB().NewQuery(`DELETE FROM {{leafen_held_comments}}
				WHERE [[id]] = {:line}`).Bind(params).Execute(); err != nil {
				return err
			}
			released[line.Workspace] = append(released[line.Workspace], files...)
		}
		for workspaceID, files := range released {
			if err := reconcileProductFileReferenceLifecycle(txApp, workspaceID, files); err != nil {
				return err
			}
		}
		return nil
	})
	return went, err
}

type dueHeldComment struct {
	ID        int64  `db:"id"`
	Workspace string `db:"workspace_id"`
	// Holds are the active ones that cover it now, as a JSON array.
	Holds string `db:"holds"`
}

// dueHeldComments are the next lines past their days that none of the holds
// they were kept for keeps.
func dueHeldComments(app core.App, now int64) ([]dueHeldComment, error) {
	lines := []dueHeldComment{}
	err := app.DB().NewQuery(`
		SELECT [[kept]].[[id]], [[kept]].[[workspace_id]], ` + heldCommentHoldsSQL("[[kept]]", heldCommentPageSQL) + ` AS [[holds]]
		FROM {{leafen_held_comments}} AS [[kept]]
		WHERE ` + releasedHeldCommentsSQL + heldCommentForActiveHoldSQL("[[named]].[[holds_json]]") + `)
			AND [[kept]].[[changed_at]] <= {:until}
		ORDER BY [[kept]].[[changed_at]] LIMIT {:limit}
	`).Bind(dbx.Params{"until": now - pageDeletionHoldPeriod.Milliseconds(), "limit": heldCommentsPurgeSize}).All(&lines)
	return lines, err
}

// heldCommentsNextDue is when the next line no active hold keeps ends its
// days; none while every line is kept for one.
func heldCommentsNextDue(app core.App) (sql.NullInt64, error) {
	due := sql.NullInt64{}
	err := app.DB().NewQuery(`
		SELECT MIN([[kept]].[[changed_at]]) + {:days} FROM {{leafen_held_comments}} AS [[kept]]
		WHERE ` + releasedHeldCommentsSQL + heldCommentForActiveHoldSQL("[[named]].[[holds_json]]") + `)
	`).Bind(dbx.Params{"days": pageDeletionHoldPeriod.Milliseconds()}).Row(&due)
	return due, err
}
