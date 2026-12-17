package messenger

import (
	"context"
	"errors"
	"strconv"

	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Inviting where only administrators may, as Slack's: a member asks, the
// administrators hear of it from Slackbot (invite_request_cards.go), and one
// says yes (the invitation goes out as the member's) or no
// (admin.inviteRequests.*).

func (w *web) registerInviteRequests(api *slackapi.API) {
	api.Handle("admin.inviteRequests.list", reading(w.inviteRequests("")))
	api.Handle("admin.inviteRequests.approved.list", reading(w.inviteRequests("approved")))
	api.Handle("admin.inviteRequests.denied.list", reading(w.inviteRequests("denied")))
	api.Handle("admin.inviteRequests.approve", changing(w.inviteDecided("approved")))
	api.Handle("admin.inviteRequests.deny", changing(w.inviteDecided("denied")))
}

// askInvite asks the administrators to invite an address.
func (w *web) askInvite(ctx context.Context, me caller, invite store.Invite) error {
	id, err := ids.Named("Ir", 10)
	if err != nil {
		return err
	}
	request := store.InviteRequest{ID: id, Workspace: me.workspace.ID, Email: invite.Email, Role: invite.Role, Channels: invite.Channels,
		Reason: invite.Message, RequestedBy: me.user.PK, CreatedAt: w.now().Unix(), GuestUntil: invite.GuestUntil}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.AskInvite(request) }); err != nil {
		return err
	}
	w.tellInviteRequest(ctx, me, request)
	w.toAdministrators(ctx, me, realtime.Event{"type": "invite_requested", "invite_request": map[string]any{"id": id, "email": invite.Email}})
	return nil
}

// toAdministrators sends an event to those who look after a workspace.
func (w *web) toAdministrators(ctx context.Context, me caller, event realtime.Event) {
	members, err := me.data.Members(ctx, me.workspace)
	if err != nil {
		return
	}
	accounts := []string{}
	for _, one := range members {
		if isAdmin(one.Role) && !one.Deactivated {
			accounts = append(accounts, one.AccountID)
		}
	}
	w.live.Send(accounts, event)
}

func (w *web) inviteRequests(decision string) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, err := w.adminIn(ctx, call)
		if err != nil {
			return nil, err
		}
		after, _ := strconv.Atoi(arg(call, "cursor"))
		limit, err := number(call, "limit", 100)
		if err != nil || limit < 1 || limit > 1000 {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		list, err := me.data.InviteRequests(ctx, me.workspace.ID, decision, max(0, after), limit+1)
		if err != nil {
			return nil, err
		}
		next := ""
		if len(list) > limit {
			list, next = list[:limit], strconv.Itoa(max(0, after)+limit)
		}
		objects := []map[string]any{}
		for _, one := range list {
			people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{one.RequestedBy, one.DecidedBy})
			if err != nil {
				return nil, err
			}
			channels := []map[string]any{}
			for _, pk := range one.Channels {
				if channel, err := me.data.ChannelByPK(ctx, me.user.PK, pk); err == nil {
					channels = append(channels, map[string]any{"id": channel.ID, "name": channel.Name})
				}
			}
			request := map[string]any{"id": one.ID, "email": one.Email, "date_created": one.CreatedAt, "requester_ids": []string{people[one.RequestedBy].ID}, "channel_ids": channels, "invite_type": one.Role, "request_reason": one.Reason,
				"date_expire": 0, "is_resend": false, "team": map[string]any{"id": me.workspace.ID, "name": me.workspace.Name, "domain": me.workspace.Domain}}
			if decision == "" {
				objects = append(objects, request)
				continue
			}
			objects = append(objects, map[string]any{"invite_request": request, decision + "_by": map[string]any{"actor_type": "user", "actor_id": people[one.DecidedBy].ID}, "date_" + decision: one.DecidedAt})
		}
		name := map[string]string{"": "invite_requests", "approved": "approved_requests", "denied": "denied_requests"}[decision]
		return slackapi.Result{name: objects, "response_metadata": map[string]any{"next_cursor": next}}, nil
	}
}

// inviteDecided says yes or no to a request; a yes sends the invitation.
func (w *web) inviteDecided(decision string) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, err := w.adminIn(ctx, call)
		if err != nil {
			return nil, err
		}
		one, err := me.data.InviteRequestByID(ctx, me.workspace.ID, arg(call, "invite_request_id"))
		if err == nil && one.Decision != "" {
			err = store.ErrNotFound
		}
		if err != nil {
			return nil, found(err, "invite_request_not_found")
		}
		result := map[string]any{"email": one.Email}
		if decision == "approved" {
			invite, err := me.data.InviteTo(ctx, me.workspace.ID, one.Email)
			if errors.Is(err, store.ErrNotFound) || err == nil && !invite.Waits(w.now()) {
				if invite.ID, err = ids.Named("I", 10); err != nil {
					return nil, err
				}
				invite.CreatedAt = w.now().Unix()
			} else if err != nil {
				return nil, err
			}
			invite.Workspace, invite.Email, invite.Role, invite.Channels, invite.Message = me.workspace.ID, one.Email, one.Role, one.Channels, one.Reason
			invite.InvitedBy, invite.ExpiresAt, invite.GuestUntil = one.RequestedBy, w.now().Add(inviteLife).Unix(), one.GuestUntil
			if err := w.invite(ctx, me, invite); err != nil {
				return nil, err
			}
			if err := w.handInvite(ctx, me, invite, result); err != nil {
				return nil, err
			}
		}
		if err := me.data.Write(ctx, func(writer *store.Writer) error {
			if err := writer.DecideInvite(me.workspace.ID, one.ID, decision, me.user.PK, w.now()); err != nil {
				return err
			}
			return w.audit(writer, me, "invite_request_"+decision, map[string]any{"type": "invite", "invite": map[string]any{"id": one.ID, "name": one.Email}}, nil)
		}); err != nil {
			return nil, found(err, "invite_request_not_found")
		}
		w.settleRequest(ctx, me, one, decision)
		w.toAdministrators(ctx, me, realtime.Event{"type": "invite_requested"})
		answer := slackapi.Result{}
		for name, value := range result {
			answer[name] = value
		}
		return answer, nil
	}
}
