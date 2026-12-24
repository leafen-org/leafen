package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strconv"
	"time"

	"leafen.org/leafen/internal/messenger/listdoc"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// What a person hears of a list's item and what was done to it, from an item's
// right-click menu: "알림 받기" — all of it, its comments, the changes to its
// fields or none of it — and "내역 보기", each change made to its fields, who
// made it and when. Until they choose, whoever an item was given to hears all
// of it, whoever made it or wrote in its thread its comments; those who hear
// of its fields hear, in their activity, of each change someone else makes.
// The methods' names and shapes are ours.
func (w *web) registerItemNotes(api *slackapi.API) {
	api.Handle(subscriptionsListRecordGetMethod, reading(w.itemFollowGet))
	api.Handle(subscriptionsListRecordSetMethod, changing(w.itemFollowSet))
	api.Handle(slackListsItemsHistoryMethod, reading(w.itemHistory))
}

// openItem is the list and its item a call names, as its caller may read it.
func (w *web) openItem(ctx context.Context, call *slackapi.Call) (openList, store.ListItem, error) {
	open, err := w.list(ctx, call, "list_id", "read")
	if err != nil {
		return open, store.ListItem{}, err
	}
	item, err := open.me.data.ItemOf(ctx, open.file.PK, arg(call, "id"))
	if errors.Is(err, store.ErrNotFound) {
		err = slackapi.Refuse("record_not_found")
	}
	return open, item, err
}

// itemFollowGet is what the caller hears of an item (level), whether they
// chose it, and their reminder about it, if they have one.
func (w *web) itemFollowGet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	open, item, err := w.openItem(ctx, call)
	if err != nil {
		return nil, err
	}
	level, err := open.me.data.ItemFollow(ctx, item.PK, open.me.user.PK)
	if err != nil {
		return nil, err
	}
	chosen := level != ""
	if !chosen {
		told, err := open.me.data.ToldOfItem(ctx, open.me.user.PK, item.ID)
		if err != nil {
			return nil, err
		}
		wrote, err := open.me.data.WroteOnItem(ctx, open.file.PK, item.ID, open.me.user.PK)
		if err != nil {
			return nil, err
		}
		switch {
		case told && slices.Contains(named(open.list.Columns, item), open.me.user.ID):
			level = store.FollowAll
		case wrote || item.CreatedBy == open.me.user.PK:
			level = store.FollowComments
		default:
			level = store.FollowNone
		}
	}
	answer := listRecordFollowWire{Level: level, Chosen: chosen}
	todo, has, err := open.me.data.ItemTodo(ctx, open.me.user.PK, open.file.ID, item.ID)
	if err != nil {
		return nil, err
	}
	if has {
		reminder := todoObject(todo, "", w.now())
		answer.Reminder = &reminder
	}
	return slackapi.Answer(answer), nil
}

func (w *web) itemFollowSet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	open, item, err := w.openItem(ctx, call)
	if err != nil {
		return nil, err
	}
	level := arg(call, "level")
	if !slices.Contains([]string{store.FollowAll, store.FollowComments, store.FollowFields, store.FollowNone}, level) {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if err := open.me.data.Write(ctx, func(writer *store.Writer) error { return writer.FollowItem(item.PK, open.me.user.PK, level) }); err != nil {
		return nil, err
	}
	return slackapi.Answer(listRecordFollowWire{Level: level, Chosen: true}), nil
}

// itemHistory is each change made to an item's fields, the newest first, a
// page at a time: who made it, when, and the cells it set as the list keeps
// them (a null for one emptied).
func (w *web) itemHistory(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	open, item, err := w.openItem(ctx, call)
	if err != nil {
		return nil, err
	}
	limit, err := number(call, "limit", 50)
	if err != nil || limit < 1 || limit > 200 {
		return nil, slackapi.Refuse("invalid_limit")
	}
	before, _ := strconv.ParseInt(arg(call, "cursor"), 10, 64)
	changes, last, err := open.me.data.ItemChanges(ctx, item.PK, before, limit)
	if err != nil {
		return nil, err
	}
	numbers := []int64{}
	for _, change := range changes {
		numbers = append(numbers, change.User)
	}
	people, err := open.me.data.PeopleByPK(ctx, open.me.workspace, numbers)
	if err != nil {
		return nil, err
	}
	objects := make([]listItemChangeWire, 0, len(changes))
	for _, change := range changes {
		// What a field was set to while it was of another type is no value of it now.
		if maps.DeleteFunc(change.Cells, func(name string, _ json.RawMessage) bool { return store.IsAside(name) }); len(change.Cells) == 0 {
			continue
		}
		objects = append(objects, listItemChangeWire{User: people[change.User].ID, Date: change.At, Cells: change.Cells})
	}
	next := ""
	if len(changes) == limit {
		next = strconv.FormatInt(last, 10)
	}
	return slackapi.Answer(listItemHistoryAnswer{Changes: objects, ResponseMetadata: conversationsCursorWire{NextCursor: next}}), nil
}

// keepItem keeps an item as it now stands, its people and files with it,
// keeps what changed in its fields, tells those who hear of them, and tells
// the people it was given to or taken from (before, those it named).
func (w *web) keepItem(writer *store.Writer, open openList, item store.ListItem, before []string) (store.ListItem, error) {
	now, made := w.now(), item.PK == 0
	was := map[string]json.RawMessage{}
	if !made {
		kept, err := writer.ItemOf(item.List, item.ID)
		if err != nil {
			return item, err
		}
		was = kept.Cells
	}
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
	if err := w.noteItemChange(writer, open, item, was, made); err != nil {
		return item, err
	}
	if err := w.tellAssigned(writer, open, item, was, before); err != nil {
		return item, err
	}
	return item, writer.ListEdited(open.file.PK, open.me.user.PK, now)
}

// tellGivenItems tells people just given a list of the items in it that name them:
// those whoever named them was asked about, before the people could open it.
func (w *web) tellGivenItems(writer *store.Writer, me caller, file store.File, items []string, people []int64) error {
	if len(items) == 0 || file.Filetype != store.ListFiletype {
		return nil
	}
	list, err := writer.ListOf(file.PK)
	if err != nil {
		return err
	}
	for _, id := range items {
		item, err := writer.ItemOf(file.PK, id)
		if errors.Is(err, store.ErrNotFound) {
			continue
		} else if err != nil {
			return err
		}
		for _, person := range named(list.Columns, item) {
			if user, err := writer.UserNumber(person); errors.Is(err, store.ErrNotFound) || err == nil && (user == me.user.PK || !slices.Contains(people, user)) {
				continue
			} else if err != nil {
				return err
			}
			if err := writer.NoteAssigned(person, me.user.PK, file, item.ID, w.now()); err != nil {
				return err
			}
		}
	}
	return nil
}

// noteItemChange keeps the cells a change set in an item, and puts it on the
// activity of those who hear of its fields: whoever it was given to and those
// who asked (not of an item just made: nobody has asked yet).
func (w *web) noteItemChange(writer *store.Writer, open openList, item store.ListItem, was map[string]json.RawMessage, made bool) error {
	set, columns := map[string]json.RawMessage{}, []string{}
	for _, column := range open.list.Columns {
		now, then := item.Cells[column.ID], was[column.ID]
		if string(now) == string(then) {
			continue
		}
		columns = append(columns, column.ID)
		set[column.ID] = now
		if len(now) == 0 {
			set[column.ID] = json.RawMessage("null")
		}
	}
	if len(set) == 0 {
		return nil
	}
	if err := writer.NoteItemChange(item.PK, open.me.user.PK, w.now(), set); err != nil || made {
		return err
	}
	follows, err := writer.FollowsOfItem(item.PK)
	if err != nil {
		return err
	}
	hears, err := itemGivenTo(writer, open.list.Columns, item, was, follows)
	if err != nil {
		return err
	}
	for user, level := range follows {
		if level == store.FollowAll || level == store.FollowFields {
			hears = append(hears, user)
		}
	}
	slices.Sort(hears)
	for _, user := range slices.Compact(hears) {
		if user == open.me.user.PK {
			continue
		}
		if err := w.noteItemUpdated(writer, open, item, user, columns); err != nil {
			return err
		}
	}
	return nil
}

// noteItemUpdated puts a change to an item's columns on the activity of
// someone who hears of it, if they may open its list.
func (w *web) noteItemUpdated(writer *store.Writer, open openList, item store.ListItem, user int64, columns []string) error {
	if opens, err := writer.OpensFile(user, open.file.PK); err != nil || !opens {
		return err
	}
	return writer.NoteItemUpdated(user, open.me.user.PK, open.file.ID, item.ID, columns, w.now())
}

// itemGivenTo are the people an item is given to, now and as it was, who were told
// so and chose nothing else to hear of it (follows).
func itemGivenTo(writer *store.Writer, columns []listdoc.Column, item store.ListItem, was map[string]json.RawMessage, follows map[int64]string) ([]int64, error) {
	now, people := named(columns, item), []int64{}
	for _, id := range named(columns, store.ListItem{Cells: was}) {
		if !slices.Contains(now, id) {
			continue
		}
		user, err := writer.UserNumber(id)
		if errors.Is(err, store.ErrNotFound) {
			continue
		} else if err != nil {
			return nil, err
		}
		if _, chose := follows[user]; chose {
			continue
		}
		if told, err := writer.ToldOfItem(user, item.ID); err != nil {
			return nil, err
		} else if told {
			people = append(people, user)
		}
	}
	return people, nil
}

// tellAssigned tells the people newly named in an item that it is theirs, and
// those no longer named in it, who had been told, that it isn't: it goes from
// their activity, and what changed in it takes its place there.
func (w *web) tellAssigned(writer *store.Writer, open openList, item store.ListItem, was map[string]json.RawMessage, before []string) error {
	now := named(open.list.Columns, item)
	for _, id := range now {
		if id == open.me.user.ID || slices.Contains(before, id) {
			continue
		}
		if err := writer.NoteAssigned(id, open.me.user.PK, open.file, item.ID, w.now()); err != nil {
			return err
		}
	}
	for _, id := range before {
		if slices.Contains(now, id) {
			continue
		}
		user, err := writer.UserNumber(id)
		if errors.Is(err, store.ErrNotFound) {
			continue
		} else if err != nil {
			return err
		}
		told, err := writer.NoteUnassigned(user, item.ID)
		if err != nil {
			return err
		}
		follows, err := writer.FollowsOfItem(item.PK)
		if err != nil {
			return err
		}
		if _, chose := follows[user]; chose || !told || user == open.me.user.PK {
			continue
		}
		columns := []string{}
		for _, column := range open.list.Columns {
			if column.Holds() == "user" && slices.Contains(listdoc.Strings(was[column.ID]), id) && !slices.Contains(listdoc.Strings(item.Cells[column.ID]), id) {
				columns = append(columns, column.ID)
			}
		}
		if err := w.noteItemUpdated(writer, open, item, user, columns); err != nil {
			return err
		}
	}
	return nil
}

// itemHears are who hear of a comment on a list's item: whoever made it or it
// was given to, those who wrote on it before and those who asked for its
// comments, not those who asked for its fields alone or none of it; those the
// comment names hear of it whatever they asked.
func itemHears(writer *store.Writer, file store.File, comment store.Comment, named []int64) ([]int64, error) {
	hears, err := writer.WroteOnItem(file.PK, comment.Anchor)
	if err != nil {
		return nil, err
	}
	item, err := writer.ItemOf(file.PK, comment.Anchor)
	if errors.Is(err, store.ErrNotFound) {
		return append(hears, named...), nil
	} else if err != nil {
		return nil, err
	}
	follows, err := writer.FollowsOfItem(item.PK)
	if err != nil {
		return nil, err
	}
	list, err := writer.ListOf(file.PK)
	if err != nil {
		return nil, err
	}
	theirs, err := itemGivenTo(writer, list.Columns, item, item.Cells, follows)
	if err != nil {
		return nil, err
	}
	for _, user := range append(theirs, item.CreatedBy) {
		if opens, err := writer.OpensFile(user, file.PK); err != nil {
			return nil, err
		} else if opens {
			hears = append(hears, user)
		}
	}
	hears = slices.DeleteFunc(hears, func(user int64) bool { _, chose := follows[user]; return chose })
	for user, level := range follows {
		if level == store.FollowAll || level == store.FollowComments {
			hears = append(hears, user)
		}
	}
	return append(hears, named...), nil
}

// itemTodo makes the caller's to-do of a list's item, titled by its name,
// due when given: their reminder about it.
func (w *web) itemTodo(ctx context.Context, call *slackapi.Call, list, record string, due time.Time) (slackapi.Result, error) {
	call.Args["list_id"], call.Args["id"] = list, record
	open, item, err := w.openItem(ctx, call)
	if err != nil {
		return nil, err
	}
	name := listdoc.Primary(open.list.Columns)
	title := name.Text(item.Cells[name.ID], listdoc.Names{})
	if runes := []rune(title); len(runes) > maxTodoTitle {
		title = string(runes[:maxTodoTitle])
	}
	made, err := todoID()
	if err != nil {
		return nil, err
	}
	err = open.me.data.Write(ctx, func(writer *store.Writer) error {
		made, err = writer.AddItemTodo(made, open.me.user.PK, title, open.file.ID, item.ID, due, w.now())
		return err
	})
	if err != nil {
		return nil, err
	}
	return w.answerTodo(ctx, open.me, call, made)
}
