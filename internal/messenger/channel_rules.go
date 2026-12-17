package messenger

import (
	"context"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Who may post, answer in threads, call everyone and begin a huddle in a
// channel, as Slack's channel settings have them.

// among says whether a rule lets someone.
func (w *web) among(ctx context.Context, me caller, who *store.Who) (bool, error) {
	if who == nil || slices.Contains(who.User, me.user.ID) {
		return true, nil
	}
	person, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err != nil {
		return false, err
	}
	switch {
	case isAdmin(person.Role) && (slices.Contains(who.Type, "admin") || slices.Contains(who.Type, "org_admin")):
		return true, nil
	case slices.Contains(who.Type, "ra") && (isAdmin(person.Role) || person.Role == "member"), slices.Contains(who.Type, "everyone"):
		return true, nil
	}
	if len(who.Subteam) == 0 {
		return false, nil
	}
	groups, err := me.data.Usergroups(ctx, me.workspace.Org, false)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(groups, func(group store.Usergroup) bool {
		return slices.Contains(who.Subteam, group.ID) && slices.Contains(group.Users, me.user.ID)
	}), nil
}

// mayPost refuses a message a channel's rules keep its writer from: in the
// channel itself, in a thread, or calling everyone there. What the
// messenger itself says goes everywhere.
func (w *web) mayPost(ctx context.Context, me caller, channel store.Channel, thread, broadcast bool, text string) error {
	if me.itself {
		return nil
	}
	if channel.Kind != "public" && channel.Kind != "private" {
		return w.unpartedIn(ctx, me, channel, "")
	}
	rules, err := me.data.RulesOfChannel(ctx, channel.PK)
	if err != nil {
		return err
	}
	if !thread || broadcast {
		if may, err := w.among(ctx, me, rules.Post); err != nil {
			return err
		} else if !may {
			if threads, err := w.among(ctx, me, rules.Thread); err == nil && threads {
				return slackapi.Refuse("restricted_action_thread_only_channel")
			}
			return slackapi.Refuse("restricted_action_read_only_channel")
		}
	}
	if thread {
		// One who may post may answer too, unless threads have a rule of
		// their own.
		rule := rules.Thread
		if may, err := w.among(ctx, me, rule); err != nil {
			return err
		} else if !may {
			return slackapi.Refuse("restricted_action_non_threadable_channel")
		}
	}
	for word, on := range map[string]*store.Switch{"<!here": rules.Here, "<!channel": rules.Channel, "<!everyone": rules.Channel} {
		if on != nil && !on.Enabled && strings.Contains(text, word) {
			return slackapi.Refuse("restricted_action")
		}
	}
	return nil
}

// rulesObject is a channel's rules as Slack's prefs say them, with what the
// caller may do by them.
func (w *web) rulesObject(ctx context.Context, me caller, channel store.Channel) (map[string]any, error) {
	rules, err := me.data.RulesOfChannel(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	post, err := w.among(ctx, me, rules.Post)
	if err != nil {
		return nil, err
	}
	thread, err := w.among(ctx, me, rules.Thread)
	if err != nil {
		return nil, err
	}
	return map[string]any{"prefs": rules, "may_post": post, "may_thread": thread}, nil
}
