package messenger

import (
	"context"
	"errors"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// The organization's workspaces as its people find, join, ask for and leave
// them, in the workspace directory.

// workspacesList are the organization's workspaces a person may find: those
// they are in and those its people find (open, by request or by invitation
// alone) — a hidden one only when they are in it or invited to it —, those an
// invitation to their address waits in to join, for someone in none yet
// too, who comes in by them; with a query, those whose
// name or description holds it and those a coworker it names is in, by
// their names or email address.
func (w *web) workspacesList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.joiner(ctx, call)
	if err != nil {
		return nil, err
	}
	all, err := me.data.Workspaces(ctx)
	if err != nil {
		return nil, err
	}
	query := strings.ToLower(strings.TrimSpace(arg(call, "query")))
	holds := func(words ...string) bool {
		return slices.ContainsFunc(words, func(word string) bool { return word != "" && strings.Contains(strings.ToLower(word), query) })
	}
	// Its active members counted, and its administrators by name as its
	// directory's card shows them; with a query, where a coworker it names is.
	cards, err := me.data.WorkspaceCards(ctx, me.workspace.Org)
	if err != nil {
		return nil, err
	}
	// A guest is told of the people they see alone (guests_hidden.go), which
	// names without who they are of can't be: none, nor where one they ask of
	// is, and of no workspace but those they are in or invited to.
	_, _, guest, err := w.guestCalling(ctx, call)
	if err != nil {
		return nil, err
	}
	named := map[string]bool{}
	if query != "" && !guest {
		if named, err = me.data.WorkspacesNaming(ctx, me.workspace.Org, query); err != nil {
			return nil, err
		}
	}
	teams := []map[string]any{}
	for _, place := range all {
		_, in := me.in(place.ID)
		if place.Org != me.workspace.Org {
			continue
		}
		// One an invitation to their address waits in they join, hidden or not.
		_, invited, err := w.invitedTo(ctx, me, place.ID)
		if err != nil {
			return nil, err
		}
		if !in && !invited && (guest || place.Discoverability == "hidden") {
			continue
		}
		about, err := me.data.WorkspaceAbout(ctx, place.ID)
		if err != nil {
			return nil, err
		}
		if query != "" && !named[place.ID] && !holds(place.Name, about) {
			continue
		}
		card := cards[place.ID]
		if card == nil {
			card = &store.WorkspaceCard{Admins: []string{}}
		}
		if guest {
			card.Admins = []string{}
		}
		// One their email address lets them into they join as an open one.
		joins := place.Discoverability == "open" || invited
		if !in && !joins {
			set, err := settingsOf(ctx, me.data, place.ID)
			if err != nil {
				return nil, err
			}
			joins = set.joinsByDomain(me.account.Email)
		}
		teams = append(teams, map[string]any{"id": place.ID, "name": place.Name, "domain": place.Domain, "icon": teamIcon(place), "description": about,
			"discoverability": discoverabilityWord(place.Discoverability), "is_member": in, "member_count": card.Active, "admins": card.Admins, "can_join": joins})
	}
	return slackapi.Result{"teams": teams}, nil
}

// workspacesJoin puts the caller in an open workspace of their organization,
// or one their email address lets them into; someone in none yet comes into
// the organization with it.
func (w *web) workspacesJoin(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.joiner(ctx, call)
	if err != nil {
		return nil, err
	}
	if _, in := me.in(arg(call, "team_id")); in {
		return nil, slackapi.Refuse("user_already_team_member")
	}
	place, err := w.orgWorkspace(ctx, me, arg(call, "team_id"))
	if err != nil {
		return nil, err
	}
	// An invitation to their address lets them in as it says, as its link
	// does: opened here, not by the mail, it is theirs as much.
	if invite, invited, err := w.invitedTo(ctx, me, place.ID); err != nil {
		return nil, err
	} else if invited {
		if err := w.service.inviteArrived(ctx, account.Arrival{ID: invite.ID, UserID: me.account.UserID}); err != nil {
			return nil, err
		}
		return slackapi.Result{"team": place.ID}, nil
	}
	if place.Discoverability != "open" {
		set, err := settingsOf(ctx, me.data, place.ID)
		if err != nil {
			return nil, err
		}
		if !set.joinsByDomain(me.account.Email) {
			return nil, slackapi.Refuse("restricted_action")
		}
	}
	person, err := me.data.PersonByID(ctx, place, me.user.ID)
	if err != nil {
		return nil, err
	}
	// Named in the organization before anyone hears they came: someone in no
	// workspace yet has no name there, and others read then would see their ID.
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if me.outside {
			if err := writer.JoinOrganization(place.Org, me.user.PK, "member", w.now()); err != nil {
				return err
			}
		}
		return writer.RealName(me.user.PK, place.Org, me.account.Name, me.account.Email, w.now())
	}); err != nil {
		return nil, err
	}
	if err := w.putIn(ctx, me, place, person, "member", nil, "user_joined_team"); err != nil {
		return nil, err
	}
	return slackapi.Result{"team": place.ID}, nil
}

// workspacesRequest asks the administrators of a workspace found by request to
// let the caller in: an invitation request of theirs, which an administrator
// approves or denies as any other.
func (w *web) workspacesRequest(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.joiner(ctx, call)
	if err != nil {
		return nil, err
	}
	if _, in := me.in(arg(call, "team_id")); in {
		return nil, slackapi.Refuse("user_already_team_member")
	}
	place, err := w.orgWorkspace(ctx, me, arg(call, "team_id"))
	if err != nil {
		return nil, err
	}
	if place.Discoverability != "request" {
		return nil, slackapi.Refuse("restricted_action")
	}
	if me.account.Email == "" {
		return nil, slackapi.Refuse("invalid_email")
	}
	there := me
	there.workspace = place
	if err := w.askInvite(ctx, there, store.Invite{Email: me.account.Email, Role: "member"}); err != nil {
		return nil, err
	}
	return slackapi.Result{}, nil
}

// workspacesLeave takes the caller out of one of their workspaces — never
// their last, nor one they are the primary owner of — and out of its
// channels no other workspace of theirs has. Their direct messages stay theirs.
func (w *web) workspacesLeave(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	place, in := me.in(arg(call, "team_id"))
	if !in {
		return nil, slackapi.Refuse("team_not_found")
	}
	if len(me.places()) < 2 {
		return nil, slackapi.Refuse("cant_leave_last_team")
	}
	self, err := me.data.PersonByID(ctx, place, me.user.ID)
	if err != nil {
		return nil, err
	}
	if self.Role == "primary_owner" {
		return nil, slackapi.Refuse("cant_leave_primary_owner")
	}
	// One their company group must be in keeps them while they are in it.
	if required, err := me.data.RequiredThere(ctx, place.ID, me.account.UserID); err != nil {
		return nil, err
	} else if required {
		return nil, slackapi.Refuse("cant_leave_required")
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.LeaveWorkspace(place.ID, me.user.PK, w.now()); err != nil {
			return err
		}
		return w.audit(writer, me, "user_left_team", userEntity(self), map[string]any{"team_id": place.ID})
	}); err != nil {
		return nil, err
	}
	w.people.forget(me.account.UserID)
	w.live.Send([]string{me.account.UserID}, workspaceChanged(workspaceChangedEventWire{}))
	return slackapi.Result{}, w.leftPlaces(ctx, me, place.ID)
}

// invitedTo is the invitation to the caller's address that waits in a
// workspace, and whether there is one.
func (w *web) invitedTo(ctx context.Context, me caller, workspace string) (store.Invite, bool, error) {
	if me.account.Email == "" {
		return store.Invite{}, false, nil
	}
	invite, err := me.data.InviteTo(ctx, workspace, strings.ToLower(me.account.Email))
	if errors.Is(err, store.ErrNotFound) {
		return invite, false, nil
	}
	return invite, err == nil && invite.Waits(w.now()), err
}
