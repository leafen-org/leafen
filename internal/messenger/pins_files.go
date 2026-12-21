package messenger

import (
	"context"
	"errors"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// starFile saves a file the caller may read for later, or takes it out —
// Slack's stars.add and stars.remove with file, a canvas's or a list's ⋮
// "저장됨에 추가" —, their other windows hearing it.
func (w *web) starFile(ctx context.Context, me caller, call *slackapi.Call, add bool) (slackapi.Result, error) {
	file, err := w.file(ctx, me, call)
	if err != nil && add {
		return nil, err
	}
	// One no longer theirs to read may still be taken out.
	id := arg(call, "file")
	if err == nil {
		id = file.ID
	}
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		if add {
			return writer.SaveFile(me.user.PK, id, w.now())
		}
		return writer.UnsaveFile(me.user.PK, id)
	})
	switch {
	case errors.Is(err, store.ErrExists):
		return nil, slackapi.Refuse("already_starred")
	case errors.Is(err, store.ErrNotFound):
		return nil, slackapi.Refuse("not_starred")
	case err != nil:
		return nil, err
	}
	// The person's own: an app hears it by their token alone, where it was saved.
	event := starEvent(add, me.user.ID, starEventItemWire{Type: "file", File: &fileAtWire{ID: id}}, w.now())
	event[placesKey] = []string{me.workspace.ID}
	w.live.Send([]string{me.account.UserID}, event)
	return slackapi.Result{}, nil
}
