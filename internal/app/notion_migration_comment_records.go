package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A migration's Notion comments, written as Leafen comments: each marked with
// who wrote it in Notion and when, each kept in the migration's ledger so a
// run again doesn't move it twice.

// createNotionMigrationComments writes one page's or block's Notion comments,
// each thread in the order it was written (which thread each goes in:
// notion_migration_comment_threads.go). A comment the migration moved
// before — by an earlier run, or this one before a restart — isn't moved
// again, even if it was deleted in Leafen since; the ledger keeps each.
// bundle is the connection of a tool's bundle the comments come from, empty
// for Notion; words are the discussions on words of the page a block's
// comments stand in (notion_migration_comment_quotes.go), nil for a page's.
func createNotionMigrationComments(
	app core.App, job storedJob, migrationID, pageID, blockID string, row bool, comments []notionProviderComment, people func(string) string,
	members map[string]string, bundle string, words notionMigrationPageDiscussions,
) (int, error) {
	sort.SliceStable(comments, func(i, j int) bool { return comments[i].CreatedTime < comments[j].CreatedTime })
	comments, keys, err := notionMigrationCommentThreads(app, blockID, bundle, comments)
	if err != nil {
		return 0, err
	}
	moved, err := notionMigrationMovedComments(app, migrationID, comments)
	if err != nil {
		return 0, err
	}
	writers := map[string]string{}
	if bundle != "" {
		if writers, err = notionMigrationBundleWriters(app, job.WorkspaceID, bundle, comments, members); err != nil {
			return 0, err
		}
	}
	threads, started, created := map[string]string{}, map[string]bool{}, 0
	location := personLocation(app, job.Owner)
	language, _ := serverTextLanguage(app, job.Owner, nil) // dropped read: words only; unread, they take the default language
	resolver := &notionImportReferenceResolver{app: app, jobID: job.ID, resolved: map[string]string{}}
	authorize := func(txApp core.App) (commentAuthorization, error) {
		return authorizeCommentPage(txApp, job.Owner, pageID, permissionWorkspaceWrite, "")
	}
	if row {
		authorize = func(txApp core.App) (commentAuthorization, error) {
			authorization, _, err := authorizeDatabaseRowCommentTarget(txApp, job.Owner, pageID, permissionWorkspaceWrite)
			return authorization, err
		}
	}
	for _, comment := range comments {
		thread := keys[comment.ID]
		root := !started[thread]
		started[thread] = true
		if native, done := moved[comment.ID]; done {
			if bundle == "" {
				if err := nameNotionMigrationMovedComment(app, native, notionMigrationCommentText(comment, people, "", location, language)); err != nil {
					return created, err
				}
			}
			// A thread whose first comment is still in Leafen goes on under it.
			if root {
				var present int
				if err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_comments}} WHERE [[id]]={:id}`).
					Bind(dbx.Params{"id": native}).Row(&present); err != nil {
					return created, err
				}
				if present > 0 {
					threads[thread] = native
					if blockID != "" {
						markNotionMigrationMovedThread(app, job, pageID, native, comment, words, authorize)
					}
				}
			}
			continue
		}
		// A bundle's comment says who wrote it in its tool already, in its
		// first line; the source's Leafen author is whoever imported it.
		first := ""
		if bundle == "" {
			first = notionMigrationCommentText(comment, people, "", location, language)
		}
		spans, err := notionMigrationCommentSpans(resolver, members, first, comment.RichText)
		if err != nil {
			return created, err
		}
		// The body as a comment's own: its text runs under "rich" (2026-10-13:
		// a list of runs, which nothing reads, showed every moved comment
		// empty), each with its formatting (notion_migration_comment_spans.go).
		parts := map[string]any{"rich": spans}
		digest := sha256.Sum256([]byte("notion-migration-comment\x00" + migrationID + "\x00" + comment.ID))
		id := notionMigrationCommentIDPrefix + hex.EncodeToString(digest[:12])
		input := commentCreateInput{ID: id, RequestID: id, ParentID: threads[thread]}
		// A thread's first comment stands on its block, and names the words
		// it was left on there; its replies follow it.
		anchored := false
		if input.ParentID == "" {
			input.BlockID = blockID
			if place, anchor := notionMigrationThreadWords(app, job.ID, pageID, comment.Parent.BlockID,
				words[canonicalNotionID(comment.DiscussionID)]); place != "" && blockID != "" {
				input.BlockID, anchored = place, true
				for key, value := range anchor {
					parts[key] = value
				}
			}
		}
		if input.Body, err = json.Marshal(parts); err != nil {
			return created, err
		}
		var made int
		if err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_comments}} WHERE [[id]]={:id}`).
			Bind(dbx.Params{"id": id}).Row(&made); err != nil {
			return created, err
		}
		response := commentMutationResponse{}
		switch {
		case made > 0:
			// One made before the ledger could keep it is kept now, not made
			// again.
		case row:
			authorization, authErr := authorize(app)
			if authErr != nil {
				return created, authErr
			}
			response, err = createCommentRecordForTarget(app, job.Owner, authorization.Target, input, authorize)
		default:
			response, err = createCommentRecord(app, job.Owner, pageID, input)
		}
		if err != nil {
			return created, err
		}
		if anchored && made == 0 && !response.Duplicate {
			markNotionMigrationCommentWords(app, job.Owner, response.Comment, authorize)
		}
		if made == 0 && !response.Duplicate {
			if err := keepNotionMigrationCommentTime(app, id, comment.CreatedTime); err != nil {
				return created, err
			}
			writer := importedCommentAuthorByName
			if bundle != "" {
				// None for one the person bringing the bundle wrote.
				writer = writers[comment.ID]
			}
			if err := keepWorkspaceImportCommentAuthor(app, workspaceImportStagedComment{ID: id, KeptAuthor: writer}); err != nil {
				return created, err
			}
		}
		if _, err := app.DB().NewQuery(`
			INSERT OR IGNORE INTO {{leafen_notion_migration_ledger}}
				([[migration_id]],[[workspace_id]],[[source_id]],[[kind]],[[native_id]])
			VALUES ({:migrationId},{:workspaceId},{:sourceId},{:kind},{:nativeId})
		`).Bind(dbx.Params{
			"migrationId": migrationID, "workspaceId": job.WorkspaceID, "sourceId": comment.ID,
			"kind": notionMigrationLedgerComment, "nativeId": id,
		}).Execute(); err != nil {
			return created, err
		}
		if threads[thread] == "" {
			threads[thread] = id
		}
		created++
	}
	return created, nil
}

// keepNotionMigrationCommentTime gives a moved comment the time it was
// written where it comes from, as the migration keeps when its pages, blocks
// and rows were made: its discussion reads at the times and in the order it
// was held, its first line still naming who wrote it there (2026-12-09: a
// Leafen file's comments, moved into a workspace that has pages, read as
// written at the move). A time that doesn't read, or one yet to come, leaves
// the comment as made.
func keepNotionMigrationCommentTime(app core.App, id, written string) error {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05.000Z"} {
		parsed, err := time.Parse(layout, strings.TrimSpace(written))
		if err != nil {
			continue
		}
		if parsed.After(time.Now()) {
			return nil
		}
		_, err = app.DB().NewQuery(`UPDATE {{leafen_comments}} SET [[created_at]]={:at} WHERE [[id]]={:id}`).
			Bind(dbx.Params{"at": parsed.UTC().Format(time.RFC3339Nano), "id": id}).Execute()
		return err
	}
	return nil
}

// notionMigrationMovedComments finds which of a page's comments the
// migration moved before, and what each became.
func notionMigrationMovedComments(app core.App, migrationID string, comments []notionProviderComment) (map[string]string, error) {
	ids := make([]string, 0, len(comments))
	for _, comment := range comments {
		ids = append(ids, comment.ID)
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows := []struct {
		SourceID string `db:"source_id"`
		NativeID string `db:"native_id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[source_id]],[[native_id]] FROM {{leafen_notion_migration_ledger}}
		WHERE [[migration_id]]={:migrationId} AND [[kind]]={:kind}
			AND [[source_id]] IN (SELECT [[value]] FROM json_each({:ids}))
	`).Bind(dbx.Params{"migrationId": migrationID, "kind": notionMigrationLedgerComment, "ids": string(encoded)}).All(&rows); err != nil {
		return nil, err
	}
	moved := make(map[string]string, len(rows))
	for _, row := range rows {
		moved[row.SourceID] = row.NativeID
	}
	return moved, nil
}

// notionMigrationCommentText marks a comment with who wrote it in Notion
// and when, since its Leafen author is the person who moved it.
func notionMigrationCommentText(comment notionProviderComment, people func(string) string, text string, location *time.Location, language string) string {
	author := people(comment.CreatedBy.ID)
	if author == "" && comment.CreatedBy.Name != nil {
		author = *comment.CreatedBy.Name
	}
	if author == "" {
		author = comment.DisplayName.ResolvedName
	}
	if author == "" && comment.CreatedBy.ID != "" {
		// Someone without a name goes by the code their values show them by.
		author = notionUserPlaceholder(language, notionMigrationKeptID(comment.CreatedBy.ID))
	}
	if author == "" {
		author = notionMigrationCommentUnnamed
	}
	return commentAuthorLine(author, comment.CreatedTime, location) + "\n" + text
}

// notionMigrationCommentUnnamed begins the first line of a comment whose
// writer Notion says nothing of, their ID neither.
const notionMigrationCommentUnnamed = "Notion"

// nameNotionMigrationMovedComment gives a comment moved before the first line
// a move gives it now, when it still opens with no one's name: an earlier
// version named someone without a name so, and not by the code the pages show
// them by. One changed since, or named, stays as it is.
func nameNotionMigrationMovedComment(app core.App, commentID, first string) error {
	first = strings.TrimSuffix(first, "\n")
	author, when, found := strings.Cut(first, commentAuthorLineBetween)
	if !found || author == notionMigrationCommentUnnamed {
		return nil
	}
	_, err := app.DB().NewQuery(`
		UPDATE {{leafen_comments}} SET [[revision]]=[[revision]]+1,
			[[body_json]]=json_set([[body_json]], '$.rich[0].text', {:first} || substr(json_extract([[body_json]], '$.rich[0].text'), length({:unnamed})+1))
		WHERE [[id]]={:id} AND json_valid([[body_json]]) AND substr(json_extract([[body_json]], '$.rich[0].text'), 1, length({:unnamed})+1)={:unnamed} || char(10)
	`).Bind(dbx.Params{
		"id": commentID, "first": first, "unnamed": notionMigrationCommentUnnamed + commentAuthorLineBetween + when,
	}).Execute()
	return err
}

// commentAuthorLine names who wrote a comment outside Leafen — in Notion, in
// another tool — and when, to the minute on the clock of whoever moved it in
// (person_clock.go).
func commentAuthorLine(author, written string, location *time.Location) string {
	when := written
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05.000Z"} {
		if parsed, err := time.Parse(layout, written); err == nil {
			when = personClockText(parsed, location)
			break
		}
	}
	return author + commentAuthorLineBetween + when
}

// commentAuthorLineBetween stands between the name and the time of that line.
const commentAuthorLineBetween = " · "

// notionMigrationCommentIDPrefix begins the ID a migration gives a comment.
const notionMigrationCommentIDPrefix = "notion-"
