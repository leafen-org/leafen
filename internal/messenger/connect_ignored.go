package messenger

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// An invitation another organization's person sent someone here by name,
// ignored, as Slack's directory has it: it goes from among theirs, and whoever
// sent it hears nothing. They may block its sender too: no invitation of
// theirs reaches them again (takeDirect) until they let them, in their
// preferences — Slack's support does that there, here the list itself. The
// methods are the messenger's own; Slack publishes none for it.

func (w *web) registerConnectIgnored(api *slackapi.API) {
	api.Handle("conversations.ignoreSharedInvite", changing(w.ignoreSharedInvite))
	api.Handle("users.blockedInviters.list", reading(w.blockedInviters))
	api.Handle("users.blockedInviters.remove", changing(w.allowInviter))
}

// inviterOf is who sent an invitation from another server, as it said.
func inviterOf(invite store.IncomingInvite) store.BlockedInviter {
	var about struct {
		Team struct {
			Name string `json:"name"`
		} `json:"inviting_team"`
		Inviter struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"inviting_user"`
	}
	_ = json.Unmarshal([]byte(invite.About), &about)
	return store.BlockedInviter{Server: invite.Server, ID: about.Inviter.ID, Name: about.Inviter.Name, Team: about.Team.Name}
}

// ignoreSharedInvite ignores an invitation of the caller's (invite_id) that
// waits, or was ignored before; with block, its sender's every one, now and
// later.
func (w *web) ignoreSharedInvite(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	invite, err := me.data.IncomingInviteByID(ctx, arg(call, "invite_id"))
	if err != nil {
		return nil, found(err, "invite_not_found")
	}
	if invite.User != me.user.PK || invite.Status != "pending" && invite.Status != "ignored" {
		return nil, slackapi.Refuse("invite_not_found")
	}
	going := []store.IncomingInvite{invite}
	by, block := inviterOf(invite), flag(call, "block")
	if block {
		waiting, err := me.data.IncomingInvites(ctx, me.user.PK, false)
		if err != nil {
			return nil, err
		}
		for _, one := range waiting {
			if sent := inviterOf(one); sent.Server == by.Server && sent.ID == by.ID {
				going = append(going, one)
			}
		}
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		for _, one := range going {
			if err := writer.IgnoreIncomingInvite(one.ID); err != nil {
				return err
			}
		}
		if !block {
			return nil
		}
		return writer.BlockInviter(me.user.PK, by, true)
	}); err != nil {
		return nil, err
	}
	// The person's other windows read what waits again.
	w.live.Send([]string{me.account.UserID}, realtime.Event{"type": "connect_invite_received", "invite_id": invite.ID})
	return slackapi.Result{}, nil
}

// blockedInviterID names a blocked sender in an answer: their server and the
// ID they have there.
func blockedInviterID(one store.BlockedInviter) string { return one.Server + "/" + one.ID }

// blockedInviters are those whose invitations the caller blocked.
func (w *web) blockedInviters(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	blocked, err := me.data.BlockedInviters(ctx, me.user.PK)
	if err != nil {
		return nil, err
	}
	listed := []map[string]any{}
	for _, one := range blocked {
		listed = append(listed, map[string]any{"id": blockedInviterID(one), "name": one.Name, "team_name": one.Team})
	}
	return slackapi.Result{"blocked": listed}, nil
}

// allowInviter lets a blocked sender's invitations come to the caller again.
func (w *web) allowInviter(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	server, id, named := strings.Cut(arg(call, "id"), "/")
	if !named {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	return slackapi.Result{}, me.data.Write(ctx, func(writer *store.Writer) error {
		return writer.BlockInviter(me.user.PK, store.BlockedInviter{Server: server, ID: id}, false)
	})
}

// blocksInviter says whether someone here blocked a sender of another
// server's.
func blocksInviter(ctx context.Context, data *store.Store, user int64, server, sender string) (bool, error) {
	blocked, err := data.BlockedInviters(ctx, user)
	return slices.ContainsFunc(blocked, func(one store.BlockedInviter) bool { return one.Server == server && one.ID == sender }), err
}
