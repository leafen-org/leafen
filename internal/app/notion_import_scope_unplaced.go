package app

import (
	"context"
	"strconv"
	"strings"
	"time"
)

// A page or database whose parent Notion didn't say of in a read's time may
// be a top one or inside a page: neither is known. A read that reached the
// end of the list gave each as a top one all the same (2026-12-22: thirteen
// databases inside two pages stood beside the pages in an agent's list,
// which says to take all of it), so it says there are more instead, and the
// read from its cursor asks Notion about those again, and nothing else. A
// read that places none of them fails, as Notion doesn't answer, rather than
// have whoever reads ask forever.

// notionScopeUnplacedMark starts a cursor that goes on with what is still to
// be placed: how many, and when, so that no cursor comes twice.
const notionScopeUnplacedMark = "unplaced:"

func notionScopeUnplacedCursor(count int) string {
	return notionScopeUnplacedMark + strconv.Itoa(count) + ":" + strconv.FormatInt(time.Now().UnixMilli(), 10)
}

// notionScopeUnplacedOf is how many are still to be placed from a cursor of
// the top ones, and whether it is such a cursor.
func notionScopeUnplacedOf(cursor string) (int, bool) {
	rest, unplaced := strings.CutPrefix(strings.TrimPrefix(cursor, notionImportScopeTopCursor), notionScopeUnplacedMark)
	counted, _, _ := strings.Cut(rest, ":")
	// dropped read: words only; a cursor without a count still goes on
	count, _ := strconv.Atoi(counted)
	return count, unplaced
}

// walkedTopLevel is walkTopLevel once the list was read to its end: nothing
// new comes but the databases the data sources hadn't all shown.
func (client notionProviderClient) walkedTopLevel(ctx context.Context, _ string, read *notionScopeRead) (
	[]notionScopeSearchResult, string, <-chan struct{}, error,
) {
	if client.readsDataSources() {
		client.readScopeDatabases(ctx, read, time.Now())
	}
	climbed := make(chan struct{})
	close(climbed)
	return nil, "", climbed, nil
}
