package messenger

import (
	"context"
	"strconv"

	"leafen.org/leafen/internal/messenger/listdoc"
)

// A view's page is found without holding the list: the list is read a run
// at a time, and of each item the view shows only what decides its place is
// kept — its own fields and the cells its sorts read —; the keys are put in
// the view's order, and only the page's items are read again whole. Read
// whole for each page, a list of 5,000 items of 30 cells was held entire
// for each view's page anyone asked for.

// viewPage is a page of the items a view shows, from the start'th in its
// order, at most limit of them and as many as come to listPageMost, where
// the next begins, and how many it shows in all.
func (w *web) viewPage(ctx context.Context, open openList, view listdoc.View, start, limit int, bare bool) ([]listdoc.Item, string, int, error) {
	columns := open.list.Columns
	names, err := w.listNames(ctx, open.me, columns, nil)
	if err != nil {
		return nil, "", 0, err
	}
	keys := []listdoc.Item{}
	for after := int64(0); ; {
		run, err := open.me.data.ListItems(ctx, open.file.PK, false, after, listReadRun)
		if err != nil {
			return nil, "", 0, err
		}
		docs, err := w.asDoc(ctx, open.me, run)
		if err != nil {
			return nil, "", 0, err
		}
		w.addListNames(ctx, open.me, columns, docs, names)
		for _, doc := range docs {
			if view.Shows(doc, columns, names) {
				keys = append(keys, view.OrderKey(doc))
			}
		}
		if len(run) < listReadRun {
			break
		}
		after = run[len(run)-1].Position
	}
	view.Order(keys, columns, names)
	total := len(keys)
	keys = keys[min(start, len(keys)):]
	items, weight, taken := []listdoc.Item{}, 0, 0
	// The page's items whole, a run at a time, until it is full; one gone
	// since the list was read is left out.
	for taken < min(limit, len(keys)) {
		wanted := keys[taken:min(taken+listReadRun, limit, len(keys))]
		ids := make([]string, 0, len(wanted))
		for _, key := range wanted {
			ids = append(ids, key.ID)
		}
		run, err := open.me.data.ListItemsNamed(ctx, open.file.PK, ids)
		if err != nil {
			return nil, "", 0, err
		}
		docs, err := w.asDoc(ctx, open.me, run)
		if err != nil {
			return nil, "", 0, err
		}
		byID := make(map[string]listdoc.Item, len(docs))
		for _, doc := range docs {
			byID[doc.ID] = doc
		}
		for _, key := range wanted {
			doc, ok := byID[key.ID]
			if !ok {
				taken++
				continue
			}
			size := pageWeight(doc, bare)
			if len(items) > 0 && weight+size > listPageMost {
				return items, strconv.Itoa(start + taken), total, nil
			}
			items, weight, taken = append(items, doc), weight+size, taken+1
		}
	}
	next := ""
	if taken < len(keys) {
		next = strconv.Itoa(start + taken)
	}
	return items, next, total, nil
}
