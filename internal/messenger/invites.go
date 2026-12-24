package messenger

import (
	"context"
	"errors"
	"net/mail"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Invitations to a workspace: to addresses, by mail, with the channels they
// come into and as what (a member, or a guest of those channels alone), or a
// link for whoever it is handed to. Their links are the server's
// (account.Checks.InviteAddress), so someone new makes their account by one
// even where its sign-up is closed. The methods' names and shapes are ours, as
// the Web API has none.
func (w *web) registerInvites(api *slackapi.API) {
	api.Handle(usersInvitesSendMethod, changing(w.invitesSend))
	api.Handle(usersInvitesResendMethod, changing(w.invitesResend))
	api.Handle(usersInvitesListMethod, reading(w.invitesList))
	api.Handle(usersInvitesRevokeMethod, changing(w.invitesRevoke))
	api.Handle(usersInvitesRevokeAllMethod, changing(w.invitesRevokeAll))
	api.Handle(usersInvitesLinkMethod, changing(w.invitesLink))
	api.Handle(usersInvitesAccountsMethod, reading(w.invitesAccounts))
	w.registerInviteLinks(api)
}

const (
	// inviteLife is how long an invitation to an address works.
	inviteLife = 30 * 24 * time.Hour
	// inviteLinkLife is how long a workspace's link works.
	inviteLinkLife = 30 * 24 * time.Hour
	mostInvites    = 100
	// mostInviteWords is how much an inviter writes to whom they invite, which
	// the window counts down.
	mostInviteWords = 560
	inviteItem      = "i:"
)

// inviter is a call's caller as someone who may invite, with their role:
// anyone still in the workspace (guests never come this far — guests.go).
func (w *web) inviter(ctx context.Context, call *slackapi.Call) (caller, string, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return me, "", err
	}
	person, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err != nil {
		return me, "", err
	}
	if person.Role == "" {
		return me, "", slackapi.Refuse("user_is_restricted")
	}
	return me, person.Role, nil
}

func isAdmin(role string) bool {
	return role == "admin" || role == "owner" || role == "primary_owner"
}

// inviteObject is an invitation as the admin pages list it.
func inviteObject(invite store.Invite, people map[int64]store.Person, now time.Time) inviteWire {
	status := "pending"
	switch {
	case invite.AcceptedAt != 0:
		status = "accepted"
	case invite.RevokedAt != 0:
		status = "revoked"
	case !invite.Waits(now):
		status = "expired"
	}
	object := inviteWire{ID: invite.ID, Email: invite.Email, Type: invite.Role, Status: status, DateCreated: invite.CreatedAt, DateExpires: invite.ExpiresAt,
		DateAccepted: invite.AcceptedAt}
	if by, ok := people[invite.InvitedBy]; ok {
		object.InvitedBy = by.ID
	}
	if who, ok := people[invite.AcceptedBy]; ok {
		object.User = who.ID
	}
	// Until they come, as what it lets them in now.
	if stands, ok := people[invite.Invitee]; ok && (status == "pending" || status == "expired") {
		object.Type = comesAs(invite, stands.Role)
	}
	return object
}

// invitesSend invites each address of a call (emails): one that is a member
// already is said to be, one invited before is invited anew as it was.
func (w *web) invitesSend(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, role, err := w.inviter(ctx, call)
	if err != nil {
		return nil, err
	}
	return w.sendInvites(ctx, me, role, call)
}

// sendInvites invites a call's addresses into the caller's workspace, as
// someone of a role there.
func (w *web) sendInvites(ctx context.Context, me caller, role string, call *slackapi.Call) (slackapi.Result, error) {
	// Where only administrators invite, a member's are asked of them.
	set, err := rulesOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	asks := !isAdmin(role) && (set.Invites == "admins" || arg(call, "type") != "" && arg(call, "type") != "member")
	kind := arg(call, "type")
	if kind == "" {
		kind = "member"
	}
	if kind != "member" && kind != "multi_channel_guest" && kind != "single_channel_guest" {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	given, err := names(call, "channel_ids")
	if err != nil {
		return nil, err
	}
	channels := []int64{}
	for _, id := range given {
		channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id)
		if err != nil {
			return nil, found(err, "channel_not_found")
		}
		// One of another workspace than this one the invited don't come into.
		if channel.Kind != "public" && (channel.Kind != "private" || !channel.IsMember) || !slices.Contains(w.channelPlaces(ctx, me, channel), me.workspace.ID) {
			return nil, slackapi.Refuse("channel_not_found")
		}
		if kind != "member" {
			if rules, err := me.data.RulesOfChannel(ctx, channel.PK); err != nil || rules.Guests != nil {
				return nil, errors.Join(err, restrictedRefusal(store.ErrRestricted))
			}
		}
		channels = append(channels, channel.PK)
	}
	if kind != "member" {
		if len(channels) == 0 || kind == "single_channel_guest" && len(channels) > 1 {
			return nil, slackapi.Refuse("channels_required")
		}
	}
	message := arg(call, "message")
	if len([]rune(message)) > mostInviteWords {
		return nil, slackapi.Refuse("msg_too_long")
	}
	// Until when a guest stays one, as the window's "만료 날짜 설정" says.
	until, err := number(call, "guest_expiration_ts", 0)
	if err != nil || until < 0 || until != 0 && (kind == "member" || int64(until) <= w.now().Unix()) {
		return nil, slackapi.Refuse("invalid_expiration")
	}
	addresses, err := names(call, "emails")
	if err != nil {
		return nil, err
	}
	addresses = slices.DeleteFunc(addresses, func(one string) bool { return one == "" })
	if len(addresses) == 0 || len(addresses) > mostInvites {
		return nil, slackapi.Refuse("invalid_emails")
	}
	// As they are now: someone may have just been deactivated.
	members, err := me.data.People(ctx, me.workspace)
	if err != nil {
		return nil, err
	}
	results := []inviteSentWire{}
	for _, one := range addresses {
		results = append(results, inviteSentWire{Email: one})
		result := &results[len(results)-1]
		parsed, err := mail.ParseAddress(one)
		if err != nil || !strings.Contains(parsed.Address, "@") {
			result.Error = "invalid_email"
			continue
		}
		address := strings.ToLower(parsed.Address)
		if at := slices.IndexFunc(members, func(person store.Person) bool {
			return strings.EqualFold(person.Profile.Email, address) && person.Role != "" && !person.Invited
		}); at >= 0 {
			// One who was deactivated comes back by being activated.
			result.Error = "already_in_team"
			if members[at].Deactivated {
				result.Error = "user_disabled"
			}
			continue
		}
		invite, err := me.data.InviteTo(ctx, me.workspace.ID, address)
		if errors.Is(err, store.ErrNotFound) || err == nil && !invite.Waits(w.now()) {
			if invite.ID, err = ids.Named("I", 10); err != nil {
				return nil, err
			}
			invite.CreatedAt = w.now().Unix()
		} else if err != nil {
			return nil, err
		}
		before := invite
		invite.Workspace, invite.Email, invite.Role, invite.Channels, invite.Message = me.workspace.ID, address, kind, channels, message
		invite.InvitedBy, invite.ExpiresAt, invite.GuestUntil = me.user.PK, w.now().Add(inviteLife).Unix(), int64(until)
		if asks {
			if err := w.askInvite(ctx, me, invite); err != nil {
				return nil, err
			}
			result.OK, result.Requested = true, true
			continue
		}
		if err := w.inviteAs(ctx, me, before, &invite); err != nil {
			return nil, err
		}
		result.OK, result.ID = true, invite.ID
		if result.Mailed, result.Link, err = w.handInvite(ctx, me, invite); err != nil {
			return nil, err
		}
	}
	return slackapi.Answer(invitesSentAnswer{Invites: results}), nil
}

// mails says whether what the messenger mails goes out, as far as the
// server says.
func (w *web) mails(ctx context.Context) (bool, error) {
	w.service.mu.RLock()
	server := w.service.notices.server
	w.service.mu.RUnlock()
	// Before the server's delivery is up, an invitation waits for it.
	if server == nil {
		return true, nil
	}
	return server.Mails(ctx)
}

// handInvite gives whoever invited someone the invitation's link to hand
// over themselves, where the server mails nothing (mailed false), or mails it
// without its link, having no address others open it at (outsideOff,
// delivery.InvitationWay); no word of either where it went with its link.
func (w *web) handInvite(ctx context.Context, me caller, invite store.Invite) (mailed *bool, link string, err error) {
	mails, err := w.mails(ctx)
	if err != nil || mails && !w.outsideOff() {
		return nil, "", err
	}
	if link, err = w.service.inviteLink(ctx, me.data, invite); err != nil {
		return nil, "", err
	}
	return &mails, link, nil
}

// inviteGiven answers with an invitation given its whole time, and its link
// to hand over.
func (w *web) inviteGiven(ctx context.Context, me caller, invite store.Invite) (slackapi.Result, error) {
	mailed, link, err := w.handInvite(ctx, me, invite)
	return slackapi.Answer(inviteAnewAnswer{ID: invite.ID, DateExpires: invite.ExpiresAt, Mailed: mailed, Link: link}), err
}

// invite keeps an invitation to an address and has it mailed, where the
// server mails; anew says someone invited before is what it says now.
func (w *web) invite(ctx context.Context, me caller, invite store.Invite, anew bool) error {
	if w.checks.InviteAddress == nil {
		return slackapi.Refuse("service_unavailable")
	}
	// One invited by address is a person of the workspace until they come (invitees.go).
	made := invite.Email != "" && invite.Invitee == 0
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if made {
			person, err := writer.InvitedPerson(me.workspace, invite.Email, invite.Role, invite.Channels, w.now())
			if err != nil {
				return err
			}
			invite.Invitee = person.PK
		} else if anew {
			if err := writer.InvitedAnew(me.workspace, invite.Invitee, invite.Role, invite.Channels, w.now()); err != nil {
				return err
			}
		}
		return writer.KeepInvite(invite)
	}); err != nil {
		return err
	}
	w.invitesChanged(ctx, me)
	if made || anew {
		w.tellInvitee(ctx, me, invite.Invitee)
	}
	if mails, err := w.mails(ctx); err != nil || !mails {
		return err
	}
	w.service.mu.RLock()
	outbox := w.service.notices.mail
	w.service.mu.RUnlock()
	if outbox == nil {
		return slackapi.Refuse("service_unavailable")
	}
	now := w.now().UnixMilli()
	if err := outbox.Queue(ctx, nil, now, delivery.Queued{ID: inviteItem + invite.ID, Place: Name, Address: invite.Email, Due: now}); err != nil {
		return err
	}
	outbox.Wake()
	return nil
}

// inviteLink is an invitation's link, a path of the server's.
func (service *Service) inviteLink(ctx context.Context, data *store.Store, invite store.Invite) (string, error) {
	service.mu.RLock()
	make := service.inviteAddress
	service.mu.RUnlock()
	if make == nil {
		return "", slackapi.Refuse("service_unavailable")
	}
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		return "", err
	}
	place := store.Workspace{ID: invite.Workspace}
	for _, workspace := range workspaces {
		if workspace.ID == invite.Workspace {
			place = workspace
		}
	}
	accounts, err := data.AccountsOf(ctx, []int64{invite.InvitedBy})
	if err != nil {
		return "", err
	}
	owner, err := invitesAsOwner(ctx, data, place, invite.InvitedBy)
	if err != nil {
		return "", err
	}
	// A link set to never run out works as long as the server's links may.
	lifetime := endlessInvite
	if invite.ExpiresAt != 0 {
		lifetime = time.Until(time.Unix(invite.ExpiresAt, 0))
	}
	return make(ctx, account.AddressInvitation{Service: Name, ID: invite.ID, Email: invite.Email, By: accounts[invite.InvitedBy], ByOwner: owner,
		To: place.Name, Next: Prefix, Lifetime: lifetime})
}

// invitesAsOwner says whether someone lets people into a workspace as one
// who runs it — an administrator or owner of it or of its organization,
// whose invitations nobody approves —, so their invitations' mail goes at
// an owner's pace, as the server's own workspace owners' does. A member's,
// and one a member asked for that an administrator let go, go at anyone's.
func invitesAsOwner(ctx context.Context, data *store.Store, place store.Workspace, user int64) (bool, error) {
	people, err := data.PeopleByPK(ctx, place, []int64{user})
	if err != nil || isAdmin(people[user].Role) {
		return err == nil, err
	}
	role, err := data.OrgRole(ctx, place.Org, user)
	return isAdmin(role), err
}

// endlessInvite is the server link's life for an invitation with no end of
// its own: the messenger's (Waits) ends it, when it is turned off.
const endlessInvite = 100 * 365 * 24 * time.Hour

// ownInvite is the invitation a call names, refused to whoever neither sent
// it nor is an admin.
func (w *web) ownInvite(ctx context.Context, call *slackapi.Call) (caller, store.Invite, error) {
	me, role, err := w.inviter(ctx, call)
	if err != nil {
		return me, store.Invite{}, err
	}
	invite, err := me.data.InviteByID(ctx, arg(call, "invite_id"))
	if err == nil && (invite.Workspace != me.workspace.ID || invite.InvitedBy != me.user.PK && !isAdmin(role)) {
		err = store.ErrNotFound
	}
	return me, invite, found(err, "invite_not_found")
}

// invitesResend mails an invitation once more: as a new one, as the server
// mails each only once.
func (w *web) invitesResend(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, invite, err := w.ownInvite(ctx, call)
	if err != nil {
		return nil, err
	}
	if invite.Email == "" || invite.AcceptedAt != 0 || invite.RevokedAt != 0 {
		return nil, slackapi.Refuse("invite_not_found")
	}
	return w.inviteAnew(ctx, me, invite)
}

// inviteAnew puts another invitation in place of one, its whole time before
// it, and has it go out.
func (w *web) inviteAnew(ctx context.Context, me caller, invite store.Invite) (slackapi.Result, error) {
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.EndInvite(invite.ID, w.now()) }); err != nil {
		return nil, err
	}
	var err error
	if invite.ID, err = ids.Named("I", 10); err != nil {
		return nil, err
	}
	invite.CreatedAt, invite.ExpiresAt = w.now().Unix(), w.now().Add(inviteLife).Unix()
	if err := w.invite(ctx, me, invite, false); err != nil {
		return nil, err
	}
	return w.inviteGiven(ctx, me, invite)
}

func (w *web) invitesRevoke(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, invite, err := w.ownInvite(ctx, call)
	if err != nil {
		return nil, err
	}
	return slackapi.Result{}, w.withdraw(ctx, me, invite)
}

// withdraw takes an invitation back, and the person it stood for with it.
func (w *web) withdraw(ctx context.Context, me caller, invite store.Invite) error {
	drop := invite.Invitee != 0 && invite.AcceptedAt == 0
	left := []int64{}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		err := writer.EndInvite(invite.ID, w.now())
		if err == nil && drop {
			left, err = writer.DropInvitee(invite.Invitee)
		}
		return err
	}); err != nil {
		return err
	}
	w.invitesChanged(ctx, me)
	if drop {
		w.tellInviteesGone(ctx, me, []int64{invite.Invitee}, left)
	}
	return nil
}

// tellInvitee puts someone just invited by address before the workspace's
// people, as one who changed.
func (w *web) tellInvitee(ctx context.Context, me caller, invitee int64) {
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{invitee})
	if person, ok := people[invitee]; err == nil && ok {
		w.sendToWorkspace(ctx, me, userEvent(userEventWire{Type: userChangeEvent, User: userRecord(me.workspace, person)}))
	}
}

// invitesChanged tells a workspace's administrators its invitations changed:
// the admin pages' lists open on them read them again.
func (w *web) invitesChanged(ctx context.Context, me caller) {
	w.toAdministrators(ctx, me, realtime.Event(slackapi.Fields(invitesChangedEventWire{Type: invitesChangedEvent})))
}

// invitesList are the invitations to addresses: every one for an admin,
// one's own for anyone else.
func (w *web) invitesList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, role, err := w.inviter(ctx, call)
	if err != nil {
		return nil, err
	}
	by := me.user.PK
	if isAdmin(role) {
		by = 0
	}
	const most = 100
	invites, err := me.data.Invites(ctx, me.workspace.ID, by, arg(call, "cursor"), most+1)
	if err != nil {
		return nil, err
	}
	next := ""
	if len(invites) > most {
		invites = invites[:most]
		next = invites[most-1].ID
	}
	users := []int64{}
	for _, invite := range invites {
		users = append(users, invite.InvitedBy, invite.AcceptedBy, invite.Invitee)
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, users)
	if err != nil {
		return nil, err
	}
	objects := []inviteWire{}
	for _, invite := range invites {
		objects = append(objects, inviteObject(invite, people, w.now()))
	}
	return slackapi.Answer(invitesListAnswer{Invites: objects, ResponseMetadata: conversationsCursorWire{NextCursor: next}}), nil
}
