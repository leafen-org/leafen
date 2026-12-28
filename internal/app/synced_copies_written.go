package app

// A page written out — an export's HTML and Markdown, the Markdown the API
// and MCP read — writes a synced copy as its original's blocks. A copy may
// stand inside the original it shows, and two originals may each hold a copy
// of the other: followed as they stand they go on without end, and the
// server ended with them. So an original whose blocks are being written
// around a copy isn't written in it again, as the editor shows none there
// (SyncedBlockContent.tsx, "synced.unavailable").
//
// Originals holding two copies each of the one before grow the other way: a
// page of 25 of them is written out as 33 million blocks. So what the copies
// on a page add to it has an end, and on a server of little memory a nearer
// one, as much text as it takes whole on its own (ygoDocumentHeldMost); a
// page's own blocks are never counted.

// The most the copies on one page add to it as it is written, in an export's
// file — some 250,000 short lines, a second or two of work — and in the
// Markdown a read answers, whose page itself is kept to 20,000 blocks.
const (
	syncedCopiesInExport   = 32 << 20
	syncedCopiesInMarkdown = 8 << 20
)

// syncedCopyBlockOwnBytes is what a block weighs beside its words: its tags,
// its ID and its attributes.
const syncedCopyBlockOwnBytes = 128

// syncedCopiesWritten follows the synced blocks of one page as it is written.
type syncedCopiesWritten struct {
	showing map[string]bool
	// copies is how many copies stand around what is being written now.
	copies int
	// bytes is what copies have added so far, most what they may.
	bytes, most int64
}

func newSyncedCopiesWritten(most int64) *syncedCopiesWritten {
	return &syncedCopiesWritten{showing: map[string]bool{}, most: min(ygoDocumentHeldMost(), most)}
}

// original writes an original where it stands.
func (written *syncedCopiesWritten) original(id string, write func()) {
	around := written.showing[id]
	written.showing[id] = true
	defer func() { written.showing[id] = around }()
	write()
}

// copy writes a copy of the original named, or doesn't, false, where the
// original's blocks are being written around it already.
func (written *syncedCopiesWritten) copy(original string, write func()) bool {
	if written.showing[original] {
		return false
	}
	written.copies++
	defer func() { written.copies-- }()
	written.original(original, write)
	return true
}

// takes counts what a block or a row adds when a copy writes it, and says
// whether the page's copies stay within what they may add.
func (written *syncedCopiesWritten) takes(bytes int64) bool {
	if written.copies == 0 {
		return true
	}
	written.bytes += bytes
	return written.bytes <= written.most
}

// askedOnce is ask, asked once of each ID: a synced block's name and page are
// written with every copy of it.
func askedOnce(ask func(string) string) func(string) string {
	answers := map[string]string{}
	return func(id string) string {
		answer, asked := answers[id]
		if !asked {
			answer = ask(id)
			answers[id] = answer
		}
		return answer
	}
}

// syncedCopyBlockBytes is what a block weighs: words is the length of its
// text, and content what else it keeps — a table row's cells, a caption.
func syncedCopyBlockBytes(words int, content map[string]any) int64 {
	return syncedCopyBlockOwnBytes + int64(words) + heldTextBytes(content)
}

// heldTextBytes is how long the texts a stored value holds are together.
func heldTextBytes(value any) int64 {
	bytes := int64(0)
	switch held := value.(type) {
	case string:
		return int64(len(held))
	case []any:
		for _, item := range held {
			bytes += heldTextBytes(item)
		}
	case map[string]any:
		for _, item := range held {
			bytes += heldTextBytes(item)
		}
	}
	return bytes
}
