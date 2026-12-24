package messenger

import (
	"context"
	"strings"

	"leafen.org/leafen/internal/messenger/appdoc"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/messenger/workflowdoc"
)

// What the steps of an app's workflows about canvases share.

func (turn *turn) canvasAccess(step workflowdoc.Step) string {
	if access := turn.inWords(step, "access_level"); access == "edit" || access == "write" {
		return "write"
	}
	return "read"
}

// canvasFrom makes a canvas like another, what it is told in its variables'
// places.
func (turn *turn) canvasFrom(ctx context.Context, step workflowdoc.Step, channel, from string, given func(string) any) error {
	values := map[string]string{}
	if said, ok := turn.in(step, "placeholder_values").(map[string]any); ok {
		for name, value := range said {
			values[name] = appdoc.Written(value)
		}
	}
	made, err := turn.call(ctx, canvasesCopyMethod, map[string]any{"canvas_id": from, "title": turn.inWords(step, "title"), "variables": values})
	if err != nil {
		return err
	}
	id, _ := made["canvas_id"].(string)
	turn.out(step, "canvas_id", id)
	if err := turn.shareGiven(ctx, canvasesAccessSetMethod, "canvas_id", id, turn.inIDs(step, "owner_id"), "", "write"); err != nil {
		return err
	}
	return turn.canvasTab(ctx, step, channel)
}

// canvasTab puts the canvas a step made on a channel's tabs, where it is for
// one.
func (turn *turn) canvasTab(ctx context.Context, step workflowdoc.Step, channel string) error {
	if channel == "" {
		return nil
	}
	return turn.same(ctx, step, "canvas_tab", map[string]any{"canvas": turn.state.Vars[step.ID+".canvas_id"].Is, "channel": channel})
}

// canvasOf is a channel's own canvas.
func (turn *turn) canvasOf(ctx context.Context, id string) (string, error) {
	channel, err := turn.channelOf(ctx, id)
	if err != nil {
		return "", err
	}
	canvas, _, err := turn.me.data.ChannelCanvas(ctx, channel.PK)
	if err == nil && canvas == "" {
		err = slackapi.Refuse("canvas_not_found")
	}
	return canvas, err
}

// canvasSaid tells a channel, or a person, of a canvas shared with them, with
// the words that go with it.
func (turn *turn) canvasSaid(ctx context.Context, step workflowdoc.Step, to, canvas string) error {
	into := store.Channel{}
	var err error
	if strings.HasPrefix(to, "U") {
		into, err = turn.direct(ctx, to)
	} else {
		into, err = turn.channelOf(ctx, to)
	}
	if err != nil {
		return err
	}
	address, _ := turn.given(workflowdoc.Canvas, canvas, "")["address"].(string)
	_, err = turn.post(ctx, into, 0, strings.TrimSpace(plainWords(turn.in(step, "message"))+"\n"+address), "")
	return err
}
