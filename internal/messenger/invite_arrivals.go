package messenger

import (
	"context"
	"errors"
	"slices"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/messenger/store"
)

// Someone coming in by an invitation: the server asks whether one still
// waits, and tells of whoever came by it — let into the workspace, its
// channels, as what it said, and whoever invited them told.

// Invitations are what the server asks and tells of the messenger's
// invitations, for its registration (account.Invitations).
func (service *Service) Invitations() account.Invitations {
	return account.Invitations{Waits: service.inviteWaits, Arrived: service.inviteArrived}
}

func (service *Service) inviteWaits(ctx context.Context, id string) (bool, error) {
	data := service.Data()
	if data == nil {
		return false, errNotOpen
	}
	invite, err := data.InviteByID(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	}
	return err == nil && invite.Waits(time.Now()), err
}

// comesAs is the role an invitation lets someone in with: what they were made
// since (stands, "" for nobody), or a guest where the invitation says one.
func comesAs(invite store.Invite, stands string) string {
	if stands == "" || isGuest(invite.Role) && !isGuest(stands) {
		return invite.Role
	}
	return stands
}

// inviteArrived lets in someone who came by an invitation: into the
// workspace as what it said, its newcomers' channels and the invitation's
// own; whoever is in already comes into the channels alone. Whoever invited
// them hears of it in their direct messages.
func (service *Service) inviteArrived(ctx context.Context, arrival account.Arrival) error {
	data := service.Data()
	service.mu.RLock()
	w := service.web
	service.mu.RUnlock()
	if data == nil || w == nil {
		return errNotOpen
	}
	invite, err := data.InviteByID(ctx, arrival.ID)
	if err != nil {
		return err
	}
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(workspaces, func(one store.Workspace) bool { return one.ID == invite.Workspace })
	if at < 0 {
		return store.ErrNotFound
	}
	workspace, now := workspaces[at], w.now()
	shown, err := joinLinesShown(ctx, data, workspace.ID)
	if err != nil {
		return err
	}
	var user store.User
	var claimed []store.Claimed
	fresh, looksAfter := false, false
	joined := map[int64]int64{}
	name, email := w.accountName(ctx, arrival.UserID)
	if err := data.Write(ctx, func(writer *store.Writer) error {
		clear(joined)
		claimed = claimed[:0]
		if user, err = writer.Person(arrival.UserID, now); err != nil {
			return err
		}
		role, err := writer.WorkspaceRole(workspace.ID, user.PK)
		if err != nil {
			return err
		}
		channels := slices.Clone(invite.Channels)
		if fresh = role == ""; fresh {
			if err := writer.JoinOrganization(workspace.Org, user.PK, "member", now); err != nil {
				return err
			}
			if name != "" {
				if err := writer.RealName(user.PK, workspace.Org, name, email, now); err != nil {
					return err
				}
			}
			// As what they were made since they were invited: an owner or an
			// administrator too, which no invitation says by itself.
			stands, err := writer.WorkspaceRole(workspace.ID, invite.Invitee)
			if err != nil {
				return err
			}
			as := comesAs(invite, stands)
			if isGuest(as) && !isGuest(stands) && invite.Invitee != 0 {
				// Invited anew as a guest before the person was told: of the
				// invitation's channels alone.
				if err := writer.KeepOnly(invite.Invitee, workspace.Org, channels); err != nil {
					return err
				}
			} else if isGuest(as) && !isGuest(invite.Role) {
				// Made a guest before the invitation was told: the channels
				// they were left in are all of theirs (ClaimInvitee).
				channels = nil
			}
			if err := writer.JoinWorkspace(workspace.ID, user.PK, as, now); err != nil {
				return err
			}
			looksAfter = isAdmin(as)
			if invite.GuestUntil != 0 && isGuest(as) {
				if err := writer.SetRole(workspace, user.PK, as, invite.GuestUntil); err != nil {
					return err
				}
			}
			if !isGuest(as) {
				general, err := writer.JoinGeneral(workspace.ID, user.PK, now)
				if err != nil {
					return err
				}
				if err := sayJoined(writer, general, user.PK, now, joined, shown); err != nil {
					return err
				}
			}
		}
		for _, channel := range channels {
			member, err := writer.IsMember(channel, user.PK)
			if err != nil {
				return err
			}
			if member {
				continue
			}
			// One of another workspace than the invitation's isn't theirs to come into.
			if err := writer.Join(channel, user.PK, now); errors.Is(err, store.ErrNotInPlaces) {
				continue
			} else if err != nil {
				return err
			}
			if err := sayJoined(writer, []int64{channel}, user.PK, now, joined, shown); err != nil {
				return err
			}
		}
		if invite.Email == "" && fresh {
			if err := writer.UseInviteLink(invite.ID); err != nil {
				return err
			}
		}
		// What was the invited person's is theirs now.
		if invite.Invitee != 0 && invite.Invitee != user.PK {
			one, err := writer.ClaimInvitee(invite.Invitee, user.PK, workspace)
			if err != nil {
				return err
			}
			claimed = append(claimed, one)
		}
		return writer.TakeInvite(invite.ID, user.PK, now)
	}); err != nil {
		return err
	}
	w.inviteesInCanvases(ctx, claimed)
	w.people.forget(arrival.UserID)
	if fresh {
		w.people.tellCame(ctx, data, user, workspace)
	}
	w.people.announceJoins(ctx, data, user, workspace, joined)
	w.invitesChanged(ctx, caller{data: data, user: user, workspace: workspace})
	if looksAfter {
		// @admins and @owners follow the roles.
		if err := w.syncRoleGroups(ctx, caller{data: data, user: user, workspace: workspace}); err != nil {
			return err
		}
	}
	if len(claimed) > 0 {
		// Theirs just became more: their own screens read them all.
		w.live.Send([]string{arrival.UserID}, workspaceChanged(workspaceChangedEventWire{}, workspace.ID))
	}
	w.people.tellInviteesCame(ctx, data, claimed, workspace)
	// A link's maker hears of it while their link says so (the invitation's
	// settings).
	if !fresh || invite.Email == "" && !invite.Notify || invite.InvitedBy == 0 || invite.InvitedBy == user.PK {
		return nil
	}
	// Whoever asked not to be told of these again isn't.
	if prefs, err := data.Prefs(ctx, invite.InvitedBy); err != nil || prefs[prefArrivals] == "false" {
		return err
	}
	return w.greetInviter(ctx, caller{data: data, user: user, workspace: workspace}, invite.InvitedBy)
}

// greetInviter tells whoever invited a newcomer that they came, in the
// direct messages between them.
func (w *web) greetInviter(ctx context.Context, newcomer caller, inviter int64) error {
	channel, err := w.directBetween(ctx, newcomer, inviter)
	if err != nil {
		return err
	}
	var ts int64
	if err := newcomer.data.Write(ctx, func(writer *store.Writer) error {
		if ts, err = writer.Post(store.Message{Conversation: channel.PK, User: newcomer.user.PK, Subtype: "joiner_notification_for_inviter", At: w.now()}); err != nil {
			return err
		}
		// The line is the newcomer's own: theirs to have read, the inviter's
		// alone to see as new.
		return writer.ReadUpTo([]store.ReadPosition{{Conversation: channel.PK, User: newcomer.user.PK, TS: ts}})
	}); err != nil {
		return err
	}
	w.sendMessage(ctx, newcomer, channel, map[string]any{"type": "message", "subtype": "joiner_notification_for_inviter", "user": newcomer.user.ID, "text": "", "ts": store.TS(ts)})
	return nil
}
