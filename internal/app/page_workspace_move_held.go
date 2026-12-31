package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A move going back stops at the first rows it can't take, and is held there
// for as long as they are refused (undo_holds.go). What its later tables carry
// would stay in the other workspace meanwhile, and a page is read by its own
// workspace's things alone: its blocks, its databases and their items were
// gone from a page whose people are told nothing of it is, and let go by an
// administrator it stayed so.
//
// So at each failure whatever can go back does, around what can't: the pages
// first, each once the one it is under is back, then the tables after the one
// it stopped at, and, of a window refused, each of its rows alone. A page that
// can't go keeps what is on it, and what is under it: they read whole where
// they are. Where the move stands isn't changed, which says for how long it is
// held; its next steps find these back, and end it once the refused ones go too.

const pageWorkspaceMovePagesTable = "leafen_pages"

func takePageWorkspaceMoveBackAround(app core.App, move storedPageWorkspaceMove) error {
	direction, err := pageWorkspaceMoveDirections(app, move, true)
	if err != nil {
		return err
	}
	held, taken, away := 0, 0, false
	if err := app.DB().NewQuery(`SELECT EXISTS(SELECT 1 FROM {{leafen_undo_holds}} WHERE [[job_id]]={:jobId})`).
		Bind(dbx.Params{"jobId": move.JobID}).Row(&held); err != nil {
		return err
	}
	for _, lane := range pageWorkspaceMoveLanes {
		if lane.Table != pageWorkspaceMovePagesTable {
			continue
		}
		for back := -1; back != 0; taken += back {
			if back, err = takePageWorkspaceMoveLaneBack(app, move, lane, direction, pageWorkspaceMoveAboveBackSQL); err != nil {
				return err
			}
		}
		if away, _, err = pageWorkspaceMoveLaneSides(app, move, lane, direction); err != nil {
			return err
		}
	}
	for index := min(move.Lane, len(pageWorkspaceMoveLanes)-1); index >= 0; index-- {
		lane, only := pageWorkspaceMoveLanes[index], ""
		if lane.Table == pageWorkspaceMovePagesTable {
			continue
		}
		if away {
			only = pageWorkspaceMovePageBackSQL(lane)
		}
		back, err := takePageWorkspaceMoveLaneBack(app, move, lane, direction, only)
		if err != nil {
			return err
		}
		taken += back
	}
	if held != 0 && taken == 0 {
		return nil
	}
	return app.RunInTransaction(func(txApp core.App) error {
		return listPageWorkspaceMovePagesWhereTheyAre(txApp, move)
	})
}

// pageWorkspaceMoveAwaySQL says a page of the move is still where it went.
func pageWorkspaceMoveAwaySQL(page string) string {
	return `EXISTS (SELECT 1 FROM {{leafen_pages}} AS [[away]]
		JOIN {{leafen_page_workspace_move_items}} AS [[away_item]]
			ON [[away_item]].[[job_id]] = {:jobId} AND [[away_item]].[[kind]] = 'page' AND [[away_item]].[[item_id]] = [[away]].[[id]]
		WHERE [[away]].[[id]] = ` + page + ` AND [[away]].[[workspace]] = {:from})`
}

// pageWorkspaceMoveAboveBackSQL keeps the pages whose page above — a database
// item's is the one its database is on — is back, or never went.
var pageWorkspaceMoveAboveBackSQL = ` AND NOT ` + pageWorkspaceMoveAwaySQL(`CASE WHEN [[row]].[[data_source_id]] = '' THEN [[row]].[[parent_id]]
	ELSE (SELECT [[above]].[[page_id]] FROM {{leafen_data_sources}} AS [[above]] WHERE [[above]].[[id]] = [[row]].[[data_source_id]]) END`)

// pageWorkspaceMovePageBackSQL keeps a lane's rows whose page is back: a
// file's are all those that show it.
func pageWorkspaceMovePageBackSQL(lane pageWorkspaceMoveTable) string {
	page := `[[item]].[[item_id]]`
	switch lane.Kind {
	case pageWorkspaceMoveItemSource:
		page = `(SELECT [[on]].[[page_id]] FROM {{leafen_data_sources}} AS [[on]] WHERE [[on]].[[id]] = [[item]].[[item_id]])`
	case pageWorkspaceMoveItemProperty:
		page = `(SELECT [[on]].[[page_id]] FROM {{leafen_database_properties}} AS [[on]] WHERE [[on]].[[id]] = [[item]].[[item_id]])`
	case pageWorkspaceMoveItemTemplate:
		page = `(SELECT [[on]].[[page_id]] FROM {{leafen_database_templates}} AS [[on]] WHERE [[on]].[[id]] = [[item]].[[item_id]])`
	case pageWorkspaceMoveItemFile:
		return ` AND NOT EXISTS (SELECT 1 FROM {{leafen_file_references}} AS [[on]]
			WHERE [[on]].[[file_id]] = [[item]].[[item_id]] AND ` + pageWorkspaceMoveAwaySQL(`[[on]].[[page_id]]`) + `)`
	}
	return ` AND NOT ` + pageWorkspaceMoveAwaySQL(page)
}

// takePageWorkspaceMoveLaneBack takes back what goes of a lane, of the rows
// only keeps ("" for all), and says how much: by windows, as the move's own
// steps do, and a refused window's rows one by one.
func takePageWorkspaceMoveLaneBack(
	app core.App, move storedPageWorkspaceMove, lane pageWorkspaceMoveTable, direction pageWorkspaceMoveDirection, only string,
) (int, error) {
	taken, refused := 0, false
	for full := true; full; {
		changed := 0
		err := app.RunInTransaction(func(txApp core.App) error {
			var err error
			changed, _, full, err = pageWorkspaceMoveWindow(txApp, move, lane, direction, true, only)
			return err
		})
		if refused = err != nil; refused {
			break
		}
		taken += changed
	}
	sets, scope := pageWorkspaceMoveChange(move, lane)
	if !refused || lane.Rule != pageWorkspaceMoveRuleMove || scope == "" {
		return taken, nil
	}
	params := direction.params(move, lane)
	params["limit"] = pageWorkspaceMoveWindowRows
	for after := int64(-1); ; {
		rows := []int64{}
		params["after"] = after
		if err := app.DB().NewQuery(`
			SELECT DISTINCT [[row]].[[rowid]] FROM {{leafen_page_workspace_move_items}} AS [[item]]
			JOIN {{` + lane.Table + `}} AS [[row]] ON [[row]].[[` + lane.Key + `]] = [[item]].[[item_id]]
			WHERE [[item]].[[job_id]] = {:jobId}` + pageWorkspaceMoveKindSQL(lane) + scope + only + ` AND [[row]].[[rowid]] > {:after}
			ORDER BY [[row]].[[rowid]] LIMIT {:limit}
		`).Bind(params).Column(&rows); err != nil || len(rows) == 0 {
			return taken, err
		}
		after = rows[len(rows)-1]
		alone := 0
		if err := app.RunInTransaction(func(txApp core.App) error {
			change := direction.params(move, lane)
			for _, row := range rows {
				change["row"] = row
				// One refused stays, for the move's own steps to try again and say why.
				if _, err := txApp.DB().NewQuery(`UPDATE {{` + lane.Table + `}} SET ` + sets + ` WHERE [[rowid]]={:row}`).Bind(change).Execute(); err == nil {
					alone++
				}
			}
			return nil
		}); err != nil {
			return taken, err
		}
		taken += alone
	}
}

// pageWorkspaceMoveLaneSides says a lane holds rows the direction has yet to
// take, and rows where it takes them.
func pageWorkspaceMoveLaneSides(
	app core.App, move storedPageWorkspaceMove, lane pageWorkspaceMoveTable, direction pageWorkspaceMoveDirection,
) (left, there bool, err error) {
	_, scope := pageWorkspaceMoveChange(move, lane)
	if scope == "" {
		return false, false, nil
	}
	standing := `SELECT EXISTS(SELECT 1 FROM {{leafen_page_workspace_move_items}} AS [[item]]
		JOIN {{` + lane.Table + `}} AS [[row]] ON [[row]].[[` + lane.Key + `]] = [[item]].[[item_id]]
		WHERE [[item]].[[job_id]] = {:jobId}` + pageWorkspaceMoveKindSQL(lane) + scope + `)`
	if err := app.DB().NewQuery(standing).Bind(direction.params(move, lane)).Row(&left); err != nil {
		return false, false, err
	}
	direction.fromWorkspace, direction.fromOwner = direction.toWorkspace, direction.toOwner
	err = app.DB().NewQuery(standing).Bind(direction.params(move, lane)).Row(&there)
	return left, there, err
}
