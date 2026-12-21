package messenger

import (
	"context"
	"errors"
	"strconv"

	"leafen.org/leafen/internal/messenger/canvasdoc"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// canvasesVersions lists a canvas's versions, the newest first: each is how
// it stood at the end of a minute in which it was edited.
func (w *web) canvasesVersions(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, file, _, err := w.canvas(ctx, call, "read")
	if err != nil {
		return nil, err
	}
	if err := w.versionsAllowed(ctx, me); err != nil {
		return nil, err
	}
	most := more(call, 200)
	before, _ := keyset(call)
	versions, err := me.data.CanvasVersions(ctx, file.PK, before, most+1)
	if err != nil {
		return nil, err
	}
	next := ""
	if len(versions) > most {
		versions = versions[:most]
		next = keysetOf(int64(versions[most-1].Version), "")
	}
	list, err := w.versionObjects(ctx, me, versions)
	return slackapi.Result{"versions": list, "response_metadata": map[string]any{"next_cursor": next}}, err
}

// versionObjects are a canvas's or a list's versions as a method answers
// them: when each was edited last, and by whom.
func (w *web) versionObjects(ctx context.Context, me caller, versions []store.CanvasVersion) ([]map[string]any, error) {
	editors := []int64{}
	for _, version := range versions {
		editors = append(editors, version.EditedBy)
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, editors)
	if err != nil {
		return nil, err
	}
	list := []map[string]any{}
	for _, version := range versions {
		one := map[string]any{"version": version.Version, "title": version.Title, "edited": version.EditedAt}
		if person, ok := people[version.EditedBy]; ok {
			one["user"] = person.ID
		}
		list = append(list, one)
	}
	return list, nil
}

// version is the version a call names, as a canvas.
func (w *web) version(ctx context.Context, me caller, file store.File, call *slackapi.Call) (canvasdoc.Canvas, error) {
	if err := w.versionsAllowed(ctx, me); err != nil {
		return canvasdoc.Canvas{}, err
	}
	number, err := strconv.ParseInt(arg(call, "version"), 10, 64)
	if err != nil {
		if given, ok := call.Args["version"].(float64); ok {
			number = int64(given)
		}
	}
	state, err := me.data.CanvasVersionState(ctx, file.PK, number)
	if errors.Is(err, store.ErrNotFound) {
		// Its versions went with a canvas deleted meanwhile.
		if _, err := me.data.CanvasOf(ctx, file.PK); err != nil {
			return canvasdoc.Canvas{}, goneCanvas(err)
		}
		return canvasdoc.Canvas{}, slackapi.Refuse("version_not_found")
	} else if err != nil {
		return canvasdoc.Canvas{}, err
	}
	return canvasdoc.Read(state)
}

func (w *web) canvasesVersion(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, file, _, err := w.canvas(ctx, call, "read")
	if err != nil {
		return nil, err
	}
	canvas, err := w.version(ctx, me, file, call)
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"title": canvasdoc.TitleText(canvas.Title), "blocks": canvasdoc.JSON(canvas.Blocks),
		"title_blocks": canvasdoc.JSON(canvas.Title)}, nil
}

// canvasesRestore puts an earlier version's words back as an edit of the
// canvas, which itself stays in the history.
func (w *web) canvasesRestore(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, file, _, err := w.canvas(ctx, call, "write")
	if err != nil {
		return nil, err
	}
	canvas, err := w.version(ctx, me, file, call)
	if err != nil {
		return nil, err
	}
	return slackapi.Result{}, w.canvases.change(ctx, me, file, []canvasdoc.Change{
		{Operation: "rename", Blocks: canvas.Title}, {Operation: "replace", Blocks: canvas.Blocks}})
}
