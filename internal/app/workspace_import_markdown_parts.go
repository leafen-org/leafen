package app

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"github.com/yuin/goldmark/text"
)

// A long Markdown file is read a part at a time (2026-10-14: read whole, a
// 20 MiB file took the server's memory from 0.2 to 2 GB before its import
// began): each part ends where a block starts at the left margin after a
// blank line outside fenced code, so no block is cut, and the blocks are
// staged as each part is read, nested as they would be read whole. Every
// part is read with the file's link reference definitions, which may stand
// anywhere in it.

// workspaceImportMarkdownPartBytes is about how much Markdown a part holds.
const workspaceImportMarkdownPartBytes = 512 << 10

var workspaceImportMarkdownDefinitionPattern = regexp.MustCompile(`^ {0,3}\[[^\]]+\]:[ \t]*\S`)

func parseWorkspaceImportMarkdown(markdown string) ([]workspaceImportStagedItem, error) {
	items := []workspaceImportStagedItem{}
	err := workspaceImportMarkdownSource(markdown)(func(item workspaceImportStagedItem) error {
		items = append(items, item)
		return nil
	})
	return items, err
}

// workspaceImportMarkdownSource stages a Markdown file's blocks a part at a
// time.
func workspaceImportMarkdownSource(markdown string) workspaceImportItemSource {
	return workspaceImportTitledMarkdownSource(markdown, "", "", nil)
}

// workspaceImportTitledMarkdownSource stages the Markdown of a page whose
// file names it so: its own sub-pages it names inline hang on their fields,
// a first heading naming them being its title
// (workspace_import_field_pages.go). What the import names, it names in the
// import's language. An inline database's data source, properties and view
// go right before its block, its rows right after; the dates in its cells
// are read as reading says.
func workspaceImportTitledMarkdownSource(markdown, title, locale string, reading *workspaceImportCSVReading) workspaceImportItemSource {
	return func(emit func(workspaceImportStagedItem) error) error {
		normalized := strings.ReplaceAll(strings.ReplaceAll(markdown, "\r\n", "\n"), "\r", "\n")
		normalized, head, headed := workspaceImportPageHeadOf(normalized)
		if headed {
			if err := emit(workspaceImportStagedItem{Head: &head}); err != nil {
				return err
			}
		}
		parts, definitions := workspaceImportMarkdownParts(workspaceImportMarkdownParagraphLines(workspaceImportMarkdownCodeSpanLines(normalized)))
		builder := newWorkspaceImportItemBuilder()
		placed, inline := map[string]bool{}, map[string]bool{}
		fields := newWorkspaceImportFieldPages(normalized, title)
		for _, part := range parts {
			if definitions != "" {
				part += "\n\n" + definitions
			}
			source := []byte(part)
			reader := workspaceImportMarkdownReader{
				source: source, locale: locale, reading: reading, placed: placed, named: fields.inline, inlineDatabases: inline,
			}
			if !reader.children(workspaceImportMarkdown.Parser().Parse(text.NewReader(source)), 0) {
				return workspaceImportInputError()
			}
			for index, block := range reader.list.blocks {
				if builder.count == 0 && index == 0 {
					if heading, titled := fields.titleHeading(block); titled {
						if err := emit(heading); err != nil {
							return err
						}
						continue
					}
				}
				block.Anchors = fields.anchors(block)
				if err := emitWorkspaceImportMarkdownBlock(emit, builder, block); err != nil {
					return err
				}
				if block.Type == graphBlockTypeChildPage && inline[block.ID] {
					if err := emit(workspaceImportStagedItem{InlineDatabase: block.ID}); err != nil {
						return err
					}
				}
			}
		}
		if builder.count == 0 {
			return emit(builder.item(workspaceImportParsedBlock{Type: graphBlockTypeParagraph, Content: json.RawMessage(`{}`)}))
		}
		return nil
	}
}

func emitWorkspaceImportMarkdownBlock(emit func(workspaceImportStagedItem) error, builder *workspaceImportItemBuilder, block workspaceImportParsedBlock) error {
	if block.Database == nil {
		return emit(builder.item(block))
	}
	for _, operation := range block.Database.setup {
		if err := emit(stagedWorkspaceImportOperation(operation)); err != nil {
			return err
		}
	}
	if err := emit(builder.item(block)); err != nil {
		return err
	}
	for _, operation := range block.Database.rows {
		if err := emit(stagedWorkspaceImportOperation(operation)); err != nil {
			return err
		}
	}
	return nil
}

var (
	workspaceImportMarkdownHeadingOrQuote = regexp.MustCompile(`^ {0,3}(#{1,6}(?:[ \t]|$)|>)`)
	workspaceImportMarkdownListMarker     = regexp.MustCompile(`^ {0,3}(?:[-*+]|\d{1,9}[.)])(?:[ \t]|$)`)
	workspaceImportMarkdownQuoteMarker    = regexp.MustCompile(`^ {0,3}>[ \t]?`)
	workspaceImportMarkdownOwnBlock       = regexp.MustCompile(`^ {0,3}(?:\||<|(?:-[ \t]*){3,}$|(?:\*[ \t]*){3,}$|(?:_[ \t]*){3,}$)`)
	workspaceImportMarkdownNumberedItem   = regexp.MustCompile(`^( {0,3}\d{1,9})[.)][ \t]+\S`)
)

// workspaceImportMarkdownParagraphLines keeps a line that starts with "#" or
// ">" right under a paragraph's or a list item's line as a line of it, and a
// quote's line that starts with "#" right under its paragraph's line, as
// Notion's import reads Markdown (seen 2026-11-05: only a blank line before
// one starts a heading or a quote; a list item still starts after text;
// 2026-11-13: "> a" then "> # b" is a quote "a" and "# b"). A list item
// opening with a heading, a quote, code or a rule has no such line of words
// (2026-11-13: the second line of "- > a" as "> b" became words of the
// quote, and a "#" line of code in "- ```" was escaped). A line of words
// right under a quote's words goes on them, as CommonMark's lazy line does
// and as Notion's export writes a quote's line breaks ("> a", "b", then the
// "> " that ends it; seen 2026-11-30 and 2026-12-01): a quoted line under it
// is still the quote's, so that "> " ends the quote instead of becoming a
// ">" in its words. A "#" line right under a quote's words goes on them too,
// as under a paragraph's (seen 2026-12-01 in two imports: "> a", "# b", "> "
// is a quote "a\n# b"); a list item or a rule there starts its own block, as
// it does under a paragraph. A numbered item right under a paragraph's words,
// or a quote's in the quote, starts a list whatever its first number (seen
// 2026-12-01 in two imports: "a", "2. b" is a paragraph "a" and a numbered
// item "b", and "> a", "> 2. b" a quote "a" holding one), where CommonMark
// starts one there only at 1: a blank line goes before it. A line whose words
// begin with another marker ("2026. 12. 1. 회의", a date) stays a line of
// the words, as CommonMark reads it, unless its first number is 1: as lists
// nested in one another it would keep only "회의", as Leafen numbers a list's
// items from 1 and so loses "2026" and "12" (Notion's import makes the nested
// lists, its numbers lost the same way). Right under a quote's words and
// unquoted, where the import starts a list at any marker, its first marker
// is escaped so the line goes on the quote's words.
func workspaceImportMarkdownParagraphLines(markdown string) string {
	lines := strings.Split(markdown, "\n")
	fence, fenceAt, inParagraph, itemWords := "", 0, false, false
	quoteFence, inQuote, quoteItem := "", false, false
	for index, line := range lines {
		trimmed := strings.TrimLeft(line, " ")
		lead := len(line) - len(trimmed)
		indented := lead > 3
		quoted := !indented && strings.HasPrefix(trimmed, ">")
		lazy := inQuote && !quoted
		if !quoted {
			quoteFence, inQuote, quoteItem = "", false, false
		}
		if fence != "" {
			if lead <= fenceAt+3 && strings.HasPrefix(trimmed, fence) && strings.Trim(trimmed, fence[:1]) == "" {
				fence = ""
				continue
			}
			if lead >= fenceAt || strings.TrimSpace(line) == "" {
				continue
			}
			// A line left of the code ends it, and the list item holding it.
			fence = ""
		}
		switch {
		case !indented && workspaceImportMarkdownFence(trimmed) != "":
			fence, fenceAt, inParagraph = workspaceImportMarkdownFence(trimmed), lead, false
		case strings.TrimSpace(line) == "":
			inParagraph = false
		case (inParagraph || lazy) && !(quoted && inQuote) && workspaceImportMarkdownHeadingOrQuote.MatchString(line):
			lines[index] = line[:lead] + "\\" + trimmed
			inQuote = lazy
		case quoted:
			inParagraph = false
			words := line
			for marker := workspaceImportMarkdownQuoteMarker.FindString(words); marker != ""; marker = workspaceImportMarkdownQuoteMarker.FindString(words) {
				words = words[len(marker):]
			}
			switch text := strings.TrimLeft(words, " "); {
			case quoteFence != "":
				if strings.HasPrefix(text, quoteFence) && strings.Trim(text, quoteFence[:1]) == "" {
					quoteFence = ""
				}
			case inQuote && workspaceImportMarkdownHeadingOrQuote.MatchString(words):
				lines[index] = line[:len(line)-len(text)] + "\\" + text
			default:
				switch dated := workspaceImportMarkdownNumberedWords(words); {
				case inQuote && !quoteItem && dated:
					// It stays a line of the quote's words.
				case inQuote && !quoteItem && workspaceImportMarkdownNumberedItem.MatchString(words):
					lines[index] = strings.TrimRight(line[:len(line)-len(words)], " \t") + "\n" + line
					quoteItem = true
				default:
					quoteItem = workspaceImportMarkdownListMarker.MatchString(words)
				}
				quoteFence, inQuote = workspaceImportMarkdownLineWords(words)
			}
		case lazy && workspaceImportMarkdownNumberedWords(line):
			marker := workspaceImportMarkdownNumberedItem.FindStringSubmatch(line)
			lines[index] = marker[1] + "\\" + line[len(marker[1]):]
			inParagraph, inQuote = true, true
		case inParagraph && !itemWords && workspaceImportMarkdownNumberedWords(line):
			// It stays a line of the paragraph's words.
		case workspaceImportMarkdownListMarker.MatchString(line):
			if inParagraph && !itemWords && workspaceImportMarkdownNumberedItem.MatchString(line) {
				lines[index] = "\n" + line
			}
			fence, inParagraph = workspaceImportMarkdownLineWords(line)
			fenceAt, itemWords = len(line)-len(workspaceImportMarkdownItemWords(line)), true
		case workspaceImportMarkdownHeadingOrQuote.MatchString(line), workspaceImportMarkdownOwnBlock.MatchString(line):
			inParagraph = false
		case !indented:
			itemWords = itemWords && inParagraph
			inParagraph, inQuote = true, lazy
		default:
			// An indented line goes on the words above it.
			inQuote = lazy
		}
	}
	return strings.Join(lines, "\n")
}

// workspaceImportMarkdownLineWords reads what a line holds after a list
// item's markers: the fence of code it opens, or whether it is words that
// lines under it go on.
func workspaceImportMarkdownLineWords(line string) (string, bool) {
	words := workspaceImportMarkdownItemWords(line)
	if fence := workspaceImportMarkdownFence(strings.TrimLeft(words, " ")); fence != "" {
		return fence, false
	}
	return "", strings.TrimSpace(words) != "" &&
		!workspaceImportMarkdownHeadingOrQuote.MatchString(words) && !workspaceImportMarkdownOwnBlock.MatchString(words)
}

// workspaceImportMarkdownItemWords is what a line holds after its list
// markers ("- 1. a" holds "a").
func workspaceImportMarkdownItemWords(line string) string {
	words := line
	for marker := workspaceImportMarkdownListMarker.FindString(words); marker != ""; marker = workspaceImportMarkdownListMarker.FindString(words) {
		words = strings.TrimLeft(words[len(marker):], " \t")
	}
	return words
}

// workspaceImportMarkdownFence is the fence a line opens code with, none for
// a line that opens none.
func workspaceImportMarkdownFence(trimmed string) string {
	if !strings.HasPrefix(trimmed, "```") && !strings.HasPrefix(trimmed, "~~~") {
		return ""
	}
	return strings.Repeat(trimmed[:1], len(trimmed)-len(strings.TrimLeft(trimmed, trimmed[:1])))
}

// workspaceImportMarkdownParts cuts Markdown into parts, and gathers its link
// reference definitions.
func workspaceImportMarkdownParts(markdown string) ([]string, string) {
	if len(markdown) <= workspaceImportMarkdownPartBytes {
		return []string{markdown}, ""
	}
	parts, definitions := []string{}, []string{}
	start, size, fence, blank := 0, 0, "", false
	for offset := 0; offset < len(markdown); {
		end := strings.IndexByte(markdown[offset:], '\n')
		if end < 0 {
			end = len(markdown)
		} else {
			end += offset + 1
		}
		line := strings.TrimRight(markdown[offset:end], "\n")
		trimmed := strings.TrimLeft(line, " ")
		indented := len(line)-len(trimmed) > 3
		// A caption line stays with the block it is the caption of.
		if fence == "" && blank && size >= workspaceImportMarkdownPartBytes && line != "" && line[0] != ' ' && line[0] != '\t' &&
			!strings.HasPrefix(line, "[]("+workspaceImportCaptionMark) {
			parts = append(parts, markdown[start:offset])
			start, size = offset, 0
		}
		switch {
		case fence != "":
			if !indented && strings.HasPrefix(trimmed, fence) && strings.Trim(trimmed, fence[:1]) == "" {
				fence = ""
			}
		case !indented && (strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~")):
			marker := trimmed[:3]
			fence = marker[:1] + strings.Repeat(marker[:1], len(trimmed)-len(strings.TrimLeft(trimmed, marker[:1]))-1)
		case workspaceImportMarkdownDefinitionPattern.MatchString(line):
			definitions = append(definitions, line)
		}
		blank = strings.TrimSpace(line) == ""
		size += end - offset
		offset = end
	}
	if start < len(markdown) {
		parts = append(parts, markdown[start:])
	}
	return parts, strings.Join(definitions, "\n")
}

// workspaceImportMarkdownNumberedWords tells a numbered line, its first number
// not 1, whose words begin with another list marker ("2026. 12. 1. 회의").
func workspaceImportMarkdownNumberedWords(line string) bool {
	marker := workspaceImportMarkdownNumberedItem.FindStringSubmatch(line)
	if marker == nil {
		return false
	}
	number, err := strconv.Atoi(strings.TrimSpace(marker[1]))
	words := strings.TrimLeft(line[len(marker[1])+1:], " \t")
	return err == nil && number != 1 && workspaceImportMarkdownListMarker.MatchString(words)
}
