package messenger

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/appdoc"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// What happens in the messenger that starts an app's workflows: its event
// triggers, each of one kind of event (slack#/events/…), where its bot is,
// kept to what its filter passes. They hear what the apps hear, from the
// same list written down (apps.hear, apps.spreadKept), so one is started
// after a restart too. What an app's own bot does starts none of its own, and
// what others do no more an hour than the app is told of (app_rate.go).

// eventTrigger is an app's workflow an event starts.
type eventTrigger struct {
	workflow string
	trigger  appdoc.Trigger
}

// eventTriggersOf are an installation's.
func eventTriggersOf(ctx context.Context, data *store.Store, one heardBy) ([]eventTrigger, error) {
	if len(one.manifest.Workflows) == 0 {
		return nil, nil
	}
	all, err := data.AppWorkflows(ctx, one.app.ID, one.installation.Workspace)
	if err != nil {
		return nil, err
	}
	found := []eventTrigger{}
	for _, workflow := range all {
		trigger := appdoc.Trigger{}
		if workflow.Published != "" && json.Unmarshal([]byte(workflow.AppTrigger), &trigger) == nil && trigger.Type == appdoc.TriggerOnEvent && trigger.Event != nil {
			found = append(found, eventTrigger{workflow: workflow.ID, trigger: trigger})
		}
	}
	return found, nil
}

// triggerNames are what an event of the live line is to a trigger, by name.
func triggerNames(event realtime.Event) []string {
	kind, _ := event["type"].(string)
	if kind == "message" {
		subtype, _ := event["subtype"].(string)
		if event["is_ephemeral"] == true || subtype != "" && subtype != "file_share" && subtype != "thread_broadcast" || huddleLine(event) {
			return nil
		}
		return []string{"message_posted", "app_mentioned"}
	}
	if name, ok := map[string]string{"channel_archive": "channel_archived", "channel_unarchive": "channel_unarchived", "channel_rename": "channel_renamed",
		"group_archive": "channel_archived", "group_unarchive": "channel_unarchived", "group_rename": "channel_renamed", "group_deleted": "channel_deleted",
		"dnd_updated_user": "dnd_updated", "member_joined_channel": "user_joined_channel", "member_left_channel": "user_left_channel", "team_join": "user_joined_team"}[kind]; ok {
		return []string{name}
	}
	if _, ok := appdoc.TriggerEvents[kind]; ok {
		return []string{kind}
	}
	return nil
}

// triggers says whether an event may start one of an app's workflows here.
func (one heardBy) triggers(names []string) bool {
	return slices.ContainsFunc(one.started, func(of eventTrigger) bool { return slices.Contains(names, of.trigger.Event.Of()) })
}

// start starts the apps' workflows an event starts.
func (apps *apps) start(ctx context.Context, event realtime.Event) {
	names := triggerNames(event)
	installed, err := apps.installed(ctx)
	if len(names) == 0 || err != nil || !slices.ContainsFunc(installed, func(one heardBy) bool { return one.triggers(names) }) {
		return
	}
	data, channel := apps.web.service.Data(), channelOfEvent(event)
	place, known := apps.placeOf(ctx, event, channel)
	if data == nil || !known {
		return
	}
	for _, one := range installed {
		if !one.triggers(names) || !place.holds(one.installation) || one.bot.ID == "" {
			continue
		}
		bot := store.User{PK: one.installation.BotUser, ID: one.bot.ID}
		heard, err := namedTo(ctx, data.WithinInstallation(one.installation), bot.PK, event)
		if err != nil {
			continue
		}
		happened := triggerData(ctx, data, one, heard, channel)
		if happened["user_id"] == bot.ID || happened["creator_id"] == bot.ID || !apps.sees(ctx, one, bot, channel, event) {
			continue
		}
		for _, of := range one.started {
			name := of.trigger.Event.Of()
			if !slices.Contains(names, name) || !slices.Contains(one.installation.BotScopes, triggerScope(name, kindOf(happened))) {
				continue
			}
			if name == "app_mentioned" && !strings.Contains(appdoc.Written(happened["text"]), "<@"+bot.ID) || !of.fits(channel, happened) {
				continue
			}
			workflow, err := data.WorkflowByID(ctx, of.workflow)
			if err != nil || workflow.Published == "" {
				continue
			}
			// Counted with the events the app is told: two apps that start each
			// other's workflows stop at its hour's share, as its events do.
			now := apps.web.now()
			if may, limited := appEventCounts.counted(one.installation.ID, now); !may {
				if limited {
					apps.tellLimited(ctx, one, now)
				}
				continue
			}
			told := map[string]any{"event_type": "slack#/events/" + name}
			for field, value := range happened {
				told[field] = value
			}
			person, _ := happened["user_id"].(string)
			_, _ = apps.web.workflows.start(ctx, data, workflow, happening{how: "event", person: person, data: told})
		}
	}
}

// triggerScope is the scope a bot hears of an event with, in a conversation of
// a kind, as it would by the events of its own.
func triggerScope(name, kind string) string {
	if of, ok := map[string]string{"app_mentioned": "app_mentions:read", "message_metadata_posted": "metadata.message:read", "reaction_added": "reactions:read", "reaction_removed": "reactions:read",
		"pin_added": "pins:read", "pin_removed": "pins:read", "dnd_updated": "dnd:read", "emoji_changed": "emoji:read", "user_joined_team": "users:read"}[name]; ok {
		return of
	}
	if strings.HasPrefix(name, "shared_channel_invite_") {
		return "conversations.connect:read"
	}
	what := ":read"
	if name == "message_posted" {
		what = ":history"
	}
	return cmpOr(map[string]string{"private": "groups", "im": "im", "mpim": "mpim"}[kind], "channels") + what
}

func kindOf(happened map[string]any) string {
	kind, _ := happened["channel_type"].(string)
	return kind
}

// mayHear refuses a trigger of an event its app's bot hears nothing of.
func (w *web) mayHear(ctx context.Context, me caller, one heardBy, event appdoc.TriggerEvent) error {
	needed := []string{}
	for _, id := range event.Channels {
		channel, err := me.data.ConversationByID(ctx, one.installation.BotUser, me.workspace, id)
		if err != nil || !channel.IsMember && channel.Kind != "public" {
			return slackapi.Refuse("channel_not_found")
		}
		needed = append(needed, triggerScope(event.Of(), channel.Kind))
	}
	if len(event.Channels) == 0 {
		// Anywhere the bot is: by the scope of one kind at least.
		for _, kind := range []string{"public", "private", "im", "mpim"} {
			scope := triggerScope(event.Of(), kind)
			if slices.Contains(one.installation.BotScopes, scope) {
				return nil
			}
			needed = append(needed, scope)
		}
	}
	for _, scope := range needed {
		if !slices.Contains(one.installation.BotScopes, scope) {
			return &slackapi.Error{Code: "missing_scope", Needed: scope, Provided: strings.Join(one.installation.BotScopes, ",")}
		}
	}
	return nil
}

// fits says whether a trigger is for what happened: in one of its channels,
// with its filter's leave.
func (of eventTrigger) fits(channel string, happened map[string]any) bool {
	event := of.trigger.Event
	if len(event.Channels) > 0 && !slices.Contains(event.Channels, channel) {
		return false
	}
	if said, ok := happened["metadata"].(map[string]any); event.Metadata != "" && (!ok || said["event_type"] != event.Metadata) {
		return false
	}
	return event.Filter.Passes(func(name string) any {
		return appdoc.Within(map[string]any{"data": happened}, strings.Split(name, "."))
	})
}

// triggerData is what happened as a trigger tells its workflow of it
// ({{data.…}}), under the manifest's names.
func triggerData(ctx context.Context, data *store.Store, one heardBy, event realtime.Event, channel string) map[string]any {
	plain := map[string]any{}
	if raw, err := json.Marshal(event); err != nil || json.Unmarshal(raw, &plain) != nil {
		return plain
	}
	told := map[string]any{"event_timestamp": plain["event_ts"]}
	put := func(name string, value any) {
		if value != nil && value != "" {
			told[name] = value
		}
	}
	put("channel_id", channel)
	if channel != "" {
		if pk, err := data.ConversationPK(ctx, channel); err == nil {
			if here, err := data.ChannelByPK(ctx, 0, pk); err == nil {
				put("channel_name", here.Name)
				put("channel_type", map[string]string{"public": "public", "private": "private", "im": "im", "mpim": "mpim"}[here.Kind])
			}
		}
	}
	for to, from := range map[string]string{"user_id": "user", "text": "text", "thread_ts": "thread_ts", "reaction": "reaction", "item_user": "item_user", "inviter_id": "inviter",
		"dnd_status": "dnd_status", "subtype": "subtype", "name": "name", "names": "names", "value": "value", "new_name": "new_name", "old_name": "old_name", "metadata": "metadata",
		"app_id": "app_id", "invite": "invite", "accepting_user": "accepting_user", "approving_user": "approving_user", "declining_user": "declining_user",
		"connected_team_id": "connected_team_id", "disconnected_team_id": "previously_connected_team_id", "is_ext_shared": "is_ext_shared"} {
		put(to, plain[from])
	}
	if person, ok := plain["user"].(map[string]any); ok {
		// Someone new of the workspace comes whole, but for their address
		// where the bot may not read addresses.
		person = personTold(person, one.installation.BotScopes)
		put("user", person)
		put("user_id", person["id"])
	}
	if made, ok := plain["channel"].(map[string]any); ok && plain["type"] == "channel_created" {
		put("creator_id", made["creator"])
		put("created", made["created"])
		delete(told, "user_id")
	}
	at := plain["ts"]
	if item, ok := plain["item"].(map[string]any); ok {
		at = item["ts"]
	} else if said, ok := plain["message_ts"]; ok {
		at = said
	}
	if ts := appdoc.Written(at); ts != "" && channel != "" {
		put("message_ts", ts)
		put("message_context", map[string]any{"message_ts": ts, "channel_id": channel})
	}
	return told
}

// triggerGives are the values a trigger has for its workflow's inputs, by the
// names they go by, and what each is.
func triggerGives(trigger appdoc.Trigger) map[string]string {
	const user, channel, at = "slack#/types/user_id", "slack#/types/channel_id", "slack#/types/timestamp"
	gives := map[string]string{"event_timestamp": at}
	put := func(kind string, names ...string) {
		for _, name := range names {
			gives["data."+name] = kind
		}
	}
	switch trigger.Type {
	case appdoc.TriggerLink:
		put(user, "user_id")
		put(channel, "channel_id")
		put("string", "location")
		put("slack#/types/interactivity", "interactivity")
	case appdoc.TriggerSchedule:
		put(user, "user_id")
	case appdoc.TriggerOnEvent:
		put("string", "event_type")
		switch of := trigger.Event.Of(); {
		case of == "emoji_changed":
			put("string", "subtype", "name", "names", "value", "new_name", "old_name")
		case of == "dnd_updated":
			put(user, "user_id")
			put("object", "dnd_status")
		case of == "user_joined_team":
			put("object", "user")
		case of == "channel_created":
			put(user, "creator_id")
			put(channel, "channel_id")
			put("string", "channel_name", "channel_type")
		default:
			put(user, "user_id")
			put(channel, "channel_id")
			put("string", "channel_name", "channel_type")
			for events, names := range map[string][]string{"message_posted app_mentioned": {"text", "message_ts", "thread_ts"}, "reaction_added reaction_removed": {"reaction", "message_ts", "item_user"},
				"pin_added pin_removed message_metadata_posted": {"message_ts"}, "user_joined_channel": {"inviter_id"}} {
				if slices.Contains(strings.Fields(events), of) {
					put("string", names...)
				}
			}
			if of == "message_metadata_posted" {
				put("object", "metadata")
			}
		}
	}
	return gives
}
