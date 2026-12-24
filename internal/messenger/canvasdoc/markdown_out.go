package canvasdoc

import (
	"fmt"
	"strconv"
	"strings"
)

// Markdown writes a canvas's blocks as the Markdown FromMarkdown reads.
func Markdown(blocks []Node) string {
	return strings.TrimRight(blocksText(blocks), "\n") + "\n"
}

func blocksText(blocks []Node) string {
	parts := []string{}
	for _, block := range blocks {
		parts = append(parts, blockText(block))
	}
	return strings.Join(parts, "\n\n")
}

func blockText(block Node) string {
	switch block.Type {
	case Heading:
		return strings.Repeat("#", max(1, min(level(block), 3))) + " " + lineText(block.Content)
	case BulletList, OrderedList, TaskList:
		return listText(block, "\n")
	case Quote:
		return prefixed(blocksText(block.Content), "> ", "> ")
	case Callout:
		return "::: {.callout}\n" + blocksText(block.Content) + "\n:::"
	case Columns:
		parts := []string{"::: {.layout}"}
		for _, column := range block.Content {
			parts = append(parts, "::: {.column}\n"+blocksText(column.Content)+"\n:::")
		}
		return strings.Join(append(parts, ":::"), "\n")
	case Code:
		words := codeText(block.Content)
		fence := "```"
		for strings.Contains(words, fence) {
			fence += "`"
		}
		return fence + block.Attr("language") + "\n" + words + "\n" + fence
	case Rule:
		return "---"
	case Table:
		return tableText(block)
	case Image:
		address := block.Attr("file")
		if address == "" {
			address = block.Attr("src")
		}
		return "![" + escaped(block.Attr("alt")) + "](" + address + ")"
	case File:
		return "![](" + block.Attr("file") + ")"
	case UserCard:
		return "![](@" + block.Attr("user") + ")"
	case Message:
		return "![](#" + block.Attr("channel") + "/" + block.Attr("ts") + ")"
	case Bookmark:
		return "![](" + block.Attr("url") + ")"
	case Placeholder:
		return "![" + escaped(block.Attr("title")) + "](canvas_placeholder:" + block.Attr("kind") + ")"
	}
	return lineText(block.Content)
}

// listText writes a list, its items parted by between: a line's end, or
// <br> in a table's cell.
func listText(list Node, between string) string {
	lines := []string{}
	number := 1
	if start, err := strconv.Atoi(fmt.Sprint(list.Attrs["start"])); err == nil {
		number = start
	}
	for _, item := range list.Content {
		mark := "- "
		switch {
		case list.Type == OrderedList:
			mark = strconv.Itoa(number) + ". "
			number++
		case list.Type == TaskList && item.Attrs["checked"] == true:
			mark = "- [x] "
		case list.Type == TaskList:
			mark = "- [ ] "
		}
		inside := []string{}
		for _, part := range item.Content {
			switch part.Type {
			case BulletList, OrderedList, TaskList:
				inside = append(inside, listText(part, between))
			default:
				inside = append(inside, lineText(part.Content))
			}
		}
		indent := "  "
		if list.Type == OrderedList {
			indent = "   "
		}
		lines = append(lines, prefixed(strings.Join(inside, "\n"), mark, indent))
	}
	return strings.ReplaceAll(strings.Join(lines, "\n"), "\n", between)
}

// prefixed puts first before a text's first line and rest before the others.
func prefixed(words, first, rest string) string {
	lines := strings.Split(words, "\n")
	for i := range lines {
		if i == 0 {
			lines[i] = strings.TrimRight(first+lines[i], " ")
		} else if lines[i] != "" || strings.TrimSpace(rest) != "" {
			lines[i] = strings.TrimRight(rest+lines[i], " ")
		}
	}
	return strings.Join(lines, "\n")
}

func tableText(table Node) string {
	lines := []string{}
	for i, row := range table.Content {
		cells := []string{}
		for _, cell := range row.Content {
			parts := []string{}
			for _, block := range cell.Content {
				if block.Type == BulletList || block.Type == OrderedList || block.Type == TaskList {
					parts = append(parts, listText(block, "<br>"))
				} else {
					parts = append(parts, strings.ReplaceAll(blockText(block), "\n", "<br>"))
				}
			}
			cells = append(cells, strings.ReplaceAll(strings.Join(parts, "<br>"), "|", `\|`))
		}
		lines = append(lines, "| "+strings.Join(cells, " | ")+" |")
		if i == 0 {
			lines = append(lines, "|"+strings.Repeat(" --- |", len(cells)))
		}
	}
	return strings.Join(lines, "\n")
}

// formats in the order Markdown opens them, the outermost first.
var formats = []struct{ name, open, end string }{{Bold, "**", "**"}, {Italic, "_", "_"}, {Strike, "~~", "~~"}}

// lineText writes a line's parts. A format's signs stand right against the
// words they hold, so blanks at its ends go outside of them.
func lineText(parts []Node) string {
	var line strings.Builder
	for _, part := range parts {
		switch part.Type {
		case Text:
			line.WriteString(formatted(part))
		case Break:
			line.WriteString("\\\n")
		case User:
			line.WriteString("<@" + part.Attr("user") + ">")
		case Channel:
			line.WriteString("<#" + part.Attr("channel") + ">")
		case Emoji:
			line.WriteString(":" + part.Attr("name") + ":")
		case Date:
			line.WriteString("![](slack_date:" + part.Attr("date") + ")")
		case Variable:
			line.WriteString("![" + escaped(part.Attr("name")) + "](canvas_variable:" + part.Attr("kind") + ")")
		case Given:
			line.WriteString("![](" + part.Attr("file") + ")")
		}
	}
	return line.String()
}

func formatted(part Node) string {
	words := part.Text
	if _, span := part.Marks[Span]; span {
		fence := "`"
		for strings.Contains(words, fence) {
			fence += "`"
		}
		return fence + words + fence
	}
	inner := strings.TrimSpace(words)
	if inner == "" || len(part.Marks) == 0 {
		return escaped(words)
	}
	before, after, _ := strings.Cut(words, inner)
	inner = escaped(inner)
	if link, ok := part.Marks[Link]; ok {
		if href, _ := link["href"].(string); href != "" {
			inner = "[" + inner + "](" + href + ")"
		}
	}
	for i := len(formats) - 1; i >= 0; i-- {
		if _, ok := part.Marks[formats[i].name]; ok {
			inner = formats[i].open + inner + formats[i].end
		}
	}
	return before + inner + after
}

// escaped keeps a text's signs from being read as Markdown.
func escaped(words string) string {
	var line strings.Builder
	for i, r := range words {
		if strings.ContainsRune("\\`*_[]~<", r) || (strings.ContainsRune("#>+-", r) && i == 0) {
			line.WriteByte('\\')
		}
		line.WriteRune(r)
	}
	return line.String()
}

// Words are a canvas's words alone, a line to each block, for search and
// for a card's first lines.
func Words(blocks []Node) string {
	lines := []string{}
	var gather func(blocks []Node)
	gather = func(blocks []Node) {
		for _, block := range blocks {
			line, inline := "", false
			for _, part := range block.Content {
				switch part.Type {
				case Text:
					line, inline = line+part.Text, true
				case Break:
					line, inline = line+"\n", true
				case User:
					line, inline = line+"<@"+part.Attr("user")+">", true
				case Channel:
					line, inline = line+"<#"+part.Attr("channel")+">", true
				case Emoji:
					line, inline = line+":"+part.Attr("name")+":", true
				case Date:
					line, inline = line+part.Attr("date"), true
				case Variable:
					line, inline = line+"{{"+part.Attr("name")+"}}", true
				case Given:
					// Named by its ID alone here: its name is its own.
					inline = true
				}
			}
			switch {
			case inline:
				lines = append(lines, line)
			case block.Type == Image && block.Attr("alt") != "":
				lines = append(lines, block.Attr("alt"))
			default:
				gather(block.Content)
			}
		}
	}
	gather(blocks)
	return strings.Join(lines, "\n")
}

// TitleText is a title's line as plain text, its emoji by their names.
func TitleText(title []Node) string {
	return strings.TrimSpace(Words([]Node{{Type: Title, Content: title}}))
}
