package messenger

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// The analytics' metadata, as Slack's admin.analytics.*.metadata: who the
// workspace's members are, what its channels are, and its messages without
// their words (each one's length, reactions and files), a page at a time.

func (w *web) registerAnalyticsMetadata(api *slackapi.API) {
	api.Handle("admin.analytics.members.metadata", reading(w.membersMetadata))
	api.Handle("admin.analytics.channels.metadata", reading(w.channelsMetadata))
	api.Handle("admin.analytics.messages.metadata", reading(w.messagesMetadata))
}

func pageAnswer(name string, rows []map[string]any, total int, next string) slackapi.Result {
	answer := slackapi.Result{name: rows, "total_count": total}
	if next != "" {
		answer["response_metadata"] = map[string]any{"next_cursor": next}
	}
	return answer
}

func (w *web) membersMetadata(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminIn(ctx, call)
	if err != nil {
		return nil, err
	}
	limit, after, err := activityPage(call, 500)
	if err != nil {
		return nil, err
	}
	roles, kinds := map[string]bool{}, listed(call, "member_types")
	if len(kinds) > 9 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	for _, kind := range kinds {
		one, ok := memberTypes[kind]
		if !ok {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		for _, role := range one {
			roles[role] = true
		}
	}
	// Those who left since the day named come too; by default the active.
	var since int64 = -1
	if words := arg(call, "include_deactivated_since"); words != "" {
		at, err := time.Parse(dayLayout, words)
		if err != nil || at.After(w.now()) {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		since = at.Unix()
	}
	query := strings.ToLower(strings.TrimSpace(arg(call, "query")))
	members, err := me.data.Members(ctx, me.workspace)
	if err != nil {
		return nil, err
	}
	rows := []map[string]any{}
	for _, one := range members {
		gone := one.LeftAt != 0 || one.Deactivated
		if one.Kind != "person" || (len(kinds) > 0 && !roles[one.Role]) || (gone && (since < 0 || one.LeftAt < since)) {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(one.RealName+" "+one.DisplayName+" "+one.Profile.Email), query) {
			continue
		}
		rows = append(rows, map[string]any{"user_id": one.ID, "team_id": me.workspace.ID, "enterprise_id": me.workspace.Org, "date_created": one.JoinedAt,
			"username": one.DisplayName, "real_name": one.RealName, "display_name": one.DisplayName, "user_title": one.Profile.Title, "email": one.Profile.Email})
	}
	sort.Slice(rows, func(a, b int) bool { return rows[a]["user_id"].(string) < rows[b]["user_id"].(string) })
	shown, next := activityAfter(rows, "user_id", after, limit)
	return pageAnswer("members", shown, len(rows), next), nil
}

func (w *web) channelsMetadata(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminIn(ctx, call)
	if err != nil {
		return nil, err
	}
	limit, after, err := activityPage(call, 500)
	if err != nil {
		return nil, err
	}
	privacy := arg(call, "privacy")
	if privacy == "" {
		privacy = "public"
	}
	if privacy != "public" && privacy != "private" && privacy != "all" {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	query := strings.ToLower(strings.TrimSpace(arg(call, "query")))
	all, err := me.data.WorkspaceChannels(ctx, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	// The page's are chosen first, by what is known of them all, and only
	// they are read whole.
	wanted := slices.DeleteFunc(all, func(ref store.ChannelRef) bool {
		return privacy != "all" && ref.Kind != privacy || query != "" && !strings.Contains(strings.ToLower(ref.Name), query)
	})
	page := wanted[sort.Search(len(wanted), func(at int) bool { return wanted[at].ID > after }):]
	next := ""
	if len(page) > limit {
		page, next = page[:limit], page[limit-1].ID
	}
	rows := []map[string]any{}
	for _, ref := range page {
		channel, err := me.data.ChannelByPK(ctx, 0, ref.PK)
		if errors.Is(err, store.ErrNotFound) {
			continue
		} else if err != nil {
			return nil, err
		}
		row := map[string]any{"channel_id": channel.ID, "team_id": me.workspace.ID, "name": channel.Name, "topic": channel.Topic, "purpose": channel.Purpose,
			"date_created": channel.CreatedAt, "is_private": channel.Kind == "private", "is_ext_shared": false,
			"is_org_shared": len(w.channelPlaces(ctx, me, channel)) > 1}
		members, guests, err := me.data.ChannelHolds(ctx, channel.PK, me.workspace.ID)
		if err != nil {
			return nil, err
		}
		row["total_member_count"], row["full_member_count"], row["guest_member_count"] = members, members-guests, guests
		if channel.Latest != 0 {
			row["date_last_message_posted"] = channel.Latest / 1_000_000
		}
		rows = append(rows, row)
	}
	answer := pageAnswer("channels", rows, len(wanted), next)
	answer["date"] = dayText(w.lastWholeDay())
	return answer, nil
}

// messagesMetadata is a channel's messages without their words, the newest
// first, between two times (all of them by default).
func (w *web) messagesMetadata(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminIn(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.anyChannel(ctx, me, arg(call, "channel"))
	if err != nil {
		return nil, err
	}
	if !slices.Contains(w.channelPlaces(ctx, me, channel), me.workspace.ID) {
		return nil, slackapi.Refuse("channel_not_found")
	}
	bounds := store.Range{}
	for name, into := range map[string]*int64{"oldest_ts": &bounds.After, "latest_ts": &bounds.Before} {
		if words := arg(call, name); words != "" {
			at, ok := store.ParseTS(words)
			if !ok {
				return nil, slackapi.Refuse("invalid_arguments")
			}
			*into = at
		}
	}
	if cursor := arg(call, "cursor"); cursor != "" {
		at, ok := store.ParseTS(cursor)
		if !ok {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		bounds.Before = at
	}
	limit := 100
	if words := arg(call, "limit"); words != "" {
		if limit, err = strconv.Atoi(words); err != nil || limit < 1 || limit > 1000 {
			return nil, slackapi.Refuse("invalid_arguments")
		}
	}
	page, more, err := me.data.History(ctx, channel.PK, bounds, limit)
	if err != nil {
		return nil, err
	}
	writers := []int64{}
	for _, one := range page {
		writers = append(writers, one.User)
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, writers)
	if err != nil {
		return nil, err
	}
	messages := []map[string]any{}
	for _, one := range page {
		if one.Deleted {
			continue
		}
		row := map[string]any{"type": "message", "ts": store.TS(one.TS), "user_id": people[one.User].ID, "text_character_count": utf8.RuneCountInString(one.Text),
			"display_as_bot": one.Bot != "", "reactions": []any{}, "files": []any{}}
		if one.Subtype != "" {
			row["subtype"] = one.Subtype
		}
		if one.ThreadTS != 0 {
			row["thread_ts"] = store.TS(one.ThreadTS)
		}
		if one.ClientMsgID != "" {
			row["client_msg_id"] = one.ClientMsgID
		}
		reactions := []any{}
		for _, reaction := range one.Reactions {
			reactions = append(reactions, map[string]any{"name": reaction.Name, "count": len(reaction.Users)})
		}
		files := []any{}
		for _, file := range one.Files {
			files = append(files, map[string]any{"id": file.ID, "created": file.CreatedAt, "timestamp": file.CreatedAt, "mimetype": file.Mimetype,
				"filetype": file.Filetype, "pretty_type": strings.ToUpper(file.Filetype)})
		}
		row["reactions"], row["files"] = reactions, files
		messages = append(messages, row)
	}
	answer := slackapi.Result{"messages": messages}
	if more && len(page) > 0 {
		answer["response_metadata"] = map[string]any{"next_cursor": store.TS(page[len(page)-1].TS)}
	}
	return answer, nil
}
