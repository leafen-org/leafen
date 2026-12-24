package messenger

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/messenger/listdoc"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// The MCP server's tools of a list's records: adding and changing them by
// their columns' names, and what is said of one.

// record is a record of a list the person may open.
func (c *mcpCaller) record(ctx context.Context, list, id string) (store.ListItem, error) {
	file, err := c.as.data.FileByID(ctx, list)
	if err != nil {
		return store.ListItem{}, err
	}
	item, err := c.as.data.ItemOf(ctx, file.PK, id)
	if errors.Is(err, store.ErrNotFound) {
		err = &slackapi.Error{Code: "invalid_row_id"}
	}
	return item, err
}

// fieldsGiven are the cells a call fills, its columns named by their names
// or their keys.
func (list mcpList) fieldsGiven(given any) ([]map[string]any, error) {
	columns, _ := given.(map[string]any)
	if len(columns) == 0 {
		return nil, &mcpRefusal{"invalid_args: give the columns to fill, by their names or keys"}
	}
	names := []string{}
	for name := range columns {
		names = append(names, name)
	}
	slices.Sort(names)
	fields, missing, several, wrong, filled := []map[string]any{}, []string{}, []string{}, []string{}, map[string]string{}
	for _, name := range names {
		found := slices.DeleteFunc(slices.Clone(list.columns), func(column listdoc.Column) bool { return column.ID != name && column.Key != name })
		if len(found) == 0 {
			found = slices.DeleteFunc(slices.Clone(list.columns), func(column listdoc.Column) bool {
				return !strings.EqualFold(strings.TrimSpace(column.Name), strings.TrimSpace(name))
			})
		}
		if len(found) == 0 {
			missing = append(missing, name)
			continue
		} else if len(found) > 1 {
			several = append(several, name)
			continue
		}
		if twice, had := filled[found[0].ID]; had {
			return nil, &mcpRefusal{"duplicate_column_names: " + twice + ", " + name}
		}
		filled[found[0].ID] = name
		kind, value, why := cellGiven(found[0], columns[name])
		if why != "" {
			wrong = append(wrong, found[0].ID+": "+why)
			continue
		}
		fields = append(fields, map[string]any{"column_id": found[0].ID, kind: value})
	}
	switch {
	case len(missing) > 0:
		return nil, &mcpRefusal{"column_names_not_found: " + strings.Join(missing, ", ")}
	case len(several) > 0:
		return nil, &mcpRefusal{"ambiguous_column_names: " + strings.Join(several, ", ") + ": give their keys, as slack_read_list with schema_only gives them"}
	case len(wrong) > 0:
		return nil, &mcpRefusal{"execution_failed: data_not_matching_schema: " + list.id + ", " + strings.Join(wrong, ", ")}
	}
	return fields, nil
}

func (list mcpList) recordSaid(done, record string) string {
	return mcpResult("Record " + done + " successfully!\n\n**Record ID**: " + record + "\n**Link**: " + list.link + "?record_id=" + record + "\n")
}

func mcpAddRecord(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	list, err := c.list(ctx, mcpArg(args, "list_id"), "")
	if err != nil {
		return "", err
	}
	fields, err := list.fieldsGiven(args["columns"])
	if err != nil {
		return "", err
	}
	parent := mcpArg(args, "parent_record_id")
	if parent != "" {
		if above, err := c.record(ctx, list.id, parent); err != nil {
			return "", &mcpRefusal{"execution_failed: parent_record_not_found"}
		} else if above.ParentID != "" {
			return "", &mcpRefusal{"execution_failed: parent_record_is_subtask: " + above.ParentID}
		}
	}
	answer, err := c.call(ctx, slackListsItemsCreateMethod, map[string]any{"list_id": list.id, "initial_fields": fields, "parent_item_id": parent})
	if err != nil {
		return "", err
	}
	item, _ := answer["item"].(map[string]any)
	return list.recordSaid("added", mcpArg(item, "id")), nil
}

func mcpUpdateRecord(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	list, err := c.list(ctx, mcpArg(args, "list_id"), "")
	if err != nil {
		return "", err
	}
	record := mcpArg(args, "record_id")
	if _, err := c.record(ctx, list.id, record); err != nil {
		return "", err
	}
	cells, err := list.fieldsGiven(args["updated_columns"])
	if err != nil {
		return "", err
	}
	for _, cell := range cells {
		cell["row_id"] = record
	}
	if _, err := c.call(ctx, slackListsItemsUpdateMethod, map[string]any{"list_id": list.id, "cells": cells}); err != nil {
		return "", err
	}
	return list.recordSaid("updated", record), nil
}

// comments are what was said of a record, the oldest first.
func (c *mcpCaller) comments(ctx context.Context, list, record string) ([]map[string]any, error) {
	found, cursor := []map[string]any{}, ""
	for range 50 {
		answer, err := c.call(ctx, filesCommentsListMethod, map[string]any{"file": list, "cursor": cursor})
		if err != nil {
			return nil, err
		}
		comments, _ := answer["comments"].([]any)
		for _, one := range comments {
			if comment, _ := one.(map[string]any); mcpArg(comment, "anchor") == record {
				found = append(found, comment)
			}
		}
		if cursor = pageAfter(answer); cursor == "" {
			break
		}
	}
	return found, nil
}

// commentsShown is how many of a record's comments one answer says.
const commentsShown = 50

// mcpReadComments says what was said of a record: the latest first where
// there are more than one answer says, each page the oldest of its own first.
func mcpReadComments(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	list, record := mcpArg(args, "list_id"), mcpArg(args, "record_id")
	if _, err := c.list(ctx, list, ""); err != nil {
		return "", err
	} else if _, err := c.record(ctx, list, record); err != nil {
		return "", err
	}
	comments, err := c.comments(ctx, list, record)
	if err != nil {
		return "", err
	}
	if len(comments) == 0 {
		return mcpResult("Record " + record + " has no comments.\n"), nil
	}
	// The cursor is how many of the latest were said before.
	past, _ := strconv.Atoi(mcpArg(args, "cursor"))
	till := max(len(comments)-past, 0)
	from, many := max(till-commentsShown, 0), "comments"
	if len(comments) == 1 {
		many = "comment"
	}
	said := fmt.Sprintf("**Comments on record %s** (%d %s, oldest first)\n", record, len(comments), many)
	for _, comment := range comments[from:till] {
		said += "\n---\n" + c.person(ctx, mcpArg(comment, "user")).called() + " · comment_ts `" + mcpArg(comment, "id") + "`\n" + plainMarks.Replace(mcpArg(comment, "text")) + "\n"
	}
	if from > 0 {
		said += fmt.Sprintf("\nThere are %d older ones: call again with the cursor: `%d`\n", from, len(comments)-from)
	}
	return mcpResult(said), nil
}

// mostCommented is how long a comment made by a tool may be.
const mostCommented = 4000

func commentGiven(args map[string]any) (string, error) {
	words := strings.TrimSpace(mcpArg(args, "comment_text"))
	if words == "" {
		return "", &slackapi.Error{Code: "no_text"}
	} else if len([]rune(words)) > mostCommented {
		return "", &slackapi.Error{Code: "msg_too_long"}
	}
	return mrkdwn(words), nil
}

func commentDone(done, record, comment string) string {
	return mcpResult("Comment " + done + " successfully!\n\n**Record ID**: " + record + "\n**comment_ts**: " + comment + "\n")
}

func mcpAddComment(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	list, record := mcpArg(args, "list_id"), mcpArg(args, "record_id")
	words, err := commentGiven(args)
	if err != nil {
		return "", err
	}
	if _, err := c.list(ctx, list, ""); err != nil {
		return "", err
	} else if _, err := c.record(ctx, list, record); err != nil {
		return "", err
	}
	answer, err := c.call(ctx, filesCommentsAddMethod, map[string]any{"file": list, "anchor": record, "text": words})
	if err != nil {
		return "", err
	}
	comment, _ := answer["comment"].(map[string]any)
	return commentDone("added", record, mcpArg(comment, "id")), nil
}

func mcpUpdateComment(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	record, id := mcpArg(args, "record_id"), mcpArg(args, "comment_ts")
	words, err := commentGiven(args)
	if err != nil {
		return "", err
	}
	list, err := c.list(ctx, mcpArg(args, "list_id"), "")
	if err != nil {
		return "", err
	}
	missing := &slackapi.Error{Code: "comment_not_found"}
	file, err := c.as.data.FileByID(ctx, list.id)
	if err != nil {
		return "", err
	}
	if comment, err := c.as.data.CommentByID(ctx, id); errors.Is(err, store.ErrNotFound) || err == nil && (comment.File != file.PK || comment.Anchor != record) {
		return "", missing
	} else if err != nil {
		return "", err
	}
	if _, err := c.call(ctx, filesCommentsEditMethod, map[string]any{"id": id, "text": words}); err != nil {
		return "", err
	}
	return commentDone("updated", record, id), nil
}
