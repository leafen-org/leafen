package messenger

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"strings"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// An invitation its host's administrators approve first (the workspace's
// slack_connect_approval_required): accepted, it waits; approved, its
// person comes into the channel and their server is sent it; declined,
// their server's copy is archived. The apps hear of each, as Slack's.

func (w *web) registerConnectApproval(api *slackapi.API) {
	api.Handle("conversations.approveSharedInvite", changing(w.decideSharedInvite(true)))
	api.Handle("conversations.declineSharedInvite", changing(w.decideSharedInvite(false)))
	api.Handle("conversations.requestSharedInvite.list", reading(w.inviteRequestsList))
	api.Handle("conversations.requestSharedInvite.approve", changing(w.decideInviteRequest(true)))
	api.Handle("conversations.requestSharedInvite.deny", changing(w.decideInviteRequest(false)))
}

// inviteRequestsList are a member's invitations waiting on the workspace's
// administrators (Slack's invite requests), and, asked, those decided.
func (w *web) inviteRequestsList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	requests, err := me.data.ConnectRequests(ctx, me.workspace.Org, flag(call, "include_approved"), flag(call, "include_denied"))
	if err != nil {
		return nil, err
	}
	who := arg(call, "user_id")
	listed := []map[string]any{}
	for _, one := range requests {
		people, _ := me.data.PeopleByPK(ctx, me.workspace, []int64{one.InvitedBy, one.Invitee})
		if who != "" && people[one.InvitedBy].ID != who {
			continue
		}
		channel, _ := me.data.ChannelByPK(ctx, 0, one.Conversation)
		item := map[string]any{"id": one.ID, "date_created": one.CreatedAt, "date_last_updated": max(one.CreatedAt, one.DecidedAt),
			"inviting_team": map[string]any{"id": me.workspace.ID, "name": me.workspace.Name}, "inviting_user": map[string]any{"id": people[one.InvitedBy].ID, "name": people[one.InvitedBy].RealName},
			"is_external_limited": one.Limited, "is_sponsored": false, "recipient_email": one.Email, "target_user": map[string]any{"recipient_email": one.Email},
			"channel": map[string]any{"id": channel.ID, "name": channel.Name, "is_private": channel.Kind == "private", "is_im": false, "date_created": channel.CreatedAt}}
		if asked, named := people[one.Invitee]; named && one.Invitee != 0 {
			item["target_user"] = map[string]any{"id": asked.ID, "name": asked.Name()}
		}
		if one.Requested == 3 {
			item["date_denied"] = one.DecidedAt
		}
		listed = append(listed, item)
	}
	return slackapi.Result{"invite_requests": listed, "response_metadata": map[string]any{"next_cursor": ""}}, nil
}

// decideInviteRequest approves an invite request — its link becomes the
// inviter's, listed among their invitations — or denies it.
func (w *web) decideInviteRequest(approve bool) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, err := w.adminOf(ctx, call)
		if err != nil {
			return nil, err
		}
		invite, err := me.data.ConnectInviteByID(ctx, arg(call, "invite_id"))
		if err != nil {
			return nil, refusedFor(err, "invite_not_found")
		}
		if err := requestWaits(invite.Requested); err != nil {
			return nil, err
		}
		if approve {
			if invite.Note, err = approvedNote(call, invite.Note); err != nil {
				return nil, err
			}
		} else if len([]rune(arg(call, "message"))) > mostInviteNote {
			return nil, slackapi.Refuse("message_too_long")
		}
		limited := invite.Limited
		if _, given := call.Args["is_external_limited"]; given {
			limited = flag(call, "is_external_limited")
		}
		if err := me.data.Write(ctx, func(writer *store.Writer) error {
			return writer.DecideRequest(invite.ID, approve, limited, invite.Note, w.now())
		}); err != nil {
			// Another administrator decided it meanwhile: theirs stands.
			if errors.Is(err, store.ErrMoved) {
				now, _ := me.data.ConnectInviteByID(ctx, invite.ID)
				if err := requestWaits(now.Requested); err != nil {
					return nil, err
				}
				return nil, slackapi.Refuse("invite_not_found")
			}
			return nil, err
		}
		if approve && invite.Invitee != 0 {
			invite.Limited = limited
			return slackapi.Result{"invite_id": invite.ID}, w.sendDirect(ctx, me.data, invite)
		} else if approve {
			w.mailConnect(ctx, invite)
		}
		return slackapi.Result{"invite_id": invite.ID}, nil
	}
}

// approvedNote is the note an invitation goes out with once its request is
// approved: what its inviter wrote, or, where the approval says something
// (message), that in its place (is_override) or under it.
func approvedNote(call *slackapi.Call, wrote string) (string, error) {
	var said struct {
		Text     *string `json:"text"`
		Override *bool   `json:"is_override"`
	}
	if given, err := structured(call, "message", &said); err != nil || !given {
		return wrote, err
	}
	var missing []string
	if said.Text == nil {
		missing = append(missing, slackapi.MissingField("text"))
	}
	if said.Override == nil {
		missing = append(missing, slackapi.MissingField("is_override"))
	}
	if missing != nil {
		return wrote, &slackapi.Error{Code: "invalid_arguments", Messages: missing}
	}
	note := strings.TrimSpace(*said.Text)
	if !*said.Override && wrote != "" {
		note = strings.TrimSpace(wrote + "\n" + note)
	}
	if len([]rune(note)) > mostInviteNote {
		return wrote, slackapi.Refuse("message_too_long")
	}
	return note, nil
}

// requestWaits is nil for an invite request waiting on the administrators,
// else why it can't be decided now.
func requestWaits(requested int) error {
	switch requested {
	case 1:
		return nil
	case 2:
		return slackapi.Refuse("invite_already_approved")
	case 3:
		return slackapi.Refuse("invite_already_denied")
	}
	return slackapi.Refuse("invite_not_found")
}

// awaitsApproval is nil for an invitation waiting on its host's
// administrators, else why it can't be approved or declined now.
func awaitsApproval(status string, approve bool) error {
	switch status {
	case "accepted":
		return nil
	case "approved":
		return slackapi.Refuse(map[bool]string{true: "already_approved", false: "approval_inactive"}[approve])
	}
	return slackapi.Refuse("approval_not_found")
}

func (w *web) decideSharedInvite(approve bool) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, err := w.adminOf(ctx, call)
		if err != nil {
			return nil, err
		}
		invite, err := me.data.ConnectInviteByID(ctx, arg(call, "invite_id"))
		if err != nil || invite.Direction != "outgoing" {
			return nil, refusedFor(err, "invite_not_found")
		}
		channel, err := me.data.ChannelByPK(ctx, 0, invite.Conversation)
		if err != nil || channel.Org != me.workspace.Org {
			return nil, slackapi.Refuse("invite_not_found")
		}
		if err := awaitsApproval(invite.Status, approve); err != nil {
			return nil, err
		}
		// Decided or revoked by another meanwhile, it stays as they left it.
		decidedSince := func(err error) error {
			if !errors.Is(err, store.ErrMoved) {
				return wordsRefused(err)
			}
			now, _ := me.data.ConnectInviteByID(ctx, invite.ID)
			if err := awaitsApproval(now.Status, approve); err != nil {
				return err
			}
			return slackapi.Refuse("approval_not_found")
		}
		if approve && channel.Archived {
			return nil, slackapi.Refuse("is_archived")
		}
		known, err := me.data.RemoteServerByID(ctx, invite.Server)
		if err != nil {
			return nil, slackapi.Refuse("approval_not_found")
		}
		var accepting struct {
			Team struct{ ID, Name string } `json:"accepting_team"`
		}
		if err := json.Unmarshal([]byte(invite.Accepting), &accepting); err != nil {
			return nil, slackapi.Refuse("approval_not_found")
		}
		if !approve {
			if err := me.data.Write(ctx, func(writer *store.Writer) error {
				return writer.DecideConnectInvite(invite.ID, "accepted", "declined", "", "", "", w.now())
			}); err != nil {
				return nil, decidedSince(err)
			}
			w.tellInvite(ctx, me.data, invite.ID, "shared_channel_invite_declined", map[string]any{"declining_team_id": me.workspace.ID, "declining_user": map[string]any{"id": me.user.ID}})
			w.outbox.put(serverTarget+known.ID, map[string]any{"op": "invite.declined", "invite_id": keptAs(invite)})
			w.federation.send(known.ID)
			return slackapi.Result{}, nil
		}
		if err := me.data.Write(ctx, func(writer *store.Writer) error {
			// Still waiting where it is written: one whose organization was
			// cut off meanwhile was revoked with it, and stays so.
			if err := writer.DecideConnectInvite(invite.ID, "accepted", "approved", "", "", "", w.now()); err != nil {
				return err
			}
			// Connected from here on.
			return writer.KnowTeam(accepting.Team.ID, invite.Server, accepting.Team.Name, w.now())
		}); err != nil {
			return nil, decidedSince(err)
		}
		sent, err := w.admit(ctx, me.data, invite.ID)
		if err != nil {
			return nil, err
		}
		w.tellInvite(ctx, me.data, invite.ID, "shared_channel_invite_approved", map[string]any{"approving_team_id": me.workspace.ID, "approving_user": map[string]any{"id": me.user.ID}})
		sent["op"] = "invite.approved"
		w.outbox.put(serverTarget+known.ID, sent)
		w.federation.send(known.ID)
		return slackapi.Result{}, nil
	}
}

func refusedFor(err error, code string) error {
	if err == nil {
		return slackapi.Refuse(code)
	}
	return found(err, code)
}

// tellInvite tells the apps of the channel's workspace what became of an
// invitation, as Slack's shared_channel_invite_* events.
func (w *web) tellInvite(ctx context.Context, data *store.Store, id, kind string, more map[string]any) {
	invite, err := data.ConnectInviteByID(ctx, id)
	if err != nil {
		return
	}
	channel, err := data.ChannelByPK(ctx, 0, invite.Conversation)
	if err != nil {
		return
	}
	event := realtime.Event{"type": kind, "invite": map[string]any{"id": invite.ID, "date_created": invite.CreatedAt, "recipient_email": invite.Email},
		"channel": map[string]any{"id": channel.ID, "name": channel.Name, "is_private": channel.Kind == "private", "is_im": false}, placesKey: channel.Workspaces}
	for name, value := range more {
		event[name] = value
	}
	w.apps.hear(event)
}

// takeApproved is a host's word that an invitation accepted here waiting on
// its administrators was approved: the copy is filled.
func (w *web) takeApproved(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	told := sharedChannel{}
	if err := json.Unmarshal(body, &told); err != nil {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	invite, err := data.ConnectInviteByID(ctx, told.Invite)
	server := "S" + strings.ToUpper(fingerprint(key))
	if err != nil || invite.Direction != "incoming" || invite.Server != server {
		return nil, slackapi.Refuse("invite_not_found")
	}
	if invite.Status == "approved" {
		return map[string]any{}, nil
	}
	// One revoked here since — its organization cut off — stays so.
	if invite.Status != "accepted" {
		return nil, slackapi.Refuse("invite_not_found")
	}
	channel, err := data.ChannelByPK(ctx, 0, invite.Conversation)
	if err != nil {
		return nil, err
	}
	if err := data.Write(ctx, func(writer *store.Writer) error {
		// Read again where it is written: one revoked meanwhile stays so.
		if err := writer.DecideConnectInvite(invite.ID, "accepted", "approved", "", "", "", w.now()); err != nil {
			return err
		}
		return w.fillCopy(writer, channel.Org, invite.Conversation, server, told)
	}); errors.Is(err, store.ErrMoved) {
		// Told twice at once, the copy is filled once.
		if now, err := data.ConnectInviteByID(ctx, invite.ID); err == nil && now.Status == "approved" {
			return map[string]any{}, nil
		}
		return nil, slackapi.Refuse("invite_not_found")
	} else if err != nil {
		return nil, wordsRefused(err)
	}
	w.federation.fill(invite.Conversation)
	// Whoever accepted it may have left since: the copy is the others' too.
	me, err := w.callerOf(ctx, data, firstWorkspace(channel), invite.InvitedBy)
	if err != nil {
		return map[string]any{}, nil
	}
	if copy, err := data.ConversationByID(ctx, me.user.PK, me.workspace, channel.ID); err == nil {
		w.live.Send([]string{me.account.UserID}, realtime.Event{"type": "channel_joined", "channel": conversationObject(me, copy, nil)})
	}
	return map[string]any{}, nil
}

// takeDeclined is a host's word that an invitation accepted here was
// declined: the copy is archived.
func (w *web) takeDeclined(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var told struct {
		Invite string `json:"invite_id"`
	}
	if err := json.Unmarshal(body, &told); err != nil {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	invite, err := data.ConnectInviteByID(ctx, told.Invite)
	if err != nil || invite.Direction != "incoming" || invite.Server != "S"+strings.ToUpper(fingerprint(key)) {
		return nil, slackapi.Refuse("invite_not_found")
	}
	channel, err := data.ChannelByPK(ctx, 0, invite.Conversation)
	if err != nil {
		return nil, err
	}
	me, err := w.callerOf(ctx, data, firstWorkspace(channel), invite.InvitedBy)
	if err != nil {
		me = caller{data: data, workspace: store.Workspace{ID: firstWorkspace(channel), Org: channel.Org}}
	}
	// One declined or revoked already stays so; its copy is put away still.
	if err := data.Write(ctx, func(writer *store.Writer) error {
		return writer.DecideConnectInvite(invite.ID, "accepted", "declined", "", "", "", w.now())
	}); err != nil && !errors.Is(err, store.ErrMoved) {
		return nil, err
	}
	// Shared still by others' invitations here, the copy stays theirs: only
	// the one declined goes (connect_links.go).
	if takers, err := data.Takers(ctx, invite.Conversation); err != nil || len(takers) > 0 {
		if err == nil && !takers[invite.InvitedBy] {
			err = w.declinedLeaves(ctx, me, channel)
		}
		return map[string]any{}, err
	}
	if copy, err := data.ConversationByID(ctx, me.user.PK, me.workspace, channel.ID); err == nil && !copy.Frozen {
		return map[string]any{}, w.freezeCopy(ctx, me, copy, "")
	}
	return map[string]any{}, nil
}
