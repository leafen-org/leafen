package messenger

import (
	"context"

	"leafen.org/leafen/internal/messenger/store"
)

// inviteAs invites an address as what an invitation says, one invited before
// (before, its Invitee) too: they are that from now on. One an administrator
// made something else than a member since is only theirs to change who may
// change them there (membered); for anyone else they are invited anew as they
// were.
func (w *web) inviteAs(ctx context.Context, me caller, before store.Invite, invite *store.Invite) error {
	anew := before.Invitee != 0
	if anew {
		people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{before.Invitee})
		if err != nil {
			return err
		}
		if role := people[before.Invitee].Role; role != "" && role != "member" {
			mine, err := w.rank(ctx, me)
			if err != nil {
				return err
			}
			needs := 1
			if above(role) > 0 {
				needs = max(2, above(role))
			}
			if anew = mine >= needs; !anew {
				invite.Role, invite.Channels, invite.GuestUntil = before.Role, before.Channels, before.GuestUntil
			}
		}
	}
	return w.invite(ctx, me, *invite, anew)
}
