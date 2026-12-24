package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"

	"leafen.org/leafen/internal/messenger/listdoc"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// cell is a cell as a call gives it: its column, its row for an update, and
// its value by the name of its kind.
type cell map[string]json.RawMessage

func (cell cell) word(name string) string {
	var word string
	_ = json.Unmarshal(cell[name], &word)
	return word
}

// stands says whether an item's cell holds what a call says it did (was, null
// for an empty one); of a call that says nothing of it, always.
func (cell cell) stands(item store.ListItem) bool {
	was, said := cell["was"]
	if !said {
		return true
	}
	var then, now any
	if json.Unmarshal(was, &then) != nil {
		return false
	}
	if held := item.Cells[cell.word("column_id")]; len(held) > 0 && json.Unmarshal(held, &now) != nil {
		return false
	}
	return reflect.DeepEqual(then, now)
}

// setCell puts what a call gives in a cell of an item, checked against its
// column and, for what it newly names, against what the caller may see.
func (w *web) setCell(ctx context.Context, open openList, item *store.ListItem, given cell, places listdoc.Places) error {
	id := given.word("column_id")
	column, ok := listdoc.ColumnOf(open.list.Columns, id)
	if !ok {
		if id == "" {
			return slackapi.Refuse("column_id_not_provided")
		}
		return slackapi.Refuse("column_not_found")
	}
	if item.Cells == nil {
		item.Cells = map[string]json.RawMessage{}
	}
	before := listdoc.Strings(item.Cells[id])
	if column.Holds() == "vote" {
		// A vote is the caller's own, given or taken back.
		on := false
		if json.Unmarshal(given["vote"], &on) != nil {
			return slackapi.Refuse("invalid_vote_value")
		}
		votes := slices.DeleteFunc(before, func(one string) bool { return one == open.me.user.ID })
		if on {
			votes = append(votes, open.me.user.ID)
		}
		raw, err := json.Marshal(votes)
		if err != nil {
			return err
		}
		given = cell{"vote": raw}
	}
	value, err := column.Read(given, places)
	if err != nil {
		return badList(err)
	}
	if len(value) == 0 {
		delete(item.Cells, id)
		return nil
	}
	for _, named := range listdoc.Strings(value) {
		if slices.Contains(before, named) {
			continue
		}
		var err error
		switch column.Holds() {
		case "user":
			_, err = open.me.data.PersonByID(ctx, open.me.workspace, named)
			err = found(err, "user_not_found")
		case "channel":
			if _, err = open.me.data.ConversationByID(ctx, open.me.user.PK, open.me.workspace, named); errors.Is(err, store.ErrNotFound) {
				// One that stood in the cell is put back by whoever edits the list, as
				// an undo does, whether or not they may see it.
				if stood, failed := open.me.data.StoodInCell(ctx, item.PK, id, named); failed != nil {
					err = failed
				} else if stood {
					err = nil
				}
			}
			err = found(err, "channel_not_found")
		case "attachment", "canvas":
			var file store.File
			if file, err = fileFor(ctx, open.me, open.me.user.PK, named); err != nil && file.PK != 0 && !file.Deleted && file.Org == open.file.Org {
				// One that stood in the list is put back by whoever edits it, as an
				// undo does (store/files_stood.go).
				if stood, failed := open.me.data.StoodIn(ctx, open.file.PK, file.PK); failed != nil {
					err = failed
				} else if stood {
					err = nil
				}
			}
			if err == nil && column.Holds() == "canvas" && file.Filetype != store.CanvasFiletype {
				err = slackapi.Refuse("file_not_found")
			}
		}
		if err != nil {
			return err
		}
	}
	item.Cells[id] = value
	return nil
}

// found is an error as its method answers it: code for something missing.
func found(err error, code string) error {
	if errors.Is(err, store.ErrNotFound) {
		return slackapi.Refuse(code)
	}
	return err
}

// named are whom an item's cells name in the columns that tell their people
// (an assignee's always, unless turned off).
func named(columns []listdoc.Column, item store.ListItem) []string {
	people := []string{}
	for _, column := range columns {
		assigns := column.Type == listdoc.Assignee || column.Type == "assignee"
		if column.Holds() != "user" || column.Options == nil || column.Options.NotifyUsers == nil && !assigns ||
			column.Options.NotifyUsers != nil && !*column.Options.NotifyUsers {
			continue
		}
		people = append(people, listdoc.Strings(item.Cells[column.ID])...)
	}
	return people
}

// holdPeopleAndFiles keeps beside an item whom it is assigned to and which
// files its cells hold.
func (w *web) holdPeopleAndFiles(writer *store.Writer, list store.List, item store.ListItem) error {
	people, files := []string{}, []string{}
	for _, column := range list.Columns {
		switch words := listdoc.Strings(item.Cells[column.ID]); {
		case column.Type == listdoc.Assignee || column.Type == "assignee":
			people = append(people, words...)
		case column.Holds() == "attachment" || column.Holds() == "canvas":
			files = append(files, words...)
		}
	}
	if err := writer.Assign(item.PK, people); err != nil {
		return err
	}
	return writer.HoldInItem(list.File, item.PK, files)
}

// done says whether an item's task is marked complete.
func done(list store.List, item store.ListItem) bool {
	completed, tracks := listdoc.ByType(list.Columns, listdoc.Completed)
	return tracks && len(item.Cells[completed.ID]) > 0
}
