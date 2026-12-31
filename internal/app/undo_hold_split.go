package app

import (
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Where a held way back's data would stay split if let go where it stands,
// read from how far it got: what is back where the move came from, and what
// is still where it went. The administrators see it before they choose
// (undo_hold_admin.go), the window that lets one go shows it again, and the
// pages it leaves split keep it for whoever opens them (undo_hold_pages.go),
// as those of a block move that gave its way back up do (block_move_left_split.go).

// undoHoldPlace is a page or a workspace a move came from or went to.
type undoHoldPlace struct {
	Kind        string `json:"kind"`
	ID          string `json:"id"`
	Title       string `json:"title"`
	WorkspaceID string `json:"workspaceId,omitempty"`
}

// undoHoldPart is a kind of thing on one side, how many where counted
// (0: some), and the database it belongs to where it is one's.
type undoHoldPart struct {
	What  string `json:"what"`
	Count int    `json:"count,omitzero"`
	Name  string `json:"name,omitempty"`
}

// undoHoldSplit is the two sides. A copy of blocks (copy) has one: what it
// copied stays where it went, the blocks it copied never left their page.
type undoHoldSplit struct {
	Back      undoHoldPlace  `json:"back"`
	Away      undoHoldPlace  `json:"away"`
	BackParts []undoHoldPart `json:"backParts"`
	AwayParts []undoHoldPart `json:"awayParts"`
	Copy      bool           `json:"copy,omitzero"`
}

func undoHoldSplitOf(app core.App, jobID, kind string) (undoHoldSplit, error) {
	if kind == undoHoldWorkspaceMove {
		return pageWorkspaceMoveUndoSplit(app, jobID)
	}
	return blockMoveUndoSplit(app, jobID)
}

func undoHoldPage(app core.App, pageID string) undoHoldPlace {
	place := undoHoldPlace{Kind: "page", ID: pageID}
	// dropped read: a place's name only; unread, it is named by its kind alone
	_ = app.DB().NewQuery(`SELECT [[title]],[[workspace]] FROM {{leafen_pages}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": pageID}).Row(&place.Title, &place.WorkspaceID)
	return place
}

func undoHoldWorkspace(app core.App, workspaceID string) undoHoldPlace {
	place := undoHoldPlace{Kind: "workspace", ID: workspaceID, WorkspaceID: workspaceID}
	// dropped read: a place's name only; unread, it is named by its kind alone
	_ = app.DB().NewQuery(`SELECT [[name]] FROM {{leafen_workspaces}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": workspaceID}).Row(&place.Title)
	return place
}

// blockMoveUndoSplit: the blocks on each page, and each database's own
// part, views, properties and rows on each.
func blockMoveUndoSplit(app core.App, jobID string) (undoHoldSplit, error) {
	job, err := loadBlockMoveJobByID(app, jobID, "")
	if err != nil {
		return undoHoldSplit{}, err
	}
	split := undoHoldSplit{
		Back: undoHoldPage(app, job.SourcePageID), Away: undoHoldPage(app, job.DestinationPageID),
		BackParts: []undoHoldPart{}, AwayParts: []undoHoldPart{}, Copy: job.Operation == blockMoveOperationCopy,
	}
	blocks := []struct {
		Moved int `db:"moved"`
		Count int `db:"count"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[moved]], COUNT(*) AS [[count]] FROM {{leafen_block_move_items}}
		WHERE [[job_id]]={:jobId} GROUP BY [[moved]]
	`).Bind(dbx.Params{"jobId": jobID}).All(&blocks); err != nil {
		return split, err
	}
	for _, side := range blocks {
		if split.Copy && side.Moved != 1 {
			continue
		}
		split.add(side.Moved == 1, undoHoldPart{What: "blocks", Count: side.Count})
	}
	parts := []struct {
		DataSourceID string `db:"data_source_id"`
		Name         string `db:"name"`
		Lane         int    `db:"lane"`
		Moved        int    `db:"moved"`
		Count        int    `db:"count"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[item]].[[data_source_id]], COALESCE([[source]].[[title]],'') AS [[name]],
			[[item]].[[lane]], [[item]].[[moved]], COUNT(*) AS [[count]]
		FROM {{leafen_block_move_database_items}} [[item]]
		LEFT JOIN {{leafen_data_sources}} [[source]] ON [[source]].[[id]]=[[item]].[[data_source_id]]
		WHERE [[item]].[[job_id]]={:jobId}
		GROUP BY [[item]].[[data_source_id]], [[item]].[[lane]], [[item]].[[moved]]
		ORDER BY [[item]].[[data_source_id]], [[item]].[[lane]]
	`).Bind(dbx.Params{"jobId": jobID}).All(&parts); err != nil {
		return split, err
	}
	for _, part := range parts {
		what := "databaseParts"
		switch part.Lane {
		case blockMoveDatabaseLaneSource:
			what = "database"
		case blockMoveDatabaseLaneView:
			what = "views"
		case blockMoveDatabaseLaneProperty:
			what = "properties"
		case blockMoveDatabaseLaneRow:
			what = "rows"
		}
		split.add(part.Moved == 1, undoHoldPart{What: what, Count: part.Count, Name: part.Name})
	}
	return split, nil
}

// pageWorkspaceMoveUndoSplit: what of the move's tables is back, and what is
// still where it went, by the workspace their rows are in: what could go back
// around the part it stands at has (page_workspace_move_held.go).
func pageWorkspaceMoveUndoSplit(app core.App, jobID string) (undoHoldSplit, error) {
	move, err := loadPageWorkspaceMove(app, jobID)
	if err != nil {
		return undoHoldSplit{}, err
	}
	split := undoHoldSplit{
		Back: undoHoldWorkspace(app, move.SourceWorkspaceID), Away: undoHoldWorkspace(app, move.TargetWorkspaceID),
		BackParts: []undoHoldPart{}, AwayParts: []undoHoldPart{},
	}
	direction, err := pageWorkspaceMoveDirections(app, move, true)
	if err != nil {
		return undoHoldSplit{}, err
	}
	back, away := map[string]bool{}, map[string]bool{}
	for _, lane := range pageWorkspaceMoveLanes {
		if lane.Rule != pageWorkspaceMoveRuleMove {
			continue
		}
		left, there, err := pageWorkspaceMoveLaneSides(app, move, lane, direction)
		if err != nil {
			return undoHoldSplit{}, err
		}
		what := pageWorkspaceMoveLaneWhat(lane.Table)
		back[what], away[what] = back[what] || there, away[what] || left
	}
	for _, what := range []string{"pages", "content", "comments", "databases", "files", "other"} {
		if back[what] {
			split.BackParts = append(split.BackParts, undoHoldPart{What: what})
		}
		if away[what] {
			split.AwayParts = append(split.AwayParts, undoHoldPart{What: what})
		}
	}
	return split, nil
}

// pageWorkspaceMoveLaneWhat is the kind of thing a moved table keeps, in
// the words the administrators read.
func pageWorkspaceMoveLaneWhat(table string) string {
	has := func(words ...string) bool {
		for _, word := range words {
			if strings.Contains(table, word) {
				return true
			}
		}
		return false
	}
	switch {
	case table == "leafen_pages":
		return "pages"
	case has("comment"):
		return "comments"
	case has("database", "data_source"):
		return "databases"
	case has("file"):
		return "files"
	case has("block", "graph", "ygo", "mutation_receipts", "child_page"):
		return "content"
	}
	return "other"
}

func (split *undoHoldSplit) add(away bool, part undoHoldPart) {
	if away {
		split.AwayParts = append(split.AwayParts, part)
		return
	}
	split.BackParts = append(split.BackParts, part)
}
