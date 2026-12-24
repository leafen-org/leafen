package messenger

import (
	"context"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// What a workspace's owners alone do: what reaches into every conversation,
// private channels and direct messages too — gathering them for a case, keeping
// them on a legal hold, the data loss prevention rules that read them and what
// they found, barriers between people —, the record of what was done, bringing
// another workspace's messages in under its people's names, exports made by
// themselves, how long what is said is kept, and asking everyone for a second
// sign-in step. Its administrators look after its people, channels and
// settings, and export its public channels.

// isOwner says whether a role owns the workspace.
func isOwner(role string) bool {
	return role == "owner" || role == "primary_owner"
}

// ownerOf is a call's caller as an owner of the workspace it is about.
func (w *web) ownerOf(ctx context.Context, call *slackapi.Call) (caller, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return me, err
	}
	return me, w.ownerOnly(ctx, me)
}

// ownerOnly refuses one who looks after the workspace without owning it.
func (w *web) ownerOnly(ctx context.Context, me caller) error {
	self, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err == nil && !isOwner(self.Role) {
		err = slackapi.Refuse("not_an_owner")
	}
	return err
}

// keepsChannel lets a channel's own message history be set by the
// workspace's owners, or by its administrators where the owners let them
// (data retention's override for administrators).
func (w *web) keepsChannel(do func(context.Context, caller, store.Channel, *slackapi.Call) error) func(context.Context, caller, store.Channel, *slackapi.Call) error {
	return func(ctx context.Context, me caller, channel store.Channel, call *slackapi.Call) error {
		self, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
		if err != nil {
			return err
		}
		if !isOwner(self.Role) {
			set, err := settingsOf(ctx, me.data, me.workspace.ID)
			if err != nil {
				return err
			}
			if set.RetentionOverride != "admin" {
				return slackapi.Refuse("not_an_owner")
			}
		}
		return do(ctx, me, channel, call)
	}
}
