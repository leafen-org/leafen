package messenger

import (
	"context"
	"slices"

	"leafen.org/leafen/internal/messenger/canvasdoc"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/store"
)

// Mentions in a canvas's words, told once each when first named in a
// section, as the canvas settles: an app's bot named there hears Slack's
// document_mention (an app_mention of the document_mention subtype) when it
// listens for its mentions and may read the canvas.

func (rooms *canvasRooms) tellMentions(ctx context.Context, data *store.Store, file store.File, canvas canvasdoc.Canvas, editor int64) {
	told, err := data.CanvasMentionsTold(ctx, file.PK)
	if err != nil {
		return
	}
	now, fresh := [][2]string{}, []canvasdoc.Mention{}
	for _, one := range canvasdoc.Mentions(canvas.Blocks) {
		key := [2]string{one.User, one.Section}
		now = append(now, key)
		if !told[key] {
			fresh = append(fresh, one)
		}
	}
	if len(fresh) == 0 && len(now) == len(told) {
		return
	}
	if data.Write(ctx, func(writer *store.Writer) error { return writer.SetCanvasMentions(file.PK, now) }) != nil || editor == 0 || len(fresh) == 0 {
		return
	}
	people, err := data.PeopleByPK(ctx, store.Workspace{Org: file.Org}, []int64{editor})
	if err != nil || people[editor].ID == "" {
		return
	}
	channel := ""
	if file.Home != 0 {
		if home, err := data.ChannelByPK(ctx, 0, file.Home); err == nil {
			channel = home.ID
		}
	}
	for _, one := range fresh {
		rooms.web.tellDocumentMention(ctx, data, file, one, people[editor].ID, channel)
	}
}

// tellDocumentMention tells an app its bot was named in a canvas.
func (w *web) tellDocumentMention(ctx context.Context, data *store.Store, file store.File, mention canvasdoc.Mention, editor, channel string) {
	installed, err := w.apps.installed(ctx)
	if err != nil {
		return
	}
	for _, one := range installed {
		if one.bot.ID != mention.User || one.installation.Org != file.Org || one.installation.BotUser == 0 {
			continue
		}
		if asBot, _ := one.manifest.Hears("app_mention"); !asBot || !slices.Contains(one.installation.BotScopes, eventScopes["app_mention"]) {
			continue
		}
		if may, err := data.MayReadFile(ctx, one.installation.BotUser, file); err != nil || !may {
			continue
		}
		ts := store.TS(w.now().UnixMicro())
		event := realtime.Event{"type": "app_mention", "subtype": "document_mention", "user": editor, "text": "<@" + mention.User + "> was mentioned in a canvas",
			"document_mention": map[string]any{"file_id": file.ID, "section_id": mention.Section, "mentioning_user_ids": []string{editor}},
			"blocks":           []any{map[string]any{"type": "section", "block_id": mention.Section, "text": map[string]any{"type": "mrkdwn", "text": "&gt;&gt;&gt;" + mention.Line, "verbatim": false}}},
			"team":             one.installation.Workspace, "ts": ts, "event_ts": ts}
		if channel != "" {
			event["channel"] = channel
		}
		w.apps.tell(ctx, one, event, one.bot.ID, true)
	}
}
