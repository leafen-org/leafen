package messenger

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Putting a company group's people in the workspaces and channels it is
// connected to, and taking them out. Connected to a workspace, the group's
// people come into it, and whoever was in it already stays as they were. Where
// the workspace is required, whoever comes into the group later comes into it
// too, and whoever leaves the group leaves it — a workspace not required keeps
// them. A channel is one the group's people start in, and may leave for good.

// fill puts a company group's people in a workspace it is connected to;
// me is the messenger there.
func (groups *companyGroups) fill(ctx context.Context, me caller, group store.CompanyUsergroup, link store.GroupWorkspace) error {
	w := groups.web
	waiting, err := me.data.GroupUnplaced(ctx, group.ID, link.Workspace, "", groupPeopleAtOnce+1)
	if err != nil {
		return err
	}
	// More at once than one would read of: the workspace's people see them
	// when all are in, and its channels have no line for each.
	many := len(waiting) > groupPeopleAtOnce
	for len(waiting) > 0 {
		next := waiting[:min(len(waiting), groupPeopleAtOnce)]
		started := time.Now()
		people, err := w.checks.Accounts(ctx, account.AccountsWanted{IDs: next, Most: len(next)})
		if err != nil {
			return err
		}
		// One who may not act now is put in once they may.
		people = slices.DeleteFunc(people, func(one account.Account) bool { return one.Suspended })
		if err := w.putGroupIn(ctx, me, group, people, many); err != nil {
			return err
		}
		groups.rest(ctx, started)
		if waiting, err = me.data.GroupUnplaced(ctx, group.ID, link.Workspace, next[len(next)-1], groupPeopleAtOnce); err != nil {
			return err
		}
	}
	if link.State == "filling" {
		if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.GroupWorkspaceFilled(group.ID, link.Workspace) }); err != nil {
			return err
		}
	}
	if many {
		w.sendToWorkspace(ctx, me, workspaceChanged(workspaceChangedEventWire{}))
	}
	return nil
}

// putGroupIn puts some accounts of a company group in a workspace, those in
// it already as they are: each a member, in its general and default
// channels, with what an invitation to their address there waits with.
func (w *web) putGroupIn(ctx context.Context, me caller, group store.CompanyUsergroup, people []account.Account, many bool) error {
	if len(people) == 0 {
		return nil
	}
	now, place := w.now(), me.workspace
	shown, err := joinLinesShown(ctx, me.data, place.ID)
	if err != nil {
		return err
	}
	invites := map[string]store.Invite{}
	for _, one := range people {
		// An address only claimed takes up nobody's invitation.
		if one.Email == "" || !one.Proven {
			continue
		}
		invite, err := me.data.InviteTo(ctx, place.ID, strings.ToLower(one.Email))
		if errors.Is(err, store.ErrNotFound) || err == nil && !invite.Waits(now) {
			continue
		}
		if err != nil {
			return err
		}
		invites[one.UserID] = invite
	}
	came, joined, claimed := []store.User{}, map[int64]map[int64]int64{}, []store.Claimed{}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		came, claimed = came[:0], claimed[:0]
		clear(joined)
		placed := make([]string, 0, len(people))
		for _, one := range people {
			placed = append(placed, one.UserID)
			user, err := writer.Person(one.UserID, now)
			if err != nil {
				return err
			}
			if role, err := writer.WorkspaceRole(place.ID, user.PK); err != nil {
				return err
			} else if role != "" {
				continue
			}
			if err := writer.JoinOrganization(place.Org, user.PK, "member", now); err != nil {
				return err
			}
			if err := writer.RealName(user.PK, place.Org, one.Name, one.Email, now); err != nil {
				return err
			}
			if err := writer.JoinWorkspace(place.ID, user.PK, "member", now); err != nil {
				return err
			}
			into, err := writer.JoinGeneral(place.ID, user.PK, now)
			if err != nil {
				return err
			}
			if invite, invited := invites[one.UserID]; invited {
				if into, claimed, err = takeInvitation(writer, place, user, invite, into, claimed, now); err != nil {
					return err
				}
			}
			if !many {
				joined[user.PK] = map[int64]int64{}
				if err := sayJoined(writer, into, user.PK, now, joined[user.PK], shown); err != nil {
					return err
				}
			}
			if err := w.audit(writer, me, "user_added_to_team", map[string]any{"type": "user", "user": map[string]any{"id": user.ID, "name": one.Name, "email": one.Email}},
				map[string]any{"team_id": place.ID, "usergroup": group.ID, "usergroup_name": group.Name}); err != nil {
				return err
			}
			came = append(came, user)
		}
		return writer.GroupPlaced(group.ID, place.ID, placed)
	}); err != nil {
		return err
	}
	w.inviteesInCanvases(ctx, claimed)
	for _, one := range people {
		w.people.forget(one.UserID)
	}
	pks := make([]int64, 0, len(came))
	for _, user := range came {
		pks = append(pks, user.PK)
	}
	seen, err := me.data.PeopleByPK(ctx, me.workspace, pks)
	if err != nil {
		return err
	}
	for _, user := range came {
		if many {
			// The apps installed there hear of each all the same.
			event := userEvent(userEventWire{Type: teamJoinEvent, User: userRecord(place, seen[user.PK])})
			event[placesKey] = []string{place.ID}
			w.live.Send(nil, event)
		} else {
			w.people.tellCame(ctx, me.data, user, place)
			w.people.announceJoins(ctx, me.data, user, place, joined[user.PK])
		}
		w.live.Send([]string{seen[user.PK].AccountID}, workspaceChanged(workspaceChangedEventWire{}))
	}
	if !many {
		w.people.tellInviteesCame(ctx, me.data, claimed, place)
	}
	if len(invites) > 0 {
		w.invitesChanged(ctx, me)
	}
	return nil
}

// takeInvitation gives a newcomer what an invitation to their address holds:
// its channels, and what was said to the invited (with the canvases that
// called on them, to rewrite once kept).
func takeInvitation(writer *store.Writer, place store.Workspace, user store.User, invite store.Invite, into []int64, claimed []store.Claimed,
	now time.Time) ([]int64, []store.Claimed, error) {
	for _, channel := range invite.Channels {
		if slices.Contains(into, channel) {
			continue
		}
		if err := writer.Join(channel, user.PK, now); errors.Is(err, store.ErrNotInPlaces) || errors.Is(err, store.ErrRestricted) {
			continue
		} else if err != nil {
			return into, claimed, err
		}
		into = append(into, channel)
	}
	if invite.Invitee != 0 && invite.Invitee != user.PK {
		one, err := writer.ClaimInvitee(invite.Invitee, user.PK, place)
		if err != nil {
			return into, claimed, err
		}
		claimed = append(claimed, one)
	}
	return into, claimed, writer.TakeInvite(invite.ID, user.PK, now)
}

// peopleLeft takes accounts that left a company group's list out of the
// workspaces they must be in by it alone, and off the list, in one write.
func (groups *companyGroups) peopleLeft(ctx context.Context, me caller, group store.CompanyUsergroup, links []store.GroupWorkspace, accounts []string, many bool) error {
	w, started := groups.web, time.Now()
	users := map[string]store.User{}
	for _, id := range accounts {
		user, err := me.data.UserOfAccount(ctx, id)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
		users[id] = user
	}
	out := map[string]bool{}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		clear(out)
		for _, id := range accounts {
			user := users[id]
			for _, link := range links {
				if user.PK == 0 || !link.Required || link.State == "leaving" {
					continue
				}
				leaves, err := writer.LeavesWithGroup(group.ID, link.Workspace, user.PK)
				if err != nil {
					return err
				}
				if !leaves {
					continue
				}
				if err := w.takeFromPlace(writer, me, group, link.Workspace, user); err != nil {
					return err
				}
				out[id] = true
			}
			if err := writer.GroupAccountLeft(group.ID, id); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	for _, id := range accounts {
		if out[id] {
			w.tellOut(ctx, me, id, users[id], many)
		}
	}
	groups.rest(ctx, started)
	places := []string{}
	for _, link := range links {
		places = append(places, link.Workspace)
	}
	return w.leftPlaces(ctx, me, places...)
}

// takeFromPlace takes a person out of a workspace as their company group's
// connection to it says, recorded.
func (w *web) takeFromPlace(writer *store.Writer, me caller, group store.CompanyUsergroup, workspace string, user store.User) error {
	if err := writer.LeaveWorkspace(workspace, user.PK, w.now()); err != nil {
		return err
	}
	if err := writer.EndTokensOut(user.PK, w.now()); err != nil {
		return err
	}
	return w.audit(writer, me, "user_removed_from_team", map[string]any{"type": "user", "user": map[string]any{"id": user.ID}},
		map[string]any{"team_id": workspace, "usergroup": group.ID, "usergroup_name": group.Name})
}

// tellOut has someone taken out of a workspace, and those who see them, know
// it — of many at once, their screens hear it once when all are out —; one
// left in none is out of the messenger at once.
func (w *web) tellOut(ctx context.Context, me caller, account string, user store.User, many bool) {
	w.people.forget(account)
	w.canvases.recheckPerson(user.PK)
	w.live.Send([]string{account}, workspaceChanged(workspaceChangedEventWire{}))
	// dropped read: whether they are still in one; unread, their line asks
	// again by itself.
	if rest, err := me.data.MemberOf(ctx, user.PK); err == nil && len(rest) == 0 {
		w.live.Drop(account)
	}
	if !many {
		_, _ = w.personChanged(ctx, me, user.PK)
	}
}

// empty takes a company group's people out of a workspace it is being
// disconnected from — but those another group has there, guests, and its
// primary owner — and then ends the connection.
func (groups *companyGroups) empty(ctx context.Context, me caller, group store.CompanyUsergroup) error {
	w, place := groups.web, me.workspace.ID
	many := false
	for {
		there, err := me.data.GroupMembersThere(ctx, group.ID, place, groupPeopleAtOnce)
		if err != nil {
			return err
		}
		if len(there) == 0 {
			break
		}
		many = many || len(there) == groupPeopleAtOnce
		started := time.Now()
		people, err := me.data.PeopleByPK(ctx, me.workspace, there)
		if err != nil {
			return err
		}
		if err := me.data.Write(ctx, func(writer *store.Writer) error {
			for _, pk := range there {
				if err := w.takeFromPlace(writer, me, group, place, store.User{PK: pk, ID: people[pk].ID}); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return err
		}
		for _, pk := range there {
			w.tellOut(ctx, me, people[pk].AccountID, store.User{PK: pk, ID: people[pk].ID}, many)
		}
		groups.rest(ctx, started)
	}
	if many {
		w.sendToWorkspace(ctx, me, workspaceChanged(workspaceChangedEventWire{}))
	}
	if err := w.leftPlaces(ctx, me, place); err != nil {
		return err
	}
	return me.data.Write(ctx, func(writer *store.Writer) error { return writer.GroupWorkspaceEnded(group.ID, place) })
}

// fillChannels puts a company group's people in the channels it is connected
// to, each once, and says whether it put anyone in.
func (groups *companyGroups) fillChannels(ctx context.Context, me caller, group store.CompanyUsergroup) (bool, error) {
	if group.Channels == 0 {
		return false, nil
	}
	w, put := groups.web, false
	kept, err := me.data.Usergroup(ctx, me.workspace.Org, group.ID)
	if err != nil {
		return false, err
	}
	for _, id := range kept.Channels {
		waiting, err := me.data.GroupUnplacedIn(ctx, group.ID, id, 0, groupPeopleAtOnce+1)
		if err != nil {
			return put, err
		}
		if len(waiting) == 0 {
			continue
		}
		pk, err := me.data.ConversationPK(ctx, id)
		if err != nil {
			return put, err
		}
		channel, err := me.data.ChannelByPK(ctx, 0, pk)
		if err != nil {
			return put, err
		}
		there := me
		if len(channel.Workspaces) > 0 {
			there.workspace.ID = channel.Workspaces[0]
		}
		many := len(waiting) > groupPeopleAtOnce
		for len(waiting) > 0 {
			next := waiting[:min(len(waiting), groupPeopleAtOnce)]
			started := time.Now()
			people, err := me.data.PeopleByPK(ctx, there.workspace, next)
			if err != nil {
				return put, err
			}
			if err := w.putGroupInChannel(ctx, there, group, channel, people, many); err != nil {
				return put, err
			}
			put = true
			groups.rest(ctx, started)
			if waiting, err = me.data.GroupUnplacedIn(ctx, group.ID, id, next[len(next)-1], groupPeopleAtOnce); err != nil {
				return put, err
			}
		}
	}
	return put, nil
}

// putGroupInChannel puts some of a company group's people in a channel and
// marks them put there; who may not come into it, kept to other groups, is
// left for when they may.
func (w *web) putGroupInChannel(ctx context.Context, me caller, group store.CompanyUsergroup, channel store.Channel, people map[int64]store.Person, many bool) error {
	_, elsewhere := w.hostElsewhere(ctx, me.data, channel)
	if !many || elsewhere {
		placed := []string{}
		for _, person := range people {
			_, err := w.addPeople(ctx, me, channel, []store.Person{person})
			if refusal := (&slackapi.Error{}); errors.As(err, &refusal) {
				continue
			} else if err != nil {
				return err
			}
			placed = append(placed, person.AccountID)
		}
		return me.data.Write(ctx, func(writer *store.Writer) error { return writer.GroupPlaced(group.ID, channel.ID, placed) })
	}
	came := []store.Person{}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		came = came[:0]
		placed := []string{}
		for _, person := range people {
			member, err := writer.IsMember(channel.PK, person.PK)
			if err != nil {
				return err
			}
			if !member {
				if err := writer.Join(channel.PK, person.PK, w.now()); errors.Is(err, store.ErrRestricted) || errors.Is(err, store.ErrNotInPlaces) {
					continue
				} else if err != nil {
					return err
				}
				came = append(came, person)
			}
			placed = append(placed, person.AccountID)
		}
		return writer.GroupPlaced(group.ID, channel.ID, placed)
	}); err != nil {
		return err
	}
	for _, person := range came {
		w.canvases.recheckPerson(person.PK)
		// Each hears of it themselves, and the apps and workflows; not
		// everyone in the channel of everyone.
		w.live.Send([]string{person.AccountID}, realtime.Event{"type": "member_joined_channel", "user": person.ID, "channel": channel.ID,
			"channel_type": memberChannelType(channel.Kind), "team": me.workspace.ID})
		w.personJoined(ctx, me, person.ID, channel)
	}
	return nil
}

// keepToGroups takes people who left a user group out of the private
// channels kept to it that no other group of theirs is let into: only the
// people of a channel's groups are in it (admin_access_groups.go).
func (w *web) keepToGroups(ctx context.Context, me caller, group string, left []string) error {
	if len(left) == 0 {
		return nil
	}
	channels, err := me.data.RestrictedTo(ctx, group)
	if err != nil {
		return err
	}
	for _, pk := range channels {
		outside, err := me.data.MembersOutsideGroups(ctx, pk, "")
		if err != nil {
			return err
		}
		if len(outside) == 0 {
			continue
		}
		channel, err := me.data.ChannelByPK(ctx, me.user.PK, pk)
		if err != nil {
			return err
		}
		people, err := me.data.PeopleByPK(ctx, me.workspace, outside)
		if err != nil {
			return err
		}
		for _, user := range outside {
			person, known := people[user]
			if !known || !slices.Contains(left, person.ID) {
				continue
			}
			if err := w.takeOut(ctx, me, channel, person); err != nil && err.Error() != "not_in_channel" {
				return err
			}
		}
	}
	return nil
}

// tellGroup tells the organization's people what a user group is now, as
// Slack's subteam_created and subteam_updated.
func (w *web) tellGroup(ctx context.Context, me caller, group store.Usergroup, made bool) {
	kind := subteamUpdatedEvent
	if made {
		kind = subteamCreatedEvent
	}
	w.sendToOrg(ctx, me, realtime.Event(slackapi.Fields(subteamEventWire{Type: kind, Subteam: usergroupObject(me.workspace, group, true)})))
}

// tellGroupAgain is tellGroup for a group read again, and for nothing when
// it can't be: what a screen shows of it is read again as it opens.
func (w *web) tellGroupAgain(ctx context.Context, me caller, id string) {
	if group, err := me.data.Usergroup(ctx, me.workspace.Org, id); err == nil {
		w.tellGroup(ctx, me, group, false)
	}
}

// handleRefusal is the store's word that a handle is another group's.
func handleRefusal(err error) error {
	if errors.Is(err, store.ErrHandleTaken) {
		return slackapi.Refuse("handle_already_exists")
	}
	return err
}
