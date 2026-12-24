package app

import (
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/countwords"
)

// What a migration's scan, settings reading or run says while it goes on:
// where the person watches it live — Leafen's import window
// (notion_migration_live.go), with its stage, the names passing and the
// counts — and that the call goes on with it (an agent once ended its turn on
// "Notion's structure is being read now" and the person had to say "go on"
// for the one question to come; the window shows the counts an agent relayed
// about once a minute before). Said as facts, not as orders for the agent's
// turn (mcp_answer_rule.go): such an answer comes while the agent's turn goes
// on, and Leafen tells the person of the stage itself
// (notion_migration_person_lines.go).

// notionMigrationLiveWords is where an answer that starts a stage says the
// person watches it, named by its address (notionMigrationNamesLink;
// 2026-11-23: told "a line to the person with link", five agents sent the
// line without the address).
const notionMigrationLiveWords = "Leafen's import window shows it to the person live, with its counts: " + notionMigrationLinkMark

// notionMigrationLinkMark stands for an answer's link in its next, until
// the answer names it by its address (notionMigrationNamesLink).
const notionMigrationLinkMark = "the address in link"

// notionMigrationNamesLink names an answer's link by its address where its
// next speaks of it.
func notionMigrationNamesLink(next, link string) string {
	if link == "" {
		return next
	}
	return strings.ReplaceAll(next, notionMigrationLinkMark, link)
}

// notionMigrationStartedNext is a started migration's next: the one
// question that ends the scan carries the window's address.
const notionMigrationStartedNext = "Leafen reads the Notion structure now. " + notionMigrationLiveWords + "; the one question gives them that address. " +
	"leafen_notion_migration_scan with this migration_id goes on with it while its status is scanning; the one question comes once it is scanned."

// notionMigrationScanningNext is a scan's next while it reads.
func notionMigrationScanningNext(pages, databases, rows int) string {
	return countwords.Sprintf("Still scanning: %d pages, %d databases and %d rows found so far, as Leafen's import window (link) shows them live. "+
		"Calling again goes on with it.", pages, databases, rows)
}

// notionMigrationLiveLink is where the person watches a migration live:
// Leafen's import window, in the migration's workspace, as they open it.
func notionMigrationLiveLink(app core.App, authority mcpAuthority, workspaceID string) string {
	return personLinkAt(app, authority, workspacePath(app, workspaceID, "/settings?section=import&source=notion"))
}
