package messenger

import (
	"context"
	"errors"
	"math"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Deleting a workspace, as its primary owner alone may: their person proves
// again that it is them right before (account.Checks.TakeReauth), an agent by
// its person's yes to that very deletion.

// deleteAction is what a proof for deleting a workspace names.
func deleteAction(workspace string) string { return "messenger.workspace.delete:" + workspace }

// primaryOwner is the caller as the primary owner of their workspace.
func (w *web) primaryOwner(ctx context.Context, call *slackapi.Call) (caller, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return me, err
	}
	self, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err == nil && self.Role != "primary_owner" {
		err = slackapi.Refuse("not_primary_owner")
	}
	return me, err
}

// workspaceDeletion says what goes with the workspace: how many apps, and
// whether the caller may delete it.
func (w *web) workspaceDeletion(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.primaryOwner(ctx, call)
	refusal := &slackapi.Error{}
	if errors.As(err, &refusal) && refusal.Code == "not_primary_owner" {
		return slackapi.Result{"can_delete": false}, nil
	} else if err != nil {
		return nil, err
	}
	apps, err := me.data.AppsMadeFor(ctx, me.workspace.ID)
	return slackapi.Result{"can_delete": true, "apps": apps, "action": deleteAction(me.workspace.ID)}, err
}

func (w *web) workspaceDelete(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.primaryOwner(ctx, call)
	if err != nil {
		return nil, err
	}
	if call.Token != nil || w.checks.TakeReauth == nil || call.Request == nil {
		return nil, slackapi.Refuse(account.ReauthRequired)
	}
	if err := w.checks.TakeReauth(call.Request, deleteAction(me.workspace.ID)); errors.Is(err, account.ErrReauthRequired) {
		return nil, slackapi.Refuse(account.ReauthRequired)
	} else if err != nil {
		return nil, err
	}
	// Servers in its channels are told first, while they are still there.
	shared, err := me.data.SharedFrom(ctx, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	for _, one := range shared {
		channel, err := me.data.ChannelByPK(ctx, 0, one)
		if err != nil {
			return nil, err
		}
		if len(channel.Workspaces) > 1 {
			continue
		}
		if err := w.unshareAll(ctx, me, channel); err != nil {
			return nil, err
		}
	}
	var gone store.DeletedWorkspace
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := w.audit(writer, me, "workspace_deleted", map[string]any{"type": "workspace", "workspace": map[string]any{"id": me.workspace.ID, "name": me.workspace.Name}}, nil); err != nil {
			return err
		}
		gone, err = writer.DeleteWorkspace(me.workspace, w.now())
		return err
	}); err != nil {
		return nil, err
	}
	w.people.forgetAll()
	w.apps.forget()
	w.bridges.anew()
	w.live.Send(gone.Accounts, realtime.Event{"type": "workspace_deleted", "team_id": me.workspace.ID})
	if !gone.Last {
		w.live.Send(gone.Accounts, workspaceChanged(workspaceChangedEventWire{}))
	}
	return slackapi.Result{"last": gone.Last}, nil
}

// keepGone lets go of what an organization whose last workspace was deleted
// still keeps: its conversations' messages and its files, but what a legal
// hold keeps.
func (w *web) keepGone(ctx context.Context, data *store.Store) {
	orgs, err := data.GoneOrganizations(ctx)
	if err != nil {
		return
	}
	for _, org := range orgs {
		places, err := data.RetentionPlaces(ctx, org)
		if err != nil {
			return
		}
		for _, place := range places {
			w.forgetIn(ctx, data, place.PK, math.MaxInt64)
		}
		for {
			files, err := data.FilesLeft(ctx, org, forgottenAtOnce)
			if err != nil || len(files) == 0 {
				break
			}
			for _, id := range files {
				found, err := data.FileByID(ctx, id)
				if err != nil || w.deleteFile(ctx, caller{data: data, workspace: store.Workspace{Org: org}}, found) != nil {
					return
				}
				w.canvases.close(id)
			}
		}
	}
}
