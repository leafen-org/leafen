package app

import (
	"encoding/json"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Who wrote a comment an import or a move brought from someone with no
// account here. The comment is the account's of who brought it, and opens
// with its writer's name and time (commentAuthorLine), which an agent or an
// API client doesn't read as its author: told each such comment was its own
// person's, an agent gave one person's words to another (2026-12-22). Nor
// does a person: the comment stood under the name and face of who brought it,
// to everyone in the workspace. The app names the writer over the comment
// (attachCommentWriters), and the tools and the public API in the author's
// place: by the ID the workspace keeps them by where the import kept one
// (imported_comment_authors.go), else by the name the comment opens with.
// Only a comment the server's own records say was brought is read so — a
// person who begins theirs with a name and a time stays its author.

// importedCommentWriter is such a comment's writer; ID is "" for one kept by
// name alone.
type importedCommentWriter struct{ ID, Name string }

// importedCommentWriters are the writers of those of the workspace's comments
// (their bodies by ID) that were brought from someone with no account here.
func importedCommentWriters(app core.App, workspaceID string, bodies map[string]json.RawMessage) (map[string]importedCommentWriter, error) {
	writers := map[string]importedCommentWriter{}
	if len(bodies) == 0 {
		return writers, nil
	}
	ids, moved := make([]string, 0, len(bodies)), false
	for id := range bodies {
		ids = append(ids, id)
		moved = moved || strings.HasPrefix(id, notionMigrationCommentIDPrefix)
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	params := dbx.Params{"ids": string(encoded), "kind": notionMigrationLedgerComment}
	kept := []struct {
		CommentID string `db:"comment_id"`
		SourceID  string `db:"source_id"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[comment_id]], [[source_id]] FROM {{leafen_imported_comment_authors}}
		WHERE [[comment_id]] IN (SELECT [[value]] FROM json_each({:ids}))`).Bind(params).All(&kept); err != nil {
		return nil, err
	}
	sources := make([]string, 0, len(kept))
	for _, one := range kept {
		sources = append(sources, one.SourceID)
	}
	people, err := keptImportedPeople(app, workspaceID, sources)
	if err != nil {
		return nil, err
	}
	names := make(map[string]string, len(people))
	for _, person := range people {
		names[person.ID] = person.Name
	}
	for _, one := range kept {
		writer := importedCommentWriter{ID: one.SourceID, Name: names[one.SourceID]}
		if one.SourceID == importedCommentAuthorByName {
			writer.ID = ""
		}
		if writer.Name == "" {
			writer.Name = commentAuthorLineName(bodies[one.CommentID])
		}
		if writer.ID != "" || writer.Name != "" {
			writers[one.CommentID] = writer
		}
	}
	if !moved {
		return writers, nil
	}
	// Those a migration brought before it kept them there, by its ledger.
	brought := []string{}
	if err := app.DB().NewQuery(`SELECT [[ledger]].[[native_id]] FROM {{leafen_notion_migrations}} AS [[migration]]
		CROSS JOIN {{leafen_notion_migration_ledger}} AS [[ledger]] ON [[ledger]].[[migration_id]] = [[migration]].[[id]]
		WHERE [[ledger]].[[native_id]] IN (SELECT [[value]] FROM json_each({:ids})) AND [[ledger]].[[kind]] = {:kind}`).
		Bind(params).Column(&brought); err != nil {
		return nil, err
	}
	for _, id := range brought {
		if _, known := writers[id]; known {
			continue
		}
		if name := commentAuthorLineName(bodies[id]); name != "" {
			writers[id] = importedCommentWriter{Name: name}
		}
	}
	return writers, nil
}

// attachCommentWriters names on comment records who wrote each that was
// brought from someone with no account here.
func attachCommentWriters(app core.App, records []commentRecord) error {
	byWorkspace := map[string]map[string]json.RawMessage{}
	for _, record := range records {
		bodies := byWorkspace[record.WorkspaceID]
		if bodies == nil {
			bodies = map[string]json.RawMessage{}
			byWorkspace[record.WorkspaceID] = bodies
		}
		bodies[record.ID] = record.Body
	}
	for workspaceID, bodies := range byWorkspace {
		writers, err := importedCommentWriters(app, workspaceID, bodies)
		if err != nil {
			return err
		}
		for index := range records {
			if records[index].WorkspaceID == workspaceID {
				records[index].WriterName = writers[records[index].ID].Name
			}
		}
	}
	return nil
}

// commentAuthorLineName is the name a brought comment opens with
// (commentAuthorLine); "" for one that doesn't, as one changed since.
func commentAuthorLineName(body json.RawMessage) string {
	text := struct {
		Rich []struct {
			Text string `json:"text"`
		} `json:"rich"`
	}{}
	if json.Unmarshal(body, &text) != nil || len(text.Rich) == 0 {
		return ""
	}
	line, _, whole := strings.Cut(text.Rich[0].Text, "\n")
	at := strings.LastIndex(line, commentAuthorLineBetween)
	if !whole || at <= 0 {
		return ""
	}
	return strings.TrimSpace(line[:at])
}

// importedCommentWriterOf is one comment's writer (importedCommentWriters);
// false for a comment that is its account's own.
func importedCommentWriterOf(app core.App, workspaceID, id string, body json.RawMessage) (importedCommentWriter, bool, error) {
	writers, err := importedCommentWriters(app, workspaceID, map[string]json.RawMessage{id: body})
	writer, found := writers[id]
	return writer, found, err
}

// notionCommentAuthor is a comment's author and display name as the public
// API reads them: those of who wrote it, where it was brought from someone
// with no account here; else accountID's, or the name its connection gave it.
func notionCommentAuthor(app core.App, row storedComment, body notionStoredCommentBody, accountID string) (string, notionCommentName, error) {
	if body.Notion != nil && body.Notion.ResolvedName != "" {
		return accountID, notionCommentName{Type: body.Notion.DisplayNameType, ResolvedName: body.Notion.ResolvedName}, nil
	}
	name := notionCommentName{Type: "user"}
	if body.Notion != nil {
		name.Type = body.Notion.DisplayNameType
	}
	writer, brought, err := importedCommentWriterOf(app, row.WorkspaceID, row.ID, json.RawMessage(row.BodyJSON))
	if err != nil {
		return "", name, err
	}
	if brought && writer.ID != "" {
		return writer.ID, notionCommentName{Type: "user", ResolvedName: writer.Name}, nil
	}
	if brought {
		return accountID, notionCommentName{Type: "custom", ResolvedName: writer.Name}, nil
	}
	user, err := app.FindRecordById("users", row.AuthorID)
	if err != nil {
		return "", name, err
	}
	name.ResolvedName = strings.TrimSpace(user.GetString("name"))
	return accountID, name, nil
}
