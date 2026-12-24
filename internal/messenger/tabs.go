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
// messages — its canvases (and its lists), each a file. The Web API has no
// methods to add, rename, order or take them off; these ones' names are ours,
// what they answer is the Web API's properties.tabs.
func (w *web) registerTabs(api *slackapi.API) {
	api.Handle(conversationsTabsListMethod, reading(w.tabsList))
	api.Handle(conversationsTabsAddMethod, changing(w.tabsAdd))
	api.Handle(conversationsTabsRemoveMethod, changing(w.tabsRemove))
	api.Handle(conversationsTabsRenameMethod, changing(w.tabsRename))
	api.Handle(conversationsTabsReorderMethod, changing(w.tabsReorder))
	api.Handle(conversationsTabsSetPostUpdatesMethod, changing(w.tabsPostUpdates))
	api.Handle(conversationsTabsSetHiddenMethod, changing(w.tabsSetHidden))
}

// mostTabs is how many tabs a conversation keeps.
const mostTabs = 50

// tabID makes a tab's ID, Ct and letters.
func tabID() (string, error) { return ids.Named("Ct", 12) }

// topChange is a change to what stands at a conversation's top.
type topChange int

const (
	// tabRow is one to the row of tabs itself: a tab added — a canvas, a list
	// or a folder made there among them —, taken off, moved, shown or hidden.
	tabRow topChange = iota
	// tabInside is one to what a tab holds or is called: a folder's links and
	// files, its name, its going. It stays everyone's there whatever the
	// channel's rule says of the row.
	tabInside
)

// tabChannel is a conversation whose top the caller may change so: one they
// are in and that still goes on, by its rule of who changes its tabs. Every
// method that adds, changes or takes away a tab, a folder, or a link or a
// file in one asks here, and nowhere else.
func (w *web) tabChannel(ctx context.Context, me caller, id string, what topChange) (store.Channel, error) {
	channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id)
	switch {
	case errors.Is(err, store.ErrNotFound), err == nil && !readable(me, channel):
		return channel, slackapi.Refuse("channel_not_found")
	case err != nil:
		return channel, err
	case !channel.IsMember:
		return channel, slackapi.Refuse("not_in_channel")
	case channel.Archived:
		return channel, slackapi.Refuse("is_archived")
	}
	if what == tabInside {
		return channel, nil
	}
	return channel, w.refuseAct(ctx, me, channel, "can_change_tabs")
}

// tabObjects are tabs as they are told: a folder's only to a screen that
// asks for them, as one that doesn't know them would take it for a canvas.
func tabObjects(tabs []store.Tab, folders bool) []conversationTabWire {
	objects := []conversationTabWire{}
	for _, tab := range tabs {
		if tab.Kind == store.FolderTab {
			if folders {
				objects = append(objects, conversationTabWire{ID: tab.ID, Type: "folder", Data: &conversationTabDataWire{FolderID: tab.Target, Title: tab.Title}})
			}
			continue
		}
		if slices.Contains(store.BuiltInTabs, tab.Kind) {
			// A built-in tab says only where it stands and whether it was
			// shown or hidden on purpose.
			objects = append(objects, conversationTabWire{ID: tab.ID, Type: tab.Kind, IsHidden: tab.Hidden})
			continue
		}
		kind := tab.Kind
		if kind == fileTab {
			kind = "file"
		}
		empty, posts := tab.Empty, !tab.Quiet
		object := conversationTabWire{ID: tab.ID, Type: kind, Label: tab.Label,
			Data: &conversationTabDataWire{FileID: tab.Target, Title: tab.Title, IsEmpty: &empty}}
		if tab.Kind == "canvas" {
			object.PostUpdates = &posts
		}
		objects = append(objects, object)
	}
	return objects
}

// tabsChangedEvent tells a conversation's people its tabs as they are now.
func tabsChangedEvent(channel string, tabs []store.Tab) realtime.Event {
	return realtime.Event(slackapi.Fields(conversationTabsChangedEventWire{Type: conversationTabsChangedEvent, Channel: channel, Tabs: tabObjects(tabs, false)}))
}

// announceTabs tells a conversation's people that its tabs changed.
func (w *web) announceTabs(ctx context.Context, me caller, channel store.Channel) {
	tabs, err := me.data.Tabs(ctx, channel.PK)
	if err != nil {
		return
	}
	if accounts, err := me.data.MemberAccounts(ctx, channel.PK); err == nil {
		w.live.Send(accounts, tabsChangedEvent(channel.ID, tabs))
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
	has, err := me.data.HasFiles(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	ordered, err := me.data.TabsOrdered(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	answer := tabsListAnswer{Tabs: tabObjects(tabs, flag(call, "folders")), HasFiles: has, IsOrdered: ordered}
	if own != "" {
		answer.Canvas = &conversationOwnCanvasWire{FileID: own, IsEmpty: empty}
	}
	return slackapi.Answer(answer), nil
}

// tabsAdd puts a canvas or a list the caller may open at a conversation's top; its
// people may then open it, and write it, when the caller may give it to them
// (givesAtTop).
func (w *web) tabsAdd(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.tabChannel(ctx, me, arg(call, "channel"), tabRow)
	if err != nil {
		return nil, err
	}
	if plain, err := me.data.FileByID(ctx, arg(call, "file_id")); err == nil && !plain.Given() {
		return w.addFileTab(ctx, me, channel, plain)
	}
	file, access, err := w.givenByID(ctx, me, arg(call, "file_id"))
	// One another server keeps is put here by that server's people alone:
	// the others who may open it can't share it on.
	keeper := fileKeeper(file)
	if err == nil && keeper != "" && keeper != me.remote {
		err = store.ErrNotFound
	}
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
	gives, err := w.givesAtTop(ctx, me, file, access)
	if err != nil {
		return nil, err
	}
	id, err := tabID()
	if err != nil {
		return nil, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		// Who opens one another server keeps is that server's to say.
		if id, err = writer.AddTab(id, channel.PK, kind, file.ID, "", me.user.PK, w.now()); err != nil || !gives || keeper != "" {
			return err
		}
		return writer.GrantFile(file.PK, tabGrant(call, channel.PK))
	}); err != nil {
		return nil, err
	}
	if kind == "canvas" && keeper == "" {
		w.canvases.noteCanvasNow(ctx, me.data, file)
	}
	w.announceTabs(ctx, me, channel)
	w.announceGiven(ctx, me, file)
	return slackapi.Answer(tabsAddAnswer{Tab: conversationTabAddedWire{ID: id}}), nil
}

// tabGrant is what a tab gives its conversation's people of the file it
// puts there: as its access_level asks, to write it without one.
func tabGrant(call *slackapi.Call, conversation int64) store.FileGrant {
	grant := store.FileGrant{Conversation: conversation, Access: "write"}
	switch arg(call, "access_level") {
	case "read":
		grant.Access = "read"
	case store.AccessComment:
		grant.Access, grant.Comments = "read", true
	}
	return grant
}

// changeTabs changes the tabs of the conversation a call names.
func (w *web) changeTabs(ctx context.Context, call *slackapi.Call, what topChange, change func(*store.Writer, store.Channel) error) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.tabChannel(ctx, me, arg(call, "channel"), what)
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
	return w.changeTabs(ctx, call, tabRow, func(writer *store.Writer, channel store.Channel) error {
		return writer.RemoveTab(channel.PK, arg(call, "tab_id"))
	})
}

func (w *web) tabsRename(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	label := arg(call, "label")
	if utf8.RuneCountInString(label) > 80 {
		return nil, slackapi.Refuse("name_too_long")
	}
	return w.changeTabs(ctx, call, tabInside, func(writer *store.Writer, channel store.Channel) error {
		return writer.RenameTab(channel.PK, arg(call, "tab_id"), label)
	})
}

// tabsPostUpdates says whether a canvas tab tells its conversation of the
// canvas's updates (a choice in the tab's menu), for everyone there; one who
// may post there changes it.
func (w *web) tabsPostUpdates(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.tabChannel(ctx, me, arg(call, "channel"), tabInside)
	if err != nil {
		return nil, err
	}
	if err := w.mayPost(ctx, me, channel, false, false); err != nil {
		return nil, err
	}
	return w.changeTabs(ctx, call, tabInside, func(writer *store.Writer, channel store.Channel) error {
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
	return w.changeTabs(ctx, call, tabRow, func(writer *store.Writer, channel store.Channel) error {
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
// links, workflows) whatever it holds, or hides it.
func (w *web) tabsSetHidden(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	kind := arg(call, "type")
	if !slices.Contains(store.BuiltInTabs, kind) {
		return nil, slackapi.Refuse("invalid_tab_type")
	}
	made, err := builtInIDs()
	if err != nil {
		return nil, err
	}
	return w.changeTabs(ctx, call, tabRow, func(writer *store.Writer, channel store.Channel) error {
		return writer.ShowTab(channel.PK, kind, made, arg(call, "hidden") != "true", w.now())
	})
}
