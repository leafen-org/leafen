package messenger

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/listdoc"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/messenger/workflowdoc"
)

// list does the steps about lists and their items.
func (turn *turn) list(ctx context.Context, step workflowdoc.Step) error {
	open, err := turn.web.listByID(ctx, turn.me, turn.id(step, "list"))
	if err != nil {
		return err
	}
	item := turn.id(step, "item")
	columns := open.list.Columns
	switch step.Type {
	case "list_add", "list_update":
		written := map[string]string{}
		step.Input("cells", &written)
		cells := []any{}
		for _, column := range columns {
			words, ok := written[column.ID]
			if !ok {
				continue
			}
			cell, err := turn.cell(column, words)
			if err != nil {
				return err
			}
			cell["column_id"] = column.ID
			if step.Type == "list_update" {
				cell["row_id"] = item
			}
			cells = append(cells, cell)
		}
		if step.Type == "list_update" {
			_, err := turn.call(ctx, slackListsItemsUpdateMethod, map[string]any{"list_id": open.file.ID, "cells": cells})
			if err != nil {
				return err
			}
			return turn.giveItem(ctx, step, open, item)
		}
		made, err := turn.call(ctx, slackListsItemsCreateMethod, map[string]any{"list_id": open.file.ID, "initial_fields": cells})
		if err != nil {
			return err
		}
		kept, _ := made["item"].(listRecordWire)
		return turn.giveItem(ctx, step, open, kept.ID)
	case "list_item":
		return turn.giveItem(ctx, step, open, item)
	case "list_delete":
		_, err := turn.call(ctx, slackListsItemsDeleteMethod, map[string]any{"list_id": open.file.ID, "id": item})
		return err
	case "list_find":
		view := listdoc.View{ShowCompleted: true}
		if id := step.Word("column"); id != "" {
			column, ok := listdoc.ColumnOf(columns, id)
			if !ok {
				return slackapi.Refuse("column_not_found")
			}
			view.Filters = []listdoc.Filter{turn.filter(column, step.Word("equals"))}
		}
		// What it finds is all it finds, or the step fails: past the most a
		// repeat takes, a list of some of them would be taken for all. It is
		// read as a view's page is, the list never held whole.
		shown, total := []listdoc.Item{}, 0
		for {
			page, _, all, err := turn.web.viewPage(ctx, open, view, len(shown), workflowdoc.MostRepeats, false)
			if err != nil {
				return err
			}
			if total = all; total > workflowdoc.MostRepeats {
				return slackapi.Refuse("too_many_items")
			}
			if shown = append(shown, page...); len(page) == 0 || len(shown) >= total {
				break
			}
		}
		found := []any{}
		for _, one := range shown {
			found = append(found, turn.itemValue(open, one))
		}
		turn.give(step, "items", workflowdoc.Items, found)
		if len(found) > 0 {
			first, _ := found[0].(map[string]any)
			id, _ := first["id"].(string)
			return turn.giveItem(ctx, step, open, id)
		}
		return nil
	case "list_copy":
		name := turn.word(step, "name")
		if name == "" {
			name = open.file.Title
		}
		made, err := turn.call(ctx, slackListsCreateMethod, map[string]any{"name": name, "copy_from_list_id": open.file.ID, "include_copied_list_records": true})
		if err != nil {
			return err
		}
		id, _ := made["list_id"].(string)
		turn.give(step, "list", workflowdoc.List, turn.given(workflowdoc.List, id, name))
		return nil
	case "list_share":
		return turn.shareGiven(ctx, slackListsAccessSetMethod, "list_id", open.file.ID, turn.people(step, "users"), turn.id(step, "channel"), step.Word("access"))
	case "list_due_digest", "list_due_remind":
		return turn.dueItems(ctx, step, open)
	case "list_notify":
		words := turn.word(step, "message")
		record, err := open.me.data.ItemOf(ctx, open.file.PK, item)
		if err != nil {
			return found(err, "row_not_found")
		}
		name := listdoc.Primary(columns)
		title := name.Text(record.Cells[name.ID], listdoc.Names{})
		for _, person := range turn.people(step, "users") {
			channel, err := turn.direct(ctx, person)
			if err != nil {
				return err
			}
			if err := turn.say(ctx, channel, words, []any{turn.itemLink(open, item, title)}); err != nil {
				return err
			}
		}
		return nil
	}
	return slackapi.Refuse("invalid_step")
}

// filter asks a column for a value as a step writes it: a choice by its
// label, a person or a channel by a value's ID.
func (turn *turn) filter(column listdoc.Column, written string) listdoc.Filter {
	value := turn.state.Vars.One(written)
	words := strings.TrimSpace(value.Words())
	filter := listdoc.Filter{Column: column.ID, Operator: "is", Values: []string{words}}
	switch column.Holds() {
	case "select":
		if column.Options != nil {
			for _, choice := range column.Options.Choices {
				if strings.EqualFold(choice.Label, words) {
					filter.Values = []string{choice.Value}
				}
			}
		}
	case "user", "channel":
		filter.Values = value.IDs()
	}
	if words == "" {
		filter = listdoc.Filter{Column: column.ID, Operator: "is_empty"}
	}
	return filter
}

// cell is what a step writes in a list's cell, as its method takes it.
func (turn *turn) cell(column listdoc.Column, written string) (map[string]any, error) {
	value := turn.state.Vars.One(written)
	words := strings.TrimSpace(value.Words())
	switch column.Holds() {
	case "rich_text":
		if blocks, ok := value.Is.([]any); ok && value.Type == workflowdoc.Rich {
			return map[string]any{"rich_text": blocks}, nil
		}
		return map[string]any{"text": words}, nil
	case "user", "channel", "attachment", "canvas":
		return map[string]any{column.Holds(): value.IDs()}, nil
	case "select":
		if words == "" {
			return map[string]any{"select": []string{}}, nil
		}
		return map[string]any{"select": turn.filter(column, written).Values}, nil
	case "checkbox":
		return map[string]any{"checkbox": strings.EqualFold(words, "true")}, nil
	case "number", "rating":
		if words == "" {
			return map[string]any{column.Holds(): []any{}}, nil
		}
		number, err := strconv.ParseFloat(strings.ReplaceAll(words, ",", ""), 64)
		if err != nil {
			return nil, slackapi.Refuse("invalid_input_type")
		}
		return map[string]any{column.Holds(): []any{number}}, nil
	case "link":
		return map[string]any{"link": []any{map[string]any{"originalUrl": words}}}, nil
	case "date":
		if at, ok := value.Is.(float64); ok {
			zone, err := turn.web.zoneOfCaller(context.Background(), turn.me)
			if err != nil {
				return nil, err
			}
			words = time.Unix(int64(at), 0).In(zone).Format(time.DateOnly)
		}
	}
	if words == "" {
		return map[string]any{column.Holds(): []string{}}, nil
	}
	return map[string]any{column.Holds(): []string{words}}, nil
}

func (turn *turn) itemValue(open openList, item listdoc.Item) map[string]any {
	name := listdoc.Primary(open.list.Columns)
	is := map[string]any{"id": item.ID, "list": open.file.ID, "title": name.Text(item.Cells[name.ID], listdoc.Names{})}
	if turn.state.Origin != "" {
		is["address"] = turn.itemAddress(open, item.ID)
	}
	return is
}

func (turn *turn) itemAddress(open openList, item string) string {
	return turn.state.Origin + Prefix + "lists/" + turn.me.workspace.ID + "/" + open.file.ID + "?record_id=" + item
}

// itemLink is an item as part of a line.
func (turn *turn) itemLink(open openList, item, title string) map[string]any {
	if turn.state.Origin == "" {
		return map[string]any{"type": "text", "text": title}
	}
	if title == "" {
		title = item
	}
	return map[string]any{"type": "link", "url": turn.itemAddress(open, item), "text": title}
}

// giveItem gives an item and each of its cells to the steps after.
func (turn *turn) giveItem(ctx context.Context, step workflowdoc.Step, open openList, id string) error {
	item, err := open.me.data.ItemOf(ctx, open.file.PK, id)
	if err != nil {
		return found(err, "row_not_found")
	}
	docs, err := turn.web.asDoc(ctx, open.me, []store.ListItem{item})
	if err != nil {
		return err
	}
	turn.give(step, "item", workflowdoc.Item, turn.itemValue(open, docs[0]))
	for name, value := range cellValues(open.list.Columns, docs[0]) {
		turn.state.Vars[step.ID+"."+name] = value
	}
	return nil
}

// cellValues are an item's cells as a workflow's values, by their column.
func cellValues(columns []listdoc.Column, item listdoc.Item) map[string]workflowdoc.Value {
	values := map[string]workflowdoc.Value{}
	for _, column := range columns {
		raw, kind := item.Cell(column), workflowdoc.Text
		var is any
		switch column.Holds() {
		case "user":
			kind, is = workflowdoc.Users, asAny(listdoc.Strings(raw))
		case "channel":
			kind, is = workflowdoc.Channels, asAny(listdoc.Strings(raw))
		case "number", "rating":
			numbers := []float64{}
			if kind = workflowdoc.Number; json.Unmarshal(raw, &numbers) == nil && len(numbers) > 0 {
				is = numbers[0]
			}
		case "checkbox":
			kind, is = workflowdoc.Boolean, len(raw) > 0
		default:
			is = column.Text(raw, listdoc.Names{})
		}
		values[column.ID] = workflowdoc.Value{Type: kind, Is: is}
	}
	return values
}

// dueItems gathers a list's open items due within some days — late ones too
// — as a summary to use in a message, or tells each one's assignees.
func (turn *turn) dueItems(ctx context.Context, step workflowdoc.Step, open openList) error {
	due, ok := listdoc.ByType(open.list.Columns, listdoc.DueDate)
	if !ok {
		return slackapi.Refuse("column_not_found")
	}
	days, err := strconv.Atoi(turn.word(step, "days"))
	if err != nil {
		days = 7
	}
	zone, err := turn.web.zoneOfCaller(ctx, turn.me)
	if err != nil {
		return err
	}
	last := turn.web.now().In(zone).AddDate(0, 0, days).Format(time.DateOnly)
	items, _, err := turn.web.wholeList(ctx, open, false)
	if err != nil {
		return err
	}
	completed, tracks := listdoc.ByType(open.list.Columns, listdoc.Completed)
	assignee, assigns := listdoc.ByType(open.list.Columns, listdoc.Assignee)
	name := listdoc.Primary(open.list.Columns)
	lines, count := []any{}, 0
	theirs := map[string][]any{}
	order := []string{}
	slices.SortStableFunc(items, func(a, b listdoc.Item) int {
		return strings.Compare(due.Text(a.Cells[due.ID], listdoc.Names{}), due.Text(b.Cells[due.ID], listdoc.Names{}))
	})
	for _, item := range items {
		day := due.Text(item.Cells[due.ID], listdoc.Names{})
		if day == "" || day[:min(len(day), 10)] > last || tracks && len(item.Cells[completed.ID]) > 0 {
			continue
		}
		count++
		line := []any{turn.itemLink(open, item.ID, name.Text(item.Cells[name.ID], listdoc.Names{})), map[string]any{"type": "text", "text": " — " + day}}
		people := []string{}
		if assigns {
			people = listdoc.Strings(item.Cells[assignee.ID])
		}
		for _, person := range people {
			if theirs[person] == nil {
				order = append(order, person)
			}
			theirs[person] = append(theirs[person], map[string]any{"type": "rich_text_section", "elements": line})
			line = append(slices.Clone(line), map[string]any{"type": "text", "text": " "}, map[string]any{"type": "user", "user_id": person})
		}
		lines = append(lines, map[string]any{"type": "rich_text_section", "elements": line})
	}
	turn.give(step, "count", workflowdoc.Number, float64(count))
	if step.Type == "list_due_digest" {
		turn.give(step, "digest", workflowdoc.Rich, lines)
		return nil
	}
	for _, person := range order {
		channel, err := turn.direct(ctx, person)
		if err != nil {
			continue
		}
		if err := turn.sayLines(ctx, channel, open.file.Title, theirs[person]); err != nil {
			return err
		}
	}
	return nil
}
