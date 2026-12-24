package messenger

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"sort"
	"strconv"
	"time"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A workspace's analytics, as the admin pages show them and the Web API hands
// them out (admin.analytics.getFile): who is active — wrote a message or read a
// conversation that day —, what they wrote and where, the files they added and
// the devices they came from. A day is a UTC day; the pages read the days up to
// yesterday, the last whole one. Workspace administrators read them.

func (w *web) registerAnalytics(api *slackapi.API) {
	api.Handle("admin.analytics.getFile", reading(w.analyticsGetFile))
	// The messenger's own, for its admin pages.
	api.Handle("analytics.overview", reading(w.analyticsOverview))
	api.Handle("analytics.members", reading(w.analyticsMembers))
	api.Handle("analytics.channels", reading(w.analyticsChannels))
	w.registerOrgAnalytics(api)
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

// ofPeriod is an answer with the days it is of, its lines all of them.
func ofPeriod(from, to int64, name string, rows []map[string]any) slackapi.Result {
	return slackapi.Result{"date": dayText(to), "updated": store.DayTime(to + 1).Unix(), "from": dayText(from), "to": dayText(to), name: rows}
}

// linesOf is ofPeriod with all the lines, as a page of the screens reads
// them, or, asked a page at a time (paged, or a limit), as many of them from
// a cursor on, and the next one's.
func linesOf(call *slackapi.Call, from, to int64, name string, rows []map[string]any) (slackapi.Result, error) {
	if !flag(call, "paged") && arg(call, "limit") == "" {
		return ofPeriod(from, to, name, rows), nil
	}
	limit, start, err := 200, 0, error(nil)
	if words := arg(call, "limit"); words != "" {
		if limit, err = strconv.Atoi(words); err != nil || limit < 1 || limit > 1000 {
			return nil, slackapi.Refuse("invalid_limit")
		}
	}
	if words := arg(call, "cursor"); words != "" {
		if start, err = strconv.Atoi(words); err != nil || start < 0 || start > len(rows) {
			return nil, slackapi.Refuse("invalid_cursor")
		}
	}
	end, next := min(start+limit, len(rows)), ""
	if end < len(rows) {
		next = strconv.Itoa(end)
	}
	answer := ofPeriod(from, to, name, rows[start:end])
	answer["total_count"], answer["response_metadata"] = len(rows), map[string]any{"next_cursor": next}
	return answer, nil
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

// analyticsOverview is the workspace's overview page.
func (w *web) analyticsOverview(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.analyticsReader(ctx, call, false)
	if err != nil {
		return nil, err
	}
	people, err := workspacePeople(ctx, me)
	if err != nil {
		return nil, err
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
	return w.overviewOf(ctx, me, call, useScope{me.workspace.ID}, claimed, invited, func(user int64) bool { _, ours := people[user]; return ours })
}

// overviewOf is an overview page's: the members, the active and the
// writing people of each day over windows of a day, a week and 28 days, the
// messages and files of each day, and where messages were written and read.
func (w *web) overviewOf(ctx context.Context, me caller, call *slackapi.Call, scope useScope, claimed, invited int, counted func(int64) bool) (slackapi.Result, error) {
	from, to, err := w.period(call, 28)
	if err != nil {
		return nil, err
	}
	// 27 days before the first, for its 28-day window.
	all, err := w.useOf(ctx, me, from-27, to, scope)
	if err != nil {
		return nil, err
	}
	used := all[scope.key()]
	active := activeOf(used, from-27, to, counted)
	sent, read := map[string]int{"public": 0, "private": 0, "dm": 0}, map[string]int{"public": 0, "private": 0, "dm": 0}
	places := [usePlaces]string{usePublicOne: "public", usePublicSeveral: "public", usePrivate: "private", useDirect: "dm"}
	days := []map[string]any{}
	for day := from; day <= to; day++ {
		daily, dailyWrote := active.over(day, 1)
		weekly, weeklyWrote := active.over(day, 7)
		monthly, monthlyWrote := active.over(day, 28)
		messages := 0
		for at, place := range places {
			messages += used[day].Posted[at]
			sent[place] += used[day].Posted[at]
			read[place] += used[day].Viewed[at]
		}
		days = append(days, map[string]any{"date": dayText(day), "daily": daily, "weekly": weekly, "monthly": monthly,
			"posters_daily": dailyWrote, "posters_weekly": weeklyWrote, "posters_monthly": monthlyWrote,
			"messages": messages, "files": used[day].Files})
	}
	monthly, _ := active.over(to, 28)
	members := map[string]any{"total": claimed + invited, "claimed": claimed, "active": monthly}
	answer := ofPeriod(from, to, "days", days)
	answer["members"], answer["sent"], answer["read"] = members, sent, read
	return answer, nil
}

// roleWords are the account types the members page shows.
var roleWords = map[string]string{"primary_owner": "primary_owner", "owner": "owner", "admin": "admin", "member": "member",
	"multi_channel_guest": "multi_channel_guest", "single_channel_guest": "single_channel_guest"}

// memberUse is what a person did over some days.
type memberUse struct {
	Days, Posted, InChannels, Reacted, Files int
	Clients                                  store.ClientUse
}

// membersUse is each person's use in a scope from one day to another; the
// kinds of device they came from are theirs, wherever they were.
func (w *web) membersUse(ctx context.Context, me caller, scope useScope, from, to int64) (map[int64]memberUse, error) {
	all, err := w.useOf(ctx, me, from, to, scope)
	if err != nil {
		return nil, err
	}
	clients, err := me.data.ClientsUse(ctx, from, to)
	if err != nil {
		return nil, err
	}
	found := make(map[int64]memberUse, len(clients))
	for user, one := range clients {
		found[user] = memberUse{Clients: one}
	}
	for _, day := range all[scope.key()] {
		for _, did := range day.People {
			one := found[did.User]
			one.Days++
			one.Posted += int(did.Posted)
			one.InChannels += int(did.InChannels)
			one.Reacted += int(did.Reacted)
			one.Files += int(did.Files)
			found[did.User] = one
		}
	}
	return found, nil
}

// into writes a person's use on their line of a members page.
func (use memberUse) into(row map[string]any) {
	row["active_days"], row["active_days_desktop"] = use.Days, use.Clients.DesktopDays
	row["active_days_android"], row["active_days_ios"] = use.Clients.AndroidDays, use.Clients.IOSDays
	row["messages_posted"], row["channel_messages_posted"] = use.Posted, use.InChannels
	row["reactions_added"], row["files_added"] = use.Reacted, use.Files
	row["last_active"], row["last_active_desktop"] = use.Clients.LastActive, use.Clients.LastDesktop
	row["last_active_android"], row["last_active_ios"] = use.Clients.LastAndroid, use.Clients.LastIOS
}

// memberRows are the members page's lines: each person of the workspace
// and their use over the days.
func (w *web) memberRows(ctx context.Context, me caller, from, to int64) ([]map[string]any, error) {
	people, err := workspacePeople(ctx, me)
	if err != nil {
		return nil, err
	}
	used, err := w.membersUse(ctx, me, useScope{me.workspace.ID}, from, to)
	if err != nil {
		return nil, err
	}
	rows := make([]map[string]any, 0, len(people))
	for pk, one := range people {
		row := map[string]any{"user_id": one.ID, "name": one.Name(), "real_name": one.RealName, "display_name": one.DisplayName,
			"email": one.Profile.Email, "account_type": roleWords[one.Role], "created": one.JoinedAt, "claimed": one.JoinedAt}
		used[pk].into(row)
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
	rows, err := w.memberRows(ctx, me, from, to)
	if err != nil {
		return nil, err
	}
	return linesOf(call, from, to, "members", rows)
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
	rows, err := w.channelRows(ctx, me, from, to, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	return linesOf(call, from, to, "channels", rows)
}

// analyticsGetFile is the Web API's admin.analytics.getFile: one day's members
// or public channels as a gzip file of JSON lines, in the Web API's fields; a
// day not over yet isn't there.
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
		rows, err := w.memberRows(ctx, me, day, day)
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
		rows, err := w.channelRows(ctx, me, day, day, me.workspace.ID)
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
