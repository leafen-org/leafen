package app

import (
	"context"
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A move into a database's rows goes blockMoveRowsTogether blocks at a time:
// the lines among them are made pages where they stand in one change of the
// page they stand on, each then goes in as its row in its turn, and the move
// notes how far it got once they are all in, or once one is refused or waits.
// A line made a page by a change of its own wrote again the place of every
// block after it on its page — the rows before it had left the page
// (publishStructuralOrderProjectionNoting) — and a note after each row wrote the
// whole move again; with a thousand lines both grew with every row.

// blockMoveRowsTogether is how many of a move's rows go together: eight
// lines' change holds the server's one writer about as long as one line's
// did with a thousand lines after it (0.15–0.4 s on a NAS-class server),
// where thirty-two held it up to 0.8 s.
const blockMoveRowsTogether = 8

// makeBlockMoveRowLines makes the pages of the lines among rows going in
// together where they stand, as the person who moved them, in one change of
// the page they stand on, each while it is still a line there
// (blockMoveRowMadeStanding); it answers the lines it saw to, made or no
// longer lines. A line holding blocks keeps a change of its own as its row
// goes in (landBlockMoveRow): its page takes them in by a move of their own,
// which its row waits for, begun then as before; so does a block a page is
// made around, which reads the block before it as it stands then. Refused,
// each line's page is made by a change of its own as its row goes in, which
// says which; a storage failure is tried again with the move's next turn.
func (p *pocketBaseYgoPersistence) makeBlockMoveRowLines(
	ctx context.Context, job storedBlockMoveJob, rows []blockMoveRow,
) (map[string]struct{}, error) {
	lines := slices.DeleteFunc(slices.Clone(rows), func(row blockMoveRow) bool { return len(row.Made) != 1 })
	if len(lines) < 2 {
		return nil, nil
	}
	seen := map[string]struct{}{}
	err := p.applyBlockMoveLandingChange(ctx, job, job.SourcePageID, "rows:"+lines[0].BlockID,
		func(_ core.App, doc *crdt.Doc) ([]graphOperation, error) {
			clear(seen)
			made := []graphOperation{}
			for _, line := range lines {
				if inside, err := structuralOrder(doc, line.BlockID); err != nil || len(inside) > 0 {
					if err != nil {
						return nil, err
					}
					continue
				}
				operations, err := blockMoveRowMadeStanding(doc, line)
				if err != nil {
					return nil, err
				}
				seen[line.BlockID] = struct{}{}
				made = append(made, operations...)
			}
			return made, nil
		})
	if err != nil && (storageFailure(err) || ctx.Err() != nil) {
		return nil, err
	}
	if err != nil {
		p.app.Logger().Warn("leafen block move rows not made together", "job", job.ID, "error", err)
		return nil, nil
	}
	return seen, nil
}

// noteBlockMoveRowsDone notes how many of a move's rows are in, or taken
// back out (block_move_rows_back.go).
func noteBlockMoveRowsDone(app core.App, jobID string, done int) error {
	return updateNativeCopyPayload(app, jobID, func(value map[string]any) error {
		value["rowsDone"] = done
		return nil
	})
}
