package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A Leafen file names people by the IDs of the server it was made on. A move
// brings who they are beside it (workspace_import_archive_people.go); the
// file's own lines name them too (keptPeople, workspace_export_kept_people.go).
// Once all its lines are read:
//
//   - someone the file names who has no account here is as one a move didn't
//     pair: a stand-in by their name, wherever the file names them, whom
//     Settings › People › Imported people pairs once they have an account;
//   - whoever wrote a comment, made or last changed a page or a block, or
//     verified a page, and isn't the person importing, is not made them. One with an account here,
//     the file having been made on this server, is named beside the importer
//     as a stand-in is: a file is anyone's to write, so it makes no one here
//     the writer of what it holds. One the file doesn't name, as a file made
//     before its lines did, is a stand-in with no name, and their comment
//     opens with "알 수 없는 사용자" in the importer's language.
//
// Before, all of it was the importer's: a comment someone else had written
// read as theirs, under their name, to everyone in the workspace.

// workspaceImportArchiveWritersTables are, in an import's map, the accounts
// the lines name (named), whoever wrote or made something and isn't in
// people (written), and what one of them with no name is called (unknown).
const workspaceImportArchiveWritersTables = `
	CREATE TABLE IF NOT EXISTS named (source_id TEXT PRIMARY KEY, name TEXT NOT NULL, app INTEGER NOT NULL);
	CREATE TABLE IF NOT EXISTS written (source_id TEXT PRIMARY KEY, name TEXT NOT NULL);
	CREATE TABLE IF NOT EXISTS unknown (name TEXT NOT NULL);
`

// unknownWriterNames is what a comment's first line calls a writer the file
// doesn't name, as the app calls a person it can't name.
var unknownWriterNames = map[string]string{accountLanguageKo: "알 수 없는 사용자", accountLanguageEn: "Unknown user"}

// workspaceImportArchiveWriterFields are the fields of a line that name who
// wrote or made what it holds, or changed it last.
var workspaceImportArchiveWriterFields = []string{"authorId", "createdBy", "lastEditedBy"}

// workspaceImportArchiveNoted gathers, over a turn's lines, the people they
// name.
type workspaceImportArchiveNoted struct {
	// kept are those the file's workspace kept by name, as records of them.
	kept    []map[string]any
	named   []map[string]any
	writers map[string]bool
}

// note takes from a line the people it names, and whoever wrote or made what
// it holds.
func (noted *workspaceImportArchiveNoted) note(value map[string]any) {
	for _, person := range workspaceImportArchiveKeptPeopleOf(value) {
		if id, _ := person["id"].(string); id != "" && !workspaceImportKeptPerson(id) {
			noted.named = append(noted.named, person)
		} else {
			noted.kept = append(noted.kept, person)
		}
	}
	// Another tool's comment says its writer's name itself.
	if author, _ := value["author"].(string); strings.TrimSpace(author) != "" {
		return
	}
	for _, field := range workspaceImportArchiveWriterFields {
		noted.writer(value[field])
	}
	for _, id := range workspaceImportArchiveVerifiers(value) {
		noted.writer(id)
	}
}

func (noted *workspaceImportArchiveNoted) writer(value any) {
	id, _ := value.(string)
	if id == "" || workspaceImportKeptPerson(id) {
		return
	}
	if noted.writers == nil {
		noted.writers = map[string]bool{}
	}
	noted.writers[id] = true
}

// keep keeps in the import's map the people a turn's lines named.
func (noted *workspaceImportArchiveNoted) keep(tx *sql.Tx) error {
	for _, person := range noted.named {
		id, _ := person["id"].(string)
		name, _ := person["displayName"].(string)
		if name = strings.TrimSpace(name); name == "" {
			continue
		}
		if _, err := tx.Exec(`INSERT OR IGNORE INTO named (source_id, name, app) VALUES (?, ?, ?)`, id, name, person["notionUserType"] == "bot"); err != nil {
			return workspaceImportStorageError(err)
		}
	}
	for id := range noted.writers {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO written (source_id, name) VALUES (?, '')`, id); err != nil {
			return workspaceImportStorageError(err)
		}
	}
	return nil
}

// workspaceImportArchiveAccountHere is an account of this server a file names.
type workspaceImportArchiveAccountHere struct {
	ID   string `db:"id"`
	Name string `db:"name"`
	// Shares says the importer is in a workspace with them.
	Shares bool `db:"shares"`
}

// settleWorkspaceImportArchiveWriters says, once every line is read, who the
// people the file names are here, and keeps the names the workspace is to
// read them by.
func settleWorkspaceImportArchiveWriters(app core.App, tx *sql.Tx, workspaceID, importerID string) error {
	named, err := workspaceImportArchiveNamedPeople(tx)
	if err != nil {
		return err
	}
	writers, err := workspaceImportArchiveTexts(tx, `SELECT source_id FROM written ORDER BY source_id`)
	if err != nil {
		return err
	}
	here, err := workspaceImportArchiveAccountsHere(app, importerID, slices.AppendSeq(writers, maps.Keys(named)))
	if err != nil {
		return err
	}
	keep := func(sourceID, name string) error {
		return keepWorkspaceImportArchivePersonName(app, workspaceID, map[string]any{"id": workspaceImportStandInID(sourceID), "displayName": name})
	}
	for _, id := range slices.Sorted(maps.Keys(named)) {
		if _, account := here[id]; account || named[id].Kind != "" || id == importerID {
			continue
		}
		added, err := tx.Exec(`INSERT OR IGNORE INTO people (source_id, target_id, name, email) VALUES (?, '', ?, '')`, id, named[id].Name)
		if err != nil {
			return workspaceImportStorageError(err)
		}
		// One a move brings is who the move says.
		if count, err := added.RowsAffected(); err != nil || count == 0 {
			continue
		}
		if err := keep(id, named[id].Name); err != nil {
			return err
		}
	}
	for _, id := range writers {
		if _, _, known, err := workspaceImportArchivePerson(tx, id); err != nil {
			return err
		} else if known || id == importerID {
			if _, err := tx.Exec(`DELETE FROM written WHERE source_id = ?`, id); err != nil {
				return workspaceImportStorageError(err)
			}
			continue
		}
		name := named[id].Name
		if account := here[id]; name == "" && account.Shares {
			name = strings.TrimSpace(account.Name)
		}
		if _, account := here[id]; name == "" && !account {
			// A value or a mention of them is of the same person: one unknown
			// user, to match to an account once.
			if _, err := tx.Exec(`INSERT OR IGNORE INTO people (source_id, target_id, name, email) VALUES (?, '', '', '')`, id); err != nil {
				return workspaceImportStorageError(err)
			}
		}
		if name == "" {
			continue
		}
		if _, err := tx.Exec(`UPDATE written SET name = ? WHERE source_id = ?`, name, id); err != nil {
			return workspaceImportStorageError(err)
		}
		if err := keep(id, name); err != nil {
			return err
		}
	}
	language, err := serverTextLanguage(app, importerID, nil)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM unknown; INSERT INTO unknown (name) VALUES (?)`, unknownWriterNames[language]); err != nil {
		return workspaceImportStorageError(err)
	}
	return nil
}

// workspaceImportArchiveNamedPeople are the accounts the file's lines name,
// by ID; an app's has a kind.
func workspaceImportArchiveNamedPeople(tx *sql.Tx) (map[string]workspaceImportPerson, error) {
	rows, err := tx.Query(`SELECT source_id, name, app FROM named`)
	if err != nil {
		return nil, workspaceImportStorageError(err)
	}
	defer rows.Close()
	named := map[string]workspaceImportPerson{}
	for rows.Next() {
		person, app := workspaceImportPerson{}, false
		if err := rows.Scan(&person.SourceID, &person.Name, &app); err != nil {
			return nil, workspaceImportStorageError(err)
		}
		if app {
			person.Kind = notionMigrationPersonIntegration
		}
		named[person.SourceID] = person
	}
	if err := rows.Err(); err != nil {
		return nil, workspaceImportStorageError(err)
	}
	return named, nil
}

// workspaceImportArchiveAccountsHere are those of the IDs that are accounts
// of this server.
func workspaceImportArchiveAccountsHere(app core.App, importerID string, ids []string) (map[string]workspaceImportArchiveAccountHere, error) {
	here := map[string]workspaceImportArchiveAccountHere{}
	if len(ids) == 0 {
		return here, nil
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	workspacesOf := func(person string) string {
		return `SELECT [[id]] FROM {{leafen_workspaces}} WHERE [[workspace_owner]] = ` + person + `
			UNION SELECT [[workspace_id]] FROM {{leafen_workspace_memberships}} WHERE [[user_id]] = ` + person
	}
	accounts := []workspaceImportArchiveAccountHere{}
	if err := app.DB().NewQuery(`SELECT [[user]].[[id]], [[user]].[[name]],
			EXISTS (SELECT 1 FROM (` + workspacesOf("[[user]].[[id]]") + `) WHERE [[id]] IN (` + workspacesOf("{:importer}") + `)) AS [[shares]]
		FROM {{users}} [[user]] WHERE [[user]].[[id]] IN (SELECT [[value]] FROM json_each({:ids}))`).
		Bind(dbx.Params{"importer": importerID, "ids": string(encoded)}).All(&accounts); err != nil {
		return nil, err
	}
	for _, account := range accounts {
		here[account.ID] = account
	}
	return here, nil
}

// workspaceImportArchiveWriter is who wrote or made what a line holds is
// here: as workspaceImportArchivePerson, or for one it doesn't know who isn't
// the importer, the stand-in named beside them; false for the importer, and
// for a line that names no one.
func workspaceImportArchiveWriter(db workspaceImportArchiveQueryer, sourceID string) (string, map[string]any, bool, error) {
	person, standIn, known, err := workspaceImportArchivePerson(db, sourceID)
	if err != nil || known || sourceID == "" {
		return person, standIn, known, err
	}
	var name string
	err = db.QueryRow(`SELECT name FROM written WHERE source_id = ?`, sourceID).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return sourceID, nil, false, nil
	}
	if err != nil {
		return "", nil, false, workspaceImportStorageError(err)
	}
	standIn = map[string]any{"displayName": nil, "email": nil}
	if name != "" {
		standIn["displayName"] = name
	}
	return workspaceImportStandInID(sourceID), standIn, true, nil
}

// workspaceImportArchiveUnknownWriter is what a comment's first line calls a
// writer the file doesn't name.
func workspaceImportArchiveUnknownWriter(db workspaceImportArchiveQueryer) (string, error) {
	var name string
	if err := db.QueryRow(`SELECT name FROM unknown LIMIT 1`).Scan(&name); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", workspaceImportStorageError(err)
	}
	if name == "" {
		name = unknownWriterNames[accountLanguageEn]
	}
	return name, nil
}

// workspaceImportArchiveConnectionWrote says whether a connection wrote the
// comment by its own name, which the comment keeps and is read by.
func workspaceImportArchiveConnectionWrote(body json.RawMessage) bool {
	stored := notionStoredCommentBody{}
	return json.Unmarshal(body, &stored) == nil && stored.Notion != nil && stored.Notion.ResolvedName != "" && stored.Notion.DisplayNameType != "user"
}
