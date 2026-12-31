package app

import (
	"encoding/hex"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A Leafen archive's lines name people by ID alone: who made and last changed
// a page, a database page or a block, who wrote a comment, who reacted, whom
// a mention, a person value, a button or a filter names. An ID says who that
// is only on this server. So the first line that names each person adds
// keptPeople, who they are:
//
//   - an account of this server, by name. Restored on another server, the
//     archive reads by that name wherever it names them, and what they wrote
//     and made is no one else's there (workspace_import_archive_writers.go);
//     a comment read as written by whoever restored it. Their email stays
//     here: a file is handed on, and says no more of them than the pages in
//     it do. An app's account is named as such (kind);
//   - a person the workspace keeps by name — one a move didn't pair
//     (leafen-user:<their ID>), and a Notion person or integration a migration
//     matched to no member (notion-user:<their Notion ID>) — with what the
//     workspace keeps of them: their name, their email where the person
//     exporting reads other people's emails, and whether a Notion one was an
//     integration. A people value and a mention carry what was kept of them;
//     the rest name them by ID alone. Restoring the archive anywhere keeps
//     them by that name (workspace_import_archive_kept_names.go), as the
//     workspace did (2026-12-11: someone who only made pages came back with no
//     name, and restored pages read as made by whoever restored them).
//
// Someone only a page's text names is on no line but its text document's,
// which holds its document and nothing else. A line waits until the next one
// that isn't a text document, and names those the documents after it name
// first: a text document's place among the lines says nothing.

// workspaceArchiveKeptPeopleKey is the field a line names them in.
const workspaceArchiveKeptPeopleKey = "keptPeople"

// workspaceExportNamedWindow is how much of a text document's hexadecimal is
// looked through at a time.
const workspaceExportNamedWindow = 64 << 10

// workspaceExportKeptPeople names, once each, the people the archive's lines
// name.
type workspaceExportKeptPeople struct {
	app         core.App
	workspaceID string
	emails      func(string) bool
	named       map[string]bool
	// accounts finds this server's accounts in what a line says; shown are
	// those named to the person exporting wherever their ID stands, and member
	// says that person is one of the workspace's, who is told who made its
	// pages too (saysWho).
	accounts *workspaceMoveNamed
	shown    map[string]bool
	member   bool
	// waiting is the last line that isn't a text document's, not written yet,
	// and people whom it is to name.
	waiting *workspaceExportInventoryItem
	people  []any
}

func newWorkspaceExportKeptPeople(app core.App, job storedJob) (*workspaceExportKeptPeople, error) {
	kept := &workspaceExportKeptPeople{
		app: app, workspaceID: job.WorkspaceID, named: map[string]bool{},
		// Whose emails the person exporting reads (restricted_member_people.go).
		emails: readerEmails(app, true, job.Owner, job.WorkspaceID, nil),
	}
	accounts := []struct {
		ID   string `db:"id"`
		Name string `db:"name"`
		App  bool   `db:"app"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[user]].[[id]], [[user]].[[name]], ` + integrationAccountSQL("[[user]].[[id]]") + ` AS [[app]]
		FROM {{users}} [[user]] WHERE [[user]].[[name]] != ''`).All(&accounts); err != nil {
		return nil, err
	}
	kept.accounts = &workspaceMoveNamed{accounts: make(map[string]workspaceImportPerson, len(accounts)), found: map[string]bool{}}
	for _, account := range accounts {
		if name := strings.TrimSpace(account.Name); name != "" && len(account.ID) == workspaceMoveAccountIDLength {
			person := workspaceImportPerson{SourceID: account.ID, Name: name}
			if account.App {
				person.Kind = notionMigrationPersonIntegration
			}
			kept.accounts.accounts[account.ID] = person
		}
	}
	// Whoever is told by an ID who someone is (lookupWorkspacePeople): the
	// workspace's owner and members are named to everyone, its guests and those
	// it had, by the name they had then, to a member who isn't restricted. No
	// one else on the server is: an ID anyone typed into a page would name its
	// account to them.
	authorization, err := authorizeWorkspace(app, job.Owner, job.WorkspaceID, permissionWorkspaceRead)
	if err != nil && !isPermissionDenied(err) {
		return nil, err
	}
	kept.shown, kept.member = map[string]bool{job.Owner: true}, err == nil && !authorization.Restricted
	named := []string{`SELECT [[people]].[[user_id]] AS [[id]], '' AS [[name]] FROM (` + workspacePeopleSQL() + `) [[people]]`}
	if kept.member {
		named = append(named,
			workspaceGuestSharesSQL+` SELECT DISTINCT [[account_id]] AS [[id]], '' AS [[name]] FROM [[guest_share]] WHERE [[account_id]] IS NOT NULL`,
			workspaceGuestSharesSQL+` SELECT [[former]].[[id]], [[former]].[[name]] FROM (`+peopleFormerPeopleSQL("")+`) [[former]]`)
	}
	for _, query := range named {
		people := []struct {
			ID   string `db:"id"`
			Name string `db:"name"`
		}{}
		if err := app.DB().NewQuery(query).Bind(dbx.Params{"workspaceId": job.WorkspaceID}).All(&people); err != nil {
			return nil, err
		}
		for _, person := range people {
			kept.shown[person.ID] = true
			if account, known := kept.accounts.accounts[person.ID]; known && strings.TrimSpace(person.Name) != "" {
				account.Name = strings.TrimSpace(person.Name)
				kept.accounts.accounts[person.ID] = account
			}
		}
	}
	return kept, nil
}

// write writes a line, a text document's as it comes and another once the
// next such one comes, naming the people it and the documents after it name
// first.
func (kept *workspaceExportKeptPeople) write(item workspaceExportInventoryItem, line func(workspaceExportInventoryItem) error) error {
	if item.Kind == workspaceExportItemYgo {
		if err := kept.name(item); err != nil {
			return err
		}
		return line(item)
	}
	if err := kept.end(line); err != nil {
		return err
	}
	kept.waiting = &item
	return kept.name(item)
}

// end writes the line that waits.
func (kept *workspaceExportKeptPeople) end(line func(workspaceExportInventoryItem) error) error {
	if kept.waiting == nil {
		return nil
	}
	item := *kept.waiting
	if len(kept.people) > 0 {
		item.Value[workspaceArchiveKeptPeopleKey] = kept.people
	}
	kept.waiting, kept.people = nil, nil
	return line(item)
}

// name adds the people a line names first to those the waiting line names.
func (kept *workspaceExportKeptPeople) name(item workspaceExportInventoryItem) error {
	kept.nameAccounts(item)
	if item.Kind == workspaceExportItemYgo {
		// Its mentions of someone kept by name carry what was kept of them.
		return nil
	}
	ids := kept.first(item.Value, nil)
	if len(ids) == 0 {
		return nil
	}
	people, err := keptImportedPeople(kept.app, kept.workspaceID, ids)
	if err != nil {
		return err
	}
	for _, person := range people {
		name := strings.TrimSpace(person.Name)
		if name == "" {
			continue
		}
		entry := map[string]any{"id": person.ID, "name": name}
		if email := strings.TrimSpace(person.Email); email != "" && kept.emails(person.ID) {
			entry["email"] = email
		}
		if person.Kind != "" {
			entry["kind"] = person.Kind
		}
		kept.people = append(kept.people, entry)
	}
	return nil
}

// nameAccounts names the accounts of this server a line names first: by ID
// and name, and by no email.
func (kept *workspaceExportKeptPeople) nameAccounts(item workspaceExportInventoryItem) {
	clear(kept.accounts.found)
	if item.Kind == workspaceExportItemYgo {
		for _, field := range []string{"stateHex", "structuralStateHex"} {
			state, _ := item.Value[field].(string)
			for len(state) > 0 {
				window := state[:min(workspaceExportNamedWindow, len(state))]
				state = state[len(window):]
				if said, err := hex.DecodeString(window); err == nil {
					_, _ = kept.accounts.Write(said)
				}
			}
			kept.accounts.end()
		}
	} else {
		kept.lookThrough(item.Value)
	}
	for _, account := range kept.accounts.people() {
		if kept.named[account.SourceID] || !kept.shown[account.SourceID] && !kept.saysWho(item, account.SourceID) {
			continue
		}
		kept.named[account.SourceID] = true
		entry := map[string]any{"id": account.SourceID, "name": account.Name}
		if account.Kind != "" {
			entry["kind"] = account.Kind
		}
		kept.people = append(kept.people, entry)
	}
}

// saysWho says whether a line has the person as a comment's writer or among
// those who reacted, whose names a comment and a reaction tell everyone who
// reads them, or for a member, as who made or last changed what it holds. The
// server writes all of these.
func (kept *workspaceExportKeptPeople) saysWho(item workspaceExportInventoryItem, personID string) bool {
	for _, field := range workspaceImportArchiveWriterFields {
		if writer, _ := item.Value[field].(string); writer == personID && (kept.member || field == "authorId") {
			return true
		}
	}
	reactions, _ := item.Value["reactions"].([]any)
	for _, raw := range reactions {
		if reaction, _ := raw.(map[string]any); reaction != nil && reaction["userId"] == personID {
			return true
		}
	}
	return false
}

// lookThrough looks for accounts in each text a value holds.
func (kept *workspaceExportKeptPeople) lookThrough(value any) {
	switch typed := value.(type) {
	case string:
		if len(typed) >= workspaceMoveAccountIDLength {
			kept.accounts.text(typed)
		}
	case []any:
		for _, item := range typed {
			kept.lookThrough(item)
		}
	case map[string]any:
		for _, item := range typed {
			kept.lookThrough(item)
		}
	}
}

// first gathers the IDs of people kept by name a value names that no line
// before it named.
func (kept *workspaceExportKeptPeople) first(value any, ids []string) []string {
	switch typed := value.(type) {
	case string:
		if validImportedPeopleSourceID(typed) && !kept.named[typed] {
			kept.named[typed] = true
			ids = append(ids, typed)
		}
	case []any:
		for _, item := range typed {
			ids = kept.first(item, ids)
		}
	case map[string]any:
		for _, item := range typed {
			ids = kept.first(item, ids)
		}
	}
	return ids
}
