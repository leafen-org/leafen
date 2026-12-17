package app

import (
	"strings"
	"time"
)

// A move's first run brings the pages and databases its scan found: the
// plan the person agreed names those, and nothing Notion made after the scan
// began (2026-12-01: an empty database made in Notion after the scan came
// along with a plan that left all but three things out, said nowhere). So a
// sub-page or database in a page's body that Notion made after the scan
// began, and the scan didn't find, stays in Notion; the report names each
// (notion_migration_report_not_moved.go), and the Notion pages hanging
// unmentioned on a line don't bring it back (notion_import_unmentioned_pages.go
// passes by what the plan leaves out). What the bodies hold — rows, blocks
// and a page made from a line's "@" — comes as Notion has it when the run
// reads it. Once a run of the move has finished, a run again brings what
// Notion has new, as it says it does (notion_migration_run_again.go).

// notionMigrationAfterScanNamed is how many of what a first run left in
// Notion its report names; the rest it counts.
const notionMigrationAfterScanNamed = 10

// notionMigrationAfterScan is what a first run knows of its move's scan: its
// items, and the minute it began (Notion gives its times to the minute).
type notionMigrationAfterScan struct {
	store notionMigrationScanStore
	from  int64
}

// notionMigrationAfterScanItem is a sub-page or database a first run left in
// Notion, made there after the scan began.
type notionMigrationAfterScanItem struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Title string `json:"title,omitempty"`
}

// notionMigrationAfterScanLeft is what a run left so, in its payload.
type notionMigrationAfterScanLeft struct {
	AfterScan []notionMigrationAfterScanItem `json:"migrationAfterScan,omitempty"`
}

// newNotionMigrationAfterScan is the scan a first run of a migration goes
// by, begun when the migration was made.
func newNotionMigrationAfterScan(store notionMigrationScanStore, createdAt int64) *notionMigrationAfterScan {
	return &notionMigrationAfterScan{store: store, from: createdAt - createdAt%int64(time.Minute/time.Millisecond)}
}

// pageResults is a page's blocks as Notion gave them, without what a first
// run leaves in Notion.
func (run *notionMigrationRunPlan) pageResults(children notionProviderPage, payload *notionImportJobPayload) ([]notionProviderObject, error) {
	results, err := notionProviderPageResults(children)
	if err != nil {
		return nil, err
	}
	return run.leaveAfterScan(results, payload)
}

// leaveAfterScan is a page's blocks without the sub-pages and databases a
// first run leaves in Notion, each noted in the payload.
func (run *notionMigrationRunPlan) leaveAfterScan(blocks []notionProviderObject, payload *notionImportJobPayload) ([]notionProviderObject, error) {
	if run == nil || run.afterScan == nil {
		return blocks, nil
	}
	kept := make([]notionProviderObject, 0, len(blocks))
	for _, block := range blocks {
		left, err := run.afterScan.left(block)
		if err != nil {
			return nil, err
		}
		if !left {
			kept = append(kept, block)
			continue
		}
		payload.noteAfterScan(block)
		run.skipped[notionMigrationSourceKey(block.ID)] = true
	}
	return kept, nil
}

// left tells whether a block is a sub-page or database Notion made after the
// scan began that the scan didn't find.
func (scan *notionMigrationAfterScan) left(block notionProviderObject) (bool, error) {
	kind := ""
	switch block.Type {
	case "child_page":
		kind = notionMigrationItemPage
	case "child_database":
		kind = notionMigrationItemDatabase
	default:
		return false, nil
	}
	made, err := time.Parse(time.RFC3339, strings.TrimSpace(block.CreatedTime))
	if err != nil || made.UnixMilli() < scan.from {
		return false, nil
	}
	key := notionMigrationSourceKey(block.ID)
	for _, found := range []string{kind, notionMigrationItemSeen} {
		_, scanned, err := scan.store.find(found, key)
		if err != nil || scanned {
			return false, err
		}
	}
	return true, nil
}

// noteAfterScan keeps a block a first run left in Notion, once.
func (left *notionMigrationAfterScanLeft) noteAfterScan(block notionProviderObject) {
	for _, item := range left.AfterScan {
		if item.ID == block.ID {
			return
		}
	}
	item := notionMigrationAfterScanItem{ID: block.ID, Kind: "page", Title: block.ChildPage.Title}
	if block.Type == "child_database" {
		item.Kind, item.Title = "database", block.ChildDatabase.Title
	}
	left.AfterScan = append(left.AfterScan, item)
}

// notionMigrationAfterScanNames names what a first run left in Notion, the
// first few by title, as the report writes the source's words
// (notionMigrationReportWords), one without a title as the report calls a
// page or a database without one.
func notionMigrationAfterScanNames(left []notionMigrationAfterScanItem, text map[string]string) string {
	names := []string{}
	for index, item := range left {
		if index == notionMigrationAfterScanNamed {
			names = append(names, "…")
			break
		}
		untitled := text["untitledPage"]
		if item.Kind == "database" {
			untitled = text["untitled"]
		}
		if title := strings.TrimSpace(item.Title); title != "" {
			untitled = notionMigrationReportWords(title)
		}
		names = append(names, untitled)
	}
	return strings.Join(names, ", ")
}
