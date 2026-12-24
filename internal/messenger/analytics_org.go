package messenger

import (
	"context"
	"math"
	"slices"
	"sort"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// The analytics of a whole organization, read by its own administrators
// alone — one who looks after a workspace of it reads that workspace's
// (analytics.go). They say no more of anyone than the workspaces' pages do: a
// private channel or a direct message is a number among others, never a
// line, and what each member did is left out where a workspace has that
// turned off.

func (w *web) registerOrgAnalytics(api *slackapi.API) {
	api.Handle("analytics.organization.overview", reading(w.orgOverview))
	api.Handle("analytics.organization.workspaces", reading(w.orgWorkspacesUse))
	api.Handle("analytics.organization.members", reading(w.orgMembersUse))
	api.Handle("analytics.organization.channels", reading(w.orgChannelsUse))
	api.Handle("analytics.organization.huddles", reading(w.orgHuddles))
	api.Handle("analytics.organization.workflows", reading(w.orgWorkflows))
	api.Handle("analytics.organization.agents", reading(w.orgAgents))
}

// orgAnalyst is the caller as an administrator of the organization itself,
// signed in as a person: what adminOf asks, and their place in it.
func (w *web) orgAnalyst(ctx context.Context, call *slackapi.Call) (caller, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return me, err
	}
	role, err := me.data.OrgRole(ctx, me.workspace.Org, me.user.PK)
	if err == nil && !isAdmin(role) {
		err = slackapi.Refuse("not_an_admin")
	}
	return me, err
}

// orgPlaces are the organization's workspaces, oldest first, and their IDs.
func orgPlaces(ctx context.Context, me caller) ([]store.Workspace, []string, error) {
	all, err := me.data.Workspaces(ctx)
	if err != nil {
		return nil, nil, err
	}
	all = slices.DeleteFunc(all, func(one store.Workspace) bool { return one.Org != me.workspace.Org })
	ids := make([]string, 0, len(all))
	for _, one := range all {
		ids = append(ids, one.ID)
	}
	return all, ids, nil
}

func (w *web) orgOverview(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.orgAnalyst(ctx, call)
	if err != nil {
		return nil, err
	}
	people, err := me.data.OrgPeople(ctx, me.workspace.Org)
	if err != nil {
		return nil, err
	}
	claimed := 0
	for _, one := range people {
		if one.LeftAt == 0 {
			claimed++
		}
	}
	invited, err := me.data.InvitedToOrg(ctx, me.workspace.Org)
	if err != nil {
		return nil, err
	}
	answer, err := w.overviewOf(ctx, me, call, nil, claimed, invited, func(user int64) bool { return people[user] != nil })
	if err != nil {
		return nil, err
	}
	from, to, err := w.period(call, 28)
	if err != nil {
		return nil, err
	}
	clips, err := me.data.ClipsMade(ctx, me.workspace.Org, from, to)
	if err != nil {
		return nil, err
	}
	for at, day := range answer["days"].([]map[string]any) {
		day["clips"] = clips[from+int64(at)]
	}
	return answer, nil
}

// share is a part of a whole in percent, none where there is no whole.
func share(part, whole int) any {
	if whole == 0 {
		return nil
	}
	return int(math.Round(100 * float64(part) / float64(whole)))
}

// orgWorkspacesUse is a line for each of the organization's workspaces: its
// people, apps and public channels now, and its use over the days, with how
// its active members changed since the days before them, as many.
func (w *web) orgWorkspacesUse(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.orgAnalyst(ctx, call)
	if err != nil {
		return nil, err
	}
	from, to, err := w.period(call, 30)
	if err != nil {
		return nil, err
	}
	workspaces, ids, err := orgPlaces(ctx, me)
	if err != nil {
		return nil, err
	}
	people, err := me.data.OrgPeople(ctx, me.workspace.Org)
	if err != nil {
		return nil, err
	}
	made, err := me.data.WorkspacesMade(ctx, me.workspace.Org)
	if err != nil {
		return nil, err
	}
	places, err := me.data.PublicChannelsOf(ctx, me.workspace.Org)
	if err != nil {
		return nil, err
	}
	installed, err := me.data.Installations(ctx, me.workspace.Org, "")
	if err != nil {
		return nil, err
	}
	length := to - from + 1
	scopes := []useScope{nil}
	for _, id := range ids {
		scopes = append(scopes, useScope{id})
	}
	used, err := w.useOf(ctx, me, from-length, to, scopes...)
	if err != nil {
		return nil, err
	}
	ever, err := me.data.EverIn(ctx, me.workspace.Org)
	if err != nil {
		return nil, err
	}
	everyone, _ := activeOf(used[""], from, to, func(user int64) bool { return people[user] != nil }).over(to, length)
	rows := []map[string]any{}
	for _, one := range workspaces {
		members, guests, apps := 0, 0, map[string]bool{}
		for _, person := range people {
			if role := person.Roles[one.ID]; role != "" && person.LeftAt == 0 {
				members++
				if strings.HasSuffix(role, "_guest") {
					guests++
				}
			}
		}
		for _, app := range installed {
			if slices.Contains(app.Places(), one.ID) {
				apps[app.App] = true
			}
		}
		// Its own people's: a channel shared with it has others' use too.
		days, counted := used[one.ID], func(user int64) bool { return people[user] != nil && slices.Contains(ever[user], one.ID) }
		active, wrote := activeOf(days, from, to, counted).over(to, length)
		before, _ := activeOf(days, from-length, from-1, counted).over(from-1, length)
		posted, viewed, files := [usePlaces]int{}, [usePlaces]int{}, 0
		for day := from; day <= to; day++ {
			for at := range posted {
				posted[at] += days[day].Posted[at]
				viewed[at] += days[day].Viewed[at]
			}
			files += days[day].Files
		}
		all, seen := 0, 0
		for at := range posted {
			all, seen = all+posted[at], seen+viewed[at]
		}
		rows = append(rows, map[string]any{"team_id": one.ID, "name": one.Name, "domain": one.Domain, "created": made[one.ID],
			"total_members": members, "full_members": members - guests, "guests": guests, "apps": len(apps),
			"public_channels": places[one.ID].Own, "shared_public_channels": places[one.ID].Shared,
			"active_members": active, "active_members_share": share(active, everyone), "active_members_change": changed(before, active),
			"members_who_posted": wrote, "files_added": files, "messages_posted_by_members": all,
			"messages_public": posted[usePublicOne], "messages_shared": posted[usePublicSeveral], "messages_private": posted[usePrivate], "messages_dm": posted[useDirect],
			"messages_public_share": share(posted[usePublicOne]+posted[usePublicSeveral], all),
			"views_public_share":    share(viewed[usePublicOne]+viewed[usePublicSeveral], seen)})
	}
	sort.SliceStable(rows, func(a, b int) bool { return rows[a]["name"].(string) < rows[b]["name"].(string) })
	return ofPeriod(from, to, "workspaces", rows), nil
}

// orgAccountType is what a person is in the organization: one of its owners
// or administrators, a member, or a guest where they are nothing more
// anywhere.
func orgAccountType(one *store.OrgPerson) string {
	if isAdmin(one.Role) {
		return "org_" + one.Role
	}
	guest := ""
	for _, role := range one.Roles {
		if !strings.HasSuffix(role, "_guest") {
			return "member"
		}
		if guest != "multi_channel_guest" {
			guest = role
		}
	}
	if guest == "" {
		return "member"
	}
	return guest
}

// orgMembersUse is a line for each of the organization's people and their
// use over the days, in the workspaces that have each member's analytics on.
func (w *web) orgMembersUse(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.orgAnalyst(ctx, call)
	if err != nil {
		return nil, err
	}
	from, to, err := w.period(call, 30)
	if err != nil {
		return nil, err
	}
	workspaces, _, err := orgPlaces(ctx, me)
	if err != nil {
		return nil, err
	}
	shown, scope := []store.Workspace{}, useScope{}
	for _, one := range workspaces {
		set, err := settingsOf(ctx, me.data, one.ID)
		if err != nil {
			return nil, err
		}
		if set.MemberAnalytics {
			shown, scope = append(shown, one), append(scope, one.ID)
		}
	}
	if len(shown) == 0 {
		return nil, slackapi.Refuse("feature_not_enabled")
	}
	people, err := me.data.OrgPeople(ctx, me.workspace.Org)
	if err != nil {
		return nil, err
	}
	used, err := w.membersUse(ctx, me, scope, from, to)
	if err != nil {
		return nil, err
	}
	start, end := store.DayTime(from).Unix(), store.DayTime(to+1).Unix()
	runs, err := me.data.RunsStarted(ctx, me.workspace.Org, scope, start, end)
	if err != nil {
		return nil, err
	}
	huddles, err := me.data.HuddlesHeld(ctx, me.workspace.Org, start, end)
	if err != nil {
		return nil, err
	}
	places, err := me.data.UsePlaces(ctx, me.workspace.Org)
	if err != nil {
		return nil, err
	}
	// What is in a channel of the workspaces left out alone is theirs.
	counts := func(conversation int64) bool {
		place := places[conversation]
		return len(place.Workspaces) == 0 || place.OrgWide || slices.ContainsFunc(place.Workspaces, func(id string) bool { return slices.Contains(scope, id) })
	}
	outside, err := w.daysOutside(ctx, me, from, to, counts)
	if err != nil {
		return nil, err
	}
	fields, profile, err := w.profilesShown(ctx, me, people, shown)
	if err != nil {
		return nil, err
	}
	joined := map[int64]int{}
	for _, one := range huddles {
		if !counts(one.Conversation) {
			continue
		}
		for _, user := range togetherIn(one).people {
			joined[user]++
		}
	}
	rows := []map[string]any{}
	for pk, one := range people {
		in := []string{}
		for _, workspace := range shown {
			if one.Roles[workspace.ID] != "" {
				in = append(in, workspace.ID)
			}
		}
		// One of none of them: of a workspace whose members' analytics are
		// off, or gone from all.
		if len(in) == 0 && (one.LeftAt == 0 || used[pk].Days == 0) {
			continue
		}
		name := one.DisplayName
		if strings.TrimSpace(name) == "" {
			name = one.RealName
		}
		row := map[string]any{"user_id": one.ID, "name": name, "real_name": one.RealName, "display_name": one.DisplayName, "email": one.Email,
			"account_type": orgAccountType(one), "created": one.JoinedAt, "claimed": one.JoinedAt, "workspaces": in,
			"huddles": joined[pk], "workflow_runs": runs[pk], "outside_days": outside[pk]}
		used[pk].into(row)
		profile(row, one, in)
		if one.LeftAt != 0 {
			row["deactivated"] = one.LeftAt
		}
		rows = append(rows, row)
	}
	sort.Slice(rows, func(a, b int) bool { return rows[a]["name"].(string) < rows[b]["name"].(string) })
	answer, err := linesOf(call, from, to, "members", rows)
	if err != nil {
		return nil, err
	}
	answer["workspaces"], answer["workspaces_left_out"], answer["profile_fields"] = placeNames(shown), len(workspaces)-len(shown), fields
	return answer, nil
}

// placeNames are workspaces by ID and name, for a page to name them.
func placeNames(workspaces []store.Workspace) []map[string]any {
	named := []map[string]any{}
	for _, one := range workspaces {
		named = append(named, map[string]any{"id": one.ID, "name": one.Name})
	}
	return named
}

// orgChannelsUse is a line for each public channel of the organization's
// workspaces the caller may see, as each workspace's own page has them.
func (w *web) orgChannelsUse(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.orgAnalyst(ctx, call)
	if err != nil {
		return nil, err
	}
	from, to, err := w.period(call, 30)
	if err != nil {
		return nil, err
	}
	workspaces, ids, err := orgPlaces(ctx, me)
	if err != nil {
		return nil, err
	}
	rows, err := w.channelRows(ctx, me, from, to, ids...)
	if err != nil {
		return nil, err
	}
	held, err := me.data.HuddlesHeld(ctx, me.workspace.Org, store.DayTime(from).Unix(), store.DayTime(to+1).Unix())
	if err != nil {
		return nil, err
	}
	huddles := map[int64]int{}
	for _, one := range held {
		if togetherIn(one).count > 1 {
			huddles[one.Conversation]++
		}
	}
	numbers, err := me.data.ConversationNumbers(ctx, me.workspace.Org)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		row["huddles"] = huddles[numbers[row["channel_id"].(string)]]
	}
	answer, err := linesOf(call, from, to, "channels", rows)
	if err != nil {
		return nil, err
	}
	answer["workspaces"] = placeNames(workspaces)
	return answer, nil
}
