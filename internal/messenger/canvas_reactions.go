package messenger

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/canvasdoc"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Reactions on a canvas's sections, as Slack's "반응 추가" beside a line:
// whoever opens the canvas puts one on a section and takes their own off,
// and whoever has it open sees it at once. Like a comment it is kept beside
// the canvas, not in it. The methods' names and shapes are ours.
func (w *web) registerCanvasReactions(api *slackapi.API) {
	api.Handle("files.reactions.list", reading(w.canvasReactionsList))
	api.Handle("files.reactions.add", changing(func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		return w.reactInCanvas(ctx, call, true)
	}))
	api.Handle("files.reactions.remove", changing(func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		return w.reactInCanvas(ctx, call, false)
	}))
}

// reactedCanvas is the canvas a call names, opened by its caller.
func (w *web) reactedCanvas(ctx context.Context, call *slackapi.Call) (caller, store.File, error) {
	me, file, err := w.commented(ctx, call)
	if err == nil && file.Filetype != store.CanvasFiletype {
		err = slackapi.Refuse("file_not_found")
	}
	return me, file, err
}

func (w *web) canvasReactionsList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, file, err := w.reactedCanvas(ctx, call)
	if err != nil {
		return nil, err
	}
	reactions, err := me.data.CanvasReactions(ctx, file.PK)
	if err != nil {
		return nil, err
	}
	users := make([]int64, 0, len(reactions))
	for _, one := range reactions {
		users = append(users, one.User)
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, users)
	if err != nil {
		return nil, err
	}
	// Each name at a section once, with who put it there.
	type pill struct{ anchor, name string }
	objects, at := []map[string]any{}, map[pill]int{}
	for _, one := range reactions {
		key := pill{one.Anchor, one.Name}
		place, known := at[key]
		if !known {
			place = len(objects)
			at[key] = place
			objects = append(objects, map[string]any{"anchor": one.Anchor, "name": one.Name, "quote": one.Quote, "users": []string{}, "count": 0})
		}
		objects[place]["users"] = append(objects[place]["users"].([]string), people[one.User].ID)
		objects[place]["count"] = objects[place]["count"].(int) + 1
	}
	return slackapi.Result{"reactions": objects}, nil
}

// reactInCanvas puts the caller's reaction on a section, or takes it off.
func (w *web) reactInCanvas(ctx context.Context, call *slackapi.Call, add bool) (slackapi.Result, error) {
	me, file, err := w.reactedCanvas(ctx, call)
	if err == nil && add {
		_, _, err = w.maySayOn(ctx, call)
	}
	if err != nil {
		return nil, err
	}
	one := store.CanvasReaction{Anchor: arg(call, "anchor"), Name: strings.Trim(arg(call, "name"), ":"), User: me.user.PK, Quote: arg(call, "quote")}
	if one.Anchor == "" || len(one.Anchor) > 64 || utf8.RuneCountInString(one.Quote) > 300 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if !emojiRule.MatchString(one.Name) {
		return nil, slackapi.Refuse("invalid_name")
	}
	// One is put on a section the canvas has, so there are no more of them
	// than it has room for; taken off wherever it is.
	var standing map[string]bool
	if add {
		state, err := w.canvasState(ctx, me, file)
		if err != nil {
			return nil, err
		}
		canvas, err := canvasdoc.Read(state)
		if err != nil {
			return nil, err
		}
		if standing = canvasdoc.Sections(canvas.Blocks); !standing[one.Anchor] {
			return nil, slackapi.Refuse("section_not_found")
		}
	}
	changed := false
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if changed, err = writer.ReactInCanvas(file.PK, one, add, w.now()); err != nil || !add {
			return err
		}
		return writer.DropGoneReactions(file.PK, standing)
	}); err != nil {
		return nil, noRoomToReact(err)
	}
	if !changed && add {
		return nil, slackapi.Refuse("already_reacted")
	} else if !changed {
		return nil, slackapi.Refuse("no_reaction")
	}
	w.tellWatching(ctx, me, file, realtime.Event{"type": "file_reaction", "file_id": file.ID, "anchor": one.Anchor, "name": one.Name, "quote": one.Quote, "user": me.user.ID, "added": add})
	return slackapi.Result{}, nil
}

// noRoomToReact is why one emoji more isn't put on a message or a section,
// by the names Slack's reactions.add refuses with.
func noRoomToReact(err error) error {
	switch {
	case errors.Is(err, store.ErrTooManyReactions):
		return slackapi.Refuse("too_many_reactions")
	case errors.Is(err, store.ErrTooManyEmoji):
		return slackapi.Refuse("too_many_emoji")
	}
	return err
}
