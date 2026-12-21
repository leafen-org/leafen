package messenger

import (
	"context"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// fileTab is the kind a file of a conversation's own is kept under as one of
// its tabs, as Slack's "탭으로 추가" puts one there: the table's kind for a
// tab of anything but a canvas, a list or a folder. It is told as a file's.
const fileTab = "custom"

// addFileTab puts a file shared in a conversation at its top, shown there
// whole: its people read it already where it was shared, and nobody is
// given more of it. A channel shared with other servers takes none, as
// their people's servers don't hold its bytes.
func (w *web) addFileTab(ctx context.Context, me caller, channel store.Channel, file store.File) (slackapi.Result, error) {
	if file.Deleted || file.Org != me.workspace.Org || file.StoredKey == "" {
		return nil, slackapi.Refuse("file_not_found")
	}
	shared, err := me.data.SharedIn(ctx, file.PK, channel.PK)
	if err != nil {
		return nil, err
	}
	if !shared {
		return nil, slackapi.Refuse("file_not_found")
	}
	if channel.ExtShared {
		return nil, slackapi.Refuse("restricted_action")
	}
	tabs, err := me.data.Tabs(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	if len(tabs) >= mostTabs {
		return nil, slackapi.Refuse("too_many_tabs")
	}
	id, err := tabID()
	if err != nil {
		return nil, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		id, err = writer.AddTab(id, channel.PK, fileTab, file.ID, "", me.user.PK, w.now())
		return err
	}); err != nil {
		return nil, err
	}
	w.announceTabs(ctx, me, channel)
	return slackapi.Result{"tab": map[string]any{"id": id}}, nil
}
