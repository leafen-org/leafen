package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Who may post, answer in threads, call everyone, begin a huddle and change
// the tabs in a channel, and whether guests come into it, as Slack's channel
// settings have them.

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
	return me.data.InAnyUsergroup(ctx, me.workspace.Org, me.user.PK, who.Subteam)
}

// mayPost refuses a message a channel's rules keep its writer from: in the
// channel itself, or in a thread (calling everyone there is mayCall's).
// What the messenger itself says goes everywhere.
func (w *web) mayPost(ctx context.Context, me caller, channel store.Channel, thread, broadcast bool) error {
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
	return nil
}

// channelCalls refuses @here, @channel and @everyone in what is said in a
// channel whose rules don't allow them.
func (w *web) channelCalls(ctx context.Context, me caller, channel store.Channel, text string) error {
	if me.itself || channel.Kind != "public" && channel.Kind != "private" || !callsEveryone.MatchString(text) {
		return nil
	}
	rules, err := me.data.RulesOfChannel(ctx, channel.PK)
	if err != nil {
		return err
	}
	for word, on := range map[string]*store.Switch{"<!here": rules.Here, "<!channel": rules.Channel, "<!everyone": rules.Channel} {
		if on != nil && !on.Enabled && strings.Contains(text, word) {
			return slackapi.Refuse("restricted_action")
		}
	}
	return nil
}

// mayTab says whether someone adds, takes off, moves, shows and hides a
// channel's tabs: anyone in it, or who manages it alone where its rule says
// so (asked by tabChannel, and by the screens to offer it).
func (w *web) mayTab(ctx context.Context, me caller, channel store.Channel) (bool, error) {
	if me.itself || channel.Kind != "public" && channel.Kind != "private" {
		return true, nil
	}
	rules, err := me.data.RulesOfChannel(ctx, channel.PK)
	if err != nil || rules.Tabs == nil || rules.Tabs.Enabled {
		return err == nil, err
	}
	return w.mayManage(ctx, me, channel)
}

// guestsGo takes the guests of a channel out of it, as it lets none in any
// more: one who can't be taken out keeps none of the others there, and is
// said; kept from guests again, those left are taken out.
func (w *web) guestsGo(ctx context.Context, me caller, channel store.Channel) error {
	guests, err := me.data.GuestsIn(ctx, channel.PK)
	if err != nil || len(guests) == 0 {
		return err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, guests)
	if err != nil {
		return err
	}
	var failed []error
	for _, guest := range guests {
		failed = append(failed, w.takeOut(ctx, me, channel, people[guest]))
	}
	return errors.Join(failed...)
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
		return slackapi.Result{"prefs": map[string]any{}, "may_post": true, "may_thread": true, "may_change_tabs": true}, nil
	}
	return w.rulesObject(ctx, me, channel)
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
	tabs, err := w.mayTab(ctx, me, channel)
	if err != nil {
		return nil, err
	}
	// Which calls on everyone they make there, for the box's list to say
	// the others are off (mayCall's one rule).
	calls := map[string]bool{}
	for _, call := range []string{"here", "channel", "everyone"} {
		if calls[call], err = w.mayCallOne(ctx, me, channel, call); err != nil {
			return nil, err
		}
	}
	return map[string]any{"prefs": rules, "may_post": post, "may_thread": thread, "may_change_tabs": tabs, "may_call": calls}, nil
}
