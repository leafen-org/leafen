package app

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// childPageLineWords is the words of a page's lines, read once for a change
// that turns its lines into pages (createChildPageForBlock): each line's are
// its page's title. Read again for each line, a change turning a page's
// thousand long lines into pages read the page's whole text a thousand times
// and held the page it changed for as long.
type childPageLineWords struct {
	app    core.App
	pageID string
	doc    *crdt.Doc
	read   bool
}

// of is a line's words, nil while the page keeps no words.
func (words *childPageLineWords) of(blockID string) (*crdt.YText, error) {
	if !words.read {
		doc, found, err := loadYgoDoc(words.app, words.pageID)
		if err != nil {
			return nil, err
		}
		words.read = true
		if found {
			words.doc = doc
		}
	}
	if words.doc == nil {
		return nil, nil
	}
	return words.doc.GetText(ygoBlockTextRootPrefix + blockID), nil
}
