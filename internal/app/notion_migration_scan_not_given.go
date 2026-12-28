package app

import (
	"context"
	"encoding/json"
	"strconv"
)

// The scan finds what Notion doesn't give the connection as the run does
// (notion_import_not_given_search.go), for the person to add the connection
// before anything moves: once a page's blocks and all under it are read, its
// Markdown's unknown blocks the scan hasn't met are asked for, and one Notion
// won't give is an issue of the plan, as are a page or database listed
// but not given, a synced block's copy whose original isn't, and a link to a
// page that isn't. Each has the page it is in and its address in Notion. What
// rows hold is read by the run, so what is missing there it says.

// notionMigrationNotGivenCodes are the scan's codes for them, which a run's
// report counts anew from what the run met.
var notionMigrationNotGivenCodes = map[string]bool{
	notionMigrationIssuePageUnavailable: true, notionMigrationIssueBlocksUnavailable: true, notionImportIssueDatabaseUnavailable: true,
	notionImportIssuePageNotGiven: true, notionImportIssueSyncedNotGiven: true, notionImportIssueLinkNotGiven: true,
}

// notGiven is the issue for something Notion didn't give, by its name when
// the list naming it gave one, under the page or database that holds it.
func (store notionMigrationScanStore) notGiven(code, sourceID, title, parentID string) (notionMigrationIssue, error) {
	issue := notionMigrationIssue{Code: code, SourceID: sourceID, SourceTitle: title, ParentID: parentID}
	parent, err := store.titleOf(parentID)
	if err != nil || store.bundle {
		return issue, err
	}
	issue.ParentTitle = parent
	if notionImportNotGivenBlocks[code] {
		issue.Address = notionImportNotionAddress(sourceID, parentID)
	} else {
		issue.Address = notionImportNotionAddress(sourceID, "")
	}
	return issue, nil
}

// titleOf is the title of a page or database the scan read.
func (store notionMigrationScanStore) titleOf(id string) (string, error) {
	if id == "" {
		return "", nil
	}
	page, found, err := store.page(id)
	if err != nil || found {
		return page.Title, err
	}
	database, _, err := store.database(id)
	return database.Title, err
}

// refused is what an item Notion refused leaves: its issue, and its ID as
// met, so its page's Markdown doesn't name it again.
func (store notionMigrationScanStore) refused(item notionMigrationScanItem) (notionMigrationScanChange, error) {
	code, title, parentID, sourceID := notionMigrationIssuePageUnavailable, item.Title, item.ParentID, item.ID
	switch item.Kind {
	case "database", "rows", "views":
		code = notionImportIssueDatabaseUnavailable
		if database, found, err := store.database(item.ID); err != nil {
			return notionMigrationScanChange{}, err
		} else if found {
			title, parentID = database.Title, database.ParentID
		}
	case "blocks":
		// The page was read; what's inside it wasn't given.
		code = notionMigrationIssueBlocksUnavailable
		page, found, err := store.page(item.PageID)
		if err != nil {
			return notionMigrationScanChange{}, err
		}
		if found && item.ID == item.PageID {
			title, parentID = page.Title, page.ParentID
		} else {
			parentID = item.PageID
		}
	}
	issue, err := store.notGiven(code, sourceID, title, parentID)
	if err == nil && code == notionMigrationIssueBlocksUnavailable && item.ID != item.PageID && issue.Address != "" {
		issue.Address = notionImportNotionAddress(sourceID, item.PageID)
	}
	return notionMigrationScanChange{issues: []notionMigrationIssue{issue}, seen: []string{item.ID}}, err
}

// scanNotionMigrationBlockNotGiven reports a block of a page Notion gives
// without what it stands for, and says whether it is one: a link to a page
// the connection isn't on, or a synced block's copy of an original on one,
// which costs a request where the copy says it holds nothing.
func scanNotionMigrationBlockNotGiven(
	ctx context.Context, client notionProviderClient, store notionMigrationScanStore, change *notionMigrationScanChange,
	pageID string, block notionProviderObject,
) (bool, error) {
	code := ""
	switch {
	case store.bundle:
		return false, nil
	case notionImportNotGivenLinkTarget(block):
		code = notionImportIssueLinkNotGiven
	case block.Type == "synced_block" && !block.HasChildren:
		fields := struct {
			SyncedFrom *struct {
				BlockID string `json:"block_id"`
			} `json:"synced_from"`
		}{}
		if json.Unmarshal(block.Payload, &fields) != nil || fields.SyncedFrom == nil || fields.SyncedFrom.BlockID == "" {
			return false, nil
		}
		change.extra++
		_, err := client.children(ctx, block.ID, "")
		if !notionProviderMissing(err) {
			if notionProviderRefused(err) {
				err = nil
			}
			return false, err
		}
		code = notionImportIssueSyncedNotGiven
	default:
		return false, nil
	}
	issue, err := store.notGiven(code, block.ID, "", pageID)
	change.issues = append(change.issues, issue)
	return true, err
}

// queueNotionMigrationNotGiven has a page looked at for what its lists left
// out, after all it holds is read.
func queueNotionMigrationNotGiven(store notionMigrationScanStore, change *notionMigrationScanChange, item notionMigrationScanItem) {
	if item.ID == item.PageID && !item.WikiHome && !store.bundle {
		change.queue = append(change.queue, notionMigrationScanItem{Kind: "notgiven", ID: item.PageID, PageID: item.PageID})
	}
}

// scanNotionMigrationNotGiven asks for a window of the IDs a page's Markdown
// names that the scan hasn't met.
func scanNotionMigrationNotGiven(
	ctx context.Context, client notionProviderClient, store notionMigrationScanStore, change *notionMigrationScanChange,
	item notionMigrationScanItem,
) error {
	reading, read, err := notionImportPageMarkdown(ctx, client, "scan "+store.migrationID, item.PageID)
	if !read {
		// The item's own request, which none made.
		change.extra--
	}
	if err != nil || reading.NotGiven == nil {
		return err
	}
	// dropped read: a cursor of this scan's own; one that isn't a number starts over
	from, _ := strconv.Atoi(item.Cursor)
	ids := reading.NotGiven.IDs
	to := min(from+notionImportNotGivenAsks, len(ids))
	for _, id := range ids[min(from, to):to] {
		if seen, err := store.seen(id); err != nil {
			return err
		} else if seen {
			continue
		}
		change.extra++
		if _, err := client.block(ctx, id); err == nil {
			// What Notion gives by now the run reads.
			continue
		} else if !notionProviderRefused(err) {
			return err
		}
		issue, err := store.notGiven(notionImportIssuePageNotGiven, id, "", item.PageID)
		if err != nil {
			return err
		}
		change.issues, change.seen = append(change.issues, issue), append(change.seen, id)
	}
	if to < len(ids) {
		more := item
		more.Cursor = strconv.Itoa(to)
		change.queue = append(change.queue, more)
	}
	return nil
}
