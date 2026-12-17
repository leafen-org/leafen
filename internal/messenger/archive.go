package messenger

import (
	"context"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

func (w *web) registerArchive(api *slackapi.API) {
	api.Handle(conversationsArchiveMethod, slackapi.Method{Authed: true, Effect: slackapi.Changing, Run: w.conversationsArchive})
	api.Handle(conversationsStartOverMethod, slackapi.Method{Authed: true, Effect: slackapi.Changing, Run: w.conversationsStartOver})
	api.Handle(conversationsUnarchiveMethod, slackapi.Method{Authed: true, Effect: slackapi.Changing, Run: w.conversationsUnarchive})
	api.Handle("admin.conversations.convertToPrivate", slackapi.Method{Authed: true, Effect: slackapi.Changing, Run: w.convertToPrivate})
}

// convertToPrivate turns a public channel private, as Slack's (its admin
// API's name, channel_id): a workspace admin or owner or one of its channel
// managers may, never for the general channel; its history and people stay,
// and from then on only its people read it — the workspace hears, so those
// outside drop it.
func (w *web) convertToPrivate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	if call.Args["channel"] == nil {
		call.Args["channel"] = call.Args["channel_id"]
	}
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return nil, err
	}
	switch {
	case channel.Kind == "private":
		return nil, slackapi.Refuse("channel_already_private")
	case channel.Kind != "public":
		return nil, slackapi.Refuse("method_not_supported_for_channel_type")
	case channel.General:
		return nil, slackapi.Refuse("cant_convert_general")
	}
	may, err := w.mayManage(ctx, me, channel)
	if err != nil {
		return nil, err
	}
	if !may {
		return nil, slackapi.Refuse("restricted_action")
	}
	// As Slack's, a line in the channel says so (channel_convert_to_private).
	if _, err := w.saySet(ctx, me, channel, func(writer *store.Writer) error { return writer.MakePrivate(channel.PK) },
		"channel_convert_to_private", "made this channel *private*. It can only be viewed or joined by invitation.", map[string]string{}); err != nil {
		return nil, err
	}
	w.sendToPlaces(ctx, me, channel, realtime.Event{"type": "channel_converted_to_private", "channel": channel.ID, "user": me.user.ID})
	return slackapi.Result{}, nil
}

// conversationsArchive archives a channel for everyone, as Slack's: anyone
// in it but a guest may (Slack's workspace setting as it comes), never the
// workspace's general channel; it says so in the channel, nothing more can
// be posted there, it leaves everyone's sidebar, and its people hear of it.
func (w *web) conversationsArchive(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	return w.setArchived(ctx, call, true)
}

// conversationsUnarchive brings an archived channel back, its people as
// they were; anyone in it but a guest may.
func (w *web) conversationsUnarchive(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	return w.setArchived(ctx, call, false)
}

func (w *web) setArchived(ctx context.Context, call *slackapi.Call, archive bool) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return nil, err
	}
	switch {
	case channel.Kind != "public" && channel.Kind != "private":
		return nil, slackapi.Refuse("method_not_supported_for_channel_type")
	case archive && channel.General:
		return nil, slackapi.Refuse("cant_archive_general")
	case archive && channel.Archived:
		return nil, slackapi.Refuse("already_archived")
	case !archive && !channel.Archived:
		return nil, slackapi.Refuse("not_archived")
	case !channel.IsMember:
		return nil, slackapi.Refuse("not_in_channel")
	}
	return slackapi.Result{}, w.archiveChannel(ctx, me, channel, archive)
}

// archiveChannel archives a channel or brings it back, and tells whoever
// sees it.
func (w *web) archiveChannel(ctx context.Context, me caller, channel store.Channel, archive bool) error {
	return w.archiveBy(ctx, me, channel, archive, "", false)
}

// freezeCopy ends the sharing of a copy of another server's channel here —
// its host took this server off it, or one of the two organizations
// disconnected — and archives it, frozen: as Slack's, never brought back
// here. Its line names the organization that did it, or whoever here did.
func (w *web) freezeCopy(ctx context.Context, me caller, channel store.Channel, organization string) error {
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.EndCopy(channel.PK, w.now()) }); err != nil {
		return err
	}
	if !channel.Archived {
		return w.archiveBy(ctx, me, channel, true, organization, true)
	}
	// Archived here before, it is frozen now: screens on it read it again.
	w.tellChannel(ctx, me, channel, realtime.Event{"type": "channel_unshared", "channel": channel.ID, "is_ext_shared": false})
	return nil
}

// archiveBy is archiveChannel by whom its line names: someone here, or
// another server's organization by its name; freezing, a copy's sharing
// ended.
func (w *web) archiveBy(ctx context.Context, me caller, channel store.Channel, archive bool, organization string, freezing bool) error {
	// A copy of another server's channel archived as its sharing ended is
	// frozen, as Slack's: never brought back here. One archived here while
	// still shared is only archived.
	if !archive && channel.Frozen {
		return slackapi.Refuse("channel_frozen")
	}
	subtype, text, event := "channel_archive", "archived the channel", "channel_archive"
	if !archive {
		subtype, text, event = "channel_unarchive", "un-archived the channel", "channel_unarchive"
	}
	if channel.Kind == "private" {
		event = map[bool]string{true: "group_archive", false: "group_unarchive"}[archive]
	}
	// Its line says so: it is no more to be brought back.
	fields := map[string]string{}
	if archive && freezing {
		fields["frozen"] = "1"
	}
	if organization != "" {
		fields["username"] = organization
	}
	_, err := w.saySet(ctx, me, channel, func(writer *store.Writer) error { return writer.SetArchived(channel.PK, archive, w.now()) },
		subtype, text, fields)
	if err != nil {
		return err
	}
	said := realtime.Event{"type": event, "channel": channel.ID, "user": me.user.ID}
	if archive && freezing {
		said["is_frozen"] = true
	}
	w.tellChannel(ctx, me, channel, said)
	// A copy brought back here, still shared, heard nothing of its host
	// while archived: what was said meanwhile comes, as when it is shared
	// again.
	if !archive && channel.Copy {
		if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.Fill(channel.PK) }); err != nil {
			return err
		}
		w.federation.fill(channel.PK)
	}
	return nil
}

// tellChannel tells whoever sees a conversation: its workspaces' people for
// a public channel, its members for any other.
func (w *web) tellChannel(ctx context.Context, me caller, channel store.Channel, said realtime.Event) {
	if channel.Kind == "public" {
		w.sendToPlaces(ctx, me, channel, said)
	} else if accounts, err := me.data.MemberAccounts(ctx, channel.PK); err == nil {
		w.live.Send(accounts, said)
	}
}
