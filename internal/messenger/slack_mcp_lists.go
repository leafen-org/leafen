package messenger

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/messenger/listdoc"
	"leafen.org/leafen/internal/messenger/richtext"
	"leafen.org/leafen/internal/messenger/slackapi"
)

// The MCP server's tools of lists: one read as a table of its records, made,
// changed, its records added and changed by its columns' names, and what is
// said of a record.

// mcpList is a list as the tools read it.
type mcpList struct {
	id, title, link string
	rows            int
	columns         []listdoc.Column
}

// list is a list the person may open, by its ID, or by its name where that is
// what they have.
func (c *mcpCaller) list(ctx context.Context, id, title string) (mcpList, error) {
	missing := &slackapi.Error{Code: "list_not_found"}
	if id == "" && title == "" {
		return mcpList{}, missing
	}
	answer, err := map[string]any(nil), error(missing)
	if id != "" {
		answer, err = c.call(ctx, slackListsInfoMethod, map[string]any{"list_id": id})
	}
	if err != nil && title != "" {
		if id, err = c.listCalled(ctx, title); err == nil {
			answer, err = c.call(ctx, slackListsInfoMethod, map[string]any{"list_id": id})
		}
	}
	if why := refusedAs(err); why == "file_not_found" || why == "invalid_arguments" {
		return mcpList{}, missing
	} else if err != nil {
		return mcpList{}, err
	}
	about := struct {
		ID       string `json:"id"`
		Title    string `json:"title"`
		Metadata struct {
			Schema []listdoc.Column `json:"schema"`
		} `json:"list_metadata"`
		Limits struct {
			Rows int `json:"row_count"`
		} `json:"list_limits"`
	}{}
	raw, _ := json.Marshal(answer["list"])
	if err := json.Unmarshal(raw, &about); err != nil {
		return mcpList{}, err
	}
	return mcpList{id: about.ID, title: about.Title, link: c.linkOf(ctx, about.ID), rows: about.Limits.Rows, columns: about.Metadata.Schema}, nil
}

// listCalled finds a list by its name: the one called so, else one whose name
// holds it.
func (c *mcpCaller) listCalled(ctx context.Context, title string) (string, error) {
	wanted, near := strings.ToLower(strings.TrimSpace(title)), ""
	for page := 1; page <= 20; page++ {
		answer, err := c.call(ctx, "files.list", map[string]any{"types": "lists", "count": "200", "page": strconv.Itoa(page)})
		if err != nil {
			return "", err
		}
		files, _ := answer["files"].([]any)
		for _, one := range files {
			file, _ := one.(map[string]any)
			name := strings.ToLower(mcpArg(file, "title"))
			if name == wanted {
				return mcpArg(file, "id"), nil
			} else if near == "" && strings.Contains(name, wanted) {
				near = mcpArg(file, "id")
			}
		}
		if len(files) < 200 {
			break
		}
	}
	if near == "" {
		return "", &slackapi.Error{Code: "list_not_found"}
	}
	return near, nil
}

// headed is what a list is, over its columns or its records.
func (list mcpList) headed() string {
	return "## " + list.title + "\n**ID**: " + list.id + "\n**Link**: " + list.link + "\n**Columns**: " + strconv.Itoa(len(list.columns))
}

func mcpReadList(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	list, err := c.list(ctx, mcpArg(args, "list_id"), mcpArg(args, "list_title"))
	if err != nil {
		return "", err
	}
	if mcpBool(args, "schema_only", false) {
		said := list.headed() + "\n\n"
		for _, column := range list.columns {
			said += "- " + column.Name + " (" + column.Type + ") [key: " + column.ID + "]"
			if column.Primary {
				said += " [primary]"
			}
			if column.Options != nil && len(column.Options.Choices) > 0 {
				labels := []string{}
				for _, choice := range column.Options.Choices {
					labels = append(labels, choice.Label)
				}
				said += " [options: " + strings.Join(labels, ", ") + "]"
			}
			said += "\n"
		}
		return mcpSaid(map[string]any{"result": said, "next_cursor": ""}), nil
	}
	_, limit := mcpPage(args, 1000, 100)
	answer, err := c.call(ctx, slackListsItemsListMethod, map[string]any{"list_id": list.id, "limit": strconv.Itoa(limit), "cursor": mcpArg(args, "cursor"), "bare": true})
	if err != nil {
		return "", err
	}
	items := []listdoc.Item{}
	raw, _ := json.Marshal(answer["items"])
	if err := json.Unmarshal(raw, &items); err != nil {
		return "", err
	}
	under := slices.ContainsFunc(items, func(item listdoc.Item) bool { return item.Parent != "" })
	head := []string{"Record ID"}
	if under {
		head = append(head, "Parent ID")
	}
	for _, column := range list.columns {
		head = append(head, column.Name)
	}
	rows := [][]string{head}
	for _, item := range items {
		row := []string{item.ID}
		if under {
			row = append(row, item.Parent)
		}
		for _, column := range list.columns {
			row = append(row, c.cellSaid(ctx, column, item.Cell(column)))
		}
		rows = append(rows, row)
	}
	next := pageAfter(answer)
	if mcpArg(args, "format") == "csv" {
		written := bytes.Buffer{}
		if err := csv.NewWriter(&written).WriteAll(rows); err != nil {
			return "", err
		}
		return mcpSaid(map[string]any{"result": strings.TrimSuffix(written.String(), "\n"), "next_cursor": next}), nil
	}
	said := list.headed() + " | **Records**: " + strconv.Itoa(list.rows) + "\n\n"
	for at, row := range rows {
		for i := range row {
			row[i] = strings.ReplaceAll(row[i], "|", `\|`)
		}
		said += "| " + strings.Join(row, " | ") + " |\n"
		if at == 0 {
			said += "|" + strings.Repeat(" ------ |", len(row)) + "\n"
		}
	}
	if under {
		said += "\nRows with a Parent ID are subtasks of that record.\n"
	}
	if next == "" {
		said += fmt.Sprintf("\nAll %d records shown — no more pages.\n", list.rows)
	} else {
		said += fmt.Sprintf("\nShowing %d of %d records.\n\n%s\n", len(items), list.rows, mcpMore(next))
	}
	return mcpSaid(map[string]any{"result": said, "next_cursor": next}), nil
}

// columnGiven is a column as a tool is given it: a name, a type, and a
// select's choices — words, or each with its label, value and color.
func columnGiven(given map[string]any) (listdoc.Column, error) {
	column := listdoc.Column{ID: mcpArg(given, "key"), Name: mcpArg(given, "name"), Type: mcpArg(given, "type")}
	if column.Type == "currency" {
		// Kept as the number it is.
		column.Type = "number"
	}
	choices := given["options"]
	if whole, ok := choices.(map[string]any); ok {
		choices = whole["choices"]
	}
	list, _ := choices.([]any)
	for _, one := range list {
		choice := listdoc.Choice{Label: mcpArg(map[string]any{"one": one}, "one")}
		if whole, ok := one.(map[string]any); ok {
			choice = listdoc.Choice{Value: mcpArg(whole, "value"), Label: cmpOr(mcpArg(whole, "label"), mcpArg(whole, "value")), Color: mcpArg(whole, "color")}
		}
		if column.Options == nil {
			column.Options = &listdoc.Options{}
		}
		column.Options.Choices = append(column.Options.Choices, choice)
	}
	if (column.Type == "select" || column.Type == "multi_select") && column.Options == nil && column.ID == "" {
		return column, &mcpRefusal{"execution_failed: invalid_columns: " + column.Name + " needs its options"}
	}
	return column, nil
}

func mcpCreateList(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	made, columns := map[string]any{"name": mcpArg(args, "name"), "todo_mode": mcpBool(args, "todo_mode", false)}, []listdoc.Column{}
	if about := richtext.FromTextBlocks(mrkdwn(mcpArg(args, "description"))); about != "" {
		made["description_blocks"] = json.RawMessage(about)
	}
	given, _ := args["columns"].([]any)
	for at, one := range given {
		asked, _ := one.(map[string]any)
		column, err := columnGiven(asked)
		if err != nil {
			return "", err
		}
		column.ID, column.Key = "", "column_"+strconv.Itoa(at+1)
		column.Primary = column.Type == "text" && !slices.ContainsFunc(columns, func(one listdoc.Column) bool { return one.Primary })
		columns = append(columns, column)
	}
	if len(columns) > 0 {
		if !slices.ContainsFunc(columns, func(one listdoc.Column) bool { return one.Primary }) {
			columns = slices.Insert(columns, 0, listdoc.Column{Key: "name", Name: "Task", Primary: true, Type: "text"})
		}
		made["schema"] = columns
	}
	answer, err := c.call(ctx, slackListsCreateMethod, made)
	if err != nil {
		if refusedAs(err) == "invalid_column_type" || refusedAs(err) == "invalid_schema" {
			return "", &slackapi.Error{Code: "invalid_columns"}
		}
		return "", err
	}
	about := struct {
		Metadata struct {
			Schema []listdoc.Column `json:"schema"`
		} `json:"list_metadata"`
	}{}
	raw, _ := json.Marshal(answer)
	_ = json.Unmarshal(raw, &about)
	kinds, id := []string{}, mcpArg(answer, "list_id")
	for _, column := range about.Metadata.Schema {
		kinds = append(kinds, column.Name+" ("+column.Type+")")
	}
	said := "List created successfully!\n\n**Name**: " + mcpArg(args, "name") + "\n**ID**: " + id + "\n**Link**: " + c.linkOf(ctx, id) + "\n"
	if about := mcpArg(args, "description"); about != "" {
		said += "**Description**: " + about + "\n"
	}
	return mcpResult(said + "**Columns**: " + strings.Join(kinds, ", ") + "\n"), nil
}

// mcpUpdateList changes a list itself: its name and description, whether it
// tracks tasks, and its columns one by one, each said to be done or why not.
func mcpUpdateList(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	list, err := c.list(ctx, mcpArg(args, "list_id"), "")
	if err != nil {
		return "", err
	}
	done, change := []string{}, map[string]any{"id": list.id}
	if name := mcpArg(args, "name"); name != "" {
		change["name"], done = name, append(done, `Renamed list to "`+name+`"`)
	}
	if about, given := args["description"]; given {
		blocks := cmpOr(richtext.FromTextBlocks(mrkdwn(mcpArg(map[string]any{"one": about}, "one"))), "[]")
		change["description_blocks"], done = json.RawMessage(blocks), append(done, "Updated description")
	}
	if _, given := args["todo_mode"]; given {
		change["todo_mode"] = mcpBool(args, "todo_mode", false)
		if change["todo_mode"] == true {
			done = append(done, "Turned on task tracking (Completed, Assignee and Due Date columns; subtasks can now use them)")
		} else {
			done = append(done, "Turned off task tracking")
		}
	}
	if len(change) > 1 {
		if _, err := c.call(ctx, slackListsUpdateMethod, change); err != nil {
			return "", err
		}
	}
	for _, step := range [][3]string{{"columns_to_add", "add", "Added"}, {"columns_to_update", "update", "Updated"}, {"columns_to_delete", "delete", "Deleted"}} {
		given, _ := args[step[0]].([]any)
		for _, one := range given {
			asked, _ := one.(map[string]any)
			done = append(done, c.changeColumn(ctx, list, step[1], step[2], asked))
		}
	}
	if len(done) == 0 {
		return "", &mcpRefusal{"execution_failed: no_changes_specified"}
	}
	return mcpSaid(map[string]any{"list_id": list.id, "link": list.link, "result": strings.Join(done, "\n")}), nil
}

// changeColumn adds, changes or deletes one of a list's columns, and says so.
func (c *mcpCaller) changeColumn(ctx context.Context, list mcpList, operation, done string, asked map[string]any) string {
	column, err := columnGiven(asked)
	called := column.Name
	if operation != "add" {
		called = column.ID
		at := slices.IndexFunc(list.columns, func(one listdoc.Column) bool { return one.ID == column.ID || one.Key == column.ID })
		if at < 0 {
			return "Failed to " + operation + ` column "` + called + `": column_not_found`
		}
		was := list.columns[at]
		if column.Type != "" && column.Type != was.Type {
			return "Failed to " + operation + ` column "` + called + `": its type stays ` + was.Type + "; add a column of the other type"
		}
		column.ID, column.Name = was.ID, cmpOr(column.Name, was.Name)
		called = column.Name
	}
	if err == nil {
		_, err = c.call(ctx, slackListsColumnsEditMethod, map[string]any{"list_id": list.id, "operation": operation, "column": column})
	}
	if err != nil {
		return "Failed to " + operation + ` column "` + called + `": ` + cmpOr(refusedAs(err), err.Error())
	}
	if operation == "add" {
		return `Added column "` + called + `" (type: ` + column.Type + ")"
	}
	return done + ` column "` + called + `"`
}
