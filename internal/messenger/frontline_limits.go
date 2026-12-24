package messenger

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// What a frontline member may do: they post, answer, upload and use what full
// members made in the channels an administrator put them in, join a huddle
// there, and write to the people they share a channel with — and nothing more.
// They make, join and leave no channel, add nobody to one and take nobody out,
// rename and archive none, begin no huddle (a channel's nor one with a person),
// call no @channel,
// @here or @everyone and no user group they aren't in (mayCall), write to
// nobody outside their channels, install and remove no app and let none act
// for them, make no workflow, canvas or list, and take no part in another
// organization's channels (frontline_connect.go).
//
// One is a frontline member while their organization manages frontline
// access (store.IsFrontline); with it off they are as everyone is. This is
// the one place that decides it for the methods that alone do these things
// (frontlineGuarded); where more ways come to one, it is asked where the
// doing is (frontlineKept): a channel joined, a huddle begun, everyone
// called. The screens ask it of the reader's own preferences (frontline) to
// offer none of it.

// frontlineNot are the methods a frontline member is refused, by the error
// each answers — the one a guest gets of it.
var frontlineNot = map[string]string{
	"restricted_action": `conversations.create conversations.archive conversations.unarchive conversations.kick conversations.mpimToPrivate
		agents.conversations.create workflows.create workflows.update workflows.delete workflows.duplicate workflows.publish
		workflows.unpublish workflows.setPhoto workflows.triggers.create workflows.triggers.update workflows.triggers.delete
		workflows.triggers.permissions.add workflows.triggers.permissions.remove workflows.triggers.permissions.set
		apps.install apps.remove apps.uninstall apps.developerInstall apps.managedInstall
		canvases.create canvases.copy conversations.canvases.create canvases.setTemplate slackLists.create slackLists.import
		users.channelSections.share users.channelSections.shareLink`,
	"not_authorized": `conversations.rename`,
	"user_is_restricted": `conversations.leave conversations.invite oauth.v2.allow apps.auth.external.start apps.userConnection.connect
		conversations.acceptSharedInvite conversations.declineSharedInvite conversations.ignoreSharedInvite conversations.inviteShared
		conversations.inviteSharedDM conversations.inviteSharedLink conversations.disableSharedInviteLink users.blockedInviters.remove`,
}

// frontlineRules decide by a call's arguments whether a frontline member may
// make it.
var frontlineRules = map[string]func(w *web, ctx context.Context, me caller, call *slackapi.Call) error{
	// Direct messages and groups only with people they share a channel with,
	// as a guest of many channels opens them.
	"conversations.open": func(w *web, ctx context.Context, me caller, call *slackapi.Call) error {
		return w.guestOpens(ctx, me, false, call)
	},
	// No channel joined, as a guest joins none — one they can't even see
	// (they read their own channels alone) answers so too, not as missing;
	// one they are in already answers as it does for anyone.
	"conversations.join": func(w *web, ctx context.Context, me caller, call *slackapi.Call) error {
		channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, arg(call, "channel"))
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
		if err != nil || !channel.IsMember {
			return slackapi.Refuse("user_is_restricted")
		}
		return nil
	},
}

// frontlineGuarded puts the frontline members' rule in front of each method
// it decides.
func (w *web) frontlineGuarded(api *slackapi.API) {
	rules := map[string]func(*web, context.Context, caller, *slackapi.Call) error{}
	for code, names := range frontlineNot {
		refusal := slackapi.Refuse(code)
		for _, name := range strings.Fields(names) {
			rules[name] = func(*web, context.Context, caller, *slackapi.Call) error { return refusal }
		}
	}
	for name, rule := range frontlineRules {
		rules[name] = rule
	}
	for name, rule := range rules {
		if !api.Personal(name) {
			continue
		}
		api.Around(name, func(ctx context.Context, call *slackapi.Call) (slackapi.Result, bool, error) {
			me, role, err := w.roleCalling(ctx, call)
			if err != nil || role == "" {
				return nil, err != nil, err
			}
			if frontline, err := me.data.IsFrontline(ctx, me.workspace.Org, me.user.PK); err != nil || !frontline {
				return nil, err != nil, err
			}
			err = rule(w, ctx, me, call)
			return nil, err != nil, err
		})
	}
}

// isFrontline says whether the caller is a frontline member now: an app's
// bot, another server's person and the messenger's own steps are none.
func (w *web) isFrontline(ctx context.Context, me caller) (bool, error) {
	if me.bot != "" || me.remote != "" || me.itself || me.user.PK == 0 {
		return false, nil
	}
	return me.data.IsFrontline(ctx, me.workspace.Org, me.user.PK)
}

// frontlineKept refuses a frontline member, where the doing is, what they
// may not do (code: the error the Web API's method answers).
func (w *web) frontlineKept(ctx context.Context, me caller, code string) error {
	frontline, err := w.isFrontline(ctx, me)
	if err == nil && frontline {
		err = slackapi.Refuse(code)
	}
	return err
}

// callsGroup finds a user group called on in a message's text, its ID.
var callsGroup = regexp.MustCompile(`<!subteam\^([^>|]+)(?:\|[^>]*)?>`)

// frontlineCalls refuses a frontline member's @channel, @here and
// @everyone, and a user group they aren't in called on.
func (w *web) frontlineCalls(ctx context.Context, me caller, text string) error {
	everyone, groups := callsEveryone.MatchString(text), callsGroup.FindAllStringSubmatch(text, -1)
	if !everyone && len(groups) == 0 {
		return nil
	}
	if frontline, err := w.isFrontline(ctx, me); err != nil || !frontline {
		return err
	}
	if everyone {
		return slackapi.Refuse("restricted_action")
	}
	for _, group := range groups {
		in, err := me.data.InAnyUsergroup(ctx, me.workspace.Org, me.user.PK, []string{group[1]})
		if err != nil {
			return err
		} else if !in {
			return slackapi.Refuse("restricted_action")
		}
	}
	return nil
}

// frontlinePref is the reader's own preference that says they are a
// frontline member, for their screens: theirs to read, no one's to set.
const frontlinePref = "frontline"

// frontlineTold tells people's screens whether they are frontline members
// now.
func (w *web) frontlineTold(ctx context.Context, me caller, users ...int64) {
	accounts, err := me.data.AccountsOf(ctx, users)
	if err != nil {
		return
	}
	for _, user := range users {
		frontline, err := me.data.IsFrontline(ctx, me.workspace.Org, user)
		if err != nil || accounts[user] == "" {
			continue
		}
		w.live.Send([]string{accounts[user]}, prefChanged(frontlinePref, strconv.FormatBool(frontline)))
	}
}
