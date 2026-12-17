package messenger

import (
	"context"
	"slices"

	"leafen.org/leafen/internal/messenger/slackapi"
)

// huddleThemes are the pictures a huddle can have behind its people, as
// Slack's "Choose a huddle theme" offers its own; "" is the plain one.
var huddleThemes = []string{"", "dusk", "forest", "ocean", "sunrise"}

// huddlesSetTheme has everyone in a huddle see the theme one of them chose,
// for as long as it goes on.
func (w *web) huddlesSetTheme(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, channel, one, err := w.huddle(ctx, call)
	if err != nil {
		return nil, err
	}
	theme := arg(call, "theme")
	if !slices.Contains(huddleThemes, theme) {
		return nil, slackapi.Refuse("invalid_theme")
	}
	if !slices.Contains(w.huddles.Here(one.ID), me.user.ID) || !w.huddles.SetTheme(one.ID, theme) {
		return nil, slackapi.Refuse("not_in_huddle")
	}
	room, err := w.huddleChanged(ctx, me, channel, one, false)
	return slackapi.Result{"room": room}, err
}
