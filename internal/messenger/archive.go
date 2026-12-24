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
	w.registerChannelPrivacy(api)
}

// conversationsArchive archives a channel for everyone: anyone in it but a
// guest may (the workspace's setting as it comes), or who manages it alone by
// its rules, never the workspace's general channel; it says so in the channel, nothing more can be posted there,
// it leaves everyone's sidebar, and its people hear of it.
func (w *web) conversationsArchive(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	return w.setArchived(ctx, call, true)
}

// conversationsUnarchive brings an archived channel back, its people as
// they were; anyone in it but a guest may.
func (w *web) conversationsUnarchive(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	return w.setArchived(ctx, call, false)
}

func (w *web) setArchived(ctx context.Context, call *slackapi.Call, archive bool) (slackapi.Result, error) {
	me, channel, err := w.archivable(ctx, call, archive)
	if err != nil {
		return nil, err
	}
	return slackapi.Result{}, w.archiveChannel(ctx, me, channel, archive)
}

// archivable is the channel a call archives or brings back; a refusal where
// it can't.
func (w *web) archivable(ctx context.Context, call *slackapi.Call, archive bool) (caller, store.Channel, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return me, store.Channel{}, err
	}
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return me, channel, err
	}
	switch {
	case channel.Kind != "public" && channel.Kind != "private":
		err = slackapi.Refuse("method_not_supported_for_channel_type")
	case archive && channel.General:
		err = slackapi.Refuse("cant_archive_general")
	case archive && channel.Archived:
		err = slackapi.Refuse("already_archived")
	case !archive && !channel.Archived:
		err = slackapi.Refuse("not_archived")
	case !channel.IsMember:
		err = slackapi.Refuse("not_in_channel")
	case !archive && channel.Frozen:
		err = slackapi.Refuse("channel_frozen")
	case archive:
		err = w.refuseAct(ctx, me, channel, "can_archive")
	}
	return me, channel, err
}

// archiveChannel archives a channel or brings it back, and tells whoever
// sees it.
func (w *web) archiveChannel(ctx context.Context, me caller, channel store.Channel, archive bool) error {
	return w.archiveBy(ctx, me, channel, archive, "", false)
}

// freezeCopy ends the sharing of a copy of another server's channel here —
// its host took this server off it, or one of the two organizations
// disconnected — and archives it, frozen: never brought back here. Its line
// names the organization that did it, or whoever here did.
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
	// frozen: never brought back here. One archived here while still shared is
	// only archived.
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
