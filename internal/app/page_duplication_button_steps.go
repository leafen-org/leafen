package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A button's steps name what they work on by its ID: the database a page is
// added to, the properties it fills, its template and the pages a relation
// takes; the database whose pages a step edits or archives; the form, the
// page or the database it opens. A copy that took one names its copy,
// wherever the button is — on a copied page, in the body of a copied item, a
// template or a page made from one, in blocks copied with a database, or a
// button property of a copied database. What the copy didn't take stays
// named as it was, and the button goes on working on it there. Before, a
// copied page's button named its source's database and properties: pressed,
// it added its page to the source's table, and a form's view, already the
// copy's, was found in no database.
//
// A name is read as an archive's import reads it (workspace_import_archive_
// named.go): by what its field holds, and in any other field — a value set
// into a relation, a filter's — by the ID itself.

// buttonStepNames are the IDs the steps hold, by what each names;
// buttonStepNamed those that may name anything.
type buttonStepNames map[string]map[string]struct{}

// buttonStepCopies are their copies, by the same.
type buttonStepCopies map[string]map[string]string

const buttonStepNamed = "named"

// buttonStepNamedKinds are what an ID is looked up among, first to last, as
// an import looks it up (workspaceImportArchiveNamedKinds).
var buttonStepNamedKinds = []string{"property", "view", "data_source", "page", "row", "template", "block"}

// buttonStepReferenceKind is what a field of a step names, as a database's
// settings name it, with the fields only a step has. A page's may be a row's
// or a database's, by its block (interactiveAutomationOpenTarget).
func buttonStepReferenceKind(field string) string {
	switch field {
	case "templateId":
		return "template"
	case "rowIds":
		return "row"
	case "propertyIds":
		return "property"
	}
	kind := pageDuplicationDatabaseReferenceKind(field)
	if kind == "page" || kind == "block" {
		return buttonStepNamed
	}
	return kind
}

// buttonStepsOf are the steps a block's content or a property's settings
// keep, nil where they keep none.
func buttonStepsOf(record map[string]any) map[string]any {
	for _, key := range []string{buttonBlockStepsKey, buttonPropertyStepsKey} {
		if steps, ok := record[key].(map[string]any); ok {
			return steps
		}
	}
	return nil
}

// collect adds what the steps kept in record name.
func (names buttonStepNames) collect(record map[string]any) {
	if steps := buttonStepsOf(record); steps != nil {
		names.collectWithin("", steps)
	}
}

func (names buttonStepNames) collectWithin(field string, value any) {
	switch typed := value.(type) {
	case string:
		if kind := buttonStepReferenceKind(field); kind != "" && typed != "" {
			names.add(kind, typed)
		}
		if workspaceImportArchiveIDShaped(typed) {
			names.add(buttonStepNamed, typed)
		}
	case []any:
		for _, child := range typed {
			names.collectWithin(field, child)
		}
	case map[string]any:
		for key, child := range typed {
			names.collectWithin(key, child)
		}
	}
}

// collectButtonStepReferences adds what the steps kept in a block's content
// name to what the block names, for a copy that asks whether each is known
// (pageDuplicationReferencesSettled): a database's own properties and
// templates are known with it, which the steps name beside them.
func collectButtonStepReferences(content map[string]any, references *pageDuplicationReferenceSet) {
	names := buttonStepNames{}
	names.collect(content)
	for id := range names["data_source"] {
		references.dataSourceIDs[id] = struct{}{}
	}
	for id := range names["view"] {
		references.viewIDs[id] = struct{}{}
	}
	for _, kind := range []string{buttonStepNamed, "row"} {
		for id := range names[kind] {
			if _, template := names["template"][id]; !template {
				references.pageIDs[id], references.blockIDs[id] = struct{}{}, struct{}{}
			}
		}
	}
}

func (names buttonStepNames) add(kind, id string) {
	if names[kind] == nil {
		names[kind] = map[string]struct{}{}
	}
	names[kind][id] = struct{}{}
}

// copies are the copies the jobs made of what is named, and, for a
// page's copy that a copied body carries or that blocks were copied beside,
// those that copy made (copyJobsBeside).
func (names buttonStepNames) copies(app core.App, jobIDs ...string) (buttonStepCopies, error) {
	copies := buttonStepCopies{}
	if len(names) == 0 {
		return copies, nil
	}
	for _, jobID := range jobIDs {
		beside, err := copyJobsBeside(app, jobID)
		if err != nil {
			return nil, err
		}
		for _, job := range append([]string{jobID}, beside...) {
			if err := names.addCopies(app, job, copies); err != nil {
				return nil, err
			}
		}
		// The page holding a database copied alone isn't copied: it is named as it is.
		if err := leaveDatabaseAloneHolder(app, jobID, copies[buttonStepNamed]); err != nil {
			return nil, err
		}
	}
	return copies, nil
}

func (names buttonStepNames) addCopies(app core.App, jobID string, copies buttonStepCopies) error {
	for kind, ids := range names {
		if copies[kind] == nil {
			copies[kind] = map[string]string{}
		}
		among := []string{kind}
		if kind == buttonStepNamed {
			among = buttonStepNamedKinds
		}
		for _, each := range among {
			found, err := buttonStepCopiesOf(app, jobID, each, referenceIDs(ids))
			if err != nil {
				return err
			}
			for source, target := range found {
				if copies[kind][source] == "" {
					copies[kind][source] = target
				}
			}
		}
	}
	return nil
}

func buttonStepCopiesOf(app core.App, jobID, kind string, ids []string) (map[string]string, error) {
	if kind != "template" {
		return pageDuplicationReferenceMappings(app, jobID, kind, ids)
	}
	return databaseTemplateCopiesOf(app, jobID, ids)
}

// databaseTemplateCopiesOf are the copies a copy job makes of the templates
// among ids, of the databases it copies (copyDatabaseTemplates), which come
// after the blocks and settings that name them.
func databaseTemplateCopiesOf(app core.App, jobID string, ids []string) (map[string]string, error) {
	copies := map[string]string{}
	if len(ids) == 0 {
		return copies, nil
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	taken := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[template]].[[id]] FROM {{leafen_database_templates}} AS [[template]]
		JOIN {{leafen_page_duplication_identity_map}} AS [[source]] ON [[source]].[[job_id]] = {:jobId}
			AND [[source]].[[kind]] = 'data_source' AND [[source]].[[source_id]] = [[template]].[[data_source_id]]
		LEFT JOIN {{leafen_database_toolbar_template_state}} AS [[state]] ON [[state]].[[template_id]] = [[template]].[[id]]
		WHERE [[template]].[[id]] IN (SELECT [[value]] FROM json_each({:ids})) AND COALESCE([[state]].[[deleted_at]], '') = ''
	`).Bind(dbx.Params{"jobId": jobID, "ids": string(encoded)}).Column(&taken); err != nil {
		return nil, err
	}
	for _, id := range taken {
		copies[id] = databaseTemplateCopyID(jobID, id)
	}
	return copies, nil
}

// none is whether nothing the steps name was copied.
func (copies buttonStepCopies) none() bool {
	for _, found := range copies {
		if len(found) > 0 {
			return false
		}
	}
	return true
}

// rewrite points the steps kept in record at the copies.
func (copies buttonStepCopies) rewrite(record map[string]any) {
	if steps := buttonStepsOf(record); steps != nil && !copies.none() {
		copies.rewriteWithin("", steps)
	}
}

func (copies buttonStepCopies) rewriteWithin(field string, value any) any {
	switch typed := value.(type) {
	case string:
		if target := copies[buttonStepReferenceKind(field)][typed]; target != "" {
			return target
		}
		if target := copies[buttonStepNamed][typed]; target != "" && workspaceImportArchiveIDShaped(typed) {
			return target
		}
	case []any:
		for index, child := range typed {
			typed[index] = copies.rewriteWithin(field, child)
		}
	case map[string]any:
		for key, child := range typed {
			typed[key] = copies.rewriteWithin(key, child)
		}
	}
	return value
}

// nameCopiedButtonSteps points the steps the records keep — the contents of
// blocks of the page pageID, or properties' settings, which name no page — at
// the copies a job made of what they name.
func nameCopiedButtonSteps(app core.App, jobID, pageID string, records []map[string]any) error {
	if err := closeCopiedSteps(app, jobID, pageID, records); err != nil {
		return err
	}
	names := buttonStepNames{}
	for _, record := range records {
		names.collect(record)
	}
	copies, err := names.copies(app, jobID)
	if err != nil {
		return err
	}
	for _, record := range records {
		copies.rewrite(record)
	}
	// A step that came in shut names what it works on where it is kept (held_things_copy.go).
	return nameCopiedHeldThings(app, jobID, pageID, records)
}
