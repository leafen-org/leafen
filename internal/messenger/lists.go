package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/listdoc"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/richtext"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Lists, as Slack's Web API has them (slackLists.*): tables whose columns
// each hold one kind of thing, a list a file of its own kind given to people
// and channels as a canvas is. What the Web API has no method for — a list's
// columns and views changed, its items moved and put away, a CSV read, its
// versions — are methods with names and shapes of ours. Whoever has a list open
// (file_sub on the live line) hears each change of it.
func (w *web) registerLists(api *slackapi.API) {
	authed := func(effect slackapi.Effect, run func(context.Context, *slackapi.Call) (slackapi.Result, error)) slackapi.Method {
		return slackapi.Method{Authed: true, Effect: effect, MaxBody: 16 << 20, Run: run}
	}
	withPlaces := func(run func(context.Context, *slackapi.Call, listdoc.Places) (slackapi.Result, error)) slackapi.Method {
		return authed(slackapi.Changing, func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
			origin, err := api.Origin(call)
			if err != nil {
				return nil, err
			}
			message := placesOf(origin).Message
			return run(ctx, call, listdoc.Places{Message: func(address string) (channel, ts, thread string) {
				channel, ts = message(address)
				if at, err := url.Parse(address); err == nil && channel != "" {
					thread = at.Query().Get("thread_ts")
				}
				return channel, ts, thread
			}})
		})
	}
	api.Handle(slackListsCreateMethod, authed(slackapi.Changing, w.listsCreate))
	api.Handle(slackListsUpdateMethod, authed(slackapi.Changing, w.listsUpdate))
	api.Handle(slackListsFillMethod, authed(slackapi.Changing, w.listsFill))
	api.Handle(slackListsInfoMethod, authed(slackapi.Reading, w.listsInfo))
	api.Handle(slackListsDeleteMethod, authed(slackapi.Changing, w.listsDelete))
	api.Handle(slackListsColumnsEditMethod, authed(slackapi.Changing, w.listsColumnsEdit))
	api.Handle(slackListsViewsEditMethod, authed(slackapi.Changing, w.listsViewsEdit))
	api.Handle(slackListsAccessSetMethod, authed(slackapi.Changing, func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		open, err := w.list(ctx, call, "list_id", "write")
		if err != nil {
			return nil, err
		}
		return w.accessSet(ctx, open.me, open.file, open.access, call)
	}))
	api.Handle(slackListsAccessDeleteMethod, authed(slackapi.Changing, func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		open, err := w.list(ctx, call, "list_id", "write")
		if err != nil {
			return nil, err
		}
		return w.accessDelete(ctx, open.me, open.file, call)
	}))
	api.Handle(slackListsAccessLackingMethod, authed(slackapi.Reading, w.accessLacking))
	api.Handle(slackListsItemsListMethod, authed(slackapi.Reading, w.itemsList))
	api.Handle(slackListsItemsInfoMethod, authed(slackapi.Reading, w.itemsInfo))
	api.Handle(slackListsItemsAssignedMethod, authed(slackapi.Reading, w.itemsAssigned))
	api.Handle(slackListsItemsCreateMethod, withPlaces(w.itemsCreate))
	api.Handle(slackListsItemsUpdateMethod, withPlaces(w.itemsUpdate))
	api.Handle(slackListsItemsMoveMethod, authed(slackapi.Changing, w.itemsMove))
	api.Handle(slackListsItemsArchiveMethod, authed(slackapi.Changing, w.itemsArchive))
	api.Handle(slackListsItemsDeleteMethod, authed(slackapi.Changing, w.itemsDelete))
	api.Handle(slackListsItemsDeleteMultipleMethod, authed(slackapi.Changing, w.itemsDelete))
	api.Handle(slackListsItemsRestoreMethod, authed(slackapi.Changing, w.itemsRestore))
	api.Handle(slackListsDownloadStartMethod, authed(slackapi.Reading, w.listsDownloadStart))
	api.Handle(slackListsDownloadGetMethod, authed(slackapi.Reading, w.listsDownloadGet))
	api.Handle(slackListsImportMethod, authed(slackapi.Changing, w.listsImport))
	api.Handle(slackListsVersionsListMethod, authed(slackapi.Reading, w.listsVersions))
	api.Handle(slackListsVersionsGetMethod, authed(slackapi.Reading, w.listsVersion))
	api.Handle(slackListsVersionsRestoreMethod, authed(slackapi.Changing, w.listsRestore))
}

// openList is a list a call names, as its caller may open it.
type openList struct {
	me     caller
	file   store.File
	list   store.List
	access string
}

// list is the list a call names, refused to someone who may do less than
// least with it.
func (w *web) list(ctx context.Context, call *slackapi.Call, name, least string) (openList, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return openList{}, err
	}
	open, err := w.listByID(ctx, me, arg(call, name))
	if err == nil && least == "write" && open.access == "read" {
		err = slackapi.Refuse("no_permission")
	}
	if err == nil && least == "write" {
		err = w.listsAllowed(ctx, me)
	}
	return open, err
}

func (w *web) listByID(ctx context.Context, me caller, id string) (openList, error) {
	open := openList{me: me}
	var err error
	if open.file, open.access, err = w.givenByID(ctx, me, id); err == nil {
		open.list, err = me.data.ListOf(ctx, open.file.PK)
	}
	if errors.Is(err, store.ErrNotFound) {
		err = slackapi.Refuse("list_not_found")
	}
	return open, err
}

// badList is a refusal of something a list can't hold, as its method
// answers it.
func badList(err error) error {
	bad := &listdoc.Bad{}
	if errors.As(err, &bad) {
		return &slackapi.Error{Code: bad.Code, Detail: bad.Detail}
	}
	return err
}

// listTitle reads a list's name.
func listTitle(call *slackapi.Call) (string, error) {
	title := arg(call, "name")
	if utf8.RuneCountInString(title) > listdoc.MostTitle {
		return "", slackapi.Refuse("over_title_length_maximum")
	}
	return title, nil
}

// listDescription reads a list's description, rich text blocks; given says
// whether the call has one.
func listDescription(call *slackapi.Call) (blocks string, given bool, err error) {
	list := []map[string]any{}
	if given, err = structured(call, "description_blocks", &list); err != nil || !given {
		return "", given, err
	}
	for _, block := range list {
		if block["type"] != "rich_text" || !richtext.LinksAllowed(block) {
			return "", true, slackapi.Refuse("invalid_arguments")
		}
	}
	kept, err := json.Marshal(list)
	if richtext.Words(string(kept)) == "" {
		return "", true, err
	}
	return string(kept), true, err
}

// schemaArg reads a call's columns.
func schemaArg(call *slackapi.Call) ([]listdoc.Column, bool, error) {
	columns := []listdoc.Column{}
	given, err := structured(call, "schema", &columns)
	for i := range columns {
		// A new list's columns get IDs of their own.
		columns[i].ID = ""
	}
	return columns, given && err == nil, err
}

// keepList keeps a new list of the caller's with its items, at a
// conversation's top when the call names one.
func (w *web) keepList(ctx context.Context, me caller, title string, list store.List, items []store.ListItem) (store.File, error) {
	if len(list.Views) == 0 {
		all, err := listdoc.AllItems(me.user.ID, w.now().Unix())
		if err != nil {
			return store.File{}, err
		}
		list.Views = []listdoc.View{all}
	}
	id, err := ids.New(ids.File)
	if err != nil {
		return store.File{}, err
	}
	file := store.File{}
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		if file, err = writer.NewList(id, me.user.PK, me.workspace.Org, title, list, w.now()); err != nil {
			return err
		}
		return w.putItems(writer, me, file, list, items)
	})
	if err == nil {
		w.lists.settleSoon(file.ID)
	}
	return file, err
}

// putItems puts items — another list's, a version's, a CSV's — in a list as
// new ones of its own, in their order, their subtasks with them.
func (w *web) putItems(writer *store.Writer, me caller, file store.File, list store.List, items []store.ListItem) error {
	now, fresh := w.now().Unix(), map[int64]int64{}
	for at := 0; at < len(items); at++ {
		item := items[at]
		if item.Parent != 0 && fresh[item.Parent] == 0 {
			// Its own item comes after it in their order: kept after that.
			parent := slices.IndexFunc(items, func(one store.ListItem) bool { return one.PK == item.Parent })
			if parent < 0 {
				item.Parent = 0
			} else if parent > at {
				items = append(items, item)
				continue
			}
		}
		id, err := ids.Named("Rec", 11)
		if err != nil {
			return err
		}
		was := item.PK
		item.ID, item.List, item.Parent = id, file.PK, fresh[item.Parent]
		item.CreatedBy, item.CreatedAt, item.UpdatedBy, item.UpdatedAt = me.user.PK, now, me.user.PK, now
		if item.Position, err = writer.PlaceAfter(file.PK, 0); err != nil {
			return err
		}
		if item, err = writer.AddListItem(item); err != nil {
			return err
		}
		if was != 0 {
			fresh[was] = item.PK
		}
		if err := w.holdPeopleAndFiles(writer, list, item); err != nil {
			return err
		}
	}
	return nil
}

// changeList changes a list itself — its columns, views, words — as it
// stands in one write, and tells whoever it reaches.
func (w *web) changeList(ctx context.Context, open openList, change func(list *store.List, title *string) error, after func(*store.Writer, store.List) error) error {
	title := open.file.Title
	err := open.me.data.Write(ctx, func(writer *store.Writer) error {
		list, err := writer.ListOf(open.file.PK)
		if err != nil {
			return err
		}
		if err := change(&list, &title); err != nil {
			return err
		}
		if err := writer.SaveList(list, title, open.me.user.PK, w.now()); err != nil || after == nil {
			return err
		}
		return after(writer, list)
	})
	if err != nil {
		return badList(err)
	}
	w.lists.settleSoon(open.file.ID)
	w.tellWatching(ctx, open.me, open.file, listEvent(listChangedEventWire{Type: listChangedEvent, ListID: open.file.ID}))
	if title != open.file.Title {
		w.announceGiven(ctx, open.me, open.file)
	}
	return nil
}

// tellWatching sends an event to whoever has a canvas or a list open and
// may open it still.
func (w *web) tellWatching(ctx context.Context, me caller, file store.File, event realtime.Event) {
	if watching := w.live.Watchers(file.ID); len(watching) > 0 {
		if readers, err := me.data.ReadersAmong(ctx, file.PK, watching); err == nil {
			w.live.SendWatching(file.ID, readers, event)
		}
	}
	// A shared channel's tab: the servers it is shared with tell theirs.
	w.tellServers(ctx, me.data, file.ID, event)
}

// listsInfo is what a list's screen shows around its items: its columns and
// views, what the caller may do, and whom it is given to.
func (w *web) listsInfo(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	open, err := w.list(ctx, call, "list_id", "read")
	if err != nil {
		return nil, err
	}
	grants, err := open.me.data.FileGrants(ctx, open.file.PK)
	if err != nil {
		return nil, err
	}
	wanted := []int64{open.file.User, open.list.EditedBy}
	for _, grant := range grants {
		wanted = append(wanted, grant.User)
	}
	people, err := open.me.data.PeopleByPK(ctx, open.me.workspace, wanted)
	if err != nil {
		return nil, err
	}
	facts, err := w.listFacts(ctx, open, people)
	if err != nil {
		return nil, err
	}
	users, channels := w.sharing(ctx, open.me, grants, people)
	w.noteOpened(ctx, open.me, open.file)
	// Those who opened it, the caller now among them.
	viewers, shares := w.viewers(ctx, open.me, open.file), open.access != "read" && w.shareAllowed(ctx, open.me, open.file) == nil
	facts.Viewers, facts.CanShare = &viewers, &shares
	return slackapi.Answer(listsInfoAnswer{List: w.listObject(ctx, open, people, facts), Users: users, Channels: channels, Everyone: open.file.Everyone,
		OwnerShares: open.file.OwnerShares}), nil
}

// listsDelete deletes a list, as its owner or a workspace admin may; its
// owner may put it back for a day.
func (w *web) listsDelete(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	open, err := w.list(ctx, call, "list_id", "read")
	if err != nil {
		return nil, err
	}
	if err := w.mayDelete(ctx, open.me, open.access); err != nil {
		return nil, err
	}
	return slackapi.Result{}, w.deleteForNow(ctx, open.me, open.file)
}
