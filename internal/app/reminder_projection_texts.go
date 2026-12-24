package app

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// reminderBlockTexts reads the texts of a page's blocks that can remind,
// mention someone or name a page — those with a mention or a link, and those
// whose stored content can (a to-do's due date and assignees, a table's
// cells) — from the page's text document where it is kept, and copies them
// out. The document is given back before anything else is read: a change of
// the page waits for those reading it (ygo_document_reads.go), and who last
// edited each block, the pages its links name and the time zones of those
// who set reminders are read from the database after: held while all of that
// was read, the document kept a page's change waiting (2026-12-22: a new line
// on a page of 10,000 lines took 1.3 s at the median, as long as with no
// document kept). Blocks with none of these remind and mention nobody and are
// left out. found is false for a page without a text document.
func reminderBlockTexts(
	app core.App, pageID string, blocks []storedReminderBlock,
) (map[string]*crdt.YText, bool, error) {
	doc, found, done, err := borrowYgoStreamDocument(app, ygoCollaborationStream, pageID)
	if done != nil {
		defer done()
	}
	if err != nil || !found {
		return nil, found, err
	}
	copies := crdt.New()
	texts := map[string]*crdt.YText{}
	for _, block := range blocks {
		delta := blockMentionText(doc, block).ToDelta()
		if block.Content == "" && !textDeltaMarksAnything(delta) {
			continue
		}
		copied := copies.GetText(ygoBlockTextRootPrefix + block.ID)
		copies.Transact(func(transaction *crdt.Transaction) { copied.ApplyDelta(transaction, delta) })
		texts[block.ID] = copied
	}
	return texts, true, nil
}

// textDeltaMarksAnything says whether a text has a mention or a link in it,
// suggested or standing.
func textDeltaMarksAnything(deltas []crdt.Delta) bool {
	for _, delta := range deltas {
		if delta.Attributes["mention"] != nil || delta.Attributes["link"] != nil {
			return true
		}
	}
	return false
}
