package messenger

import (
	"context"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// eraseChannel deletes a channel for everyone at once; its messages go with
// the next clean-up, but for what a legal hold keeps.
func (w *web) eraseChannel(ctx context.Context, me caller, channel store.Channel) error {
	if channel.General {
		return slackapi.Refuse("cant_delete_general")
	}
	accounts, err := me.data.MemberAccounts(ctx, channel.PK)
	if err != nil {
		return err
	}
	// Who were in it, for the apps to hear of it: gone with it once erased.
	members, err := me.data.MemberIDs(ctx, channel.PK)
	if err != nil {
		return err
	}
	if err := w.unshareAll(ctx, me, channel); err != nil {
		return err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.Erase(channel.PK, w.now()) }); err != nil {
		return err
	}
	places := channel.Workspaces
	if len(places) == 0 {
		places = []string{me.workspace.ID}
	}
	event := realtime.Event{"type": "channel_deleted", "channel": channel.ID, "user": me.user.ID, placesKey: places}
	if channel.Kind == "public" {
		w.sendToPlaces(ctx, me, channel, event)
	} else {
		event["type"], event[membersKey] = "group_deleted", members
		w.live.Send(accounts, event)
	}
	return nil
}
