package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"math"
	"slices"
	"strconv"

	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/listdoc"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// asDoc is a list's items as listdoc reads them, their people by ID.
func (w *web) asDoc(ctx context.Context, me caller, items []store.ListItem) ([]listdoc.Item, error) {
	wanted := map[int64]bool{}
	for _, item := range items {
		wanted[item.CreatedBy], wanted[item.UpdatedBy] = true, true
	}
	numbers := make([]int64, 0, len(wanted))
	for number := range wanted {
		numbers = append(numbers, number)
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, numbers)
	if err != nil {
		return nil, err
	}
	docs := make([]listdoc.Item, 0, len(items))
	for _, item := range items {
		if item.Cells == nil {
			item.Cells = map[string]json.RawMessage{}
		}
		docs = append(docs, listdoc.Item{ID: item.ID, Parent: item.ParentID, Cells: item.Cells, CreatedBy: people[item.CreatedBy].ID,
			UpdatedBy: people[item.UpdatedBy].ID, CreatedAt: item.CreatedAt, UpdatedAt: item.UpdatedAt, Position: item.Position, Archived: item.Archived})
	}
	return docs, nil
}

// itemObject is an item as Slack's methods answer it.
func itemObject(list string, columns []listdoc.Column, item listdoc.Item) map[string]any {
	fields := []map[string]any{}
	for _, column := range columns {
		if value := item.Cell(column); len(value) > 0 {
			fields = append(fields, column.Cell(value))
		}
	}
	object := map[string]any{"id": item.ID, "list_id": list, "date_created": item.CreatedAt, "created_by": item.CreatedBy,
		"updated_by": item.UpdatedBy, "updated_timestamp": strconv.FormatInt(item.UpdatedAt, 10), "fields": fields}
	if item.Parent != "" {
		object["parent_record_id"] = item.Parent
	}
	if item.Archived {
		object["archived"] = true
	}
	return object
}

func itemObjects(list string, columns []listdoc.Column, items []listdoc.Item) []map[string]any {
	objects := make([]map[string]any, 0, len(items))
	for _, item := range items {
		objects = append(objects, itemObject(list, columns, item))
	}
	return objects
}

// number reads a whole number a call gives, or what stands for none.
func number(call *slackapi.Call, name string, none int) (int, error) {
	switch value := call.Args[name].(type) {
	case nil:
		return none, nil
	case float64:
		return int(value), nil
	default:
		text := arg(call, name)
		if text == "" {
			return none, nil
		}
		given, err := strconv.Atoi(text)
		if err != nil {
			return 0, slackapi.Refuse("invalid_arguments")
		}
		return given, nil
	}
}

// itemsList answers a page of a list's items in their order, or — given a
// view_id — those that view shows, in its order. bare answers each item's
// cells alone, as our own screens read a whole list.
func (w *web) itemsList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	open, err := w.list(ctx, call, "list_id", "read")
	if err != nil {
		return nil, err
	}
	limit, err := number(call, "limit", listdoc.MostRows)
	if err != nil || limit < 1 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	limit = min(limit, listdoc.MostRows)
	start, err := number(call, "cursor", 0)
	if err != nil || start < 0 {
		return nil, slackapi.Refuse("invalid_cursor")
	}
	viewID, archived := arg(call, "view_id"), flag(call, "archived")
	var items []listdoc.Item
	next := ""
	if viewID == "" {
		// The next page starts after the last item's place in the list.
		page, err := open.me.data.ListItems(ctx, open.file.PK, archived, int64(start), limit+1)
		if err != nil {
			return nil, err
		}
		if len(page) > limit {
			page = page[:limit]
			next = strconv.FormatInt(page[limit-1].Position, 10)
		}
		if items, err = w.asDoc(ctx, open.me, page); err != nil {
			return nil, err
		}
	} else {
		at := slices.IndexFunc(open.list.Views, func(view listdoc.View) bool { return view.ID == viewID })
		if at < 0 || archived {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		all, err := open.me.data.ListItems(ctx, open.file.PK, false, 0, 0)
		if err != nil {
			return nil, err
		}
		docs, err := w.asDoc(ctx, open.me, all)
		if err != nil {
			return nil, err
		}
		names, err := w.listNames(ctx, open.me, open.list.Columns, docs)
		if err != nil {
			return nil, err
		}
		shown := open.list.Views[at].Shown(docs, open.list.Columns, names)
		items = shown[min(start, len(shown)):min(start+limit, len(shown))]
		if start+limit < len(shown) {
			next = strconv.Itoa(start + limit)
		}
	}
	answer := slackapi.Result{"response_metadata": map[string]any{"next_cursor": next}}
	if flag(call, "bare") {
		answer["items"] = items
	} else {
		answer["items"] = itemObjects(open.file.ID, open.list.Columns, items)
	}
	if flag(call, "include_list") {
		people, err := open.me.data.PeopleByPK(ctx, open.me.workspace, []int64{open.file.User, open.list.EditedBy})
		if err != nil {
			return nil, err
		}
		if answer["list"], err = w.listObject(ctx, open, people); err != nil {
			return nil, err
		}
	}
	return answer, nil
}

// listNames are what the people, channels and files in items' cells are
// called, as the caller may know them.
func (w *web) listNames(ctx context.Context, me caller, columns []listdoc.Column, items []listdoc.Item) (listdoc.Names, error) {
	names := listdoc.Names{Users: map[string]string{}, Channels: map[string]string{}, Files: map[string]string{}}
	everyone, err := w.people.named(ctx, me)
	if err != nil {
		return names, err
	}
	for _, person := range everyone {
		names.Users[person.ID] = person.Name()
	}
	for _, column := range columns {
		kind := column.Holds()
		if kind != "channel" && kind != "attachment" && kind != "canvas" {
			continue
		}
		for _, item := range items {
			for _, id := range listdoc.Strings(item.Cells[column.ID]) {
				if kind == "channel" {
					if _, known := names.Channels[id]; !known {
						names.Channels[id] = ""
						if channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id); err == nil {
							names.Channels[id] = channel.Name
						}
					}
				} else if _, known := names.Files[id]; !known {
					names.Files[id] = ""
					if file, err := me.data.FileByID(ctx, id); err == nil && !file.Deleted && file.Org == me.workspace.Org {
						names.Files[id] = file.Title
					}
				}
			}
		}
	}
	return names, nil
}

func (w *web) itemsInfo(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	open, err := w.list(ctx, call, "list_id", "read")
	if err != nil {
		return nil, err
	}
	item, err := open.me.data.ItemOf(ctx, open.file.PK, arg(call, "id"))
	if errors.Is(err, store.ErrNotFound) {
		return nil, slackapi.Refuse("record_not_found")
	} else if err != nil {
		return nil, err
	}
	subtasks, err := open.me.data.Subtasks(ctx, item.PK)
	if err != nil {
		return nil, err
	}
	docs, err := w.asDoc(ctx, open.me, append([]store.ListItem{item}, subtasks...))
	if err != nil {
		return nil, err
	}
	people, err := open.me.data.PeopleByPK(ctx, open.me.workspace, []int64{open.file.User, open.list.EditedBy})
	if err != nil {
		return nil, err
	}
	list, err := w.listObject(ctx, open, people)
	if err != nil {
		return nil, err
	}
	objects := itemObjects(open.file.ID, open.list.Columns, docs)
	return slackapi.Result{"list": list, "record": objects[0], "subtasks": objects[1:]}, nil
}

// itemsAssigned are the items assigned to the caller in every list they may
// open, the newest first: those not completed, or all.
func (w *web) itemsAssigned(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	before, err := number(call, "cursor", math.MaxInt64)
	if err != nil {
		return nil, slackapi.Refuse("invalid_cursor")
	}
	limit, err := number(call, "limit", 100)
	if err != nil || limit < 1 || limit > 200 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	found, err := me.data.AssignedTo(ctx, me.user.PK, me.workspace.Org, flag(call, "completed"), int64(before), limit+1)
	if err != nil {
		return nil, err
	}
	next := ""
	if len(found) > limit {
		found = found[:limit]
		next = strconv.FormatInt(found[limit-1].PK, 10)
	}
	items := make([]store.ListItem, 0, len(found))
	for _, one := range found {
		items = append(items, one.ListItem)
	}
	docs, err := w.asDoc(ctx, me, items)
	if err != nil {
		return nil, err
	}
	objects, lists := []map[string]any{}, map[string]any{}
	open := map[string]openList{}
	for i, one := range found {
		list, known := open[one.ListID]
		if !known {
			if list, err = w.listByID(ctx, me, one.ListID); err != nil {
				return nil, err
			}
			open[one.ListID] = list
			lists[one.ListID] = map[string]any{"title": list.file.Title, "schema": list.list.Columns}
		}
		objects = append(objects, itemObject(one.ListID, list.list.Columns, docs[i]))
	}
	return slackapi.Result{"items": objects, "lists": lists, "response_metadata": map[string]any{"next_cursor": next}}, nil
}

// keepItem keeps an item a call made or changed, and tells those it newly
// names.
func (w *web) keepItem(writer *store.Writer, open openList, item store.ListItem, before []string) (store.ListItem, error) {
	now := w.now()
	item.Done, item.UpdatedBy, item.UpdatedAt = done(open.list, item), open.me.user.PK, now.Unix()
	var err error
	if item.PK == 0 {
		item, err = writer.AddListItem(item)
	} else {
		err = writer.SaveListItem(item)
	}
	if err != nil {
		return item, err
	}
	if err := w.holdPeopleAndFiles(writer, open.list, item); err != nil {
		return item, err
	}
	for _, id := range named(open.list.Columns, item) {
		if id != open.me.user.ID && !slices.Contains(before, id) {
			if err := writer.NoteAssigned(id, open.me.user.PK, open.file.ID, item.ID, now); err != nil {
				return item, err
			}
		}
	}
	return item, writer.ListEdited(open.file.PK, open.me.user.PK, now)
}

// itemsChanged tells whoever has a list open which of its items changed and
// which went, and has its newest version kept.
func (w *web) itemsChanged(ctx context.Context, open openList, changed []store.ListItem, gone []string) ([]listdoc.Item, error) {
	docs, err := w.asDoc(ctx, open.me, changed)
	if err != nil {
		return nil, err
	}
	w.lists.settleSoon(open.file.ID)
	w.tellWatching(ctx, open.me, open.file, realtime.Event{"type": "list_items_changed", "list_id": open.file.ID, "items": docs, "gone": gone})
	return docs, nil
}

func (w *web) itemsCreate(ctx context.Context, call *slackapi.Call, places listdoc.Places) (slackapi.Result, error) {
	open, err := w.list(ctx, call, "list_id", "write")
	if err != nil {
		return nil, err
	}
	fields := []cell{}
	if _, err := structured(call, "initial_fields", &fields); err != nil {
		return nil, err
	}
	item, changed := store.ListItem{List: open.file.PK}, []store.ListItem{}
	for _, column := range open.list.Columns {
		if column.Options == nil || len(column.Options.Default) == 0 || slices.ContainsFunc(fields, func(field cell) bool { return field.word("column_id") == column.ID }) {
			continue
		}
		given := cell{}
		if json.Unmarshal(column.Options.Default, &given) == nil && given != nil {
			id, _ := json.Marshal(column.ID)
			given["column_id"] = id
			// A default whose person or choice is gone fills nothing.
			_ = w.setCell(ctx, open, &item, given, places)
		}
	}
	for _, field := range fields {
		if err := w.setCell(ctx, open, &item, field, places); err != nil {
			return nil, err
		}
	}
	parent, copied, after := arg(call, "parent_item_id"), arg(call, "duplicated_item_id"), arg(call, "after")
	err = open.me.data.Write(ctx, func(writer *store.Writer) error {
		rows, err := writer.ListRows(open.file.PK)
		if err != nil {
			return err
		}
		if rows >= listdoc.MostRows {
			return slackapi.Refuse("over_row_maximum")
		}
		if parent != "" {
			above, err := writer.ItemOf(open.file.PK, parent)
			if err != nil || above.Parent != 0 {
				return errors.Join(found(err, "invalid_arguments"), slackapi.Refuse("invalid_arguments"))
			}
			item.Parent, item.ParentID = above.PK, above.ID
		}
		var subtasks []store.ListItem
		if copied != "" {
			source, err := writer.ItemOf(open.file.PK, copied)
			if err != nil {
				return found(err, "duplicated_item_not_found")
			}
			cells := map[string]json.RawMessage{}
			for id, value := range source.Cells {
				cells[id] = value
			}
			for id, value := range item.Cells {
				cells[id] = value
			}
			item.Cells, item.Parent, item.ParentID, after = cells, source.Parent, source.ParentID, source.ID
			if subtasks, err = writer.Subtasks(source.PK); err != nil {
				return err
			}
			if rows+1+len(subtasks) > listdoc.MostRows {
				return slackapi.Refuse("over_row_maximum")
			}
		}
		if item.Position, err = w.place(writer, open, after, call); err != nil {
			return err
		}
		if item, err = w.newItem(writer, open, item); err != nil {
			return err
		}
		changed = append(changed, item)
		for _, subtask := range subtasks {
			subtask.PK, subtask.Parent, subtask.ParentID = 0, item.PK, item.ID
			if subtask.Position, err = writer.PlaceAfter(open.file.PK, 0); err != nil {
				return err
			}
			if subtask, err = w.newItem(writer, open, subtask); err != nil {
				return err
			}
			changed = append(changed, subtask)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	docs, err := w.itemsChanged(ctx, open, changed, nil)
	if err != nil {
		return nil, err
	}
	for _, item := range docs {
		w.itemHappened(ctx, open, item, true, nil)
	}
	return slackapi.Result{"item": itemObject(open.file.ID, open.list.Columns, docs[0])}, nil
}

// newItem keeps an item as a new one of the caller's.
func (w *web) newItem(writer *store.Writer, open openList, item store.ListItem) (store.ListItem, error) {
	id, err := ids.Named("Rec", 11)
	if err != nil {
		return item, err
	}
	item.ID, item.CreatedBy, item.CreatedAt = id, open.me.user.PK, w.now().Unix()
	return w.keepItem(writer, open, item, nil)
}

// itemsUpdate puts values in cells, all or none of them; a cell of a row to
// be made (row_id_to_create) makes it, those naming one such row together.
func (w *web) itemsUpdate(ctx context.Context, call *slackapi.Call, places listdoc.Places) (slackapi.Result, error) {
	open, err := w.list(ctx, call, "list_id", "write")
	if err != nil {
		return nil, err
	}
	cells := []cell{}
	if given, err := structured(call, "cells", &cells); err != nil || !given || len(cells) == 0 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	rows, made := []string{}, map[string]bool{}
	byRow := map[string][]cell{}
	for _, one := range cells {
		row, creates := one.word("row_id"), false
		_ = json.Unmarshal(one["row_id_to_create"], &creates)
		if row == "" && !creates {
			return nil, slackapi.Refuse("row_id_not_provided")
		}
		if byRow[row] == nil {
			rows = append(rows, row)
		}
		byRow[row], made[row] = append(byRow[row], one), made[row] || creates
	}
	changed := []store.ListItem{}
	// The columns set in each item, in their order, for what they start.
	set := [][]string{}
	err = open.me.data.Write(ctx, func(writer *store.Writer) error {
		changed, set = changed[:0], set[:0]
		// The columns as they stand now: one may have gone meanwhile.
		list, err := writer.ListOf(open.file.PK)
		if err != nil {
			return found(err, "list_not_found")
		}
		open.list = list
		for _, row := range rows {
			item := store.ListItem{List: open.file.PK}
			if made[row] {
				if count, err := writer.ListRows(open.file.PK); err != nil {
					return err
				} else if count >= listdoc.MostRows {
					return slackapi.Refuse("over_row_maximum")
				}
				if item.Position, err = writer.PlaceAfter(open.file.PK, 0); err != nil {
					return err
				}
			} else if item, err = writer.ItemOf(open.file.PK, row); err != nil {
				return found(err, "row_not_found")
			}
			before, was := named(list.Columns, item), maps.Clone(item.Cells)
			for _, one := range byRow[row] {
				if err := w.setCell(ctx, open, &item, one, places); err != nil {
					return err
				}
			}
			columns := []string{}
			for _, column := range list.Columns {
				if string(was[column.ID]) != string(item.Cells[column.ID]) {
					columns = append(columns, column.ID)
				}
			}
			set = append(set, columns)
			if made[row] {
				item, err = w.newItem(writer, open, item)
			} else {
				item, err = w.keepItem(writer, open, item, before)
			}
			if err != nil {
				return err
			}
			changed = append(changed, item)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	docs, err := w.itemsChanged(ctx, open, changed, nil)
	if err != nil {
		return nil, err
	}
	for at, item := range docs {
		w.itemHappened(ctx, open, item, made[rows[at]], set[at])
	}
	blind, err := w.cannotOpen(ctx, open, changed)
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"items": itemObjects(open.file.ID, open.list.Columns, docs), "without_access": blind}, nil
}

// cannotOpen are the people items name who may not open their list: whoever
// named them is asked to share it with them.
func (w *web) cannotOpen(ctx context.Context, open openList, items []store.ListItem) ([]string, error) {
	blind := []string{}
	for _, item := range items {
		for _, id := range named(open.list.Columns, item) {
			if slices.Contains(blind, id) {
				continue
			}
			person, err := open.me.data.PersonByID(ctx, open.me.workspace, id)
			if errors.Is(err, store.ErrNotFound) {
				continue
			} else if err != nil {
				return nil, err
			}
			if access, err := open.me.data.FileAccess(ctx, person.PK, open.file.PK); err != nil {
				return nil, err
			} else if access == "" {
				blind = append(blind, id)
			}
		}
	}
	return blind, nil
}

// assignedRecord is the item an activity is about, with its list's title;
// nil when it or its list is gone, or the caller may no longer open it.
func (w *web) assignedRecord(ctx context.Context, me caller, activity store.Activity) (map[string]any, error) {
	detail := struct{ List, Item string }{}
	if err := json.Unmarshal([]byte(activity.Detail), &detail); err != nil {
		return nil, nil
	}
	file, _, err := w.givenByID(ctx, me, detail.List)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	item, err := me.data.ItemOf(ctx, file.PK, detail.Item)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	list, err := me.data.ListOf(ctx, file.PK)
	if err != nil {
		return nil, err
	}
	name := listdoc.Primary(list.Columns)
	return map[string]any{"id": item.ID, "list_id": file.ID, "list_title": file.Title, "text": name.Text(item.Cells[name.ID], listdoc.Names{})}, nil
}
