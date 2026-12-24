package messenger

import (
	"context"
	"slices"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Making a public channel private, or a private one public again (by the Web
// API's admin names, channel_id). Who may is decided here alone, by the account
// types (역할 및 권한 › 계정 유형, account_types.go): the kinds of account the
// workspace's table gives it as it stands — as it begins, or as its owners
// narrowed it —, the organization's administrators, and, to make one private,
// the channel's managers while the owners haven't narrowed who may. Both calls
// ask it, an agent's person is asked by it first, and a channel's details offer
// the change by it (conversations.info's can_change_privacy).

func (w *web) registerChannelPrivacy(api *slackapi.API) {
	api.Handle("admin.conversations.convertToPrivate", slackapi.Method{Authed: true, Effect: slackapi.Changing, Run: w.convertToPrivate})
	api.Handle("admin.conversations.convertToPublic", changing(w.convertToPublic))
}

// mayChangePrivacy says whether the caller may make a channel the other
// kind: a public one private, a private one public.
func (w *web) mayChangePrivacy(ctx context.Context, me caller, channel store.Channel) (bool, error) {
	key := "public_to_private"
	switch channel.Kind {
	case "private":
		key = "private_to_public"
	case "public":
	default:
		return false, nil
	}
	self, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err != nil || self.Role == "primary_owner" {
		return err == nil, err
	}
	set, err := rulesOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return false, err
	}
	settled, err := settingsOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return false, err
	}
	edited, err := accountPermissionsOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return false, err
	}
	for _, row := range accountRows(set, settled, edited) {
		if row.Key == key && slices.Contains(row.Allowed, self.Role) {
			return true, nil
		}
	}
	if org, err := me.data.OrgRole(ctx, me.workspace.Org, me.user.PK); err != nil || isAdmin(org) {
		return err == nil, err
	}
	if _, narrowed := edited[key]; narrowed || key != "public_to_private" {
		return false, nil
	}
	managers, err := me.data.Managers(ctx, channel.PK)
	return slices.Contains(managers, me.user.ID), err
}

// mayChangePrivacyOf refuses the change to whom it isn't open.
func (w *web) mayChangePrivacyOf(ctx context.Context, me caller, channel store.Channel) error {
	may, err := w.mayChangePrivacy(ctx, me, channel)
	if err == nil && !may {
		err = slackapi.Refuse("restricted_action")
	}
	return err
}

// convertToPrivate turns a public channel private, never the general
// channel; its history and people stay, and from then on only its people
// read it — the workspace hears, so those outside drop it.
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
	if err := w.mayChangePrivacyOf(ctx, me, channel); err != nil {
		return nil, err
	}
	before, err := me.data.Readers(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	// A line in the channel says so (channel_convert_to_private).
	if _, err := w.saySet(ctx, me, channel, func(writer *store.Writer) error { return writer.MakePrivate(channel.PK) },
		"channel_convert_to_private", "made this channel *private*. Seeing or joining it now takes an invitation.", map[string]string{}); err != nil {
		return nil, err
	}
	w.tellChannel(ctx, me, channel, realtime.Event{"type": "channel_converted_to_private", "channel": channel.ID, "user": me.user.ID}, before...)
	return slackapi.Result{}, nil
}

// convertToPublic makes a private channel public: every member of the
// workspace may then read it, its earlier messages too, and join it. Who is
// no administrator of the workspace or its organization learns nothing of a
// channel by it.
func (w *web) convertToPublic(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	self, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err != nil {
		return nil, err
	}
	if org, err := me.data.OrgRole(ctx, me.workspace.Org, me.user.PK); err != nil {
		return nil, err
	} else if !isAdmin(self.Role) && !isAdmin(org) {
		return nil, slackapi.Refuse("not_an_admin")
	}
	channel, err := w.anyChannel(ctx, me, channelsID(call))
	switch {
	case err != nil:
		return nil, err
	case channel.Kind != "private":
		return nil, slackapi.Refuse("channel_already_public")
	}
	if err := w.mayChangePrivacyOf(ctx, me, channel); err != nil {
		return nil, err
	}
	// A line in the channel says so (channel_convert_to_public).
	if _, err := w.saySet(ctx, me, channel, func(writer *store.Writer) error { return writer.MakePublic(channel.PK) },
		"channel_convert_to_public", "made this channel *public*. Any member of the workspace can see it and join.", map[string]string{}); err != nil {
		return nil, err
	}
	w.tellChannel(ctx, me, channel, realtime.Event{"type": "channel_converted_to_public", "channel": channel.ID, "user": me.user.ID})
	return slackapi.Result{}, w.auditChannel(ctx, me, channel, "private_channel_converted_to_public")
}

// privacy asks an agent's person before it makes a channel private or
// public, as they may themselves; making one public is said to open it.
func (asked *question) privacy() error {
	if asked.call.Args["channel_id"] == nil {
		asked.call.Args["channel_id"] = arg(asked.call, "channel")
	}
	channel, err := asked.web.anyChannel(asked.ctx, asked.me, arg(asked.call, "channel_id"))
	if err != nil {
		return err
	}
	if err := asked.web.mayChangePrivacyOf(asked.ctx, asked.me, channel); err != nil {
		return err
	}
	if asked.call.Method == "admin.conversations.convertToPublic" {
		asked.add("지난 메시지까지 모든 멤버가 읽을 수 있게 됩니다.", "Every member can then read it, its earlier messages too.")
	}
	asked.to = "#" + short(channel.Name, 80)
	return nil
}

// changePrivacyOn says on a channel's object whether the reader may make it
// the other kind, as its details offer it; never the general channel.
func (w *web) changePrivacyOn(ctx context.Context, me caller, channel store.Channel, object *conversationWire) error {
	if channel.General || channel.Kind != "public" && channel.Kind != "private" {
		return nil
	}
	var err error
	object.CanChangePrivacy, err = w.mayChangePrivacy(ctx, me, channel)
	return err
}
