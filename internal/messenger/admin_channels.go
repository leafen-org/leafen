package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// The workspace's channels as its administrators look after them, as Slack's
// admin.conversations.*: any channel, whether they are in it or not — its
// name, whether it is private or archived, who is in it, who may post there
// and how long its messages are kept. What is said in a private channel they
// aren't in stays unread.

func (w *web) registerAdminChannels(api *slackapi.API) {
	api.Handle("admin.conversations.search", reading(w.adminChannelsSearch))
	api.Handle("admin.conversations.lookup", reading(w.adminChannelsLookup))
	api.Handle("admin.conversations.create", changing(w.adminChannelsCreate))
	api.Handle("admin.conversations.rename", changing(w.onChannel(func(ctx context.Context, me caller, channel store.Channel, call *slackapi.Call) error {
		name, err := channelName(call)
		if err == nil {
			_, err = w.renameChannel(ctx, me, channel, name)
		}
		return err
	}, "channel_rename")))
	api.Handle("admin.conversations.archive", changing(w.onChannel(func(ctx context.Context, me caller, channel store.Channel, _ *slackapi.Call) error {
		return w.adminArchive(ctx, me, channel, true)
	}, "channel_archive")))
	api.Handle("admin.conversations.unarchive", changing(w.onChannel(func(ctx context.Context, me caller, channel store.Channel, _ *slackapi.Call) error {
		return w.adminArchive(ctx, me, channel, false)
	}, "channel_unarchive")))
	api.Handle("admin.conversations.delete", changing(w.onChannel(func(ctx context.Context, me caller, channel store.Channel, _ *slackapi.Call) error {
		return w.eraseChannel(ctx, me, channel)
	}, "channel_deleted")))
	api.Handle("admin.conversations.bulkArchive", changing(w.onChannels(func(ctx context.Context, me caller, channel store.Channel) error {
		return w.adminArchive(ctx, me, channel, true)
	}, "channel_archive")))
	api.Handle("admin.conversations.bulkDelete", changing(w.onChannels(w.eraseChannel, "channel_deleted")))
	api.Handle("admin.conversations.invite", changing(w.onChannel(w.adminInvite, "user_channel_join")))
	api.Handle("admin.conversations.kick", changing(w.adminKick))
	api.Handle("admin.conversations.getTeams", reading(w.adminChannelTeams))
	api.Handle("admin.conversations.setTeams", changing(w.adminSetTeams))
	api.Handle(adminConversationsGetConversationPrefsMethod, reading(w.channelPrefs))
	api.Handle("admin.conversations.setConversationPrefs", changing(w.setChannelPrefs))
	api.Handle("admin.conversations.getCustomRetention", reading(w.customRetention))
	api.Handle("admin.conversations.setCustomRetention", changing(w.onChannel(w.keepsChannel(w.setCustomRetention), "channel_retention_changed")))
	api.Handle("admin.conversations.removeCustomRetention", changing(w.onChannel(w.keepsChannel(func(ctx context.Context, me caller, channel store.Channel, _ *slackapi.Call) error {
		return me.data.Write(ctx, func(writer *store.Writer) error { return writer.SetRetention(channel.PK, nil) })
	}), "channel_retention_changed")))
	api.Handle(conversationsRulesMethod, reading(w.conversationsRules))
}

// channelsID is the channel a call of these names.
func channelsID(call *slackapi.Call) string {
	if id := arg(call, "channel_id"); id != "" {
		return id
	}
	return arg(call, "channel")
}

func (w *web) anyChannel(ctx context.Context, me caller, id string) (store.Channel, error) {
	channel, err := me.data.AnyChannel(ctx, me.user.PK, me.workspace.Org, id)
	return channel, found(err, "channel_not_found")
}

// onChannel is a method that does something to one channel and records it.
func (w *web) onChannel(do func(context.Context, caller, store.Channel, *slackapi.Call) error, action string) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, err := w.adminOf(ctx, call)
		if err != nil {
			return nil, err
		}
		channel, err := w.anyChannel(ctx, me, channelsID(call))
		if err != nil {
			return nil, err
		}
		if err := do(ctx, me, channel, call); err != nil {
			return nil, err
		}
		return slackapi.Result{}, w.auditChannel(ctx, me, channel, action)
	}
}

// mostAtOnce is how many channels one call may name.
const mostAtOnce = 100

// onChannels does something to each channel a call names.
func (w *web) onChannels(do func(context.Context, caller, store.Channel) error, action string) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, err := w.adminOf(ctx, call)
		if err != nil {
			return nil, err
		}
		ids := listed(call, "channel_ids")
		if len(ids) == 0 || len(ids) > mostAtOnce {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		not := []map[string]any{}
		for _, id := range ids {
			channel, err := w.anyChannel(ctx, me, id)
			if err == nil {
				err = do(ctx, me, channel)
			}
			if err == nil {
				err = w.auditChannel(ctx, me, channel, action)
			}
			var refusal *slackapi.Error
			if errors.As(err, &refusal) {
				not = append(not, map[string]any{"channel_id": id, "errors": []string{refusal.Code}})
			} else if err != nil {
				return nil, err
			}
		}
		return slackapi.Result{"bulk_action_id": bulkActionID(), "not_added": not}, nil
	}
}

func (w *web) auditChannel(ctx context.Context, me caller, channel store.Channel, action string) error {
	return me.data.Write(ctx, func(writer *store.Writer) error {
		return w.audit(writer, me, action, map[string]any{"type": "channel", "channel": map[string]any{"id": channel.ID, "name": channel.Name, "privacy": channel.Kind}}, nil)
	})
}

func (w *web) adminArchive(ctx context.Context, me caller, channel store.Channel, archive bool) error {
	switch {
	case archive && channel.General:
		return slackapi.Refuse("cant_archive_general")
	case archive && channel.Archived:
		return slackapi.Refuse("already_archived")
	case !archive && !channel.Archived:
		return slackapi.Refuse("not_archived")
	}
	return w.archiveChannel(ctx, me, channel, archive)
}

func (w *web) adminInvite(ctx context.Context, me caller, channel store.Channel, call *slackapi.Call) error {
	people := []store.Person{}
	for _, id := range listed(call, "user_ids") {
		// As the channel's workspaces know them (members.go).
		person, why, err := w.invitee(ctx, me, channel, id)
		if err != nil {
			return err
		} else if why != "" {
			return slackapi.Refuse(why)
		}
		people = append(people, person)
	}
	if len(people) == 0 {
		return slackapi.Refuse("no_user")
	}
	_, err := w.addPeople(ctx, me, channel, people)
	return err
}

func (w *web) adminChannelsSearch(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	limit, err := number(call, "limit", 20)
	if err != nil || limit < 1 || limit > 200 {
		return nil, slackapi.Refuse("invalid_limit")
	}
	after := 0
	if cursor := arg(call, "cursor"); cursor != "" {
		if after, err = strconv.Atoi(cursor); err != nil || after < 0 {
			return nil, slackapi.Refuse("invalid_cursor")
		}
	}
	what := store.ChannelSearch{Words: arg(call, "query"), Sort: map[string]string{"": "name", "name": "name", "member_count": "members", "created": "created", "last_activity_ts": "latest",
		"external_user_count": "outside", "channel_manager_count": "managers"}[arg(call, "sort")], Down: arg(call, "sort_dir") == "desc",
		Workspaces: listed(call, "team_ids")}
	if what.Sort == "" {
		return nil, slackapi.Refuse("invalid_sort")
	}
	for _, kind := range listed(call, "search_channel_types") {
		switch kind {
		case "private":
			what.Kind = "private"
		case "public":
			what.Kind = "public"
		case "archived":
			what.Archived = 1
		case "org_wide":
			what.OrgWide = true
		case "external_shared":
			what.Shared = true
		case "exclude_archived":
			what.Archived = -1
		default:
			return nil, slackapi.Refuse("invalid_search_channel_type")
		}
	}
	channels, count, err := me.data.SearchChannels(ctx, me.user.PK, me.workspace.Org, what, after, limit)
	if err != nil {
		return nil, err
	}
	objects, err := adminChannels(ctx, me, channels)
	if err != nil {
		return nil, err
	}
	next := ""
	if after+len(channels) < count {
		next = strconv.Itoa(after + len(channels))
	}
	return slackapi.Result{"conversations": objects, "total_count": count, "next_cursor": next}, nil
}

// adminChannelsLookup are the channels nothing was said in since a time.
func (w *web) adminChannelsLookup(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	since, err := number(call, "last_message_activity_before", 0)
	if err != nil || since <= 0 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	most, err := number(call, "max_member_count", 0)
	if err != nil || most < 0 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	limit, err := number(call, "limit", 100)
	if err != nil || limit < 1 || limit > 1000 {
		return nil, slackapi.Refuse("invalid_limit")
	}
	after, _ := strconv.Atoi(arg(call, "cursor"))
	channels, count, err := me.data.SearchChannels(ctx, me.user.PK, me.workspace.Org, store.ChannelSearch{Archived: -1, QuietSince: int64(since) * 1_000_000, MostMembers: most}, max(0, after), limit)
	if err != nil {
		return nil, err
	}
	ids, next := []string{}, ""
	for _, channel := range channels {
		ids = append(ids, channel.ID)
	}
	if after+len(channels) < count {
		next = strconv.Itoa(after + len(channels))
	}
	return slackapi.Result{"channels": ids, "response_metadata": map[string]any{"next_cursor": next}}, nil
}

func (w *web) adminChannelsCreate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	about := arg(call, "description")
	if utf8.RuneCountInString(about) > maxTopic {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	// One the whole organization shares takes a name none of its
	// workspaces has.
	if flag(call, "org_wide") {
		every := w.channelPlaces(ctx, me, store.Channel{Org: me.workspace.Org, OrgWide: true})
		if taken, err := me.data.NameTakenIn(ctx, me.workspace.Org, arg(call, "name"), every, 0); err != nil {
			return nil, err
		} else if taken {
			return nil, slackapi.Refuse("name_taken")
		}
	}
	made, err := w.makeConversation(ctx, call, false, false) // org_wide: in each of its workspaces
	if err != nil {
		return nil, err
	}
	id := made["channel"].(conversationWire).ID
	channel, err := w.anyChannel(ctx, me, id)
	if err != nil {
		return nil, err
	}
	if about != "" {
		if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.SetPurpose(channel.PK, about, me.user.PK, w.now()) }); err != nil {
			return nil, err
		}
	}
	return slackapi.Result{"channel_id": id}, w.auditChannel(ctx, me, channel, "channel_created")
}

// adminChannelTeams says the workspaces a channel is in — a channel the whole
// organization shares answers default_org_wide_channel for its organization's
// general channel, else every workspace's ID.
func (w *web) adminChannelTeams(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.anyChannel(ctx, me, channelsID(call))
	if err != nil {
		return nil, err
	}
	if channel.Kind != "public" && channel.Kind != "private" {
		return nil, slackapi.Refuse("channel_type_not_supported")
	}
	if channel.OrgWide && channel.General {
		return nil, slackapi.Refuse("default_org_wide_channel")
	}
	return slackapi.Result{"team_ids": w.channelPlaces(ctx, me, channel), "response_metadata": map[string]any{"next_cursor": ""}}, nil
}

// adminSetTeams puts a channel in workspaces of its organization:
// target_team_ids are where it is after, org_channel puts it in all of them,
// those made later too. A name already in a workspace it would come into keeps
// it out (name_taken), and the organization's general channel stays everyone's.
// The channel says so, and its people's lists and those of the workspaces it
// came into or left are read again.
func (w *web) adminSetTeams(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.anyChannel(ctx, me, channelsID(call))
	if err != nil {
		return nil, err
	}
	if channel.Kind != "public" && channel.Kind != "private" {
		return nil, slackapi.Refuse("channel_type_not_supported")
	}
	if channel.OrgWide && channel.General {
		return nil, slackapi.Refuse("default_org_wide_channel")
	}
	all, err := me.data.Workspaces(ctx)
	if err != nil {
		return nil, err
	}
	orgWide := flag(call, "org_channel")
	asked := map[string]bool{}
	for _, id := range listed(call, "target_team_ids") {
		asked[id] = true
	}
	if !orgWide && len(asked) == 0 {
		return nil, slackapi.Refuse("missing_argument")
	}
	// The workspaces in the organization's order; one not of it is refused.
	var targets, places []string
	for _, workspace := range all {
		if workspace.Org != channel.Org {
			continue
		}
		places = append(places, workspace.ID)
		if asked[workspace.ID] {
			targets = append(targets, workspace.ID)
			delete(asked, workspace.ID)
		}
	}
	if len(asked) > 0 {
		return nil, slackapi.Refuse("invalid_target_team")
	}
	if team := arg(call, "team_id"); team != "" && !slices.Contains(w.channelPlaces(ctx, me, channel), team) {
		return nil, slackapi.Refuse("invalid_target_team")
	}
	if !orgWide {
		places = targets
	} else {
		targets = nil
	}
	if taken, err := me.data.NameTakenIn(ctx, channel.Org, channel.Name, places, channel.PK); err != nil {
		return nil, err
	} else if taken {
		return nil, slackapi.Refuse("name_taken")
	}
	before := w.channelPlaces(ctx, me, channel)
	var added []string
	for _, id := range places {
		if !slices.Contains(before, id) {
			added = append(added, id)
		}
	}
	names := map[string]string{}
	for _, workspace := range all {
		names[workspace.ID] = workspace.Name
	}
	org, err := w.orgName(ctx, me.data, channel.Org, "en") // named as the English line names it
	if err != nil {
		return nil, err
	}
	var addedNames []string
	for _, id := range added {
		addedNames = append(addedNames, names[id])
	}
	// Whose people find a public one now; a private one is only there to be
	// added to.
	text, finds := "", ""
	switch {
	case orgWide && !channel.OrgWide:
		text, finds = "has made #"+channel.Name+" available to all of "+org+".", org
	case len(added) > 1:
		text, finds = "has added #"+channel.Name+" to "+strings.Join(addedNames, ", ")+", other "+org+" workspaces.", "those workspaces"
	case len(added) > 0:
		text, finds = "has added #"+channel.Name+" to "+strings.Join(addedNames, ", ")+", another "+org+" workspace.", "that workspace"
	}
	if text != "" && channel.Kind == "public" {
		text += " Any member of " + finds + " can now find and join this channel."
	}
	readers, err := me.data.Readers(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	place := func(writer *store.Writer) error { return writer.PlaceChannel(channel.PK, targets, orgWide) }
	now := channel
	if text != "" {
		if now, err = w.saySet(ctx, me, channel, place, "channel_teams", text,
			map[string]string{"team_ids": strings.Join(added, ","), "org_channel": strconv.FormatBool(orgWide && !channel.OrgWide), "org": channel.Org}); err != nil {
			return nil, err
		}
	} else {
		if err := me.data.Write(ctx, place); err != nil {
			return nil, err
		}
		if now, err = me.data.ChannelByPK(ctx, me.user.PK, channel.PK); err != nil {
			return nil, err
		}
	}
	w.tellMoved(ctx, me, now, contextTeam(me, now), readers)
	return slackapi.Result{}, w.auditChannel(ctx, me, now, "channel_moved")
}

// manageable is the channel of a call its caller may set the rules of: an
// administrator any, a channel manager their own.
func (w *web) manageable(ctx context.Context, call *slackapi.Call) (caller, store.Channel, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return me, store.Channel{}, err
	}
	channel, err := w.anyChannel(ctx, me, channelsID(call))
	if err != nil {
		return me, channel, err
	}
	if may, err := w.mayManage(ctx, me, channel); err != nil || !may {
		// One who can't see the channel isn't told it is there.
		code := "restricted_action"
		if channel.Kind == "private" && !channel.IsMember {
			code = "channel_not_found"
		}
		return me, channel, errors.Join(err, slackapi.Refuse(code))
	}
	return me, channel, nil
}

// jsonOf is a value as JSON, to tell two apart.
func jsonOf(value any) string {
	raw, _ := json.Marshal(value)
	return string(raw)
}

func (w *web) setChannelPrefs(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, channel, err := w.manageable(ctx, call)
	if err != nil {
		return nil, err
	}
	given := map[string]json.RawMessage{}
	if ok, err := structured(call, "prefs", &given); err != nil || !ok {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	rules, err := me.data.RulesOfChannel(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	before, err := me.data.RulesOfChannel(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	for name, raw := range given {
		switch name {
		case "who_can_post":
			rules.Post, err = readWho(raw)
		case "can_thread":
			rules.Thread, err = readWho(raw)
		default:
			to := rules.Of(name)
			if to == nil {
				return nil, slackapi.Refuse("invalid_arguments")
			}
			on := store.Switch{Enabled: true}
			err = json.Unmarshal(raw, &on)
			if *to = &on; on.Enabled {
				*to = nil
			}
		}
		if err != nil {
			return nil, slackapi.Refuse("invalid_arguments")
		}
	}
	change := func(writer *store.Writer) error {
		if err := writer.SetChannelRules(channel.PK, rules); err != nil {
			return err
		}
		return w.audit(writer, me, "channel_posting_pref_changed", map[string]any{"type": "channel", "channel": map[string]any{"id": channel.ID, "name": channel.Name}}, map[string]any{"prefs": rules})
	}
	// A change says so in the channel, once for what was saved together
	// (channel_posting_permissions): who posts, answers and calls everyone, and
	// whether huddles begin; the rest goes unsaid.
	said := before
	said.Post, said.Thread, said.Huddle, said.Here, said.Channel = rules.Post, rules.Thread, rules.Huddle, rules.Here, rules.Channel
	if was, now := jsonOf(before), jsonOf(said); was == now {
		err = me.data.Write(ctx, change)
	} else {
		_, err = w.saySet(ctx, me, channel, change, "channel_posting_permissions", "changed the channel posting permissions", map[string]string{})
	}
	if err != nil {
		return nil, err
	}
	if accounts, err := me.data.MemberAccounts(ctx, channel.PK); err == nil {
		w.live.Send(accounts, realtime.Event(slackapi.Fields(channelRulesChangedEventWire{Type: channelRulesChangedEvent, Channel: channel.ID})))
	}
	if _, asked := given["guest_access"]; asked && rules.Guests != nil {
		return slackapi.Result{}, w.guestsGo(ctx, me, channel)
	}
	return slackapi.Result{}, nil
}

func (w *web) customRetention(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.anyChannel(ctx, me, channelsID(call))
	if err != nil {
		return nil, err
	}
	days, own, err := me.data.Retention(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	if !own {
		set, err := rulesOf(ctx, me.data, me.workspace.ID)
		return slackapi.Result{"is_policy_enabled": false, "duration_days": set.KeepMessages}, err
	}
	return slackapi.Result{"is_policy_enabled": true, "duration_days": days}, nil
}

func (w *web) setCustomRetention(ctx context.Context, me caller, channel store.Channel, call *slackapi.Call) error {
	days, err := number(call, "duration_days", -1)
	if err != nil || days < 0 || days > 36_500 {
		return slackapi.Refuse("invalid_arguments")
	}
	return me.data.Write(ctx, func(writer *store.Writer) error { return writer.SetRetention(channel.PK, &days) })
}
