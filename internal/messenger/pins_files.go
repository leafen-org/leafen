package messenger

import (
	"context"
	"errors"

	"leafen.org/leafen/internal/messenger/realtime"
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
	kind := "star_added"
	if !add {
		kind = "star_removed"
	}
	// The person's own: an app hears it by their token alone, where it was saved.
	w.live.Send([]string{me.account.UserID}, realtime.Event{
		"type": kind, "user": me.user.ID, "event_ts": store.TS(w.now().UnixMicro()), selfKey: me.user.ID, placesKey: []string{me.workspace.ID},
		"item": map[string]any{"type": "file", "file": map[string]any{"id": id}},
	})
	return slackapi.Result{}, nil
}

// savedFileItems are the files the caller saved and may still read, as
// stars.list has them.
func (w *web) savedFileItems(ctx context.Context, me caller) ([]map[string]any, error) {
	saved, err := me.data.SavedFiles(ctx, me.user.PK)
	if err != nil {
		return nil, err
	}
	var owners []int64
	for _, one := range saved {
		owners = append(owners, one.File.User)
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, owners)
	if err != nil {
		return nil, err
	}
	items := []map[string]any{}
	for _, one := range saved {
		if _, err := fileFor(ctx, me, me.user.PK, one.File.ID); err != nil {
			continue
		}
		items = append(items, map[string]any{"type": "file", "date_create": one.SavedAt, "file": w.fileObject(ctx, one.File, people)})
	}
	return items, nil
}

// mergeSaved puts saved messages and files in one list, the newest saved first.
func mergeSaved(messages, files []map[string]any) []map[string]any {
	merged := make([]map[string]any, 0, len(messages)+len(files))
	for len(messages) > 0 || len(files) > 0 {
		if len(files) == 0 || len(messages) > 0 && messages[0]["date_create"].(int64) >= files[0]["date_create"].(int64) {
			merged, messages = append(merged, messages[0]), messages[1:]
			continue
		}
		merged, files = append(merged, files[0]), files[1:]
	}
	return merged
}
