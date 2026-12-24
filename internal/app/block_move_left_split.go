package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/countwords"
)

// A block move, or a copy of blocks, that failed and whose way back ended
// part way — given up after its retries (giveUpBlockMoveRollback) or let go
// by an administrator (letGoUndoHold) — leaves blocks in two places. It isn't
// a move refused with everything where it stood, so it isn't told as one:
// the split is kept, each page says so to whoever opens it
// (undo_hold_pages.go), and the answer of the move says how many blocks
// stayed where, to the screen that asked and to an agent. Told "couldn't
// move" alone, the lines gone from the page read as lost, and a move sent
// again took only those left (2026-12-15).

// blockMoveStillThereSQL counts the blocks of a move being ended that stand
// where it took them, or what a copy made there.
const blockMoveStillThereSQL = `(SELECT COUNT(*) FROM {{leafen_block_move_items}} [[still]]
	WHERE [[still]].[[job_id]]={:jobId} AND [[still]].[[moved]]=1)`

// keepBlockMoveLeftSplit keeps where a move whose way back is given up left
// its blocks, when some are still where it took them; one that has them all
// back is a move that failed, and nothing more.
func keepBlockMoveLeftSplit(app core.App, job storedBlockMoveJob) error {
	split, err := blockMoveUndoSplit(app, job.ID)
	if err != nil || len(split.AwayParts) == 0 {
		return err
	}
	return keepUndoSplit(app, job.ID, undoHoldBlockMove, "", split)
}

// undoSplitKept is the split a way back ended in, nil where it ended whole.
func undoSplitKept(app core.App, jobID string) (*undoHoldSplit, error) {
	encoded := ""
	err := app.DB().NewQuery(`
		SELECT [[split_json]] FROM {{leafen_undo_holds}} WHERE [[job_id]]={:jobId} AND [[let_go_at]]>0
	`).Bind(dbx.Params{"jobId": jobID}).Row(&encoded)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	split := undoHoldSplit{}
	if err := json.Unmarshal([]byte(encoded), &split); err != nil {
		return nil, err
	}
	return &split, nil
}

// blockMoveSplitAnswer is what a failed move left split, as its maker may
// read it, and the same in words for an agent; none for any other failure.
func blockMoveSplitAnswer(app core.App, jobID, actorID string) (*undoHoldSplit, string, error) {
	kept, err := undoSplitKept(app, jobID)
	if err != nil || kept == nil {
		return nil, "", err
	}
	split := undoSplitForReader(app, actorID, "", *kept)
	if split.Copy {
		return &split, fmt.Sprintf("The copy failed, and what it had copied couldn't all be removed: %s copied to %s stayed there. "+
			"The blocks it copied stand unchanged where they were.", undoHoldPartsInWords(split.AwayParts), undoHoldPlaceInWords(split.Away)), nil
	}
	back := ""
	if len(split.BackParts) > 0 {
		back = fmt.Sprintf(", and %s are on %s", undoHoldPartsInWords(split.BackParts), undoHoldPlaceInWords(split.Back))
	}
	return &split, fmt.Sprintf("The move failed, and not everything went back: %s stayed on %s%s. "+
		"Nothing was deleted. Read both pages before moving the rest, there or back.",
		undoHoldPartsInWords(split.AwayParts), undoHoldPlaceInWords(split.Away), back), nil
}

func undoHoldPlaceInWords(place undoHoldPlace) string {
	if place.ID == "" {
		return "a " + place.Kind + " you can't open"
	}
	return fmt.Sprintf("%s %s (%q)", place.Kind, place.ID, place.Title)
}

// undoHoldPartsInWords says the parts of one side for an agent, how many
// where counted and the database they belong to where named.
func undoHoldPartsInWords(parts []undoHoldPart) string {
	words := make([]string, 0, len(parts))
	for _, part := range parts {
		what := part.What
		switch {
		case part.What == "database":
			what = "a database itself"
		case part.What == "databaseParts":
			what = countwords.Of(part.Count, "other database part", "other database parts")
		case part.Count == 1:
			what = "1 " + strings.TrimSuffix(strings.Replace(part.What, "properties", "property", 1), "s")
		case part.Count > 1:
			what = fmt.Sprintf("%d %s", part.Count, part.What)
		}
		if part.Name != "" {
			what += fmt.Sprintf(" of the database %q", part.Name)
		}
		words = append(words, what)
	}
	return strings.Join(words, ", ")
}
