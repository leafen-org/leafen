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
	api.Handle("admin.conversations.convertToPublic", changing(w.onChannel(w.convertToPublic, "private_channel_converted_to_public")))
	api.Handle("admin.conversations.invite", changing(w.onChannel(w.adminInvite, "user_channel_join")))
	api.Handle("admin.conversations.kick", changing(w.adminKick))
	api.Handle("admin.conversations.getTeams", reading(w.adminChannelTeams))
	api.Handle("admin.conversations.setTeams", changing(w.adminSetTeams))
	api.Handle("admin.conversations.getConversationPrefs", reading(w.channelPrefs))
	api.Handle("admin.conversations.setConversationPrefs", changing(w.setChannelPrefs))
	api.Handle("admin.conversations.getCustomRetention", reading(w.customRetention))
	api.Handle("admin.conversations.setCustomRetention", changing(w.onChannel(w.setCustomRetention, "channel_retention_changed")))
	api.Handle("admin.conversations.removeCustomRetention", changing(w.onChannel(func(ctx context.Context, me caller, channel store.Channel, _ *slackapi.Call) error {
		return me.data.Write(ctx, func(writer *store.Writer) error { return writer.SetRetention(channel.PK, nil) })
	}, "channel_retention_changed")))
	api.Handle("conversations.rules", reading(w.conversationsRules))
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
		return slackapi.Result{"not_added": not}, nil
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

func (w *web) convertToPublic(ctx context.Context, me caller, channel store.Channel, _ *slackapi.Call) error {
	if channel.Kind != "private" {
		return slackapi.Refuse("channel_already_public")
	}
	// As Slack's, a line in the channel says so (channel_convert_to_public).
	if _, err := w.saySet(ctx, me, channel, func(writer *store.Writer) error { return writer.MakePublic(channel.PK) },
		"channel_convert_to_public", "made this channel *public*. All members of this workspace can see and join it.", map[string]string{}); err != nil {
		return err
	}
	w.sendToPlaces(ctx, me, channel, realtime.Event{"type": "channel_converted_to_public", "channel": channel.ID, "user": me.user.ID})
	return nil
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

// adminChannel is a channel as these methods list it.
func adminChannel(channel store.Channel) map[string]any {
	return map[string]any{"id": channel.ID, "name": channel.Name, "purpose": channel.Purpose, "topic": channel.Topic, "member_count": channel.Members, "created": channel.CreatedAt, "creator_id": channel.Creator,
		"is_private": channel.Kind == "private", "is_archived": channel.Archived, "is_general": channel.General, "is_member": channel.IsMember, "last_activity_ts": channel.Latest / 1_000_000,
		"is_ext_shared": false, "is_org_shared": false, "is_frozen": false, "is_global_shared": false, "is_pending_ext_shared": false, "is_disconnect_in_progress": false}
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
	what := store.ChannelSearch{Words: arg(call, "query"), Sort: map[string]string{"": "name", "name": "name", "member_count": "members", "created": "created", "last_activity_ts": "latest"}[arg(call, "sort")], Down: arg(call, "sort_dir") == "desc"}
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
	objects, next := []map[string]any{}, ""
	for _, channel := range channels {
		objects = append(objects, adminChannel(channel))
	}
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
	made, err := w.conversationsCreate(ctx, call)
	if err != nil {
		return nil, err
	}
	id := made["channel"].(conversationWire).ID
	channel, err := w.anyChannel(ctx, me, id)
	if err != nil {
		return nil, err
	}
	// org_wide makes it the whole organization's, in each of its workspaces.
	if flag(call, "org_wide") {
		if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.PlaceChannel(channel.PK, nil, true) }); err != nil {
			return nil, err
		}
		w.sendToWholeOrg(ctx, me, realtime.Event{"type": "channel_created", "channel": map[string]any{"id": channel.ID, "name": channel.Name, "created": channel.CreatedAt, "creator": me.user.ID}})
	}
	if about != "" {
		if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.SetPurpose(channel.PK, about, me.user.PK, w.now()) }); err != nil {
			return nil, err
		}
	}
	return slackapi.Result{"channel_id": id}, w.auditChannel(ctx, me, channel, "channel_created")
}

// adminChannelTeams says the workspaces a channel is in, as Slack's — a
// channel the whole organization shares answers default_org_wide_channel
// for its organization's general channel, else every workspace's ID.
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

// adminSetTeams puts a channel in workspaces of its organization, as
// Slack's: target_team_ids are where it is after, org_channel puts it in
// all of them, those made later too. A name already in a workspace it would
// come into keeps it out (name_taken), and the organization's general channel
// stays everyone's. The channel says so, and its people's lists and those of
// the workspaces it came into or left are read again.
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
	text := ""
	switch {
	case orgWide && !channel.OrgWide:
		text = "has made #" + channel.Name + " available to all of " + org + ". Any member of " + org + " can now find and join this channel."
	case len(added) > 0:
		text = "has added #" + channel.Name + " to " + strings.Join(addedNames, ", ") + ", another " + org + " workspace. Any member of that workspace can now find and join this channel."
		if len(added) > 1 {
			text = "has added #" + channel.Name + " to " + strings.Join(addedNames, ", ") + ", other " + org + " workspaces. Any member of those workspaces can now find and join this channel."
		}
	}
	place := func(writer *store.Writer) error { return writer.PlaceChannel(channel.PK, targets, orgWide) }
	now := channel
	if text != "" {
		if now, err = w.saySet(ctx, me, channel, place, "channel_teams", text,
			map[string]string{"team_ids": strings.Join(added, ","), "org_channel": strconv.FormatBool(orgWide && !channel.OrgWide)}); err != nil {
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
	// Whoever sees it now or saw it before reads it again: in their list,
	// or gone from it.
	if accounts, err := me.data.PlacesAccounts(ctx, append(before, places...)); err == nil {
		w.live.Send(accounts, realtime.Event{"type": "channel_created", "channel": map[string]any{
			"id": now.ID, "name": now.Name, "created": now.CreatedAt, "creator": now.Creator, "context_team_id": contextTeam(me, now),
		}})
	}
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

func (w *web) channelPrefs(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, channel, err := w.manageable(ctx, call)
	if err != nil {
		return nil, err
	}
	rules, err := me.data.RulesOfChannel(ctx, channel.PK)
	return slackapi.Result{"prefs": rules}, err
}

// whoKinds are the kinds of people a rule may name.
var whoKinds = []string{"admin", "org_admin", "ra", "everyone"}

// readWho reads who a rule lets: Slack's object, or its words
// ("type:admin,user:U1234,subteam:S1234"); nothing said lets anyone.
func readWho(raw json.RawMessage) (*store.Who, error) {
	who, words := store.Who{}, ""
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	if json.Unmarshal(raw, &words) == nil {
		for _, part := range strings.Split(words, ",") {
			kind, id, _ := strings.Cut(strings.TrimSpace(part), ":")
			switch kind {
			case "type":
				who.Type = append(who.Type, id)
			case "user":
				who.User = append(who.User, id)
			case "subteam":
				who.Subteam = append(who.Subteam, id)
			case "":
			default:
				return nil, slackapi.Refuse("invalid_arguments")
			}
		}
	} else if json.Unmarshal(raw, &who) != nil {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if slices.ContainsFunc(who.Type, func(kind string) bool { return !slices.Contains(whoKinds, kind) }) || len(who.User)+len(who.Subteam) > 500 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if len(who.Type)+len(who.User)+len(who.Subteam) == 0 || slices.Contains(who.Type, "everyone") {
		return nil, nil
	}
	return &who, nil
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
		case "can_huddle", "enable_at_here", "enable_at_channel":
			on := store.Switch{Enabled: true}
			err = json.Unmarshal(raw, &on)
			to := map[string]**store.Switch{"can_huddle": &rules.Huddle, "enable_at_here": &rules.Here, "enable_at_channel": &rules.Channel}[name]
			if *to = &on; on.Enabled {
				*to = nil
			}
		default:
			err = slackapi.Refuse("invalid_arguments")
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
	// A change says so in the channel, once for what was saved together, as
	// Slack's (channel_posting_permissions).
	if was, now := jsonOf(before), jsonOf(rules); was == now {
		err = me.data.Write(ctx, change)
	} else {
		_, err = w.saySet(ctx, me, channel, change, "channel_posting_permissions", "changed the channel posting permissions", map[string]string{})
	}
	if err != nil {
		return nil, err
	}
	if accounts, err := me.data.MemberAccounts(ctx, channel.PK); err == nil {
		w.live.Send(accounts, realtime.Event{"type": "channel_rules_changed", "channel": channel.ID})
	}
	return slackapi.Result{}, nil
}

// conversationsRules is what the caller may do in a conversation by its
// rules, for its box to say before they write.
func (w *web) conversationsRules(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return nil, err
	}
	if channel.Kind != "public" && channel.Kind != "private" {
		return slackapi.Result{"prefs": map[string]any{}, "may_post": true, "may_thread": true}, nil
	}
	return w.rulesObject(ctx, me, channel)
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
