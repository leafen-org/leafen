package messenger

import (
	"context"
	"slices"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Someone only invited (store/invitees.go) is there no more once they came,
// or once their invitation was taken back. It is told to everyone's open
// screens as what it is — who is gone, and who came in their place —, so
// each puts the one for the other where they stand and reads nothing again:
// people arrive one after another while a whole workspace has it open. The
// event is workspace_changed, which says the workspace changed, with
// invitees beside it: a screen opened before the server knew to say who
// reads everything again, as for any other workspace_changed.

// workspaceChanged is the live line's word that a workspace changed, with
// what it says of the invited who are there no more; to be heard by the apps
// of some workspaces where they are named.
func workspaceChanged(said workspaceChangedEventWire, places ...string) realtime.Event {
	said.Type = workspaceChangedEvent
	event := realtime.Event(slackapi.Fields(said))
	if len(places) > 0 {
		event[placesKey] = places
	}
	return event
}

// tellInviteesCame tells a workspace's people that some invited are now the
// people who came, whichever way they came in (an invitation, a company
// group). The people who came aren't told: their own screens, whose
// conversations just became more, read them all, as each way in has them.
func (p *people) tellInviteesCame(ctx context.Context, data *store.Store, claimed []store.Claimed, workspace store.Workspace) {
	for _, one := range claimed {
		person, accounts, ok := p.seenBy(ctx, data, store.User{PK: one.Person}, workspace)
		if !ok {
			continue
		}
		others := slices.DeleteFunc(accounts, func(account string) bool { return account == person.AccountID })
		came := userRecord(workspace, person)
		// Who is gone unknown, everything is read again.
		var was []string
		if one.From != "" {
			was = []string{one.From}
		}
		p.live.Send(others, workspaceChanged(workspaceChangedEventWire{Invitees: was, User: &came}, workspace.ID))
	}
}

// tellInviteesGone tells a workspace's people that some invited are there no
// more, their invitations taken back, and those in the channels they were in
// that each has other people in it now: read again alone.
func (w *web) tellInviteesGone(ctx context.Context, me caller, invitees, channels []int64) {
	if len(invitees) == 0 {
		return
	}
	w.sendToWorkspace(ctx, me, workspaceChanged(workspaceChangedEventWire{Invitees: inviteeIDs(ctx, me.data, me.workspace, invitees)}))
	for _, pk := range channels {
		channel, err := me.data.ChannelByPK(ctx, me.user.PK, pk)
		if err != nil {
			continue
		}
		if accounts, err := me.data.MemberAccounts(ctx, pk); err == nil {
			event := realtime.Event(slackapi.Fields(channelMembersChangedEventWire{Type: channelMembersChangedEvent, Channel: channel.ID}))
			event[placesKey] = []string{me.workspace.ID}
			w.live.Send(accounts, event)
		}
	}
}

// inviteeIDs are the IDs of some invited people, none when they can't be read.
func inviteeIDs(ctx context.Context, data *store.Store, workspace store.Workspace, invitees []int64) []string {
	people, err := data.PeopleByPK(ctx, workspace, invitees)
	if err != nil {
		return nil
	}
	ids := []string{}
	for _, one := range invitees {
		if person, ok := people[one]; ok {
			ids = append(ids, person.ID)
		}
	}
	return ids
}
