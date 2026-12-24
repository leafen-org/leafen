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

// listNames are what the people, channels and files in items' cells are
// called, as the caller may know them.
func (w *web) listNames(ctx context.Context, me caller, columns []listdoc.Column, items []listdoc.Item) (listdoc.Names, error) {
	names := listdoc.Names{Users: map[string]string{}, Channels: map[string]string{}, Files: map[string]string{}, Viewer: me.user.ID}
	everyone, err := w.people.named(ctx, me)
	if err != nil {
		return names, err
	}
	for _, person := range everyone {
		names.Users[person.ID] = person.Name()
	}
	w.addListNames(ctx, me, columns, items, names)
	return names, nil
}

// addListNames adds what the channels and files in items' cells are called.
func (w *web) addListNames(ctx context.Context, me caller, columns []listdoc.Column, items []listdoc.Item, names listdoc.Names) {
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
	facts, err := w.listFacts(ctx, open, people)
	if err != nil {
		return nil, err
	}
	objects := itemObjects(open.file.ID, open.list.Columns, docs)
	return slackapi.Answer(listItemInfoAnswer{List: w.listObject(ctx, open, people, facts), Record: objects[0], Subtasks: objects[1:]}), nil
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
	objects, lists := []listRecordWire{}, map[string]assignedListWire{}
	open := map[string]openList{}
	for i, one := range found {
		list, known := open[one.ListID]
		if !known {
			if list, err = w.listByID(ctx, me, one.ListID); err != nil {
				return nil, err
			}
			open[one.ListID] = list
			lists[one.ListID] = assignedListWire{Title: list.file.Title, Schema: filled(list.list.Columns)}
		}
		objects = append(objects, itemObject(one.ListID, list.list.Columns, docs[i]))
	}
	return slackapi.Answer(listItemsAssignedAnswer{Items: objects, Lists: lists, ResponseMetadata: conversationsCursorWire{NextCursor: next}}), nil
}

// itemsChanged tells whoever has a list open which of its items changed and
// which went, and has its newest version kept.
func (w *web) itemsChanged(ctx context.Context, open openList, changed []store.ListItem, gone []string) ([]listdoc.Item, error) {
	docs, err := w.asDoc(ctx, open.me, changed)
	if err != nil {
		return nil, err
	}
	w.lists.settleSoon(open.file.ID)
	w.tellWatching(ctx, open.me, open.file, listEvent(listItemsChangedEventWire{Type: listItemsChangedEvent, ListID: open.file.ID, Items: docs, Gone: gone}))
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
	return slackapi.Answer(listItemMadeAnswer{Item: itemObject(open.file.ID, open.list.Columns, docs[0])}), nil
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
// be made (row_id_to_create) makes it, those naming one such row together. A
// cell that says what it held (was) is set only while it holds that still: a
// change taken back never writes over someone else's.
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
			asked := slices.DeleteFunc(slices.Clone(byRow[row]), func(one cell) bool { return !one.stands(item) })
			for _, one := range asked {
				if err := w.setCell(ctx, open, &item, one, places); err != nil {
					return err
				}
			}
			if len(asked) == 0 {
				changed, set = append(changed, item), append(set, nil)
				continue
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
	blind, err := w.blindIn(ctx, open, changed)
	if err != nil {
		return nil, err
	}
	if flag(call, "bare") {
		return slackapi.Answer(listItemsUpdatedBareAnswer{Items: docs, WithoutAccess: blind}), nil
	}
	return slackapi.Answer(listItemsUpdatedAnswer{Items: itemObjects(open.file.ID, open.list.Columns, docs), WithoutAccess: blind}), nil
}

// blindIn are the people items name who may not open their list: whoever
// named them is asked to share it with them.
func (w *web) blindIn(ctx context.Context, open openList, items []store.ListItem) ([]string, error) {
	people := []string{}
	for _, item := range items {
		people = append(people, named(open.list.Columns, item)...)
	}
	return w.cannotOpen(ctx, open, people)
}

// cannotOpen are those of some people who may not open a list, each once.
func (w *web) cannotOpen(ctx context.Context, open openList, people []string) ([]string, error) {
	blind, seen := []string{}, map[string]bool{}
	for _, id := range people {
		if seen[id] {
			continue
		}
		seen[id] = true
		person, err := open.me.data.PersonByID(ctx, open.me.workspace, id)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return nil, err
		}
		// Who left has nothing shared with them: named in an item again, by one
		// put back or an undo, nobody is asked for them.
		if err != nil || !person.Here() || person.Deactivated {
			continue
		}
		if access, err := open.me.data.FileAccess(ctx, person.PK, open.file.PK); err != nil {
			return nil, err
		} else if access == "" {
			blind = append(blind, id)
		}
	}
	return blind, nil
}

// assignedRecord is the item an activity is about, with its list's title;
// nil when it or its list is gone, or the caller may no longer open it.
func (w *web) assignedRecord(ctx context.Context, me caller, activity store.Activity) (*listRecordNamedWire, error) {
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
	return &listRecordNamedWire{ID: item.ID, ListID: file.ID, ListTitle: file.Title, Text: name.Text(item.Cells[name.ID], listdoc.Names{})}, nil
}
