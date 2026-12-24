package messenger

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/listdoc"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// convertColumn gives one of a list's columns another type (operation
// "convert"), its cells turned to it: words are read as a number, a day or a
// choice, all else is emptied. How the list stood is kept as a version first;
// its number, given back with "unconvert", puts the column and its cells back
// as they were, those of items made or written in since emptied. The column
// keeps its ID, so what names it — a view, a workflow, an app — goes on doing so.
func (w *web) convertColumn(ctx context.Context, open openList, asked listdoc.Column, operation string, version int64) (listColumnAnswer, error) {
	made := listColumnAnswer{}
	was := store.ListState{}
	if operation == "unconvert" {
		state, err := open.me.data.ListVersion(ctx, open.file.PK, version)
		if err != nil {
			return made, found(err, "version_not_found")
		}
		was = state
	}
	err := open.me.data.Write(ctx, func(writer *store.Writer) error {
		list, err := writer.ListOf(open.file.PK)
		if err != nil {
			return err
		}
		at := slices.IndexFunc(list.Columns, func(column listdoc.Column) bool { return column.ID == asked.ID })
		if at < 0 {
			return slackapi.Refuse("column_not_found")
		}
		column := list.Columns[at]
		if !column.Converts() {
			return slackapi.Refuse("uneditable_column")
		}
		kept, items, err := writer.KeepStanding(open.file, list, w.now())
		if err != nil {
			return err
		}
		cells := map[int64]json.RawMessage{}
		if operation == "unconvert" {
			before, ok := listdoc.ColumnOf(was.List.Columns, column.ID)
			if !ok {
				return slackapi.Refuse("column_not_found")
			}
			held := map[string]json.RawMessage{}
			for _, item := range was.Items {
				held[item.ID] = item.Cells[column.ID]
			}
			for _, item := range items {
				cells[item.PK] = held[item.ID]
			}
			before.Name = column.Name
			list.Columns[at] = before
		} else {
			if !listdoc.ConvertsTo(asked.Type) {
				return slackapi.Refuse("invalid_column_type")
			}
			turned := listdoc.Column{Key: column.Key, ID: column.ID, Name: cmp.Or(strings.TrimSpace(asked.Name), column.Name), Type: asked.Type, Options: asked.Options}
			for _, item := range items {
				if value := item.Cells[column.ID]; len(value) > 0 {
					if cells[item.PK], err = turned.Turn(column, value); err != nil {
						return err
					}
				}
			}
			list.Columns[at] = turned
			made.Version = kept
		}
		if list.Columns, err = listdoc.Columns(slices.Clone(list.Columns)); err != nil {
			return err
		}
		made.Column = list.Columns[at]
		if made.Column.Type != column.Type {
			// What a view asked of the other type's values asks nothing of these; put back, it does again.
			for i := range list.Views {
				list.Views[i].Filters = slices.DeleteFunc(slices.Clone(list.Views[i].Filters), func(filter listdoc.Filter) bool { return filter.Column == column.ID })
				if before := slices.IndexFunc(was.List.Views, func(view listdoc.View) bool { return view.ID == list.Views[i].ID }); before >= 0 {
					for _, filter := range was.List.Views[before].Filters {
						if filter.Column == column.ID {
							list.Views[i].Filters = append(list.Views[i].Filters, filter)
						}
					}
				}
			}
		}
		if err := writer.SaveList(list, open.file.Title, open.me.user.PK, w.now()); err != nil {
			return err
		}
		return writer.SetColumn(open.file.PK, column.ID, cells, column.Type, made.Column.Type)
	})
	if err != nil {
		return made, badList(err)
	}
	w.lists.settleSoon(open.file.ID)
	w.tellWatching(ctx, open.me, open.file, listEvent(listChangedEventWire{Type: listChangedEvent, ListID: open.file.ID, Whole: true}))
	return made, nil
}
