package messenger

import (
	"context"
	"slices"
	"sort"
	"strconv"
	"time"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// One day's activity of a workspace's members and channels, as Slack's
// admin.analytics.members.activity and admin.analytics.channels.activity
// hand out what its analytics dashboard shows: each member's or channel's
// counts of that UTC day — the newest whole one unless a date is asked —,
// in the order of their IDs, a page at a time, with the days there are data
// for. They read the same days the analytics pages do (analytics.go).

func (w *web) registerAnalyticsActivity(api *slackapi.API) {
	api.Handle("admin.analytics.members.activity", reading(w.membersActivity))
	api.Handle("admin.analytics.channels.activity", reading(w.channelsActivity))
	api.Handle("admin.analytics.messages.activity", reading(w.messagesActivity))
}

// activityDay is the day a call asks about, and the days there are data
// for: from the first day anything was used up to yesterday.
func (w *web) activityDay(ctx context.Context, me caller, call *slackapi.Call) (day int64, dates map[string]any, err error) {
	last := w.lastWholeDay()
	first, err := me.data.FirstUseDay(ctx)
	if err != nil {
		return 0, nil, err
	}
	if first == 0 || first > last {
		first = last
	}
	dates = map[string]any{"start_date": dayText(first), "end_date": dayText(last)}
	day = last
	if words := arg(call, "date"); words != "" {
		at, err := time.Parse(dayLayout, words)
		if err != nil {
			return 0, nil, slackapi.Refuse("invalid_arguments")
		}
		day = store.Day(at)
	}
	if day > last {
		return 0, nil, slackapi.Refuse("data_not_available_for_date")
	}
	if day < first {
		return 0, nil, slackapi.Refuse("date_before_created_date")
	}
	return day, dates, nil
}

// activityPage is a page's size and where it starts (the ID after which).
func activityPage(call *slackapi.Call, most int) (int, string, error) {
	limit := 100
	if words := arg(call, "limit"); words != "" {
		n, err := strconv.Atoi(words)
		if err != nil || n < 1 || n > most {
			return 0, "", slackapi.Refuse("invalid_arguments")
		}
		limit = n
	}
	return limit, arg(call, "cursor"), nil
}

// memberTypes are the kinds of member the filter names, by the roles of each.
var memberTypes = map[string][]string{
	"regular_members": {"member"}, "single_channel_guests": {"single_channel_guest"}, "multi_channel_guests": {"multi_channel_guest"},
	"workspace_owners": {"owner", "primary_owner"}, "workspace_admins": {"admin"}, "org_owners": {"primary_owner"}, "org_admins": {},
	"frontline_members": {}, "invited": {},
}

func (w *web) membersActivity(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminIn(ctx, call)
	if err != nil {
		return nil, err
	}
	day, dates, err := w.activityDay(ctx, me, call)
	if err != nil {
		return nil, err
	}
	limit, after, err := activityPage(call, 500)
	if err != nil {
		return nil, err
	}
	roles := map[string]bool{}
	kinds := listed(call, "member_types")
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
	only := listed(call, "user_ids")
	if len(only) > 500 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	people, err := workspacePeople(ctx, me)
	if err != nil {
		return nil, err
	}
	used, err := w.membersUse(ctx, me, useScope{me.workspace.ID}, day, day)
	if err != nil {
		return nil, err
	}
	members := []map[string]any{}
	for pk, one := range people {
		if (len(kinds) > 0 && !roles[one.Role]) || (len(only) > 0 && !slices.Contains(only, one.ID)) {
			continue
		}
		// One who came after the day, or had left before it, wasn't there.
		if store.Day(time.Unix(one.JoinedAt, 0)) > day || (one.LeftAt != 0 && store.Day(time.Unix(one.LeftAt, 0)) < day) {
			continue
		}
		use := used[pk]
		active := 0
		if use.Days > 0 {
			active = 1
		}
		members = append(members, map[string]any{"user_id": one.ID, "team_id": me.workspace.ID, "enterprise_id": me.workspace.Org,
			"date_created": one.JoinedAt, "account_type": roleWords[one.Role], "is_admin": isAdmin(one.Role), "is_owner": one.Role == "owner" || one.Role == "primary_owner",
			"is_primary_owner": one.Role == "primary_owner", "is_restricted": one.Role == "multi_channel_guest", "is_ultra_restricted": one.Role == "single_channel_guest",
			"date_last_active": use.Clients.LastActive, "active_day_count": active, "message_count": use.Posted, "reaction_count": use.Reacted,
			"files_added_count": use.Files, "ai_usage_count": 0})
	}
	sort.Slice(members, func(a, b int) bool { return members[a]["user_id"].(string) < members[b]["user_id"].(string) })
	shown, next := activityAfter(members, "user_id", after, limit)
	return activityAnswer(day, dates, "members", shown, len(members), next), nil
}

func (w *web) channelsActivity(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminIn(ctx, call)
	if err != nil {
		return nil, err
	}
	day, dates, err := w.activityDay(ctx, me, call)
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
	only := listed(call, "channel_ids")
	if len(only) > 500 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	all, err := me.data.WorkspaceChannels(ctx, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	used, err := me.data.ChannelsUse(ctx, day, day)
	if err != nil {
		return nil, err
	}
	asked := []int64{}
	for _, channel := range all {
		asked = append(asked, channel.PK)
	}
	written, err := me.data.MessagesWritten(ctx, asked, store.DayTime(day).UnixMicro(), store.DayTime(day+1).UnixMicro())
	if err != nil {
		return nil, err
	}
	channels := []map[string]any{}
	for _, channel := range all {
		if (privacy != "all" && channel.Kind != privacy) || (len(only) > 0 && !slices.Contains(only, channel.ID)) {
			continue
		}
		use := used[channel.PK]
		channels = append(channels, map[string]any{"channel_id": channel.ID, "team_id": me.workspace.ID, "message_count": max(written[channel.PK], use.Posted),
			"member_message_count": use.Posted, "members_who_posted_count": use.Posters, "reaction_count": use.Reactions,
			"members_who_reacted_count": use.Reactors, "members_who_viewed_count": use.Viewers})
	}
	// A channel named that is none of the workspace's channels is refused,
	// as the Web API refuses an ID that isn't one.
	for _, id := range only {
		if !slices.ContainsFunc(all, func(channel store.ChannelRef) bool { return channel.ID == id }) {
			return nil, slackapi.Refuse("invalid_arguments")
		}
	}
	shown, next := activityAfter(channels, "channel_id", after, limit)
	return activityAnswer(day, dates, "channels", shown, len(channels), next), nil
}

// activityAfter is a page of rows in their IDs' order: those after the
// cursor's ID, as many as the limit, and the cursor of the page after it
// ("" for none).
func activityAfter(rows []map[string]any, key, after string, limit int) ([]map[string]any, string) {
	start := 0
	if after != "" {
		start = sort.Search(len(rows), func(at int) bool { return rows[at][key].(string) > after })
	}
	end := min(start+limit, len(rows))
	next := ""
	if end < len(rows) {
		next = rows[end-1][key].(string)
	}
	return rows[start:end], next
}

func activityAnswer(day int64, dates map[string]any, name string, rows []map[string]any, total int, next string) slackapi.Result {
	answer := slackapi.Result{"date": dayText(day), "available_date_range": dates, name: rows, "total_count": total}
	if next != "" {
		answer["response_metadata"] = map[string]any{"next_cursor": next}
	}
	return answer
}

// messagesActivity is what became of a channel's messages written between
// two times (the last seven days unless asked), as Slack's
// admin.analytics.messages.activity: for each, the newest first, how many
// people reacted, shared it and read up to it, the readers by the kind of
// device they last came from; the clicks aren't counted here, nor
// departments.
func (w *web) messagesActivity(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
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
	now := w.now()
	from, to := now.Add(-7*24*time.Hour).UnixMicro(), now.UnixMicro()
	for name, into := range map[string]*int64{"oldest_ts": &from, "latest_ts": &to} {
		if words := arg(call, name); words != "" {
			at, ok := store.ParseTS(words)
			if !ok {
				return nil, slackapi.Refuse("invalid_arguments")
			}
			*into = at
		}
	}
	limit := 50
	if words := arg(call, "limit"); words != "" {
		if limit, err = strconv.Atoi(words); err != nil || limit < 1 || limit > 100 {
			return nil, slackapi.Refuse("invalid_arguments")
		}
	}
	var before int64
	if cursor := arg(call, "cursor"); cursor != "" {
		at, ok := store.ParseTS(cursor)
		if !ok {
			return nil, slackapi.Refuse("invalid_cursor")
		}
		before = at
	}
	found, err := me.data.MessagesActivity(ctx, channel.PK, from, to, before, limit+1)
	if err != nil {
		return nil, err
	}
	next := ""
	if len(found) > limit {
		found, next = found[:limit], store.TS(found[limit-1].TS)
	}
	activities := []map[string]any{}
	for _, one := range found {
		activities = append(activities, map[string]any{"channel_id": channel.ID, "timestamp": store.TS(one.TS),
			"unique_user_reactions_count": one.Reactors, "unique_user_shares_count": one.Sharers, "unique_user_views_count": one.Views,
			"unique_user_clicks_count": 0, "unique_views_client": map[string]any{"desktop_views_count": one.Desktop, "mobile_views_count": one.Mobile, "web_views_count": one.Views - one.Desktop - one.Mobile},
			"unique_stats_by_department": []any{},
			"unique_stats_by_org":        []map[string]any{{"team_id": me.workspace.ID, "views": one.Views, "reactions": one.Reactors, "shares": one.Sharers, "clicks": 0}}})
	}
	answer := slackapi.Result{"message_activities": activities}
	if next != "" {
		answer["response_metadata"] = map[string]any{"next_cursor": next}
	}
	return answer, nil
}
