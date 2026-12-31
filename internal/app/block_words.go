package app

import (
	"encoding/json"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// Everything a block says, whatever its type: its text in its page's document,
// then the words its content keeps — a caption, a table row's cells
// (graphContentRichTextField), and the names and lines of blockContentWordField.
// Beyond text or not (graphTextBlockTypes) nothing here goes by the block's
// type, so a type made later is read too. An
// organization's content search reads blocks by it: reading a paragraph's text
// alone, it handed over headings, lists and to-dos as blocks without words, and
// a search for what they say found none of them.

// WordedBlock is a block to be read for what it says.
type WordedBlock struct{ ID, Type, Content string }

// BlockSaid is what a block says, and where its links go (evidence_links.go).
type BlockSaid struct {
	Words string
	Links []EvidenceLink
}

// BlocksWords is what each of a page's blocks says, by its ID, and the blocks
// it can't tell of, their page's document larger than most bytes or not
// readable: what their content keeps is still told. An inline database says its
// name. Suggested edits are among the words, both what they put in and what
// they take out.
func BlocksWords(app core.App, pageID string, blocks []WordedBlock, most int) (map[string]BlockSaid, []string, error) {
	var document *crdt.Doc
	stored, err := loadMaterializedYgoDocumentsBounded(app, []string{pageID}, 1, most)
	if text, kept := stored[pageID]; err == nil && kept {
		document = crdt.New()
		err = crdt.ApplyUpdateV1(document, text.State, nil)
	}
	if storageFailure(err) {
		return nil, nil, err
	}
	unread := err != nil
	if unread {
		document = nil
	}
	databases := []string{}
	for _, block := range blocks {
		if block.Type == graphBlockTypeInlineDatabase {
			databases = append(databases, block.ID)
		}
	}
	names := map[string]string{}
	if len(databases) > 0 {
		if names, err = searchInlineDatabaseLines(app, pageID, databases); err != nil {
			return nil, nil, err
		}
	}
	words, missed := make(map[string]BlockSaid, len(blocks)), []string{}
	for _, block := range blocks {
		words[block.ID] = blockWords(document, block, names[block.ID])
		if _, text := graphTextBlockTypes[block.Type]; text && unread {
			missed = append(missed, block.ID)
		}
	}
	return words, missed, nil
}

// blockWords is a block's words, each of the places it keeps some in on a line
// of its own, and its links.
func blockWords(document *crdt.Doc, block WordedBlock, name string) BlockSaid {
	lines := []string{}
	say := func(line string) {
		if line != "" && !slices.Contains(lines, line) {
			lines = append(lines, line)
		}
	}
	spans := []graphTextSpan{}
	if document != nil && !graphBlockWordless(block.Type) {
		read, text := rowPageBlockText(document, block.ID)
		spans = read
		say(text)
	}
	say(name)
	content := map[string]any{}
	_ = json.Unmarshal([]byte(block.Content), &content)
	if _, text := graphTextBlockTypes[block.Type]; !text {
		blockContentLines(content, say)
		return BlockSaid{strings.Join(lines, "\n"), blockLinks(spans, content)}
	}
	// A line of text says its text, and what else its content has is no words of
	// its own, but the text itself until its page's document takes it.
	if len(lines) == 0 {
		_, text := graphTextSpansAndText(databaseRowBlockTextSpans(content))
		say(text)
	}
	say(richTextLine(content["caption"]))
	return BlockSaid{strings.Join(lines, "\n"), blockLinks(spans, content)}
}

// blockContentWordField names the fields of a block's content that hold words
// as they are written, without formatting: an equation's formula, a button's
// name, a bookmark's title and its line, a picture's words for who can't see
// it, a file's name, a linked database's own, and a button's message.
func blockContentWordField(field string) bool {
	switch field {
	case "expression", "label", "buttonLabel", "title", "linkedTitle", "description", "altText", "name", "givenName", "message":
		return true
	}
	return false
}

// blockContentLines says the words a block's content holds, its fields in a set
// order.
func blockContentLines(value any, say func(string)) {
	switch typed := value.(type) {
	case []any:
		for _, item := range typed {
			blockContentLines(item, say)
		}
	case map[string]any:
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		slices.Sort(keys)
		for _, key := range keys {
			if graphContentRichTextField(key) {
				say(richTextLine(typed[key]))
			} else if text, plain := typed[key].(string); !plain {
				blockContentLines(typed[key], say)
			} else if blockContentWordField(key) {
				say(text)
			}
		}
	}
}

// richTextLine is a rich text field's words: its pieces' one after another, or
// a table row's cells between bars.
func richTextLine(value any) string {
	pieces, _ := value.([]any)
	words, cells := strings.Builder{}, []string{}
	for _, piece := range pieces {
		switch typed := piece.(type) {
		case map[string]any:
			text, _ := typed["text"].(string)
			words.WriteString(text)
		case []any:
			cells = append(cells, richTextLine(typed))
		}
	}
	if strings.TrimSpace(strings.Join(cells, "")) == "" {
		return words.String()
	}
	return strings.Join(cells, " | ")
}

// BlockSetWords is what a person set in a block's content, decoded, beside what
// it says and links to (BlocksWords): what a button writes and sends when it is
// pressed.
func BlockSetWords(content any) []string {
	words := []string{}
	switch typed := content.(type) {
	case []any:
		for _, item := range typed {
			words = append(words, BlockSetWords(item)...)
		}
	case map[string]any:
		for field, value := range typed {
			if text, plain := value.(string); !plain {
				words = append(words, BlockSetWords(value)...)
			} else if blockButtonWordField(field) {
				words = append(words, text)
			}
		}
	}
	return words
}

// blockButtonWordField names the fields of a button's steps that hold what its
// maker wrote and blockContentWordField doesn't have: a value it sets, a mail's
// subject and who it goes to, and its question's answers.
func blockButtonWordField(field string) bool {
	switch field {
	case "value", "subject", "recipientEmail", "confirmLabel", "cancelLabel":
		return true
	}
	return false
}

// linksOutside says whether an address is one a person links to, however it is
// written ("example.com" too), and not a page or a file of the server's.
func linksOutside(address string) bool {
	return address != "" && !strings.HasPrefix(address, "/") && !strings.HasPrefix(address, "#")
}
