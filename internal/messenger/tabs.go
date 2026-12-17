package messenger

import (
	"context"
	"errors"
	"slices"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A conversation's tabs: what its people keep at its top beside its
// messages — its canvases (and its lists), each a file. Slack's client adds,
// renames, orders and takes them off by methods it doesn't publish; these
// ones' names are ours, what they answer is Slack's properties.tabs.
func (w *web) registerTabs(api *slackapi.API) {
	api.Handle("conversations.tabs.list", reading(w.tabsList))
	api.Handle("conversations.tabs.add", changing(w.tabsAdd))
	api.Handle("conversations.tabs.remove", changing(w.tabsRemove))
	api.Handle("conversations.tabs.rename", changing(w.tabsRename))
	api.Handle("conversations.tabs.reorder", changing(w.tabsReorder))
	api.Handle("conversations.tabs.setPostUpdates", changing(w.tabsPostUpdates))
	api.Handle("conversations.tabs.setHidden", changing(w.tabsSetHidden))
}

// mostTabs is how many tabs a conversation keeps.
const mostTabs = 50

// tabID makes a tab's ID, Slack's Ct and letters.
func tabID() (string, error) { return ids.Named("Ct", 12) }

// tabChannel is a conversation whose tabs the caller may change: one they
// are in and that still goes on.
func (w *web) tabChannel(ctx context.Context, me caller, id string) (store.Channel, error) {
	channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return channel, slackapi.Refuse("channel_not_found")
	case err != nil:
		return channel, err
	case !channel.IsMember:
		return channel, slackapi.Refuse("not_in_channel")
	case channel.Archived:
		return channel, slackapi.Refuse("is_archived")
	}
	return channel, nil
}

func tabObjects(tabs []store.Tab) []map[string]any {
	objects := []map[string]any{}
	for _, tab := range tabs {
		if slices.Contains(store.BuiltInTabs, tab.Kind) {
			// A built-in tab says only where it stands and whether it was
			// shown or hidden on purpose.
			object := map[string]any{"id": tab.ID, "type": tab.Kind, "label": ""}
			if tab.Hidden != nil {
				object["is_hidden"] = *tab.Hidden
			}
			objects = append(objects, object)
			continue
		}
		object := map[string]any{"id": tab.ID, "type": tab.Kind, "label": tab.Label,
			"data": map[string]any{"file_id": tab.Target, "title": tab.Title, "is_empty": tab.Empty}}
		if tab.Kind == "canvas" {
			object["post_updates"] = !tab.Quiet
		}
		objects = append(objects, object)
	}
	return objects
}

// announceTabs tells a conversation's people that its tabs changed.
func (w *web) announceTabs(ctx context.Context, me caller, channel store.Channel) {
	tabs, err := me.data.Tabs(ctx, channel.PK)
	if err != nil {
		return
	}
	if accounts, err := me.data.MemberAccounts(ctx, channel.PK); err == nil {
		w.live.Send(accounts, realtime.Event{"type": "conversation_tabs_changed", "channel": channel.ID, "tabs": tabObjects(tabs)})
	}
}

func (w *web) tabsList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return nil, err
	}
	tabs, err := me.data.Tabs(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	own, empty, err := me.data.ChannelCanvas(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	has, err := me.data.HasFilesOrLinks(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	answer := slackapi.Result{"tabs": tabObjects(tabs), "has_files": has}
	if own != "" {
		answer["canvas"] = map[string]any{"file_id": own, "is_empty": empty}
	}
	return answer, nil
}

// tabsAdd puts a canvas or a list the caller may open at a conversation's top; its
// people may then open it, and write it when the caller may.
func (w *web) tabsAdd(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.tabChannel(ctx, me, arg(call, "channel"))
	if err != nil {
		return nil, err
	}
	file, access, err := w.givenByID(ctx, me, arg(call, "file_id"))
	if err == nil && channel.ExtShared {
		kind := map[bool]string{true: "lists", false: "canvases"}[file.Filetype == store.ListFiletype]
		if err := w.refuseAcross(ctx, me, me.workspace.ID, kind); err != nil {
			return nil, err
		}
	}
	if errors.Is(err, store.ErrNotFound) {
		return nil, slackapi.Refuse("file_not_found")
	} else if err != nil {
		return nil, err
	}
	kind := "canvas"
	if file.Filetype == store.ListFiletype {
		kind = "list"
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
		if id, err = writer.AddTab(id, channel.PK, kind, file.ID, "", me.user.PK, w.now()); err != nil || access == "read" {
			return err
		}
		given := arg(call, "access_level")
		if given != "read" {
			given = "write"
		}
		return writer.GrantFile(file.PK, store.FileGrant{Conversation: channel.PK, Access: given})
	}); err != nil {
		return nil, err
	}
	if kind == "canvas" {
		w.canvases.noteCanvasNow(ctx, me.data, file)
	}
	w.announceTabs(ctx, me, channel)
	w.announceGiven(ctx, me, file)
	return slackapi.Result{"tab": map[string]any{"id": id}}, nil
}

// changeTabs changes the tabs of the conversation a call names.
func (w *web) changeTabs(ctx context.Context, call *slackapi.Call, change func(*store.Writer, store.Channel) error) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.tabChannel(ctx, me, arg(call, "channel"))
	if err != nil {
		return nil, err
	}
	err = me.data.Write(ctx, func(writer *store.Writer) error { return change(writer, channel) })
	if errors.Is(err, store.ErrNotFound) {
		return nil, slackapi.Refuse("tab_not_found")
	} else if err != nil {
		return nil, err
	}
	w.announceTabs(ctx, me, channel)
	return slackapi.Result{}, nil
}

func (w *web) tabsRemove(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	return w.changeTabs(ctx, call, func(writer *store.Writer, channel store.Channel) error {
		return writer.RemoveTab(channel.PK, arg(call, "tab_id"))
	})
}

func (w *web) tabsRename(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	label := arg(call, "label")
	if utf8.RuneCountInString(label) > 80 {
		return nil, slackapi.Refuse("name_too_long")
	}
	return w.changeTabs(ctx, call, func(writer *store.Writer, channel store.Channel) error {
		return writer.RenameTab(channel.PK, arg(call, "tab_id"), label)
	})
}

// tabsPostUpdates says whether a canvas tab tells its conversation of the
// canvas's updates (Slack's tab menu: "Don't post canvas updates to
// channel"), for everyone there; one who may post there changes it.
func (w *web) tabsPostUpdates(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.tabChannel(ctx, me, arg(call, "channel"))
	if err != nil {
		return nil, err
	}
	if err := w.mayPost(ctx, me, channel, false, false, ""); err != nil {
		return nil, err
	}
	return w.changeTabs(ctx, call, func(writer *store.Writer, channel store.Channel) error {
		return writer.SetTabUpdates(channel.PK, arg(call, "tab_id"), flag(call, "post_updates"))
	})
}

// tabsReorder orders a conversation's tabs; a built-in one not yet kept
// may be named by its kind (pins, files, workflows).
func (w *web) tabsReorder(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	ids, err := names(call, "tab_ids")
	if err != nil {
		return nil, err
	}
	made, err := builtInIDs()
	if err != nil {
		return nil, err
	}
	return w.changeTabs(ctx, call, func(writer *store.Writer, channel store.Channel) error {
		for i, id := range ids {
			if slices.Contains(store.BuiltInTabs, id) {
				if ids[i], err = writer.BuiltInTab(channel.PK, id, made, w.now()); err != nil {
					return err
				}
			}
		}
		return writer.OrderTabs(channel.PK, ids)
	})
}

// builtInIDs are IDs for a conversation's built-in tabs, should they be kept now.
func builtInIDs() (map[string]string, error) {
	made := map[string]string{}
	for _, kind := range store.BuiltInTabs {
		id, err := tabID()
		if err != nil {
			return nil, err
		}
		made[kind] = id
	}
	return made, nil
}

// tabsSetHidden shows a conversation's built-in tab (its pins, files and
// links, workflows) whatever it holds, or hides it, as Slack's tab manager.
func (w *web) tabsSetHidden(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	kind := arg(call, "type")
	if !slices.Contains(store.BuiltInTabs, kind) {
		return nil, slackapi.Refuse("invalid_tab_type")
	}
	made, err := builtInIDs()
	if err != nil {
		return nil, err
	}
	return w.changeTabs(ctx, call, func(writer *store.Writer, channel store.Channel) error {
		return writer.ShowTab(channel.PK, kind, made, arg(call, "hidden") != "true", w.now())
	})
}
