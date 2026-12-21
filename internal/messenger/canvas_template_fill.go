package messenger

import (
	"context"
	"maps"

	"leafen.org/leafen/internal/messenger/canvasdoc"
	"leafen.org/leafen/internal/messenger/slackapi"
)

// canvasesCopyOrFill is canvases.copy, or with "into" a canvas filled in
// place: an empty canvas's "템플릿 찾아보기" card puts the template the
// person picks in the canvas they are writing — its title, its cover and
// its content in place of what it had — instead of making another, as
// Slack's does. The canvas filled is one the caller may write.
func (w *web) canvasesCopyOrFill(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	into := arg(call, "into")
	if into == "" {
		return w.canvasesCopy(ctx, call)
	}
	me, file, _, err := w.canvas(ctx, call, "read")
	if err != nil {
		return nil, err
	}
	named := *call
	named.Args = maps.Clone(call.Args)
	named.Args["canvas_id"] = into
	_, target, _, err := w.canvas(ctx, &named, "write")
	if err != nil {
		return nil, err
	}
	state, err := w.canvasState(ctx, me, file)
	if err != nil {
		return nil, err
	}
	canvas, err := canvasdoc.Read(state)
	if err != nil {
		return nil, err
	}
	values := map[string]string{}
	if _, err := structured(call, "variables", &values); err != nil {
		return nil, err
	}
	if canvas, err = canvasdoc.Filled(canvas, values); err != nil {
		return nil, slackapi.Refuse("values_too_long")
	}
	changes := []canvasdoc.Change{
		{Operation: "rename", Blocks: canvas.Title, Cover: canvas.Cover},
		{Operation: "replace", Blocks: canvasdoc.Fresh(canvas.Blocks)},
	}
	if err := w.canvases.change(ctx, me, target, changes); err != nil {
		return nil, badContent("canvas_editing_failed", err)
	}
	return slackapi.Result{"canvas_id": target.ID}, nil
}
