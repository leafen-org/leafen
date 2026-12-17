package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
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
// and channels as a canvas is. What Slack's client does without publishing
// it — a list's columns and views changed, its items moved and put away, a
// CSV read, its versions — are methods with names and shapes of ours.
// Whoever has a list open (file_sub on the live line) hears each change of
// it.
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
	api.Handle("slackLists.create", authed(slackapi.Changing, w.listsCreate))
	api.Handle("slackLists.update", authed(slackapi.Changing, w.listsUpdate))
	api.Handle("slackLists.info", authed(slackapi.Reading, w.listsInfo))
	api.Handle("slackLists.delete", authed(slackapi.Changing, w.listsDelete))
	api.Handle("slackLists.columns.edit", authed(slackapi.Changing, w.listsColumnsEdit))
	api.Handle("slackLists.views.edit", authed(slackapi.Changing, w.listsViewsEdit))
	api.Handle("slackLists.access.set", authed(slackapi.Changing, func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		open, err := w.list(ctx, call, "list_id", "write")
		if err != nil {
			return nil, err
		}
		return w.accessSet(ctx, open.me, open.file, open.access, call)
	}))
	api.Handle("slackLists.access.delete", authed(slackapi.Changing, func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		open, err := w.list(ctx, call, "list_id", "write")
		if err != nil {
			return nil, err
		}
		return w.accessDelete(ctx, open.me, open.file, call)
	}))
	api.Handle("slackLists.items.list", authed(slackapi.Reading, w.itemsList))
	api.Handle("slackLists.items.info", authed(slackapi.Reading, w.itemsInfo))
	api.Handle("slackLists.items.assigned", authed(slackapi.Reading, w.itemsAssigned))
	api.Handle("slackLists.items.create", withPlaces(w.itemsCreate))
	api.Handle("slackLists.items.update", withPlaces(w.itemsUpdate))
	api.Handle("slackLists.items.move", authed(slackapi.Changing, w.itemsMove))
	api.Handle("slackLists.items.archive", authed(slackapi.Changing, w.itemsArchive))
	api.Handle("slackLists.items.delete", authed(slackapi.Changing, w.itemsDelete))
	api.Handle("slackLists.items.deleteMultiple", authed(slackapi.Changing, w.itemsDelete))
	api.Handle("slackLists.download.start", authed(slackapi.Reading, w.listsDownloadStart))
	api.Handle("slackLists.download.get", authed(slackapi.Reading, w.listsDownloadGet))
	api.Handle("slackLists.import", authed(slackapi.Changing, w.listsImport))
	api.Handle("slackLists.versions.list", authed(slackapi.Reading, w.listsVersions))
	api.Handle("slackLists.versions.get", authed(slackapi.Reading, w.listsVersion))
	api.Handle("slackLists.versions.restore", authed(slackapi.Changing, w.listsRestore))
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

func (w *web) listsCreate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	if err := w.listsAllowed(ctx, me); err != nil {
		return nil, err
	}
	title, err := listTitle(call)
	if err != nil {
		return nil, err
	}
	columns, withSchema, err := schemaArg(call)
	if err != nil {
		return nil, slackapi.Refuse("invalid_schema")
	}
	description, _, err := listDescription(call)
	if err != nil {
		return nil, err
	}
	copied := arg(call, "copy_from_list_id")
	if copied == "" && title == "" {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	made := store.List{Description: description, Tasks: flag(call, "todo_mode")}
	var items []store.ListItem
	if copied != "" {
		if withSchema {
			return nil, slackapi.Refuse("invalid_copy_and_schema_args")
		}
		from, err := w.listByID(ctx, me, copied)
		if err != nil {
			return nil, err
		}
		if flag(call, "include_copied_list_records") {
			if items, err = me.data.ListItems(ctx, from.file.PK, false, 0, 0); err != nil {
				return nil, err
			}
		}
		made.Columns, made.Views, made.CopiedFrom = from.list.Columns, from.list.Views, from.file.ID
		made.Tasks = made.Tasks || from.list.Tasks
		if description == "" {
			made.Description = from.list.Description
		}
		if title == "" {
			title = from.file.Title
		}
	} else {
		if !withSchema {
			columns = listdoc.Default()
		}
		if made.Tasks {
			columns = listdoc.WithTasks(columns)
		}
		if made.Columns, err = listdoc.Columns(columns); err != nil {
			return nil, badList(err)
		}
	}
	// A list made on the screen begins with a few items to write in.
	if count, _ := strconv.Atoi(arg(call, "empty_items")); copied == "" && count > 0 {
		items = make([]store.ListItem, min(count, 10))
	}
	file, err := w.keepList(ctx, me, title, made, items)
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"list_id": file.ID, "list_metadata": map[string]any{"schema": made.Columns, "subtask_schema": made.Columns}}, nil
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
	w.tellWatching(ctx, open.me, open.file, realtime.Event{"type": "list_changed", "list_id": open.file.ID})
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
	if servers, err := me.data.TabServers(ctx, file.ID); err == nil && w.federation != nil {
		for _, server := range servers {
			w.outbox.put(serverTarget+server, map[string]any{"op": "file.event", "file": file.ID, "event": event})
			w.federation.send(server)
		}
	}
}

// listObject is a list as Slack's methods answer it, with how many items it
// has and the most it may.
func (w *web) listObject(ctx context.Context, open openList, people map[int64]store.Person) (map[string]any, error) {
	object := w.fileObject(ctx, open.file, people)
	items, archived, err := open.me.data.ListCounts(ctx, open.file.PK)
	if err != nil {
		return nil, err
	}
	description := []any{}
	if open.list.Description != "" {
		_ = json.Unmarshal([]byte(open.list.Description), &description)
	}
	object["access"], object["updated"] = open.access, open.list.EditedAt
	object["org_or_workspace_access"] = "none"
	if open.file.Everyone != "" {
		object["org_or_workspace_access"] = open.file.Everyone
	}
	if person, ok := people[open.list.EditedBy]; ok {
		object["last_editor"] = person.ID
	}
	metadata := map[string]any{"schema": open.list.Columns, "subtask_schema": open.list.Columns, "views": open.list.Views,
		"description": richtext.Words(open.list.Description), "description_blocks": description, "todo_mode": open.list.Tasks,
		"is_template": open.list.Template, "default_view": ""}
	if open.list.CopiedFrom != "" {
		metadata["creation_source"] = map[string]any{"type": "copy_from_list", "reference_id": open.list.CopiedFrom}
	}
	object["list_metadata"] = metadata
	object["list_limits"] = map[string]any{"row_count": items, "archived_row_count": archived, "row_count_limit": listdoc.MostRows,
		"over_row_maximum": items+archived >= listdoc.MostRows, "column_count": len(open.list.Columns), "column_count_limit": listdoc.MostColumns,
		"over_column_maximum": len(open.list.Columns) >= listdoc.MostColumns, "view_count": len(open.list.Views), "view_count_limit": listdoc.MostViews,
		"over_view_maximum": len(open.list.Views) >= listdoc.MostViews, "max_attachments_per_cell": listdoc.MostFiles}
	return object, nil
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
	object, err := w.listObject(ctx, open, people)
	if err != nil {
		return nil, err
	}
	users, channels := w.sharing(ctx, open.me, grants, people)
	object["can_share"] = open.access != "read" && w.shareAllowed(ctx, open.me, open.file) == nil
	return slackapi.Result{"list": object, "users": users, "channels": channels, "everyone": open.file.Everyone}, nil
}

// listsDelete deletes a list for good, as its owner or a workspace admin
// may.
func (w *web) listsDelete(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	open, err := w.list(ctx, call, "list_id", "read")
	if err != nil {
		return nil, err
	}
	if err := w.mayDelete(ctx, open.me, open.access); err != nil {
		return nil, err
	}
	return slackapi.Result{}, w.deleteFile(ctx, open.me, open.file)
}

// listsColumnsEdit changes one of a list's columns: operation "add" (column,
// after another's ID or last), "update" (its name and settings, its type
// staying), "move" (after another, or first) or "delete" (its cells go).
func (w *web) listsColumnsEdit(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	open, err := w.list(ctx, call, "list_id", "write")
	if err != nil {
		return nil, err
	}
	asked, operation, after := listdoc.Column{}, arg(call, "operation"), arg(call, "after")
	if given, err := structured(call, "column", &asked); err != nil || !given {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	var made listdoc.Column
	err = w.changeList(ctx, open, func(list *store.List, _ *string) error {
		columns := slices.Clone(list.Columns)
		at := slices.IndexFunc(columns, func(column listdoc.Column) bool { return column.ID == asked.ID })
		if operation != "add" && at < 0 {
			return slackapi.Refuse("column_not_found")
		}
		switch operation {
		case "add":
			if asked.Key, err = ids.Named("key_", 8); err != nil {
				return err
			}
			asked.ID, asked.Primary = "", false
			columns = putAfter(columns, asked, func(column listdoc.Column) bool { return column.ID == after }, after == "")
		case "update":
			column := columns[at]
			column.Name = strings.TrimSpace(asked.Name)
			if asked.Options != nil {
				column.Options = asked.Options
			}
			columns[at] = column
		case "move":
			moved := columns[at]
			if moved.Primary {
				return slackapi.Refuse("uneditable_column")
			}
			columns = putAfter(slices.Delete(columns, at, at+1), moved, func(column listdoc.Column) bool { return column.ID == after || after == "" && column.Primary }, false)
		case "delete":
			if columns[at].Primary {
				return slackapi.Refuse("uneditable_column")
			}
			columns = slices.Delete(columns, at, at+1)
			for i := range list.Views {
				if list.Views[i], err = list.Views[i].Check(columns); err != nil {
					return err
				}
			}
		default:
			return slackapi.Refuse("invalid_arguments")
		}
		if list.Columns, err = listdoc.Columns(columns); err != nil {
			return err
		}
		for _, column := range list.Columns {
			if column.ID == asked.ID || operation == "add" && column.Key == asked.Key {
				made = column
			}
		}
		return nil
	}, func(writer *store.Writer, _ store.List) error {
		if operation != "delete" {
			return nil
		}
		return writer.DropColumn(open.file.PK, asked.ID)
	})
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"column": made}, nil
}

// putAfter puts one after the one found, else last or, not last, first.
func putAfter[T any](list []T, one T, found func(T) bool, last bool) []T {
	at := slices.IndexFunc(list, found) + 1
	if at == 0 && last {
		at = len(list)
	}
	return slices.Insert(list, at, one)
}

// listsViewsEdit changes one of a list's views, which everyone who opens it
// sees: operation "add", "update" (the view as it is to be), "move" (after
// another, or first) or "delete" (never the one of all its items).
func (w *web) listsViewsEdit(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	open, err := w.list(ctx, call, "list_id", "write")
	if err != nil {
		return nil, err
	}
	asked, operation, after := listdoc.View{}, arg(call, "operation"), arg(call, "after")
	if given, err := structured(call, "view", &asked); err != nil || !given {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	err = w.changeList(ctx, open, func(list *store.List, _ *string) error {
		views := slices.Clone(list.Views)
		at := slices.IndexFunc(views, func(view listdoc.View) bool { return view.ID == asked.ID })
		if operation != "add" && at < 0 {
			return slackapi.Refuse("view_not_found")
		}
		switch operation {
		case "add":
			if len(views) >= listdoc.MostViews {
				return slackapi.Refuse("over_view_maximum")
			}
			if asked.ID, err = ids.Named("View", 10); err != nil {
				return err
			}
			asked.AllItems, asked.CreatedBy, asked.CreatedAt = false, open.me.user.ID, w.now().Unix()
			if asked, err = asked.Check(list.Columns); err != nil {
				return err
			}
			views = append(views, asked)
		case "update":
			asked.AllItems, asked.CreatedBy, asked.CreatedAt = views[at].AllItems, views[at].CreatedBy, views[at].CreatedAt
			if asked, err = asked.Check(list.Columns); err != nil {
				return err
			}
			views[at] = asked
		case "move":
			asked = views[at]
			views = putAfter(slices.Delete(views, at, at+1), asked, func(view listdoc.View) bool { return view.ID == after }, false)
		case "delete":
			if views[at].AllItems {
				return slackapi.Refuse("invalid_arguments")
			}
			views = slices.Delete(views, at, at+1)
		default:
			return slackapi.Refuse("invalid_arguments")
		}
		list.Views = views
		return nil
	}, nil)
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"view": asked}, nil
}
