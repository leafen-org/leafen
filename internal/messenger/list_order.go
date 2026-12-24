package messenger

import (
	"context"
	"slices"

	"leafen.org/leafen/internal/messenger/listdoc"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// place is where a call puts an item: after another, first of all (first),
// or last.
func (w *web) place(writer *store.Writer, open openList, after string, call *slackapi.Call) (int64, error) {
	if after == "" {
		if flag(call, "first") {
			return writer.PlaceAfter(open.file.PK, -1)
		}
		return writer.PlaceAfter(open.file.PK, 0)
	}
	beside, err := writer.ItemOf(open.file.PK, after)
	if err != nil {
		return 0, found(err, "row_not_found")
	}
	return writer.PlaceAfter(open.file.PK, beside.PK)
}

// itemsMove puts an item after another (after), first, or last; with
// parent_item_id, it becomes that item's subtask, and an item of its own
// with an empty one.
func (w *web) itemsMove(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	open, err := w.list(ctx, call, "list_id", "write")
	if err != nil {
		return nil, err
	}
	var item store.ListItem
	err = open.me.data.Write(ctx, func(writer *store.Writer) error {
		if item, err = writer.ItemOf(open.file.PK, arg(call, "id")); err != nil {
			return found(err, "row_not_found")
		}
		if _, given := call.Args["parent_item_id"]; given {
			item.Parent, item.ParentID = 0, ""
			if parent := arg(call, "parent_item_id"); parent != "" {
				above, err := writer.ItemOf(open.file.PK, parent)
				if err != nil {
					return found(err, "row_not_found")
				}
				own, err := writer.Subtasks(item.PK)
				if err != nil {
					return err
				}
				// Subtasks have none of their own.
				if above.Parent != 0 || above.PK == item.PK || len(own) > 0 {
					return slackapi.Refuse("invalid_arguments")
				}
				item.Parent, item.ParentID = above.PK, above.ID
			}
		}
		if item.Position, err = w.place(writer, open, arg(call, "after"), call); err != nil {
			return err
		}
		if err := writer.SaveListItem(item); err != nil {
			return err
		}
		return writer.ListEdited(open.file.PK, open.me.user.PK, w.now())
	})
	if err != nil {
		return nil, err
	}
	_, err = w.itemsChanged(ctx, open, []store.ListItem{item}, nil)
	return slackapi.Result{}, err
}

// itemNames are the items a call names, "ids" or one "id".
func itemNames(call *slackapi.Call) ([]string, error) {
	list, err := names(call, "ids")
	if err == nil && len(list) == 0 && arg(call, "id") != "" {
		list = []string{arg(call, "id")}
	}
	if err != nil || len(list) == 0 || len(list) > listdoc.MostRows {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	return list, nil
}

// itemsArchive puts items and their subtasks away (archived), or back.
func (w *web) itemsArchive(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	away := flag(call, "archived")
	return w.eachItem(ctx, call, !away, func(writer *store.Writer, item store.ListItem) error {
		return writer.ArchiveListItem(item.PK, away, w.now())
	})
}

// itemsDelete deletes items, their subtasks with them: whoever does may put
// them back for a day (itemsRestore).
func (w *web) itemsDelete(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	by := int64(0)
	if me, err := w.people.member(ctx, call); err != nil {
		return nil, err
	} else {
		by = me.user.PK
	}
	return w.eachItem(ctx, call, false, func(writer *store.Writer, item store.ListItem) error {
		return writer.DeleteListItem(item.PK, by, w.now())
	})
}

// itemsRestore, the messenger's own slackLists.items.restore, puts back items
// the caller deleted within the day, as they were and where they were, while they
// may still change the list: all of those a call names (ids), or none.
func (w *web) itemsRestore(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	open, err := w.list(ctx, call, "list_id", "write")
	if err != nil {
		return nil, err
	}
	names, err := itemNames(call)
	if err != nil {
		return nil, err
	}
	back := []store.ListItem{}
	if err := open.me.data.Write(ctx, func(writer *store.Writer) error {
		back = back[:0]
		// The fields as they stand now: one may have gone meanwhile.
		list, err := writer.ListOf(open.file.PK)
		if err != nil {
			return found(err, "list_not_found")
		}
		keeps := func(id string) bool {
			return slices.ContainsFunc(list.Columns, func(column listdoc.Column) bool { return column.ID == id })
		}
		for _, id := range names {
			items, err := writer.PutBackListItem(open.file.PK, open.me.user.PK, id, keeps, w.now())
			if err != nil {
				return found(err, "row_not_found")
			}
			for _, item := range items {
				if err := w.holdPeopleAndFiles(writer, list, item); err != nil {
					return err
				}
			}
			back = append(back, items...)
		}
		if rows, err := writer.ListRows(open.file.PK); err != nil {
			return err
		} else if rows > listdoc.MostRows {
			return slackapi.Refuse("over_row_maximum")
		}
		return writer.ListEdited(open.file.PK, open.me.user.PK, w.now())
	}); err != nil {
		return nil, err
	}
	_, err = w.itemsChanged(ctx, open, back, nil)
	return slackapi.Result{}, err
}

// eachItem does something to the items a call names that takes them out of
// where they were shown — or, back, puts them there again (archived items
// restored, their subtasks with them); who has the list open hears it.
func (w *web) eachItem(ctx context.Context, call *slackapi.Call, back bool, do func(*store.Writer, store.ListItem) error) (slackapi.Result, error) {
	open, err := w.list(ctx, call, "list_id", "write")
	if err != nil {
		return nil, err
	}
	list, err := itemNames(call)
	if err != nil {
		return nil, err
	}
	if err := open.me.data.Write(ctx, func(writer *store.Writer) error {
		for _, id := range list {
			item, err := writer.ItemOf(open.file.PK, id)
			if err != nil {
				return found(err, "row_not_found")
			}
			if err := do(writer, item); err != nil {
				return err
			}
		}
		return writer.ListEdited(open.file.PK, open.me.user.PK, w.now())
	}); err != nil {
		return nil, err
	}
	if back {
		w.lists.settleSoon(open.file.ID)
		w.tellWatching(ctx, open.me, open.file, listEvent(listChangedEventWire{Type: listChangedEvent, ListID: open.file.ID, Whole: true}))
		return slackapi.Result{}, nil
	}
	_, err = w.itemsChanged(ctx, open, nil, list)
	return slackapi.Result{}, err
}
