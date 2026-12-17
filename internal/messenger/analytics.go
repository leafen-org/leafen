package messenger

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"sort"
	"time"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A workspace's analytics, as Slack's admin pages show them and its Web API
// hands them out (admin.analytics.getFile): who is active — wrote a message
// or read a conversation that day —, what they wrote and where, the files
// they added and the devices they came from. A day is a UTC day; the pages
// read the days up to yesterday, the last whole one, as Slack's show the
// data of the day before. Workspace administrators read them.

func (w *web) registerAnalytics(api *slackapi.API) {
	api.Handle("admin.analytics.getFile", reading(w.analyticsGetFile))
	// The messenger's own, for its admin pages.
	api.Handle("analytics.overview", reading(w.analyticsOverview))
	api.Handle("analytics.members", reading(w.analyticsMembers))
	api.Handle("analytics.channels", reading(w.analyticsChannels))
}

const dayLayout = "2006-01-02"

// lastWholeDay is yesterday, the newest day the pages read.
func (w *web) lastWholeDay() int64 {
	return store.Day(w.now()) - 1
}

// period is the days a call asks about — from and to as dates, both
// counted — or the given number of days up to yesterday.
func (w *web) period(call *slackapi.Call, days int) (int64, int64, error) {
	to := w.lastWholeDay()
	from := to - int64(days) + 1
	read := func(name string, into *int64) error {
		if words := arg(call, name); words != "" {
			at, err := time.Parse(dayLayout, words)
			if err != nil {
				return slackapi.Refuse("invalid_date")
			}
			*into = store.Day(at)
		}
		return nil
	}
	if err := read("from", &from); err != nil {
		return 0, 0, err
	}
	if err := read("to", &to); err != nil {
		return 0, 0, err
	}
	if to > w.lastWholeDay() {
		to = w.lastWholeDay()
	}
	if from > to || to-from > 400 {
		return 0, 0, slackapi.Refuse("invalid_date")
	}
	return from, to, nil
}

func dayText(day int64) string { return store.DayTime(day).Format(dayLayout) }

// workspacePeople are the people of a workspace the analytics count: those
// with an account here, by their key.
func workspacePeople(ctx context.Context, me caller) (map[int64]store.Member, error) {
	members, err := me.data.Members(ctx, me.workspace)
	if err != nil {
		return nil, err
	}
	found := map[int64]store.Member{}
	for _, one := range members {
		if one.Kind == "person" {
			found[one.PK] = one
		}
	}
	return found, nil
}

// analyticsOverview is the overview page's: the members, the active and
// the writing people of each day over windows of a day, a week and 28 days,
// the messages and files of each day, and where messages were written and
// read.
func (w *web) analyticsOverview(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.analyticsReader(ctx, call, false)
	if err != nil {
		return nil, err
	}
	from, to, err := w.period(call, 28)
	if err != nil {
		return nil, err
	}
	people, err := workspacePeople(ctx, me)
	if err != nil {
		return nil, err
	}
	// 27 days before the first, for its 28-day window.
	active, err := me.data.ActiveDays(ctx, me.workspace.ID, from-27, to)
	if err != nil {
		return nil, err
	}
	byDay := map[int64]map[int64]bool{}
	for _, one := range active {
		if _, ours := people[one.User]; !ours {
			continue
		}
		if byDay[one.Day] == nil {
			byDay[one.Day] = map[int64]bool{}
		}
		byDay[one.Day][one.User] = byDay[one.Day][one.User] || one.Posted
	}
	window := func(day int64, length int64) (int, int) {
		seen, wrote := map[int64]bool{}, map[int64]bool{}
		for at := day - length + 1; at <= day; at++ {
			for user, posted := range byDay[at] {
				seen[user] = true
				wrote[user] = wrote[user] || posted
			}
		}
		count := 0
		for _, posted := range wrote {
			if posted {
				count++
			}
		}
		return len(seen), count
	}
	totals, err := me.data.DaysTotals(ctx, me.workspace.ID, from, to)
	if err != nil {
		return nil, err
	}
	messages, files := map[int64]int{}, map[int64]int{}
	sent, read := map[string]int{"public": 0, "private": 0, "dm": 0}, map[string]int{"public": 0, "private": 0, "dm": 0}
	for _, one := range totals {
		messages[one.Day] += one.Posted
		files[one.Day] += one.Files
		place := map[string]string{"public": "public", "private": "private", "im": "dm", "mpim": "dm"}[one.Kind]
		if place != "" {
			sent[place] += one.Posted
			read[place] += one.Viewed
		}
	}
	days := []map[string]any{}
	for day := from; day <= to; day++ {
		daily, dailyWrote := window(day, 1)
		weekly, weeklyWrote := window(day, 7)
		monthly, monthlyWrote := window(day, 28)
		days = append(days, map[string]any{"date": dayText(day), "daily": daily, "weekly": weekly, "monthly": monthly,
			"posters_daily": dailyWrote, "posters_weekly": weeklyWrote, "posters_monthly": monthlyWrote,
			"messages": messages[day], "files": files[day]})
	}
	claimed := 0
	for _, one := range people {
		if one.LeftAt == 0 && !one.Deactivated {
			claimed++
		}
	}
	invited, err := me.data.PendingInviteCount(ctx, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	monthly, _ := window(to, 28)
	members := map[string]any{"total": claimed + invited, "claimed": claimed, "active": monthly}
	return slackapi.Result{"date": dayText(to), "updated": store.DayTime(to + 1).Unix(), "members": members, "days": days, "sent": sent, "read": read}, nil
}

// roleWords are the account types the members page shows.
var roleWords = map[string]string{"primary_owner": "primary_owner", "owner": "owner", "admin": "admin", "member": "member",
	"multi_channel_guest": "multi_channel_guest", "single_channel_guest": "single_channel_guest"}

// memberRows are the members page's lines: each person of the workspace
// and their use over the days.
func memberRows(ctx context.Context, me caller, from, to int64) ([]map[string]any, error) {
	people, err := workspacePeople(ctx, me)
	if err != nil {
		return nil, err
	}
	used, err := me.data.MembersUse(ctx, me.workspace.ID, from, to)
	if err != nil {
		return nil, err
	}
	rows := []map[string]any{}
	for pk, one := range people {
		use := used[pk]
		row := map[string]any{"user_id": one.ID, "name": one.Name(), "real_name": one.RealName, "display_name": one.DisplayName,
			"email": one.Profile.Email, "account_type": roleWords[one.Role], "created": one.JoinedAt, "claimed": one.JoinedAt,
			"active_days": use.ActiveDays, "active_days_desktop": use.DesktopDays, "active_days_android": use.AndroidDays,
			"active_days_ios": use.IOSDays, "messages_posted": use.Posted, "channel_messages_posted": use.ChannelPosted,
			"reactions_added": use.Reactions, "files_added": use.Files, "last_active": use.LastActive,
			"last_active_desktop": use.LastDesktop, "last_active_android": use.LastAndroid, "last_active_ios": use.LastIOS}
		if one.LeftAt != 0 {
			row["deactivated"] = one.LeftAt
		}
		rows = append(rows, row)
	}
	sort.Slice(rows, func(a, b int) bool { return rows[a]["name"].(string) < rows[b]["name"].(string) })
	return rows, nil
}

// analyticsMembers is the members page's table over the days asked.
func (w *web) analyticsMembers(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.analyticsReader(ctx, call, true)
	if err != nil {
		return nil, err
	}
	from, to, err := w.period(call, 30)
	if err != nil {
		return nil, err
	}
	rows, err := memberRows(ctx, me, from, to)
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"date": dayText(to), "updated": store.DayTime(to + 1).Unix(), "from": dayText(from), "to": dayText(to), "members": rows}, nil
}

// channelRows are the channels page's lines: the workspace's public
// channels and their use over the days, with the posters of the days
// before them as many, to say how that changed.
func channelRows(ctx context.Context, me caller, from, to int64) ([]map[string]any, error) {
	channels, err := me.data.ConversationsIn(ctx, me.user.PK, me.workspace.Org, []string{me.workspace.ID})
	if err != nil {
		return nil, err
	}
	people, err := me.data.ChannelsPeople(ctx, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	used, err := me.data.ChannelsUse(ctx, from, to)
	if err != nil {
		return nil, err
	}
	before, err := me.data.ChannelsUse(ctx, from-(to-from+1), from-1)
	if err != nil {
		return nil, err
	}
	rows := []map[string]any{}
	for _, channel := range channels {
		counts, public := people[channel.PK]
		if !public || channel.Kind != "public" {
			continue
		}
		use := used[channel.PK]
		row := map[string]any{"channel_id": channel.ID, "name": channel.Name, "created": channel.CreatedAt,
			"external_orgs": counts.Outside, "total_members": counts.Members, "full_members": counts.Members - counts.Guests, "guests": counts.Guests,
			"messages_posted": use.Posted, "messages_posted_by_members": use.Posted, "members_who_posted": use.Posters,
			"members_who_posted_change": use.Posters - before[channel.PK].Posters, "members_who_viewed": use.Viewers,
			"reactions_added": use.Reactions, "members_who_reacted": use.Reactors}
		if use.LastActive != 0 {
			row["last_active"] = store.DayTime(use.LastActive).Unix()
		}
		rows = append(rows, row)
	}
	sort.Slice(rows, func(a, b int) bool { return rows[a]["name"].(string) < rows[b]["name"].(string) })
	return rows, nil
}

// analyticsChannels is the channels page's table over the days asked.
func (w *web) analyticsChannels(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.analyticsReader(ctx, call, false)
	if err != nil {
		return nil, err
	}
	from, to, err := w.period(call, 30)
	if err != nil {
		return nil, err
	}
	rows, err := channelRows(ctx, me, from, to)
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"date": dayText(to), "updated": store.DayTime(to + 1).Unix(), "from": dayText(from), "to": dayText(to), "channels": rows}, nil
}

// analyticsGetFile is Slack's admin.analytics.getFile: one day's members or
// public channels as a gzip file of JSON lines, in Slack's fields; a day
// not over yet isn't there.
func (w *web) analyticsGetFile(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminIn(ctx, call)
	if err != nil {
		return nil, err
	}
	kind := arg(call, "type")
	if kind != "member" && kind != "public_channel" {
		return nil, slackapi.Refuse("invalid_type")
	}
	at, err := time.Parse(dayLayout, arg(call, "date"))
	if err != nil {
		return nil, slackapi.Refuse("invalid_date")
	}
	day := store.Day(at)
	if day > w.lastWholeDay() {
		return nil, slackapi.Refuse("file_not_yet_available")
	}
	lines := []map[string]any{}
	if kind == "member" {
		rows, err := memberRows(ctx, me, day, day)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			guest := row["account_type"] == "multi_channel_guest" || row["account_type"] == "single_channel_guest"
			lines = append(lines, map[string]any{"enterprise_id": me.workspace.Org, "team_id": me.workspace.ID, "date": dayText(day),
				"user_id": row["user_id"], "email_address": row["email"], "is_guest": guest, "is_billable_member": !guest,
				"is_active": row["active_days"].(int) > 0, "is_active_desktop": row["active_days_desktop"].(int) > 0,
				"is_active_android": row["active_days_android"].(int) > 0, "is_active_ios": row["active_days_ios"].(int) > 0,
				"messages_posted_count": row["messages_posted"], "channel_messages_posted_count": row["channel_messages_posted"],
				"reactions_added_count": row["reactions_added"], "files_added_count": row["files_added"], "date_claimed": row["claimed"]})
		}
	} else {
		rows, err := channelRows(ctx, me, day, day)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			line := map[string]any{"enterprise_id": me.workspace.Org, "originating_team": map[string]any{"team_id": me.workspace.ID, "name": me.workspace.Name},
				"channel_id": row["channel_id"], "date": dayText(day)}
			if flag(call, "metadata_only") {
				line["name"] = row["name"]
			} else {
				line["date_created"], line["date_last_active"] = row["created"], row["last_active"]
				line["total_members_count"], line["full_members_count"], line["guest_member_count"] = row["total_members"], row["full_members"], row["guests"]
				line["messages_posted_count"], line["messages_posted_by_members_count"] = row["messages_posted"], row["messages_posted_by_members"]
				line["members_who_viewed_count"], line["members_who_posted_count"] = row["members_who_viewed"], row["members_who_posted"]
				line["reactions_added_count"], line["visibility"], line["channel_type"] = row["reactions_added"], "public", "regular"
				line["is_shared_externally"] = row["external_orgs"].(int) > 0
			}
			lines = append(lines, line)
		}
	}
	var body bytes.Buffer
	zipped := gzip.NewWriter(&body)
	for _, line := range lines {
		if err := json.NewEncoder(zipped).Encode(line); err != nil {
			return nil, err
		}
	}
	if err := zipped.Close(); err != nil {
		return nil, err
	}
	name := kind + "_" + dayText(day) + ".json.gz"
	return slackapi.Result{slackapi.FileKey: slackapi.File{ContentType: "application/gzip", Name: name, Body: body.Bytes()}}, nil
}
