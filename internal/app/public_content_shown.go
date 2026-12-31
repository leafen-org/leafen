package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a share link, a site or a view link shows of a page, by its marks: a
// window of a read says the mark of what it holds, and a visitor's open tab
// that follows the page (public_content_follow.go) says the marks it read, so
// the server knows without a second read whether the tab is behind. A mark is
// taken of what the visitor is given and nothing else: two reads of the same
// content have the same one, and a change of what the visitor isn't shown — a
// row outside the web, a page they can't open, a value kept from them — leaves
// it as it was, but where they are shown when its row was last edited
// (public_content_row_edits.go).

type publicContentMark [16]byte

func (mark publicContentMark) String() string { return base64.RawURLEncoding.EncodeToString(mark[:]) }

// publicContentMarkOf is a value's mark, the tokens a read seals anew each
// time for its emoji left out. Its JSON is the same for the same value: maps
// are written in their keys' order.
func publicContentMarkOf(value any) (publicContentMark, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return publicContentMark{}, err
	}
	sum := sha256.Sum256(withoutPublicEmojiTokens(encoded))
	return publicContentMark(sum[:len(publicContentMark{})]), nil
}

var publicEmojiTokenField = []byte(`"customEmojiPublic":"`)

// withoutPublicEmojiTokens takes out what the emoji tokens of an encoded
// value are, their field left; words that read like one are escaped.
func withoutPublicEmojiTokens(encoded []byte) []byte {
	if !bytes.Contains(encoded, publicEmojiTokenField) {
		return encoded
	}
	kept := make([]byte, 0, len(encoded))
	for {
		at := bytes.Index(encoded, publicEmojiTokenField)
		if at < 0 {
			return append(kept, encoded...)
		}
		at += len(publicEmojiTokenField)
		kept, encoded = append(kept, encoded[:at]...), encoded[at:]
		if end := bytes.IndexByte(encoded, '"'); end >= 0 {
			encoded = encoded[end:]
		}
	}
}

// publicContentPageMark is the mark of the page itself: its name and look,
// not when and by whom it was last changed, nor how far its text's and
// graph's own counts have come, which move for what isn't shown too.
func publicContentPageMark(page pageResponse) (publicContentMark, error) {
	page.UpdatedAt, page.LastEditedBy, page.Revision, page.Cursor = "", "", 0, 0
	return publicContentMarkOf(page)
}

// publicContentHeadMark is the mark of what a page's first window shows
// besides its graph and the pages it lists.
func publicContentHeadMark(window publicContentSnapshotResponse) (publicContentMark, error) {
	page, err := publicContentPageMark(window.Page)
	if err != nil {
		return publicContentMark{}, err
	}
	return publicContentMarkOf([]any{
		page, window.SourceRevision, window.Site, window.View, window.LinkRole, window.PageLayout, window.WorkdayCalendar,
	})
}

// publicContentItemKey names a graph item as the visitor's page keeps it by
// (publicContentDocument.ts, graphItemKey).
func publicContentItemKey(item graphReadItem) string {
	id, _ := item.Value["id"].(string)
	return item.Kind + ":" + id
}

// publicContentWindowMarks are the marks of one window: of each graph item, in
// order, of the pages it lists, and of the window as a whole, a page's first
// one with its head and the pages it lists.
type publicContentWindowMarks struct {
	head, pages publicContentMark
	items       []publicContentMark
	window      string
}

func marksOfPublicContentWindow(window publicContentSnapshotResponse, first bool) (publicContentWindowMarks, error) {
	marks := publicContentWindowMarks{items: make([]publicContentMark, len(window.Graph))}
	whole := sha256.New()
	var err error
	if first {
		if marks.head, err = publicContentHeadMark(window); err != nil {
			return publicContentWindowMarks{}, err
		}
		if marks.pages, err = publicContentMarkOf(window.Pages); err != nil {
			return publicContentWindowMarks{}, err
		}
		whole.Write(marks.head[:])
		whole.Write(marks.pages[:])
	}
	people, err := publicContentMarkOf(window.People)
	if err != nil {
		return publicContentWindowMarks{}, err
	}
	whole.Write(people[:])
	for index, item := range window.Graph {
		if marks.items[index], err = publicContentMarkOf(item); err != nil {
			return publicContentWindowMarks{}, err
		}
		whole.Write(marks.items[index][:])
	}
	marks.window = publicContentMark(whole.Sum(nil)[:len(publicContentMark{})]).String()
	return marks, nil
}

// publicContentFollowSource is a page as one share link, site or view link
// shows it: name is the link's token or the site's address, secret what a
// view link opens with.
type publicContentFollowSource struct{ kind, name, secret, pageID string }

func (source publicContentFollowSource) request() publicContentSnapshotRequest {
	request := publicContentSnapshotRequest{Action: publicContentActionSnapshot, SourceKind: source.kind, PageID: source.pageID}
	if source.kind == publicContentSourceSite {
		request.SiteSlug = source.name
	} else {
		request.Token = source.name
	}
	return request
}

// publicContentShown is what a source showed of its page when it was last
// read, by marks alone.
type publicContentShown struct {
	mark        string
	windows     []string
	head, pages publicContentMark
	people      map[string]publicContentMark
	items       map[string]publicContentMark
}

// agrees says whether marks, a visitor's of the windows they read or the one
// they were last told, are of what is shown now.
func (shown *publicContentShown) agrees(marks []string) bool {
	if len(marks) == 1 && marks[0] == shown.mark {
		return true
	}
	if len(marks) != len(shown.windows) {
		return false
	}
	for index, mark := range marks {
		if mark != shown.windows[index] {
			return false
		}
	}
	return true
}

// publicContentFollowWholeItems is the most graph items a page is told whole
// with; a visitor behind on a longer one reads it again as they opened it.
const publicContentFollowWholeItems = 2000

// publicContentReading is a page read as its source shows it now: head, the
// first window, with the people of every one; and its graph's items in their
// order — of a page of more than a few (tooMany) only those that aren't as
// they were before.
type publicContentReading struct {
	shown   *publicContentShown
	head    publicContentSnapshotResponse
	keys    []string
	items   map[string]graphReadItem
	tooMany bool
}

// readPublicContentShown reads the whole of a page through its source, as a
// visitor's reads would window by window, in one snapshot. before is what it
// showed when last read, nil for nothing.
func readPublicContentShown(
	ctx context.Context, app core.App, source publicContentFollowSource, before *publicContentShown,
) (publicContentReading, error) {
	if before == nil {
		before = &publicContentShown{}
	}
	reading := publicContentReading{}
	err := runReadSnapshot(ctx, app, func(txApp core.App) error {
		// A snapshot tried again starts over.
		reading = publicContentReading{
			shown: &publicContentShown{people: map[string]publicContentMark{}, items: map[string]publicContentMark{}},
			items: map[string]graphReadItem{},
		}
		request := source.request()
		for first := true; ; first = false {
			if err := ctx.Err(); err != nil {
				return err
			}
			window, err := readPublicContentSnapshotTransaction(txApp, request, source.secret)
			if err != nil {
				return err
			}
			if err := reading.take(window, first, before); err != nil {
				return err
			}
			if !window.GraphHasMore || window.GraphNextCursor == nil {
				return reading.finish()
			}
			if *window.GraphNextCursor == request.GraphCursor {
				return fmt.Errorf("a public page's read goes no further at its window %d", len(reading.shown.windows))
			}
			request.GraphCursor = *window.GraphNextCursor
		}
	})
	return reading, err
}

func (reading *publicContentReading) take(window publicContentSnapshotResponse, first bool, before *publicContentShown) error {
	marks, err := marksOfPublicContentWindow(window, first)
	if err != nil {
		return err
	}
	shown := reading.shown
	shown.windows = append(shown.windows, marks.window)
	if first {
		shown.head, shown.pages = marks.head, marks.pages
		reading.head = window
		reading.head.People = nil
		reading.head.CustomEmoji = nil
	}
	// The names of the people its rows hold, and its titles' emoji, from every window.
	for _, person := range window.People {
		if _, known := shown.people[person.UserID]; known {
			continue
		}
		if shown.people[person.UserID], err = publicContentMarkOf(person); err != nil {
			return err
		}
		reading.head.People = append(reading.head.People, person)
	}
	for id, token := range window.CustomEmoji {
		if reading.head.CustomEmoji == nil {
			reading.head.CustomEmoji = map[string]string{}
		}
		reading.head.CustomEmoji[id] = token
	}
	for index, item := range window.Graph {
		key := publicContentItemKey(item)
		if _, held := reading.items[key]; !held {
			reading.keys = append(reading.keys, key)
		}
		shown.items[key] = marks.items[index]
		reading.items[key] = item
	}
	// Of a long page only what changed is kept while it is read.
	if reading.tooMany = reading.tooMany || len(shown.items) > publicContentFollowWholeItems; reading.tooMany {
		reading.keepChanged(before)
	}
	return nil
}

// keepChanged lets go of the items that are as they were before, or of all
// where nothing was shown before: no one hears of them then.
func (reading *publicContentReading) keepChanged(before *publicContentShown) {
	if before.items == nil {
		clear(reading.items)
		reading.keys = nil
		return
	}
	kept := reading.keys[:0]
	for _, key := range reading.keys {
		if mark, had := before.items[key]; had && mark == reading.shown.items[key] {
			delete(reading.items, key)
			continue
		}
		kept = append(kept, key)
	}
	reading.keys = kept
}

// finish marks the page as a whole by the marks of its windows.
func (reading *publicContentReading) finish() error {
	mark, err := publicContentMarkOf(reading.shown.windows)
	reading.shown.mark = "all." + mark.String()
	return err
}
