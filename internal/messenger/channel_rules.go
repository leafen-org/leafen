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
// the tabs in a channel, whether guests come into it, and what its members do
// there themselves.

// whoKinds are the kinds of people a rule may name.
var whoKinds = []string{"admin", "org_admin", "ra", "everyone"}

// readWho reads who a rule lets: the Web API's object, or its words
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
		if err := w.readAlone(ctx, me, channel); err != nil {
			return err
		}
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

// readAlone refuses what would be written in a direct message with someone
// whose account is out of use: it stays to be read, and is nowhere to write
// — answered as their ID is where a message names it for its place.
func (w *web) readAlone(ctx context.Context, me caller, channel store.Channel) error {
	if channel.Kind != "im" || len(channel.Others) == 0 {
		return nil
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, channel.Others)
	if err != nil {
		return err
	}
	for _, person := range people {
		if outOfUse(person) {
			return slackapi.Refuse("channel_not_found")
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

// memberActs are what a channel's members do themselves, by the names of their
// rules: archiving it, inviting people of other organizations, adding and
// taking off its workflows, and saying what it is for and about.
var memberActs = []string{"can_archive", "can_invite_external", "can_manage_workflows", "can_set_purpose", "can_set_topic"}

// mayAct says whether someone does one of the things a channel's rules may
// leave to those who manage it — changing its tabs (can_change_tabs) and
// memberActs — : anyone in it, or who manages it alone where its rule says so.
// Every method doing one asks here, and the screens, to offer it.
func (w *web) mayAct(ctx context.Context, me caller, channel store.Channel, act string) (bool, error) {
	if me.itself || channel.Kind != "public" && channel.Kind != "private" {
		return true, nil
	}
	rules, err := me.data.RulesOfChannel(ctx, channel.PK)
	if err != nil {
		return false, err
	}
	if rule := *rules.Of(act); rule == nil || rule.Enabled {
		return true, nil
	}
	return w.mayManage(ctx, me, channel)
}

// refuseAct refuses one of those to who may not (mayAct).
func (w *web) refuseAct(ctx context.Context, me caller, channel store.Channel, act string) error {
	may, err := w.mayAct(ctx, me, channel, act)
	if err == nil && !may {
		err = slackapi.Refuse("restricted_action")
	}
	return err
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
		return slackapi.Answer(conversationsRulesAnswer{MayPost: true, MayThread: true, MayChangeTabs: true}), nil
	}
	rules, err := w.rulesObject(ctx, me, channel)
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(rules), nil
}

// prefsObject is a channel's rules as the Web API's prefs say them.
func prefsObject(rules store.ChannelRules) conversationPrefsWire {
	who := func(one *store.Who) *conversationRestrictedWire {
		if one == nil {
			return nil
		}
		return &conversationRestrictedWire{Type: one.Type, User: one.User, Subteam: one.Subteam}
	}
	on := func(one *store.Switch) *conversationSwitchWire {
		if one == nil {
			return nil
		}
		return &conversationSwitchWire{Enabled: one.Enabled}
	}
	return conversationPrefsWire{WhoCanPost: who(rules.Post), CanThread: who(rules.Thread), CanHuddle: on(rules.Huddle), EnableAtHere: on(rules.Here),
		EnableAtChannel: on(rules.Channel), CanChangeTabs: on(rules.Tabs), GuestAccess: on(rules.Guests), AutomatedMessages: on(rules.Automated),
		CanArchive: on(rules.Archive), CanInviteExternal: on(rules.External), CanManageWorkflows: on(rules.Workflows),
		CanSetPurpose: on(rules.Purpose), CanSetTopic: on(rules.Topic)}
}

// channelPrefs is a channel's rules as its manager reads them.
func (w *web) channelPrefs(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, channel, err := w.manageable(ctx, call)
	if err != nil {
		return nil, err
	}
	rules, err := me.data.RulesOfChannel(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(conversationPrefsAnswer{Prefs: prefsObject(rules)}), nil
}

// rulesObject is a channel's rules as the Web API's prefs say them, with what
// the caller may do by them.
func (w *web) rulesObject(ctx context.Context, me caller, channel store.Channel) (conversationsRulesAnswer, error) {
	answer := conversationsRulesAnswer{}
	rules, err := me.data.RulesOfChannel(ctx, channel.PK)
	if err != nil {
		return answer, err
	}
	post, err := w.among(ctx, me, rules.Post)
	if err != nil {
		return answer, err
	}
	thread, err := w.among(ctx, me, rules.Thread)
	if err != nil {
		return answer, err
	}
	tabs, err := w.mayAct(ctx, me, channel, "can_change_tabs")
	if err != nil {
		return answer, err
	}
	acts := map[string]bool{}
	for _, act := range memberActs {
		if acts[act], err = w.mayAct(ctx, me, channel, act); err != nil {
			return answer, err
		}
	}
	// Which calls on everyone they make there, for the box's list to say
	// the others are off (mayCall's one rule).
	calls := map[string]bool{}
	for _, call := range []string{"here", "channel", "everyone"} {
		if calls[call], err = w.mayCallOne(ctx, me, channel, call); err != nil {
			return answer, err
		}
	}
	return conversationsRulesAnswer{Prefs: prefsObject(rules), MayPost: post, MayThread: thread, MayChangeTabs: tabs, MayCall: calls, MayAct: acts}, nil
}
