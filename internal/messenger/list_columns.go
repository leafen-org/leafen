package messenger

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/listdoc"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// listsColumnsEdit changes one of a list's columns: operation "add" (column,
// after another's ID or last; its default goes in the items there are too),
// "update" (its name and settings, its type staying), "convert" (its type, its
// cells turned to it) and "unconvert" (as it was, by the version convert
// answers), "move" (after another, or first) or "delete" (its cells go).
func (w *web) listsColumnsEdit(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	open, err := w.list(ctx, call, "list_id", "write")
	if err != nil {
		return nil, err
	}
	asked, operation, after := listdoc.Column{}, arg(call, "operation"), arg(call, "after")
	if given, err := structured(call, "column", &asked); err != nil || !given {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if operation == "convert" || operation == "unconvert" {
		version, err := number(call, "version", 0)
		if err != nil {
			return nil, err
		}
		answer, err := w.convertColumn(ctx, open, asked, operation, int64(version))
		if err != nil {
			return nil, err
		}
		return slackapi.Answer(answer), nil
	}
	made, filled := listdoc.Column{}, false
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
			// A screen that still has it as another type gives that type's settings: only its name is taken,
			// so the choices its cells hold stay.
			if asked.Options != nil && (asked.Type == "" || asked.Type == column.Type) {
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
	}, func(writer *store.Writer, list store.List) error {
		switch operation {
		case "add":
			open.list = list
			filled, err = w.fillColumn(ctx, writer, open, made)
			return err
		case "delete":
			return writer.DropColumn(open.file.PK, asked.ID)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if filled {
		w.tellWatching(ctx, open.me, open.file, listEvent(listChangedEventWire{Type: listChangedEvent, ListID: open.file.ID, Whole: true}))
	}
	return slackapi.Answer(listColumnAnswer{Column: made}), nil
}

// putAfter puts one after the one found, else last or, not last, first.
func putAfter[T any](list []T, one T, found func(T) bool, last bool) []T {
	at := slices.IndexFunc(list, found) + 1
	if at == 0 && last {
		at = len(list)
	}
	return slices.Insert(list, at, one)
}

// fillColumn puts a new column's default in the items a list has, as it goes in
// each made from then on; whether it did. One whose person, channel or choice
// isn't there fills nothing.
func (w *web) fillColumn(ctx context.Context, writer *store.Writer, open openList, column listdoc.Column) (bool, error) {
	given := cell{}
	if column.Options == nil || !slices.Contains([]string{"select", "user", "channel"}, column.Type) || json.Unmarshal(column.Options.Default, &given) != nil || len(given) == 0 {
		return false, nil
	}
	id, err := json.Marshal(column.ID)
	if err != nil {
		return false, err
	}
	given["column_id"] = id
	item := store.ListItem{List: open.file.PK}
	if w.setCell(ctx, open, &item, given, listdoc.Places{}) != nil || len(item.Cells[column.ID]) == 0 {
		return false, nil
	}
	return true, writer.FillColumn(open.file.PK, column.ID, item.Cells[column.ID])
}
