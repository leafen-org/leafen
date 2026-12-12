package app

import (
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A Leafen archive's lines name the people its workspace keeps by name — a
// person a move didn't pair (leafen-user:<their ID>) and a Notion person or
// integration a migration matched to no member (notion-user:<their Notion
// ID>) — by the ID it keeps them by: who made and last changed a page, a
// database page or a block (keptCreatedBy, keptLastEditedBy), who wrote a
// comment (keptAuthorId), who reacted, and the people values that hold them.
// A people value and a mention carry what was kept of them; the rest name
// them by ID alone. So the first line that names each adds keptPeople, what
// the workspace keeps of them: their name, their email where the person
// exporting reads other people's emails, and whether a Notion one was an
// integration. Restoring the archive anywhere keeps them by that name
// (workspace_import_archive_kept_names.go), as the workspace did (2026-12-11:
// someone who only made pages came back with no name, and restored pages
// read as made by whoever restored them).

// workspaceArchiveKeptPeopleKey is the field a line names them in.
const workspaceArchiveKeptPeopleKey = "keptPeople"

// workspaceExportKeptPeople names, once each, the people kept by name the
// archive's lines name.
type workspaceExportKeptPeople struct {
	app         core.App
	workspaceID string
	emails      func(string) bool
	named       map[string]bool
}

func newWorkspaceExportKeptPeople(app core.App, job storedJob) *workspaceExportKeptPeople {
	return &workspaceExportKeptPeople{
		app: app, workspaceID: job.WorkspaceID, named: map[string]bool{},
		// Whose emails the person exporting reads (restricted_member_people.go).
		emails: readerEmails(app, true, job.Owner, job.WorkspaceID, nil),
	}
}

// name adds to a line what the workspace keeps of the people kept by name it
// names first.
func (kept *workspaceExportKeptPeople) name(item workspaceExportInventoryItem) error {
	if item.Kind == workspaceExportItemYgo {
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
	listed := []any{}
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
		listed = append(listed, entry)
	}
	if len(listed) > 0 {
		item.Value[workspaceArchiveKeptPeopleKey] = listed
	}
	return nil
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
