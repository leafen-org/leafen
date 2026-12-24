package messenger

import (
	"context"
	"slices"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// tellLateMentions tells the apps whose bots someone added to a channel of the
// message that named them there (its ts): named where they weren't, they didn't
// hear of it. Only its own writer, adding them for it, has them told, and only
// of the mention itself.
func (w *web) tellLateMentions(ctx context.Context, me caller, channel store.Channel, added []store.Person, at string) {
	ts, ok := store.ParseTS(at)
	if !ok || me.app != "" {
		return
	}
	message, err := me.data.Message(ctx, channel.PK, ts)
	if err != nil || message.Deleted || message.User != me.user.PK || message.Subtype != "" {
		return
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, usersOf([]store.Stored{message}))
	if err != nil {
		return
	}
	installed, err := w.apps.installed(ctx)
	if err != nil {
		return
	}
	event := slackapi.Fields(messageRecord(message, people, me.workspace.ID))
	event["channel"], event["event_ts"] = channel.ID, event["ts"]
	for _, one := range installed {
		if one.installation.BotUser == 0 || !slices.ContainsFunc(added, func(person store.Person) bool { return person.PK == one.installation.BotUser }) {
			continue
		}
		if asBot, _ := one.manifest.Hears("app_mention"); !asBot || !slices.Contains(one.installation.BotScopes, eventScopes["app_mention"]) {
			continue
		}
		if told := worded("app_mention", event, one.bot.ID); told != nil {
			w.apps.tell(ctx, one, told, one.bot.ID, true)
		}
	}
}
