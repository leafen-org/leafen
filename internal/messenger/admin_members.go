package messenger

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Looking after a workspace's members: who they are, what each may be — owner,
// administrator, member, guest — and taking one out, or having them back. Their
// account is the server's; here only their place in the workspace changes.

func cursorWords(next int64) string {
	if next == 0 {
		return ""
	}
	return strconv.FormatInt(next, 10)
}

func (w *web) adminUsers(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminIn(ctx, call)
	if err != nil {
		return nil, err
	}
	members, err := me.data.Members(ctx, me.workspace)
	if err != nil {
		return nil, err
	}
	frontline, err := me.data.Frontline(ctx, me.workspace.Org)
	if err != nil {
		return nil, err
	}
	// How each signs in, as the member table's column says it.
	ways, err := w.signInWays(ctx, members)
	if err != nil {
		return nil, err
	}
	users := []map[string]any{}
	for _, one := range members {
		kept, marked := frontline[one.PK]
		way := ways[one.AccountID]
		users = append(users, map[string]any{"id": one.ID, "email": one.Profile.Email, "username": one.DisplayName, "full_name": one.RealName, "role": one.Role, "has_2fa": way == account.SignInTwoFactor, "sign_in": way,
			"is_admin": isAdmin(one.Role), "is_owner": one.Role == "owner" || one.Role == "primary_owner", "is_primary_owner": one.Role == "primary_owner",
			"is_restricted": one.Role == "multi_channel_guest" || one.Role == "single_channel_guest", "is_ultra_restricted": one.Role == "single_channel_guest",
			"is_bot": false, "is_active": !one.Deactivated, "date_created": one.JoinedAt, "deactivated_ts": one.LeftAt, "expiration_ts": one.ExpiresAt, "workspaces": []string{me.workspace.ID},
			"is_frontline": marked, "access_paused_ts": kept.PausedAt, "is_invited_user": one.Invited, "invite_id": one.Invite})
	}
	return slackapi.Result{"users": users, "response_metadata": map[string]any{"next_cursor": ""}}, nil
}

// signInWays is how each of these members signs in, by their account, as the
// server says it (account.Checks.SignInWays).
func (w *web) signInWays(ctx context.Context, members []store.Member) (map[string]account.SignInWay, error) {
	if w.checks.SignInWays == nil {
		return nil, nil
	}
	accounts := make([]string, 0, len(members))
	for _, one := range members {
		if one.AccountID != "" {
			accounts = append(accounts, one.AccountID)
		}
	}
	return w.checks.SignInWays(ctx, accounts)
}

// above says how much of a workspace a role looks after: whoever changes
// another's place is above what they were and what they become: administrators
// change members, and owners administrators.
func above(role string) int {
	switch role {
	case "primary_owner":
		return 3
	case "owner":
		return 2
	case "admin":
		return 1
	}
	return 0
}

// rank is how much of their workspace a caller looks after (above): an
// administrator of the organization looks after each of its workspaces, in it
// or not (its owners as owners).
func (w *web) rank(ctx context.Context, me caller) (int, error) {
	self, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err != nil {
		return 0, err
	}
	org, err := me.data.OrgRole(ctx, me.workspace.Org, me.user.PK)
	if err != nil {
		return 0, err
	}
	if org == "primary_owner" {
		org = "owner"
	}
	return max(above(self.Role), above(org)), nil
}

// membered is the member a call names (user_id), as someone who may make them
// something else.
func (w *web) membered(ctx context.Context, call *slackapi.Call, to string) (caller, store.Person, error) {
	me, err := w.adminIn(ctx, call)
	if err != nil {
		return me, store.Person{}, err
	}
	mine, err := w.rank(ctx, me)
	if err != nil {
		return me, store.Person{}, err
	}
	person, err := me.data.PersonByID(ctx, me.workspace, arg(call, "user_id"))
	if err != nil || person.Role == "" {
		return me, person, errors.Join(found(err, "user_not_found"), slackapi.Refuse("user_not_found"))
	}
	switch {
	case person.PK == me.user.PK:
		return me, person, slackapi.Refuse("cannot_be_self")
	case person.Role == "primary_owner":
		return me, person, slackapi.Refuse("cannot_be_primary_owner")
	case above(person.Role) > mine, above(to) > mine, mine < 2 && (above(person.Role) > 0 || above(to) > 0):
		return me, person, slackapi.Refuse("cannot_be_changed")
	}
	return me, person, nil
}

// placed keeps a member's new place and has every screen know it.
func (w *web) placed(ctx context.Context, me caller, person store.Person, action string, change func(*store.Writer) error, details map[string]any) error {
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := change(writer); err != nil {
			return err
		}
		return w.audit(writer, me, action, userEntity(person), details)
	}); err != nil {
		return err
	}
	return w.placeChanged(ctx, me, person)
}

// placeChanged has every screen know a member's new place; person is as they
// were before it.
func (w *web) placeChanged(ctx context.Context, me caller, person store.Person) error {
	w.people.forget(person.AccountID)
	w.canvases.recheckPerson(person.PK)
	w.live.Send([]string{person.AccountID}, workspaceChanged(workspaceChangedEventWire{}))
	// @admins and @owners follow the roles.
	if err := w.syncRoleGroups(ctx, me); err != nil {
		return err
	}
	now, err := w.personChanged(ctx, me, person.PK)
	if err == nil && guestStatus(person) != guestStatus(now) && (isGuest(person.Role) || isGuest(now.Role)) {
		at := store.TS(w.now().UnixMicro())
		w.sendPersonToOrg(ctx, me, now.PK, userEvent(userEventWire{Type: userGuestStatusChangedEvent, User: userRecord(me.workspace, now), CacheTS: w.now().Unix(), EventTS: at}))
	}
	return err
}

// guestStatus is what Slack's user_guest_status_changed tells a change of: a
// member, a guest of many channels or of one, and a guest deactivated.
func guestStatus(person store.Person) string {
	return person.Role + map[bool]string{true: " deactivated"}[person.Deactivated]
}

func isGuest(role string) bool {
	return role == "multi_channel_guest" || role == "single_channel_guest"
}

func (w *web) roleSet(role string) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, person, err := w.membered(ctx, call, role)
		if err != nil {
			return nil, err
		}
		return slackapi.Result{}, w.placed(ctx, me, person, "role_change_to_"+map[string]string{"owner": "owner", "admin": "admin", "member": "user"}[role], func(writer *store.Writer) error {
			return errors.Join(writer.SetRole(me.workspace, person.PK, role, 0), writer.InviteAs(person.PK, role, 0, nil))
		}, map[string]any{"previous_role": person.Role})
	}
}

// guestSet makes a member a guest of some channels alone (channel_ids), of
// one of them with is_ultra_restricted, until a time when one is given.
func (w *web) guestSet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, person, err := w.membered(ctx, call, "member")
	if err != nil {
		return nil, err
	}
	role := "multi_channel_guest"
	if flag(call, "is_ultra_restricted") {
		role = "single_channel_guest"
	}
	given, err := names(call, "channel_ids")
	if err != nil {
		return nil, err
	}
	channels := []int64{}
	for _, id := range given {
		channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id)
		if err != nil || channel.Kind != "public" && (channel.Kind != "private" || !channel.IsMember) {
			return nil, errors.Join(found(err, "channel_not_found"), slackapi.Refuse("channel_not_found"))
		}
		channels = append(channels, channel.PK)
	}
	if len(channels) == 0 || role == "single_channel_guest" && len(channels) > 1 {
		return nil, slackapi.Refuse("channels_required")
	}
	expires, err := number(call, "expiration_ts", 0)
	if err != nil || expires != 0 && int64(expires) <= w.now().Unix() {
		return nil, slackapi.Refuse("invalid_expiration")
	}
	return slackapi.Result{}, w.placed(ctx, me, person, "role_change_to_guest", func(writer *store.Writer) error {
		if err := writer.SetRole(me.workspace, person.PK, role, int64(expires)); err != nil {
			return err
		}
		if err := errors.Join(writer.KeepOnly(person.PK, me.workspace.Org, channels), writer.InviteAs(person.PK, role, int64(expires), channels)); err != nil {
			return err
		}
		for _, channel := range channels {
			// One there already stays a guest there only where guests may be.
			if kept, err := writer.KeepsGuestsOut(channel); err != nil || kept {
				return errors.Join(err, restrictedRefusal(store.ErrRestricted))
			}
			if member, err := writer.IsMember(channel, person.PK); err != nil || member {
				if err != nil {
					return err
				}
				continue
			}
			if err := writer.Join(channel, person.PK, w.now()); err != nil {
				return restrictedRefusal(err)
			}
		}
		return nil
	}, map[string]any{"previous_role": person.Role})
}

// guestUntil says until when a guest stays, 0 for good.
func (w *web) guestUntil(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, person, err := w.membered(ctx, call, "member")
	if err != nil {
		return nil, err
	}
	expires, err := number(call, "expiration_ts", 0)
	if err != nil || expires != 0 && int64(expires) <= w.now().Unix() {
		return nil, slackapi.Refuse("invalid_expiration")
	}
	if person.Role != "multi_channel_guest" && person.Role != "single_channel_guest" {
		return nil, slackapi.Refuse("user_must_be_guest")
	}
	return slackapi.Result{}, w.placed(ctx, me, person, "guest_expiration_set", func(writer *store.Writer) error {
		return errors.Join(writer.SetRole(me.workspace, person.PK, person.Role, int64(expires)), writer.InviteAs(person.PK, person.Role, int64(expires), nil))
	}, map[string]any{"expiration_ts": expires})
}

// memberEnds takes a member out of the workspace: they read and write
// nothing here, and what they wrote stays; back, they are as they were.
func (w *web) memberEnds(back bool) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, person, err := w.membered(ctx, call, "member")
		if err != nil {
			return nil, err
		}
		// Someone who hasn't come yet goes with their invitation, which would
		// let them in all the same.
		if person.Invited && !back {
			invite, err := me.data.InviteFor(ctx, person.PK)
			if err != nil {
				return nil, found(err, "user_not_found")
			}
			return slackapi.Result{}, w.withdraw(ctx, me, invite)
		}
		action := "user_deactivated"
		if back {
			action = "user_reactivated"
		}
		if err := w.placed(ctx, me, person, action, func(writer *store.Writer) error { return writer.EndMember(me.workspace.ID, person.PK, w.now(), back) }, nil); err != nil {
			return nil, err
		}
		if !back {
			w.live.Drop(person.AccountID)
		}
		return slackapi.Result{}, nil
	}
}

// guestsDue takes out the guests whose time is over.
func (w *web) guestsDue(ctx context.Context) {
	data := w.service.Data()
	if data == nil {
		return
	}
	guests, err := data.ExpiredGuests(ctx, w.now())
	if err != nil || len(guests) == 0 {
		return
	}
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		return
	}
	for user, workspace := range guests {
		var before store.Person
		at := slices.IndexFunc(workspaces, func(one store.Workspace) bool { return one.ID == workspace })
		if at >= 0 {
			if people, err := data.PeopleByPK(ctx, workspaces[at], []int64{user}); err == nil {
				before = people[user]
			}
		}
		// One who never came goes with their invitation (memberEnds).
		if before.Invited {
			if invite, err := data.InviteFor(ctx, user); err == nil {
				_ = w.withdraw(ctx, caller{data: data, workspace: workspaces[at]}, invite)
			}
			continue
		}
		if data.Write(ctx, func(writer *store.Writer) error { return writer.EndMember(workspace, user, w.now(), false) }) != nil {
			continue
		}
		if accounts, err := data.AccountsOf(ctx, []int64{user}); err == nil {
			w.people.forget(accounts[user])
			w.live.Drop(accounts[user])
		}
		// The organization's screens and apps hear of it, as of a guest an
		// administrator deactivated.
		if at >= 0 && before.PK != 0 {
			me := caller{data: data, workspace: workspaces[at]}
			if now, err := w.personChanged(ctx, me, user); err == nil {
				w.sendPersonToOrg(ctx, me, now.PK, userEvent(userEventWire{Type: userGuestStatusChangedEvent, User: userRecord(me.workspace, now), CacheTS: w.now().Unix(),
					EventTS: store.TS(w.now().UnixMicro())}))
			}
		}
	}
}

// rulesEvery is how many of the schedule's turns (5 s) pass between keeping
// the workspaces' rules: an hour.
const rulesEvery = int(time.Hour / (5 * time.Second))
