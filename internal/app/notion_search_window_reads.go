package app

import (
	"context"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A search's page of results is judged and shown in one snapshot, from reads
// made for all of its pages at once. Judged and shown one by one, each page
// found took a dozen reads of its own — its record, the shares above it,
// whether it or a page above it is gone or in the trash, its parent, its
// authors — each its own read of the database: a page of a hundred results
// took about 180 ms on a desktop and four times that on a small server, and
// reading a workspace of 2,401 pages through the search (a migration's scan
// of a staged bundle) spent a sixth of its time there (2026-12-14).

// readNotionSearchWindow runs read in one snapshot, the request's app the
// snapshot's while it runs: what it reads it reads from one moment, and the
// reads primeNotionSearchPages makes are found there. What the search records
// afterwards (who read what) is written after it, on the request's own app.
func readNotionSearchWindow(ctx context.Context, event *core.RequestEvent, read func() error) error {
	app := event.App
	defer func() { event.App = app }()
	return runNotionReadSnapshot(ctx, app, func(snapshot core.App) error {
		event.App = snapshot
		return read()
	})
}

// primeNotionSearchPages reads the records of the pages among candidates
// from `from` on, count of them at most, the paths and shares above them, and
// whether each is gone or in the trash, at once into the read's memo, where
// judging and showing each then finds them. Outside a read scope it reads
// nothing. It returns where the next such read starts.
func primeNotionSearchPages(app core.App, principalID string, candidates []notionSearchCandidate, from, count int) (int, error) {
	to := min(from+count, len(candidates))
	pages := make([]string, 0, to-from)
	for _, candidate := range candidates[from:to] {
		if candidate.Kind == notionSearchPage {
			pages = append(pages, candidate.ID)
		}
	}
	if err := primeRecordsRemembered(app, pagesCollection, pages); err != nil {
		return to, err
	}
	if err := primePageShareRoles(app, principalID, pages); err != nil {
		return to, err
	}
	return to, primePageLivesRemembered(app, pages)
}
