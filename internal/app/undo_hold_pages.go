package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The pages an administrator let a held way back go on, split
// (undo_hold_let_go.go), or the server gave up one of a block move on
// (block_move_left_split.go), for whoever opens one: a page's own read
// (readContentGraph) says its splits, each with where the rest of its data
// stayed, and the screen tells it on the page. Asked of the page being
// opened, under that page's access: a guest shared the page hears it as a
// member does, however many pages a move of many left split, and a page with
// none is asked nothing more. A place the reader can't read is left unnamed,
// but the workspace they read the page in, which a guest knows by name; a
// database is named only where both places are theirs to read.

type undoSplitNote struct {
	JobID   string `json:"jobId"`
	Kind    string `json:"kind"`
	LetGoAt int64  `json:"letGoAt"`
	// ByAdministrator: one let it go split; else the server gave it up itself (block_move_left_split.go).
	ByAdministrator bool          `json:"byAdministrator,omitzero"`
	Split           undoHoldSplit `json:"split"`
}

// pageSplitsForReader are the splits a page was left in, the last first, for
// a reader of the page, which is in workspaceID.
func pageSplitsForReader(app core.App, userID, pageID, workspaceID string) ([]undoSplitNote, error) {
	rows := []struct {
		JobID   string `db:"job_id"`
		Kind    string `db:"kind"`
		LetGoAt int64  `db:"let_go_at"`
		LetGoBy string `db:"let_go_by"`
		Split   string `db:"split_json"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[split]].[[job_id]],[[hold]].[[kind]],[[hold]].[[let_go_at]],[[hold]].[[let_go_by]],[[hold]].[[split_json]]
		FROM {{leafen_undo_split_pages}} [[split]]
		JOIN {{leafen_undo_holds}} [[hold]] ON [[hold]].[[job_id]]=[[split]].[[job_id]]
		WHERE [[split]].[[page_id]]={:pageId} AND [[hold]].[[let_go_at]]>0
		ORDER BY [[hold]].[[let_go_at]] DESC,[[split]].[[job_id]]
	`).Bind(dbx.Params{"pageId": pageID}).All(&rows); err != nil || len(rows) == 0 {
		return nil, err
	}
	notes := make([]undoSplitNote, 0, len(rows))
	for _, row := range rows {
		note := undoSplitNote{JobID: row.JobID, Kind: row.Kind, LetGoAt: row.LetGoAt, ByAdministrator: row.LetGoBy != ""}
		if err := json.Unmarshal([]byte(row.Split), &note.Split); err != nil {
			return nil, err
		}
		note.Split = undoSplitForReader(app, userID, workspaceID, note.Split)
		notes = append(notes, note)
	}
	return notes, nil
}

// undoSplitForReader leaves unnamed what the reader can't read; here is the
// workspace they read of it in, or none.
func undoSplitForReader(app core.App, userID, here string, split undoHoldSplit) undoHoldSplit {
	readable := func(place *undoHoldPlace) bool {
		var err error
		switch {
		case place.Kind == "workspace" && place.ID == here:
		case place.Kind == "workspace":
			_, err = authorizeWorkspace(app, userID, place.ID, permissionWorkspaceRead)
		default:
			_, err = authorizePage(app, userID, place.ID, permissionWorkspaceRead)
		}
		if err != nil {
			*place = undoHoldPlace{Kind: place.Kind}
			return false
		}
		return true
	}
	back, away := readable(&split.Back), readable(&split.Away)
	if !back || !away {
		for _, parts := range [][]undoHoldPart{split.BackParts, split.AwayParts} {
			for index := range parts {
				parts[index].Name = ""
			}
		}
	}
	return split
}
