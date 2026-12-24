package messenger

import (
	"context"
	"errors"

	"leafen.org/leafen/internal/messenger/canvasdoc"
	"leafen.org/leafen/internal/messenger/store"
)

// filesStanding are the files that stand in a canvas as its document names
// them now, by their numbers — whoever may open the canvas reads them there —
// and those it names that don't stand, by their IDs. by is who edited it last.
//
// Anyone may write an ID, so naming a file opens nothing by itself, along any
// way a canvas is written: the screen, a call or an agent, Markdown, another
// server's person, a copy, an earlier version. One that stands or once stood
// in this canvas stands, whoever put it back. One an earlier version has, but
// never stood, was refused as it came in or lost its place before places were
// kept: it stands only if the person who first put it in is the one who put it
// up. Any other came in with this edit, and stands if its editor may read it.
// So an ID someone planted stays closed when the file's own owner edits the
// canvas after, copies it or restores a version with it.
func filesStanding(ctx context.Context, data *store.Store, canvas store.File, document canvasdoc.Canvas, by int64) ([]int64, []string, error) {
	named := canvasdoc.Files(document)
	if len(named) == 0 {
		return nil, nil, nil
	}
	standing, err := data.StandingInCanvas(ctx, canvas.PK)
	if err != nil {
		return nil, nil, err
	}
	files, out, seen := []int64{}, []string{}, map[string]bool{}
	for _, id := range named {
		if seen[id] {
			continue
		}
		seen[id] = true
		file, err := data.FileByID(ctx, id)
		if errors.Is(err, store.ErrNotFound) || err == nil && (file.Deleted || file.Org != canvas.Org || file.Filetype == store.CanvasFiletype) {
			continue
		} else if err != nil {
			return nil, nil, err
		}
		may := standing[file.PK]
		if !may {
			if may, err = mayStand(ctx, data, canvas.PK, file, by); err != nil {
				return nil, nil, err
			}
		}
		if may {
			files = append(files, file.PK)
		} else {
			out = append(out, id)
		}
	}
	return files, out, nil
}

// mayStand says whether a file that doesn't stand in a canvas now may, as its
// last editor's document names it.
func mayStand(ctx context.Context, data *store.Store, canvas int64, file store.File, by int64) (bool, error) {
	if stood, err := data.StoodIn(ctx, canvas, file.PK); err != nil || stood {
		return stood, err
	}
	if first, before, err := data.PutInCanvasBy(ctx, canvas, file.ID); err != nil || before {
		return before && first != 0 && first == file.User, err
	}
	return data.MayReadFile(ctx, by, file)
}

// canvasToCopy is a canvas as it is now, for another to be made or filled of
// it: with the files that stand in it, and no card of any other — what its
// writers were refused isn't for who copies it to let in.
func (w *web) canvasToCopy(ctx context.Context, me caller, file store.File) (canvasdoc.Canvas, error) {
	record, err := me.data.CanvasOf(ctx, file.PK)
	if err != nil {
		return canvasdoc.Canvas{}, goneCanvas(err)
	}
	state, err := w.canvasState(ctx, me, file)
	if err != nil {
		return canvasdoc.Canvas{}, err
	}
	canvas, err := canvasdoc.Read(state)
	if err != nil {
		return canvas, err
	}
	_, out, err := filesStanding(ctx, me.data, file, canvas, record.EditedBy)
	if err != nil || len(out) == 0 {
		return canvas, err
	}
	return canvasdoc.Without(canvas, out), nil
}
