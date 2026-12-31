package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Which thread each moved comment goes in. Notion's API gives each of a
// block's discussions its own discussion_id, and a discussion there is one
// thread. The comments left on a page itself it gives under one
// discussion_id whatever threads the page shows, and nothing of which
// answers which (seen 2026-12-01 on a synthetic page with three threads
// started in its comment box and a reply in one: the four came under one
// discussion_id, timed to the minute, with no field for a reply's comment,
// a resolved thread's comment among them while the others were open; two
// threads on one of its blocks came under two). On a database page a
// property's comment comes in that same list, under a discussion_id of its
// own, and the API doesn't say which of them is the page's. Notion keeps
// which comment answers which out of its API's reach, so each comment Notion
// lists for a page itself is a thread of its own here — as Notion's screen
// draws a comment sent to a page's discussion through its API — rather than
// all one thread under the first: a reply stands apart from what it
// answered, but no thread is folded into another and each is resolved on
// its own. The report says so (notion_migration_report_comments.go).
//
// A tool's bundle is read from its place in Leafen through Leafen's own
// API, which gives a page's own comments as one discussion too, a resolved
// thread's among them; there the place's own comments say each one's thread
// and whether it is resolved, so its threads come as they are and a resolved
// one is left behind, as a block's resolved discussion is.

// notionMigrationCommentThreads keeps, of a page's or a block's comments,
// those to move, each with the key of the thread it goes in; bundle is the
// connection of a tool's bundle the comments come from, empty for Notion.
func notionMigrationCommentThreads(
	app core.App, blockID, bundle string, comments []notionProviderComment,
) ([]notionProviderComment, map[string]string, error) {
	threads := make(map[string]string, len(comments))
	if blockID != "" {
		for _, comment := range comments {
			threads[comment.ID] = comment.DiscussionID
		}
		return comments, threads, nil
	}
	if bundle == "" {
		for _, comment := range comments {
			threads[comment.ID] = comment.ID
		}
		return comments, threads, nil
	}
	own, err := notionMigrationBundleThreads(app, bundle, comments)
	if err != nil {
		return nil, nil, err
	}
	kept := make([]notionProviderComment, 0, len(comments))
	for _, comment := range comments {
		thread, found := own[comment.ID]
		switch {
		case !found:
			// One its place no longer has stands alone.
			threads[comment.ID] = comment.ID
		case thread.resolved:
			continue
		default:
			threads[comment.ID] = thread.root
		}
		kept = append(kept, comment)
	}
	return kept, threads, nil
}

// notionMigrationBundleThread is a bundle comment's thread in its place:
// the thread's first comment, and whether the thread is resolved.
type notionMigrationBundleThread struct {
	root     string
	resolved bool
}

// notionMigrationBundleThreads finds, by the IDs a bundle's comments were
// shown to the migration with (notion_bundle_transport.go), each one's
// thread in the bundle's place.
func notionMigrationBundleThreads(
	app core.App, bundle string, comments []notionProviderComment,
) (map[string]notionMigrationBundleThread, error) {
	ids := make([]string, 0, len(comments))
	for _, comment := range comments {
		ids = append(ids, comment.ID)
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows := []struct {
		Presented string `db:"presented_id"`
		Root      string `db:"root"`
		Resolved  bool   `db:"resolved"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[shown]].[[presented_id]], [[root]].[[id]] AS [[root]], [[root]].[[resolved]]
		FROM {{leafen_bundle_import_ids}} AS [[shown]]
		JOIN {{leafen_bundle_import_sources}} AS [[source]] ON [[source]].[[connection_id]]=[[shown]].[[connection_id]]
		JOIN {{leafen_comments}} AS [[comment]] ON [[comment]].[[workspace_id]]=[[source]].[[staging_workspace_id]]
			AND [[comment]].[[id]]=[[shown]].[[internal_id]]
		JOIN {{leafen_comments}} AS [[root]] ON [[root]].[[workspace_id]]=[[comment]].[[workspace_id]]
			AND [[root]].[[id]]=(CASE WHEN [[comment]].[[parent_id]]='' THEN [[comment]].[[id]] ELSE [[comment]].[[parent_id]] END)
		WHERE [[shown]].[[connection_id]]={:connection} AND [[shown]].[[object_kind]]={:kind}
			AND [[shown]].[[presented_id]] IN (SELECT [[value]] FROM json_each({:ids}))
	`).Bind(dbx.Params{"connection": bundle, "kind": notionObjectIdentityComment, "ids": string(encoded)}).All(&rows); err != nil {
		return nil, err
	}
	found := make(map[string]notionMigrationBundleThread, len(rows))
	for _, row := range rows {
		found[row.Presented] = notionMigrationBundleThread{root: row.Root, resolved: row.Resolved}
	}
	return found, nil
}

// notionMigrationBundleWriters finds, by the IDs a bundle's comments were
// shown to the migration with, who the bundle's place keeps as the writer of
// each that someone other than the person bringing it wrote
// (imported_comment_authors.go). One the place keeps by an ID, whom the plan
// matches to no member, stays the moved comment's writer, for matching them
// later; anyone else is kept by the name the comment opens with.
func notionMigrationBundleWriters(
	app core.App, workspaceID, bundle string, comments []notionProviderComment, members map[string]string,
) (map[string]string, error) {
	ids := make([]string, 0, len(comments))
	for _, comment := range comments {
		ids = append(ids, comment.ID)
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows := []struct {
		Presented string `db:"presented_id"`
		Writer    string `db:"source_id"`
		Place     string `db:"staging_workspace_id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[shown]].[[presented_id]], [[kept]].[[source_id]], [[source]].[[staging_workspace_id]]
		FROM {{leafen_bundle_import_ids}} AS [[shown]]
		JOIN {{leafen_bundle_import_sources}} AS [[source]] ON [[source]].[[connection_id]]=[[shown]].[[connection_id]]
		JOIN {{leafen_imported_comment_authors}} AS [[kept]] ON [[kept]].[[comment_id]]=[[shown]].[[internal_id]]
		WHERE [[shown]].[[connection_id]]={:connection} AND [[shown]].[[object_kind]]={:kind}
			AND [[shown]].[[presented_id]] IN (SELECT [[value]] FROM json_each({:ids}))
	`).Bind(dbx.Params{"connection": bundle, "kind": notionObjectIdentityComment, "ids": string(encoded)}).All(&rows); err != nil {
		return nil, err
	}
	writers, kept, place := make(map[string]string, len(rows)), []string{}, ""
	for _, row := range rows {
		writers[row.Presented] = importedCommentAuthorByName
		if person, keeps := notionMigrationKeptPersonID(row.Writer); keeps && members[person] == "" {
			writers[row.Presented], place = row.Writer, row.Place
			kept = append(kept, row.Writer)
		}
	}
	return writers, keepNotionMigrationWriterNames(app, workspaceID, place, kept)
}

// keepNotionMigrationWriterNames keeps the names a bundle's place has for the
// writers of its comments where the workspace has none for them: the scan
// names only those in values and who made and changed what.
func keepNotionMigrationWriterNames(app core.App, workspaceID, place string, writers []string) error {
	if len(writers) == 0 {
		return nil
	}
	here, err := keptImportedPeople(app, workspaceID, writers)
	if err != nil {
		return err
	}
	named := map[string]bool{}
	for _, person := range here {
		named[person.ID] = person.Name != ""
	}
	there, err := keptImportedPeople(app, place, writers)
	if err != nil {
		return err
	}
	people := []notionMigrationPerson{}
	for _, person := range there {
		if id, keeps := notionMigrationKeptPersonID(person.ID); keeps && !named[person.ID] {
			people = append(people, notionMigrationPerson{ID: id, Name: person.Name, Email: person.Email, Type: person.Kind})
		}
	}
	return keepNotionImportedPeople(app, workspaceID, people, nil)
}

// notionMigrationPagesOwnThreads is how many pages a migration brought two
// or more comments left on the page itself to, each a thread of its own
// (above), which the report names.
func notionMigrationPagesOwnThreads(app core.App, migrationID string) (int, error) {
	pages := 0
	err := app.DB().NewQuery(`
		SELECT COUNT(*) FROM (
			SELECT 1 FROM {{leafen_notion_migration_ledger}} AS [[ledger]]
			JOIN {{leafen_comments}} AS [[comment]] ON [[comment]].[[id]]=[[ledger]].[[native_id]]
			WHERE [[ledger]].[[migration_id]]={:migrationId} AND [[ledger]].[[kind]]={:kind}
				AND [[comment]].[[parent_id]]='' AND [[comment]].[[block_id]]=''
			GROUP BY [[comment]].[[target_kind]],[[comment]].[[target_id]] HAVING COUNT(*)>1)
	`).Bind(dbx.Params{"migrationId": migrationID, "kind": notionMigrationLedgerComment}).Row(&pages)
	return pages, err
}
