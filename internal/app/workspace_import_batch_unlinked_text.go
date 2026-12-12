package app

import (
	"encoding/base64"
	"slices"
	"strings"
	"unicode/utf16"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// The mentions in a block's text that name a file of the batch that didn't
// come in (workspace_import_batch_unlinked.go), turned into their words and
// back.

// unlinkWorkspaceImportPageMentions turns one page's mentions of the pages
// names lists into their words, in these blocks' text, and says where each
// now stands.
func unlinkWorkspaceImportPageMentions(
	app core.App, pageID string, blockIDs []string, names map[string]string,
) ([]workspaceImportUnlinkedMention, error) {
	documents := map[string]*notionYgoDocument{}
	document, err := loadNotionYgoDocument(app, pageID, documents)
	if err != nil || !document.found {
		return nil, err
	}
	type edit struct {
		blockID, target, words string
		index, length          int
		attributes             crdt.Attributes
	}
	edits := []edit{}
	for _, blockID := range blockIDs {
		index := 0
		for _, delta := range document.doc.GetText(ygoBlockTextRootPrefix + blockID).ToDelta() {
			if delta.Op != crdt.DeltaOpInsert {
				continue
			}
			length := graphTextDeltaLength(delta)
			text, isText := delta.Insert.(string)
			target, _ := delta.Attributes["pageId"].(string)
			if name, missing := names[target]; isText && missing && delta.Attributes["mention"] == "page" {
				// A mention written without words carries its page's ID.
				words := text
				if strings.TrimSpace(words) == "" || words == target {
					words = name
				}
				if words != "" {
					edits = append(edits, edit{blockID, target, words, index, length, workspaceImportWordsFormat(delta.Attributes)})
				}
			}
			index += length
		}
	}
	if len(edits) == 0 {
		return nil, nil
	}
	// The words are written anew rather than the mention's format taken off:
	// a reader who had the page open got the mention as marks in place of its
	// words (collaboration_reader_mentions.go), which a format alone would
	// leave them showing.
	document.doc.Transact(func(transaction *crdt.Transaction) {
		// From each block's end back, so the places before stay where they were.
		for at := len(edits) - 1; at >= 0; at-- {
			change := edits[at]
			text := transaction.GetText(ygoBlockTextRootPrefix + change.blockID)
			text.Delete(transaction, change.index, change.length)
			text.Insert(transaction, change.index, change.words, change.attributes)
		}
	})
	if err := saveNotionYgoDocuments(app, leafenSystemAuthorID, documents); err != nil {
		return nil, err
	}
	// Each one's place, once the words before it in its block took theirs.
	kept := make([]workspaceImportUnlinkedMention, 0, len(edits))
	shift := map[string]int{}
	for _, change := range edits {
		index := change.index + shift[change.blockID]
		shift[change.blockID] += utf16TextLength(change.words) - change.length
		position := crdt.CreateRelativePositionFromIndex(document.doc.GetText(ygoBlockTextRootPrefix+change.blockID), index, 0)
		kept = append(kept, workspaceImportUnlinkedMention{
			PageID: pageID, BlockID: change.blockID, Target: change.target, Words: change.words,
			At: base64.StdEncoding.EncodeToString(crdt.EncodeRelativePosition(position)),
		})
	}
	return kept, nil
}

// workspaceImportTextWindow reads a text's words from start for length
// UTF-16 units, with the formatting of the run they start in; ok is false
// where they run past the text or cross something that isn't plain words,
// a mention included.
func workspaceImportTextWindow(deltas []crdt.Delta, start, length int) (string, crdt.Attributes, bool) {
	units := make([]uint16, 0, length)
	var first crdt.Attributes
	at := 0
	for _, delta := range deltas {
		if delta.Op != crdt.DeltaOpInsert || at >= start+length {
			continue
		}
		size := graphTextDeltaLength(delta)
		if at+size <= start {
			at += size
			continue
		}
		text, isText := delta.Insert.(string)
		if !isText || delta.Attributes["mention"] != nil || delta.Attributes["pageId"] != nil {
			return "", nil, false
		}
		if first == nil {
			first = workspaceImportWordsFormat(delta.Attributes)
		}
		encoded := utf16.Encode([]rune(text))
		units = append(units, encoded[max(start-at, 0):min(start+length-at, size)]...)
		at += size
	}
	return string(utf16.Decode(units)), first, len(units) == length
}

// workspaceImportWordsFormat is a run's formatting without what makes it a
// mention, for words written in its place.
func workspaceImportWordsFormat(attributes crdt.Attributes) crdt.Attributes {
	kept := crdt.Attributes{}
	for key, value := range attributes {
		switch key {
		case "mention", "pageId", "blockId", graphTextPieceKey:
			continue
		}
		kept[key] = value
	}
	return kept
}

// relinkWorkspaceImportPageMentions links again one page's words that were
// its mentions, where they still stand as they were.
func relinkWorkspaceImportPageMentions(app core.App, pageID string, mentions []workspaceImportUnlinkedMention) error {
	if len(mentions) == 0 {
		return nil
	}
	documents := map[string]*notionYgoDocument{}
	document, err := loadNotionYgoDocument(app, pageID, documents)
	if err != nil || !document.found {
		return err
	}
	type link struct {
		blockID, target, words string
		index, length          int
		attributes             crdt.Attributes
	}
	links := []link{}
	for _, mention := range mentions {
		encoded, err := base64.StdEncoding.DecodeString(mention.At)
		if err != nil {
			continue
		}
		position, err := crdt.DecodeRelativePosition(encoded)
		if err != nil {
			continue
		}
		absolute, found := crdt.ToAbsolutePosition(document.doc, position)
		name := ygoBlockTextRootPrefix + mention.BlockID
		if !found || absolute.Name != "" && absolute.Name != name {
			continue
		}
		length := utf16TextLength(mention.Words)
		window, attributes, ok := workspaceImportTextWindow(document.doc.GetText(name).ToDelta(), absolute.Index, length)
		if ok && window == mention.Words && length > 0 {
			links = append(links, link{mention.BlockID, mention.Target, mention.Words, absolute.Index, length, attributes})
		}
	}
	if len(links) == 0 {
		return nil
	}
	// Each run written anew as the mention, so a reader to whom it is closed
	// or missing gets it as marks, as a mention written so is sent them.
	slices.SortFunc(links, func(left, right link) int {
		if left.blockID != right.blockID {
			return strings.Compare(left.blockID, right.blockID)
		}
		return right.index - left.index
	})
	document.doc.Transact(func(transaction *crdt.Transaction) {
		for _, again := range links {
			text := transaction.GetText(ygoBlockTextRootPrefix + again.blockID)
			attributes := crdt.Attributes{}
			for key, value := range again.attributes {
				attributes[key] = value
			}
			attributes["mention"], attributes["pageId"] = "page", again.target
			text.Delete(transaction, again.index, again.length)
			text.Insert(transaction, again.index, again.words, attributes)
		}
	})
	return saveNotionYgoDocuments(app, leafenSystemAuthorID, documents)
}
