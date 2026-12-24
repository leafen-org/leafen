package messenger

import (
	"context"
	"slices"
	"strconv"

	"leafen.org/leafen/internal/messenger/listdoc"
	"leafen.org/leafen/internal/messenger/slackapi"
)

// A page of a list's items holds up to the number asked for, and as many
// as their cells come to listPageMost, past its first: one of more says
// where the next begins (next_cursor), as the Web API's readers are told to
// follow it however many came. Read whole, a list of 560 items of 13,000
// letters was a 66 MB answer, and one server could ask another for it in no way
// at all (a server answers another at most 32 MiB); its pages now come a few
// megabytes each, here and from another server alike.
const (
	// listPageMost is how much an answer's items may come to: their cells,
	// or for items as the Web API answers them three times that, each cell said
	// as its value, its words and its text.
	listPageMost = 8 << 20
	// listReadRun is how many items a page is read in at a time.
	listReadRun = 100
)

// pageWeight is what an item comes to in an answer, as listPageMost counts
// it.
func pageWeight(item listdoc.Item, bare bool) int {
	size := 0
	for _, cell := range item.Cells {
		size += len(cell)
	}
	if !bare {
		size *= 3
	}
	return size + 256
}

// itemsList answers a page of a list's items in their order, or — given a
// view_id — those that view shows, in its order. bare answers each item's
// cells alone, as our own screens read a whole list. A view's page is read
// as list_items_view.go says.
func (w *web) itemsList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	open, err := w.list(ctx, call, "list_id", "read")
	if err != nil {
		return nil, err
	}
	limit, err := number(call, "limit", listdoc.MostRows)
	if err != nil || limit < 1 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	limit = min(limit, listdoc.MostRows)
	start, err := number(call, "cursor", 0)
	if err != nil || start < 0 {
		return nil, slackapi.Refuse("invalid_cursor")
	}
	viewID, archived, bare := arg(call, "view_id"), flag(call, "archived"), flag(call, "bare")
	var items []listdoc.Item
	next := ""
	if viewID == "" {
		// The next page starts after the last item's place in the list. It
		// is read a run at a time, so that what is held is what is answered.
		after, weight := int64(start), 0
	reading:
		for len(items) < limit {
			want := min(limit-len(items), listReadRun)
			run, err := open.me.data.ListItems(ctx, open.file.PK, archived, after, want+1)
			if err != nil {
				return nil, err
			}
			more := len(run) > want
			docs, err := w.asDoc(ctx, open.me, run[:min(len(run), want)])
			if err != nil {
				return nil, err
			}
			for _, doc := range docs {
				size := pageWeight(doc, bare)
				if len(items) > 0 && weight+size > listPageMost {
					next = strconv.FormatInt(after, 10)
					break reading
				}
				items, weight, after = append(items, doc), weight+size, doc.Position
			}
			if !more {
				break
			}
			if len(items) == limit {
				next = strconv.FormatInt(after, 10)
			}
		}
	} else {
		at := slices.IndexFunc(open.list.Views, func(view listdoc.View) bool { return view.ID == viewID })
		if at < 0 || archived {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		if items, next, _, err = w.viewPage(ctx, open, open.list.Views[at], start, limit, bare); err != nil {
			return nil, err
		}
	}
	var list map[string]any
	if flag(call, "include_list") {
		people, err := open.me.data.PeopleByPK(ctx, open.me.workspace, []int64{open.file.User, open.list.EditedBy})
		if err != nil {
			return nil, err
		}
		facts, err := w.listFacts(ctx, open, people)
		if err != nil {
			return nil, err
		}
		list = w.listObject(ctx, open, people, facts)
	}
	cursor := conversationsCursorWire{NextCursor: next}
	if bare {
		return slackapi.Answer(listItemsBareAnswer{Items: items, List: list, ResponseMetadata: cursor}), nil
	}
	return slackapi.Answer(listItemsAnswer{Items: itemObjects(open.file.ID, open.list.Columns, items), List: list, ResponseMetadata: cursor}), nil
}
