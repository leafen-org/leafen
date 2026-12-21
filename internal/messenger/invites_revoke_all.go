package messenger

import (
	"context"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// revokeAllBatch is how many invitations one write takes back, so taking
// back thousands never holds the messenger's writes for long.
const revokeAllBatch = 100

// invitesRevokeAll takes back every invitation to an address that waits or
// ran out — every one of the workspace for an administrator, one's own for
// anyone else —, as Slack's admin page's "Delete All": the server goes
// through all of them, not the screen through those it has read, so none
// is left working that whoever took them back believes gone. Those sent
// while it goes stay, and each one's invited person goes with it.
func (w *web) invitesRevokeAll(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, role, err := w.inviter(ctx, call)
	if err != nil {
		return nil, err
	}
	by := me.user.PK
	if isAdmin(role) {
		by = 0
	}
	upTo := w.now().Unix()
	revoked, dropped := 0, false
	for {
		invites, found := me.data.WaitingInvites(ctx, me.workspace.ID, by, upTo, revokeAllBatch)
		if err = found; err != nil || len(invites) == 0 {
			break
		}
		ended, people := 0, false
		if err = me.data.Write(ctx, func(writer *store.Writer) error {
			for _, invite := range invites {
				// One taken up or taken back meanwhile is left as it is.
				if done, err := writer.EndWaitingInvite(invite.ID, w.now()); err != nil || !done {
					if err != nil {
						return err
					}
					continue
				}
				ended++
				if invite.Invitee != 0 {
					people = true
					if err := writer.DropInvitee(invite.Invitee); err != nil {
						return err
					}
				}
			}
			return nil
		}); err != nil {
			break
		}
		revoked, dropped = revoked+ended, dropped || people
	}
	// Those taken back before a failure are told of all the same.
	if revoked > 0 {
		w.invitesChanged(ctx, me)
	}
	if dropped {
		w.sendToWorkspace(ctx, me, realtime.Event{"type": "workspace_changed"})
	}
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"revoked": revoked}, nil
}
