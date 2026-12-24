package v3

import (
	"context"
	"database/sql"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Labels on files, as Google's Drive API has them: listLabels and
// modifyLabels, and labelInfo on a file's resource for the labels asked for
// (includeLabels). Who changes them edits the file and may apply the label;
// who sees them sees the file and may see the label.

// labelsOnFile is how many labels a file carries at most.
const labelsOnFile = 150

// valuesOf are a field's new values as they are kept, or why they can't be.
// A person is named as the people the drive suggests are (namedPerson), or by
// the account the field holds on the file already: whoever it holds stays
// while others are added, though the one changing it doesn't find them.
func (api *API) valuesOf(ctx context.Context, person member, item, label string, field *labelField, wanted labelFieldModificationWire) ([]any, error) {
	given := map[string][]string{"text": wanted.Text, "integer": wanted.Integer, "date": wanted.Date, "selection": wanted.Selection, "user": wanted.User}
	for kind, values := range given {
		if kind != field.Kind && len(values) > 0 {
			return nil, invalid("The field " + field.Name + " doesn't take " + kind + " values.")
		}
	}
	if wanted.Unset {
		return nil, nil
	}
	values := given[field.Kind]
	if most := max(field.Most, 1); len(values) > most {
		return nil, invalid("The field " + field.Name + " takes at most " + itoa(most) + " values.")
	}
	kept := make([]any, 0, len(values))
	for _, value := range values {
		switch field.Kind {
		case "text":
			if utf8.RuneCountInString(value) > labelText {
				return nil, invalid("A text value holds at most " + itoa(labelText) + " characters.")
			}
			if strings.TrimSpace(value) != "" {
				kept = append(kept, value)
			}
		case "integer":
			number, err := strconv.ParseInt(value, 10, 64)
			if err != nil || number > 1<<53 || number < -1<<53 {
				return nil, invalid("Not a whole number: " + value)
			}
			kept = append(kept, number)
		case "date":
			day, err := time.Parse(time.DateOnly, value)
			if err != nil {
				return nil, invalid("Not a date (YYYY-MM-DD): " + value)
			}
			kept = append(kept, day.Format(time.DateOnly))
		case "selection":
			choice := field.choice(value)
			if choice == nil || choice.State == "DISABLED" && !choice.ShowInApply {
				return nil, invalid("No such option: " + value)
			}
			if !slices.Contains(kept, any(value)) {
				kept = append(kept, value)
			}
		case "user":
			id, found, err := api.namedPerson(ctx, person, value)
			if err == nil && !found {
				id = value
				err = api.store.DB().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM file_label_values WHERE file_id = ? AND label_id = ? AND field_id = ? AND value = ?)`,
					item, label, field.ID, value).Scan(&found)
			}
			if err != nil {
				return nil, err
			}
			if !found {
				return nil, about(invalid("No such person: "+value), value)
			}
			if !slices.Contains(kept, any(id)) {
				kept = append(kept, id)
			}
		}
	}
	return kept, nil
}

// modifyLabels answers files.modifyLabels: all the changes, or none.
func (api *API) modifyLabels(response http.ResponseWriter, request *http.Request, person member) {
	var wanted modifyLabelsRequestWire
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	ctx, id := request.Context(), request.PathValue("fileId")
	item, _, err := api.find(ctx, api.store.DB(), person, id, "writer")
	if !api.answerFind(response, id, err) {
		return
	}
	if item.MimeType == FolderType || item.isShortcut() {
		writeInvalid(response, "Labels go on files, not on folders or shortcuts.")
		return
	}
	// What a change needs of the server's accounts is read before the write.
	type step struct {
		label  *label
		remove bool
		values map[string][]any
	}
	steps := make([]step, 0, len(wanted.Changes))
	for _, change := range wanted.Changes {
		one, err := api.loadLabel(ctx, api.store.DB(), person, change.ID)
		if err == nil && (one.role == "" || !one.InDrive || !one.Published.Valid) {
			err = errNotFound
		}
		if !answerLabel(response, err) {
			return
		}
		if !one.applies() && !(change.Remove && one.removes()) {
			writeForbidden(response, "labelMutationForbidden", "You may not apply the label "+one.body.Title+".")
			return
		}
		next := step{label: one, remove: change.Remove, values: map[string][]any{}}
		for _, field := range change.Fields {
			found := one.body.field(field.ID)
			if found == nil || found.State == "UNPUBLISHED_DRAFT" {
				writeInvalid(response, "No such field: "+field.ID)
				return
			}
			if next.values[field.ID], err = api.valuesOf(ctx, person, item.ID, one.ID, found, field); err != nil {
				writeFailure(response, err)
				return
			}
		}
		steps = append(steps, next)
	}
	now := Now()
	err = api.labelWrite(ctx, func(ctx context.Context, tx *sql.Tx) error {
		changes := []any{}
		for _, each := range steps {
			if err := heldByRule(ctx, tx, item, each.label, each.remove, each.values); err != nil {
				return err
			}
			types, err := applyLabel(ctx, tx, person, item, each.label, each.remove, each.values, now)
			if err != nil {
				return err
			}
			if len(types) > 0 {
				changes = append(changes, map[string]any{"label": "labels/" + each.label.ID, "title": each.label.body.Title, "types": types})
			}
		}
		if len(changes) == 0 {
			return nil
		}
		if err := api.record(ctx, tx, person, item, "appliedLabelChange", map[string]any{"changes": changes}); err != nil {
			return err
		}
		return noteChange(ctx, tx, item.ID)
	})
	if err != nil {
		writeFailure(response, err)
		return
	}
	ids := make([]string, 0, len(steps))
	for _, each := range steps {
		if !each.remove {
			ids = append(ids, each.label.ID)
		}
	}
	carried, err := api.labelsOn(ctx, person, []string{item.ID}, ids)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	writeFields(response, "*", modifyLabelsResponseWire{Kind: "drive#modifyLabelsResponse", ModifiedLabels: labelsOrNone(carried[item.ID])})
}

// applyLabel puts a label on a file with the values given, or takes it off,
// and names what that did as the Activity API does.
func applyLabel(ctx context.Context, tx *sql.Tx, person member, item *file, one *label, remove bool, values map[string][]any, now string) ([]string, error) {
	if remove {
		gone, err := tx.ExecContext(ctx, `DELETE FROM file_labels WHERE file_id = ? AND label_id = ?`, item.ID, one.ID)
		if err != nil {
			return nil, err
		}
		if count, _ := gone.RowsAffected(); count == 0 {
			return nil, nil
		}
		return []string{"LABEL_REMOVED"}, nil
	}
	made, err := tx.ExecContext(ctx, `INSERT INTO file_labels (file_id, label_id, applied_by, applied_time) VALUES (?, ?, ?, ?) ON CONFLICT DO NOTHING`,
		item.ID, one.ID, person.UserID, now)
	if err != nil {
		return nil, err
	}
	var types []string
	if count, _ := made.RowsAffected(); count > 0 {
		types = append(types, "LABEL_ADDED")
		// A rule that puts it on is nobody's use of it.
		if person.UserID != "" {
			if _, err := tx.ExecContext(ctx, `INSERT INTO label_uses (user_id, label_id, time) VALUES (?, ?, ?)
				ON CONFLICT DO UPDATE SET time = excluded.time`, person.UserID, one.ID, now); err != nil {
				return nil, err
			}
		}
		var carried int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM file_labels WHERE file_id = ?`, item.ID).Scan(&carried); err != nil {
			return nil, err
		}
		if carried > labelsOnFile {
			return nil, invalid("A file carries at most " + itoa(labelsOnFile) + " labels.")
		}
	}
	for field, given := range values {
		if _, err := tx.ExecContext(ctx, `DELETE FROM file_label_values WHERE file_id = ? AND label_id = ? AND field_id = ?`, item.ID, one.ID, field); err != nil {
			return nil, err
		}
		for at, value := range given {
			if _, err := tx.ExecContext(ctx, `INSERT INTO file_label_values (file_id, label_id, field_id, seq, value) VALUES (?, ?, ?, ?, ?)`,
				item.ID, one.ID, field, at, value); err != nil {
				return nil, err
			}
		}
	}
	if len(values) > 0 {
		types = append(types, "LABEL_FIELD_VALUE_CHANGED")
	}
	return types, nil
}

// labelsOrNone is a list of labels, empty where there are none.
func labelsOrNone(list []*fileLabelWire) []*fileLabelWire {
	if list == nil {
		return []*fileLabelWire{}
	}
	return list
}

// labelsOn are the labels the files carry that the person may see, each as
// the API's Label, by file; only those named, when some are.
func (api *API) labelsOn(ctx context.Context, person member, files, only []string) (map[string][]*fileLabelWire, error) {
	db := api.store.DB()
	who, err := api.labelWho(ctx, person)
	if err != nil {
		return nil, err
	}
	condition, args := "", append(who, listed(files))
	if only != nil {
		condition, args = " AND a.label_id IN (SELECT value FROM json_each(?4))", append(args, listed(only))
	}
	seen := `EXISTS (SELECT 1 FROM label_permissions p WHERE p.label_id = a.label_id AND (p.type = 'user' AND p.principal = ?1
		OR p.type <> 'user' AND p.principal IN (SELECT value FROM json_each(?2))))`
	rows, err := db.QueryContext(ctx, `SELECT a.file_id, a.label_id, a.applied_by IS NULL, l.published_revision, v.field_id, v.value, COALESCE(m.display_name, ''), COALESCE(m.email_address, ''), r.body
		FROM file_labels a JOIN labels l ON l.id = a.label_id JOIN label_revisions r ON r.id = l.published_revision
		LEFT JOIN file_label_values v ON v.file_id = a.file_id AND v.label_id = a.label_id LEFT JOIN members m ON m.user_id = v.value
		WHERE a.file_id IN (SELECT value FROM json_each(?3)) AND l.in_drive = 1 AND `+seen+condition+` ORDER BY a.file_id, l.rank, a.label_id, v.field_id, v.seq`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	carried := map[string][]*fileLabelWire{}
	bodies := map[string]*labelBody{}
	var last *fileLabelWire
	lastFile := ""
	for rows.Next() {
		var fileID, labelID, revision, name, email, text string
		var field sql.NullString
		var value any
		var unasked bool
		if err := rows.Scan(&fileID, &labelID, &unasked, &revision, &field, &value, &name, &email, &text); err != nil {
			return nil, err
		}
		if bodies[labelID] == nil {
			if bodies[labelID], err = readLabelBody(text); err != nil {
				return nil, err
			}
		}
		if last == nil || last.ID != labelID || lastFile != fileID {
			// Leafen's leafenByDefault: put there by the organization's default classification, by no one's hand.
			last = &fileLabelWire{Kind: "drive#label", ID: labelID, RevisionID: revision, Fields: map[string]*fileLabelFieldWire{}, LeafenByDefault: unasked}
			lastFile = fileID
			carried[fileID] = append(carried[fileID], last)
		}
		of := bodies[labelID].field(field.String)
		if of == nil {
			continue
		}
		one := last.Fields[of.ID]
		if one == nil {
			one = &fileLabelFieldWire{Kind: "drive#labelField", ID: of.ID, ValueType: labelValueTypes[of.Kind]}
			last.Fields[of.ID] = one
		}
		switch of.Kind {
		case "text":
			one.Text = append(one.Text, asText(value))
		case "integer":
			one.Integer = append(one.Integer, asText(value))
		case "date":
			one.DateString = append(one.DateString, asText(value))
		case "selection":
			one.Selection = append(one.Selection, asText(value))
		case "user":
			one.User = append(one.User, user(asText(value), name, email, person))
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return carried, api.nameLabelPeople(ctx, person, carried)
}

// nameLabelPeople names those the labels' person fields hold who haven't
// opened the drive yet, as the directory shows them to the person: anyone
// the drive suggests may be held, whether or not they have opened it.
func (api *API) nameLabelPeople(ctx context.Context, person member, carried map[string][]*fileLabelWire) error {
	unnamed := map[string][]*driveUserWire{}
	for _, labels := range carried {
		for _, one := range labels {
			for _, field := range one.Fields {
				for at := range field.User {
					if held := &field.User[at]; held.DisplayName == "" && held.EmailAddress == "" {
						unnamed[held.PermissionID] = append(unnamed[held.PermissionID], held)
					}
				}
			}
		}
	}
	if len(unnamed) == 0 {
		return nil
	}
	sight, err := api.directory.Visible(ctx, person.UserID)
	if err != nil {
		return err
	}
	found, err := sight.ByID(ctx, slices.Collect(maps.Keys(unnamed))...)
	for id, held := range unnamed {
		for _, one := range held {
			one.DisplayName, one.EmailAddress = found[id].Name, found[id].Email
		}
	}
	return err
}

// labelValueTypes are a kind's name in the Drive API's LabelField, whose
// field of the same name holds its values.
var labelValueTypes = map[string]string{"text": "text", "integer": "integer", "date": "dateString", "selection": "selection", "user": "user"}

func asText(value any) string {
	switch kept := value.(type) {
	case int64:
		return strconv.FormatInt(kept, 10)
	case string:
		return kept
	case []byte:
		return string(kept)
	}
	return ""
}

// fileLabels answers files.listLabels.
func (api *API) fileLabels(response http.ResponseWriter, request *http.Request, person member) {
	id := request.PathValue("fileId")
	_, _, err := api.find(request.Context(), api.store.DB(), person, id, "reader")
	if !api.answerFind(response, id, err) {
		return
	}
	carried, err := api.labelsOn(request.Context(), person, []string{id}, nil)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	writeFields(response, "*", labelListWire{Kind: "drive#labelList", Labels: labelsOrNone(carried[id])})
}

// addLabels writes labelInfo on the resources of files, for the labels a
// request names in includeLabels (comma-separated IDs; "*", Leafen's, all).
func (api *API) addLabels(ctx context.Context, person member, include string, resources []*fileWire) error {
	if include == "" || len(resources) == 0 {
		return nil
	}
	var only []string
	if include != "*" {
		for _, id := range strings.Split(include, ",") {
			only = append(only, strings.TrimSpace(id))
		}
	}
	files := make([]string, 0, len(resources))
	for _, resource := range resources {
		files = append(files, resource.ID)
	}
	carried, err := api.labelsOn(ctx, person, files, only)
	if err != nil {
		return err
	}
	for at, resource := range resources {
		if labels := carried[files[at]]; len(labels) > 0 {
			resource.LabelInfo = &fileLabelInfoWire{Labels: labels}
		}
	}
	return nil
}

// copyLabels puts on a copy what its original carries of the labels that go
// with copies (copyMode): always, or where the person may apply them.
func (api *API) copyLabels(ctx context.Context, tx *sql.Tx, person member, from, to, now string) error {
	who, err := api.labelWho(ctx, person)
	if err != nil {
		return err
	}
	// Over those the organization puts on new files (classify), whose values the copied file's take the place
	// of.
	if _, err := tx.ExecContext(ctx, `INSERT INTO file_labels (file_id, label_id, applied_by, applied_time)
		SELECT ?4, a.label_id, ?1, ?5 FROM file_labels a JOIN labels l ON l.id = a.label_id
		WHERE a.file_id = ?3 AND l.state = 'PUBLISHED' AND l.in_drive = 1 AND (l.copy_mode = 'ALWAYS_COPY' OR l.copy_mode = 'COPY_APPLIABLE' AND EXISTS (
			SELECT 1 FROM label_permissions p WHERE p.label_id = l.id AND p.role <> 'READER' AND (p.type = 'user' AND p.principal = ?1
				OR p.type <> 'user' AND p.principal IN (SELECT value FROM json_each(?2)))))
		ON CONFLICT (file_id, label_id) DO UPDATE SET applied_by = excluded.applied_by, applied_time = excluded.applied_time`,
		append(who, from, to, now)...); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM file_label_values WHERE file_id = ? AND label_id IN (
		SELECT label_id FROM file_labels WHERE file_id = ? AND applied_by IS NOT NULL)`, to, to); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO file_label_values (file_id, label_id, field_id, seq, value)
		SELECT ?2, v.label_id, v.field_id, v.seq, v.value FROM file_label_values v
		WHERE v.file_id = ?1 AND EXISTS (SELECT 1 FROM file_labels a WHERE a.file_id = ?2 AND a.label_id = v.label_id AND a.applied_by IS NOT NULL)`, from, to)
	return err
}
