package messenger

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/messenger/listdoc"
	"leafen.org/leafen/internal/messenger/richtext"
)

// A list's cells as the MCP server's tools write and take them: plain values
// by the columns' names, words in Markdown, so what was read can be written
// back as it was.

// cellSaid is what a cell holds, as the tools write it.
func (c *mcpCaller) cellSaid(ctx context.Context, column listdoc.Column, value json.RawMessage) string {
	if len(value) == 0 || string(value) == "null" {
		return ""
	}
	switch column.Type {
	case "created_time", "last_edited_time":
		return c.when(ctx, column.Text(value, listdoc.Names{}))
	case "created_by", "last_edited_by":
		return calledOn(value)
	}
	switch column.Holds() {
	case "rich_text":
		return cellMarkdown(value)
	case "checkbox":
		if string(value) == "true" {
			return "Yes"
		}
		return ""
	case "user", "vote":
		return calledOn(value)
	}
	return column.Text(value, listdoc.Names{})
}

// calledOn are those a cell names, as messages name them.
func calledOn(value json.RawMessage) string {
	said := []string{}
	for _, id := range listdoc.Strings(value) {
		said = append(said, "<@"+id+">")
	}
	return strings.Join(said, ", ")
}

// cellMarkdown is a cell's rich text as Markdown.
func cellMarkdown(blocks json.RawMessage) string {
	list := []map[string]any{}
	if json.Unmarshal(blocks, &list) != nil {
		return ""
	}
	parts := []string{}
	for _, block := range list {
		elements, _ := block["elements"].([]any)
		for _, one := range elements {
			element, _ := one.(map[string]any)
			words := strings.TrimSuffix(inlineMarkdown(element["elements"]), "\n")
			switch element["type"] {
			case "rich_text_list":
				parts = append(parts, listMarkdown(element))
			case "rich_text_quote":
				parts = append(parts, mcpQuoted(words))
			case "rich_text_preformatted":
				parts = append(parts, "```\n"+words+"\n```")
			default:
				parts = append(parts, words)
			}
		}
	}
	return strings.TrimSpace(strings.Join(parts, "\n"))
}

func listMarkdown(list map[string]any) string {
	lines, items := []string{}, []any{}
	items, _ = list["elements"].([]any)
	deep, _ := list["indent"].(float64)
	for at, one := range items {
		item, _ := one.(map[string]any)
		mark := "* "
		if list["style"] == "ordered" {
			mark = strconv.Itoa(at+1) + ". "
		}
		lines = append(lines, strings.Repeat("  ", int(deep))+mark+inlineMarkdown(item["elements"]))
	}
	return strings.Join(lines, "\n")
}

func inlineMarkdown(elements any) string {
	said := ""
	parts, _ := elements.([]any)
	for _, one := range parts {
		part, _ := one.(map[string]any)
		words := mcpArg(part, "text")
		switch part["type"] {
		case "link":
			if url := mcpArg(part, "url"); words == "" || words == url {
				words = url
			} else {
				words = "[" + words + "](" + url + ")"
			}
		case "user":
			words = "<@" + mcpArg(part, "user_id") + ">"
		case "channel":
			words = "<#" + mcpArg(part, "channel_id") + ">"
		case "usergroup":
			words = "<!subteam^" + mcpArg(part, "usergroup_id") + ">"
		case "broadcast":
			words = "<!" + mcpArg(part, "range") + ">"
		case "emoji":
			words = ":" + mcpArg(part, "name") + ":"
		}
		style, _ := part["style"].(map[string]any)
		for _, one := range [][2]string{{"code", "`"}, {"strike", "~~"}, {"italic", "_"}, {"bold", "**"}} {
			// A mark stands at the words, not at the spaces around them.
			if core := strings.TrimSpace(words); style[one[0]] == true && core != "" {
				before, after, _ := strings.Cut(words, core)
				words = before + one[1] + core + one[1] + after
			}
		}
		said += words
	}
	return said
}

var (
	markdownURL  = regexp.MustCompile(`^\[([^\]]*)\]\((\S+)\)$`)
	mentionedIDs = regexp.MustCompile(`^<[@#]([A-Z0-9]+)(\|[^>]*)?>$`)
	dayGiven     = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}(:\d{4}-\d{2}-\d{2})?$`)
)

// cellGiven is a value a tool is given for a column, as the lists' methods
// take it, or why the column can't hold it. Nothing (null, "" or []) empties
// the cell.
func cellGiven(column listdoc.Column, value any) (kind string, given any, why string) {
	kind = column.Holds()
	if kind == "" {
		return "", nil, "read_only_column"
	}
	words, empty := []string{}, value == nil || value == ""
	switch many := value.(type) {
	case []any:
		for _, one := range many {
			words = append(words, strings.TrimSpace(mcpArg(map[string]any{"one": one}, "one")))
		}
		empty = len(many) == 0
	default:
		words = append(words, strings.TrimSpace(mcpArg(map[string]any{"one": value}, "one")))
	}
	if empty {
		return kind, nil, ""
	}
	single := func(why string) string {
		if len(words) > 1 {
			return why
		}
		return ""
	}
	switch kind {
	case "rich_text":
		text := mcpArg(map[string]any{"one": value}, "one")
		return kind, json.RawMessage(cmpOr(richtext.FromTextBlocks(mrkdwn(text)), "null")), ""
	case "checkbox", "vote":
		on, off := []string{"true", "yes", "1", "done"}, []string{"false", "no", "0"}
		if word := strings.ToLower(words[0]); slices.Contains(on, word) {
			return kind, true, ""
		} else if slices.Contains(off, word) {
			return kind, false, ""
		}
		return kind, nil, "invalid_checkbox: expected true or false"
	case "number", "rating":
		number, err := strconv.ParseFloat(strings.ReplaceAll(words[0], ",", ""), 64)
		if err != nil {
			return kind, nil, "invalid_number: " + words[0]
		}
		if most := 0; kind == "rating" {
			if most = 5; column.Options != nil && column.Options.Max > 0 {
				most = column.Options.Max
			}
			if number != float64(int(number)) || number < 0 || number > float64(most) {
				return kind, nil, fmt.Sprintf("rating_out_of_range: expected a whole number from 0 to %d, where 0 clears the cell", most)
			}
		}
		return kind, []float64{number}, single("too_many_values")
	case "select":
		picked := []string{}
		for _, word := range words {
			at := -1
			if column.Options != nil {
				at = slices.IndexFunc(column.Options.Choices, func(choice listdoc.Choice) bool { return choice.Value == word || strings.EqualFold(choice.Label, word) })
			}
			if at < 0 {
				return kind, nil, "no_match_for_option"
			}
			picked = append(picked, column.Options.Choices[at].Value)
		}
		if !column.Many() {
			return kind, picked, single("too_many_values_for_single_select")
		}
		return kind, picked, ""
	case "date":
		if !dayGiven.MatchString(words[0]) {
			return kind, nil, "invalid_date: " + words[0] + "; expected YYYY-MM-DD"
		}
		return kind, words, single("too_many_values")
	case "user", "channel":
		for at, word := range words {
			if found := mentionedIDs.FindStringSubmatch(word); found != nil {
				words[at] = found[1]
			}
		}
		if !column.Many() {
			return kind, words, single("too_many_values")
		}
		return kind, words, ""
	case "link":
		links := []listdoc.Link{}
		for _, word := range words {
			link := listdoc.Link{URL: word}
			if found := markdownURL.FindStringSubmatch(word); found != nil {
				link = listdoc.Link{URL: found[2], DisplayName: found[1]}
			}
			links = append(links, link)
		}
		return kind, links, ""
	}
	return kind, words, ""
}
