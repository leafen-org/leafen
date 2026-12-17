package messenger

import (
	"context"
	"fmt"
	"strconv"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// clientDMs lists the person's direct and group direct messages for the
// DMs tab, as Slack's client reads them (client.dms — its name, a guess):
// the newest first, each with its newest message, the ones with none last;
// limit (default 100, at most 200) and cursor page through them.
func (w *web) clientDMs(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	limit := 100
	if raw := arg(call, "limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = min(n, 200)
		}
	}
	after := store.DMCursor{}
	if cursor := arg(call, "cursor"); cursor != "" {
		if _, err := fmt.Sscanf(cursor, "%d-%d", &after.Latest, &after.Conversation); err != nil {
			return nil, slackapi.Refuse("invalid_cursor")
		}
	}
	page, next, err := me.data.DirectMessages(ctx, me.user.PK, me.workspace, after, limit)
	if err != nil {
		return nil, err
	}
	var others []int64
	for _, channel := range page {
		others = append(others, channel.Others...)
	}
	latest := []store.Stored{}
	for _, channel := range page {
		if channel.Latest == 0 {
			continue
		}
		if message, err := me.data.Message(ctx, channel.PK, channel.Latest); err == nil {
			latest = append(latest, message)
			others = append(others, message.User)
		}
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, others)
	if err != nil {
		return nil, err
	}
	listed := []map[string]any{}
	for _, channel := range page {
		item := map[string]any{"channel": conversationObject(me, channel, people)}
		for _, message := range latest {
			if message.Conversation == channel.PK && !message.Deleted {
				item["latest"] = messageObject(message, people, me.workspace.ID)
			}
		}
		listed = append(listed, item)
	}
	cursor := ""
	if next != (store.DMCursor{}) {
		cursor = fmt.Sprintf("%d-%d", next.Latest, next.Conversation)
	}
	return slackapi.Result{"ims": listed, "response_metadata": map[string]any{"next_cursor": cursor}}, nil
}
