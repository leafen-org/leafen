package v3

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"

	"leafen.org/leafen/internal/directory"
)

// Default classification: the labels an organization has put on new files by
// themselves, as Google's Data classification has them — a file gets those of
// its owner's unit or groups, or of its shared drive's unit, as it is made
// and as it changes hands, whatever the person may do with the label
// themselves. What a file carries already stays as it is.

// defaultClassification is the setting: "labels", each a label's ID and,
// after a question mark, the options its fields start with, as a query names
// values: "<label>?<field>=<option>&<field>=<option>".
const defaultClassification = "drive_and_docs.default_classification"

// defaultLabel is one label put on new files.
type defaultLabel struct {
	label  string
	values map[string][]string
}

func readDefaultLabel(word string) (defaultLabel, error) {
	id, rest, _ := strings.Cut(word, "?")
	values, err := url.ParseQuery(rest)
	if id == "" || len(id) > 64 || len(word) > 4096 || err != nil {
		return defaultLabel{}, errors.New("not a label with its fields' options")
	}
	return defaultLabel{id, values}, nil
}

func defaultClassificationSetting() directory.Setting {
	return directory.Setting{Type: defaultClassification, Defaults: directory.Values{"labels": []string{}}, Check: func(values directory.Values) error {
		words := values.List("labels")
		if len(words) > labelsMost {
			return directory.Invalid{Why: "Files get at most " + itoa(labelsMost) + " labels by default."}
		}
		seen := map[string]bool{}
		for _, word := range words {
			one, err := readDefaultLabel(word)
			if err != nil || seen[one.label] {
				return directory.Invalid{Why: "Each default label is given once, by its ID."}
			}
			seen[one.label] = true
		}
		return nil
	}}
}

// classify puts the default labels on files that were made or changed hands:
// those of ids, a query of file IDs and its arguments, that aren't folders or
// shortcuts. driveID is the shared drive they are in, or owner whose they are.
func (api *API) classify(ctx context.Context, q querier, driveID, owner, ids string, args ...any) error {
	var values directory.Values
	var err error
	if driveID != "" {
		unit, unitErr := driveUnit(ctx, q, driveID)
		if unitErr != nil {
			return unitErr
		}
		values, err = api.directory.Setting(ctx, unit, defaultClassification)
	} else {
		values, err = api.directory.SettingFor(ctx, owner, defaultClassification)
	}
	if err != nil {
		return err
	}
	for _, word := range values.List("labels") {
		wanted, err := readDefaultLabel(word)
		if err != nil {
			continue
		}
		var text string
		err = q.QueryRowContext(ctx, `SELECT r.body FROM labels l JOIN label_revisions r ON r.id = l.published_revision
			WHERE l.id = ? AND l.state = 'PUBLISHED' AND l.in_drive = 1`, wanted.label).Scan(&text)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		body, err := readLabelBody(text)
		if err != nil {
			return err
		}
		// Marked by this time, the ones put on now are told from those carried before.
		now := Now()
		if _, err := q.ExecContext(ctx, `INSERT INTO file_labels (file_id, label_id, applied_by, applied_time)
			SELECT f.id, ?, NULL, ? FROM files f WHERE f.id IN (`+ids+`) AND f.mime_type NOT IN ('`+FolderType+`', '`+ShortcutType+`')
			ON CONFLICT DO NOTHING`, append([]any{wanted.label, now}, args...)...); err != nil {
			return err
		}
		for _, field := range body.Fields {
			options := slices.DeleteFunc(slices.Clone(wanted.values[field.ID]), func(id string) bool {
				choice := field.choice(id)
				return choice == nil || choice.State != "PUBLISHED"
			})
			if field.Kind != "selection" || field.State != "PUBLISHED" || len(options) == 0 {
				continue
			}
			encoded, err := json.Marshal(options[:min(len(options), max(field.Most, 1))])
			if err != nil {
				return err
			}
			if _, err := q.ExecContext(ctx, `INSERT INTO file_label_values (file_id, label_id, field_id, seq, value)
				SELECT a.file_id, a.label_id, ?, o.key, o.value FROM file_labels a, json_each(?) o
				WHERE a.label_id = ? AND a.applied_by IS NULL AND a.applied_time = ? AND a.file_id IN (`+ids+`) ON CONFLICT DO NOTHING`,
				append([]any{field.ID, string(encoded), wanted.label, now}, args...)...); err != nil {
				return err
			}
		}
	}
	return nil
}

// byDefault are the labels the organization puts on new files anywhere: while
// one is, it isn't changed, disabled or deleted, as in Google's label manager.
func (api *API) byDefault(ctx context.Context) (map[string]bool, error) {
	used := map[string]bool{}
	add := func(values directory.Values) {
		for _, word := range values.List("labels") {
			if one, err := readDefaultLabel(word); err == nil {
				used[one.label] = true
			}
		}
	}
	units, err := api.directory.Settings(ctx)
	if err != nil {
		return nil, err
	}
	for _, set := range units {
		if set.Type == defaultClassification {
			add(set.Value)
		}
	}
	groups, err := api.directory.GroupSettings(ctx)
	if err != nil {
		return nil, err
	}
	for _, set := range groups {
		if set.Type == defaultClassification {
			add(set.Value)
		}
	}
	return used, nil
}

// lock marks the labels that are put on new files.
func (api *API) lock(ctx context.Context, labels ...*label) error {
	used, err := api.byDefault(ctx)
	for _, one := range labels {
		one.locked = used[one.ID]
	}
	return err
}

// refuseInUse refuses changing a label that is put on new files.
func (api *API) refuseInUse(ctx context.Context, id string) error {
	used, err := api.byDefault(ctx)
	if err != nil || !used[id] {
		return err
	}
	return forbidden("labelLocked", "The label is used by default classification; it can be changed once no unit or group uses it.")
}
