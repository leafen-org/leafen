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

// What a person hears of a list's item and what was done to it, as Slack's
// right-click on an item has them: "알림 받기" — all of it, its comments, the
// changes to its fields or none of it — and "내역 보기", each change made to
// its fields, who made it and when. Whoever wrote in an item's thread hears
// its comments until they choose otherwise; those who choose its fields hear,
// in their activity, of each change someone else makes. The methods' names
// and shapes are ours.
func (w *web) registerItemNotes(api *slackapi.API) {
	api.Handle("subscriptions.listRecord.get", reading(w.itemFollowGet))
	api.Handle("subscriptions.listRecord.set", changing(w.itemFollowSet))
	api.Handle("slackLists.items.history", reading(w.itemHistory))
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
		level = store.FollowNone
		if wrote, err := open.me.data.WroteOnItem(ctx, open.file.PK, item.ID, open.me.user.PK); err != nil {
			return nil, err
		} else if wrote {
			level = store.FollowComments
		}
	}
	answer := slackapi.Result{"level": level, "chosen": chosen}
	todo, has, err := open.me.data.ItemTodo(ctx, open.me.user.PK, open.file.ID, item.ID)
	if err != nil {
		return nil, err
	}
	if has {
		answer["reminder"] = todoObject(todo, "", w.now())
	}
	return answer, nil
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
	return slackapi.Result{"level": level, "chosen": true}, nil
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
	objects := make([]map[string]any, 0, len(changes))
	for _, change := range changes {
		objects = append(objects, map[string]any{"user": people[change.User].ID, "date": change.At, "cells": change.Cells})
	}
	next := ""
	if len(changes) == limit {
		next = strconv.FormatInt(last, 10)
	}
	return slackapi.Result{"changes": objects, "response_metadata": map[string]string{"next_cursor": next}}, nil
}

// keepItem keeps an item as it now stands, its people and files with it,
// tells the people newly named in it, keeps what changed in its fields and
// tells those who asked to hear of them.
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
	for _, id := range named(open.list.Columns, item) {
		if id != open.me.user.ID && !slices.Contains(before, id) {
			if err := writer.NoteAssigned(id, open.me.user.PK, open.file.ID, item.ID, now); err != nil {
				return item, err
			}
		}
	}
	if err := w.noteItemChange(writer, open, item, was, made); err != nil {
		return item, err
	}
	return item, writer.ListEdited(open.file.PK, open.me.user.PK, now)
}

// noteItemChange keeps the cells a change set in an item, and puts it on
// the activity of those who asked to hear of its fields (not of an item
// just made: nobody has asked yet).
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
	for _, user := range slices.Sorted(maps.Keys(follows)) {
		if level := follows[user]; user != open.me.user.PK && (level == store.FollowAll || level == store.FollowFields) {
			if err := writer.NoteItemUpdated(user, open.me.user.PK, open.file.ID, item.ID, columns, w.now()); err != nil {
				return err
			}
		}
	}
	return nil
}

// itemHears are who hear of a comment on a list's item: those who wrote on
// it before and those who asked for its comments, not those who asked for
// its fields alone or none of it; those it names hear of it whatever they
// asked.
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
