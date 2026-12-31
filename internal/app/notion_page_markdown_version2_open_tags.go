package app

import "slices"

// notionMarkdownOpenTags are the block tags a "v2" write's lines leave open
// (notionMarkdownRepair.inline), read on from the last tag read: tags are
// only added, and each line asks what is open, so reading them all again
// took the square of a page's tags — half the time of an agent's line added
// to a page of 8,000 toggles (2026-12-30).
type notionMarkdownOpenTags struct {
	// read is how many of the tags are read.
	read int
	// stack are those no closing tag of their own closed, in order, each
	// with whether another's closed over it; one an item's closing tag
	// closed over is gone (notionMarkdownBlockTagsOpen).
	stack []notionMarkdownOpenTag
	// names are the stack's that nothing closed over, made as first asked
	// for since a tag was read.
	names []string
	named bool
	// opened are, by name, the places among the tags of those no closing
	// tag of their own closed, whatever closed over them.
	opened map[string][]int
}

type notionMarkdownOpenTag struct {
	name string
	over bool
}

// readOn reads the tags added since it was last asked.
func (open *notionMarkdownOpenTags) readOn(tags []notionMarkdownInlineBlockTag) {
	for ; open.read < len(tags); open.read++ {
		tag := tags[open.read]
		if tag.closedInSelf {
			continue
		}
		open.named = false
		if !tag.closing {
			open.stack = append(open.stack, notionMarkdownOpenTag{name: tag.name})
			if open.opened == nil {
				open.opened = map[string][]int{}
			}
			open.opened[tag.name] = append(open.opened[tag.name], open.read)
			continue
		}
		if places := open.opened[tag.name]; len(places) > 0 {
			open.opened[tag.name] = places[:len(places)-1]
		}
		for at := len(open.stack) - 1; at >= 0; at-- {
			if open.stack[at].name != tag.name {
				continue
			}
			for after := at + 1; after < len(open.stack); after++ {
				open.stack[after].over = true
			}
			if tag.name == "li" {
				open.stack = open.stack[:at]
			} else {
				open.stack = slices.Delete(open.stack, at, at+1)
			}
			break
		}
	}
}

// openTags are the block tags met so far that no closing tag closed or
// closed over, in order (notionMarkdownBlockTagsLeft).
func (repair *notionMarkdownRepair) openTags() []string {
	open := &repair.open
	open.readOn(repair.inline)
	if !open.named {
		open.names, open.named = nil, true
		for _, tag := range open.stack {
			if !tag.over {
				open.names = append(open.names, tag.name)
			}
		}
	}
	return slices.Clip(open.names)
}

// openInText tells a block tag of the name left open last that stood in
// text.
func (repair *notionMarkdownRepair) openInText(name string) bool {
	repair.open.readOn(repair.inline)
	places := repair.open.opened[name]
	return len(places) > 0 && repair.inline[places[len(places)-1]].text
}
