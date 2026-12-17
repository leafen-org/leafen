package v3

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
)

// A data protection rule may put labels on what it finds, as Google's rules
// do: an option of a list that takes one. Which value a rule set on which
// file is kept (protection_labels), so that it goes again as the rule stops
// finding, is turned off or asks for another; where two rules ask for two
// options, the one higher in the list stands. A value a rule set isn't
// changed by hand, unless the rule lets people, and then theirs stays.

// labelKey is a list of a label.
type labelKey struct{ label, field string }

// labelSet is an option a rule sets, or set.
type labelSet struct {
	choice, rule string
	free         bool
	order        int
}

// publishedLabel is what a label says as it is published, nil for one that
// is gone, disabled or never published.
func publishedLabel(ctx context.Context, q querier, id string) (*labelBody, error) {
	var text string
	err := q.QueryRowContext(ctx, `SELECT r.body FROM labels l JOIN label_revisions r ON r.id = l.published_revision WHERE l.id = ? AND l.state = 'PUBLISHED'`, id).Scan(&text)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return readLabelBody(text)
}

// labelBy puts on a file what the rules that found something in it and hold
// for it ask, and takes off what a rule set and none asks for any more.
func (api *API) labelBy(ctx context.Context, tx *sql.Tx, rules []*protectionRule, item *file) error {
	set, err := labelsSet(ctx, tx, item.ID)
	if err != nil {
		return err
	}
	labels := slices.ContainsFunc(rules, func(rule *protectionRule) bool { return rule.Action.Type == actionLabel })
	if len(set) == 0 && !labels {
		return nil
	}
	wanted, titles, err := labelsWanted(ctx, tx, rules, item.ID)
	if err != nil {
		return err
	}
	now, changes := Now(), []any{}
	told := func(key labelKey, rule string, types []string) {
		if len(types) == 0 {
			return
		}
		name := ""
		if at := slices.IndexFunc(rules, func(each *protectionRule) bool { return each.ID == rule }); at >= 0 {
			name = rules[at].Name
		}
		changes = append(changes, map[string]any{"label": "labels/" + key.label, "title": titles[key.label], "types": types, "rule": name})
	}
	for key, want := range wanted {
		if set[key].choice == want.choice {
			if set[key] != want {
				if err := keepLabelSet(ctx, tx, item.ID, key, want); err != nil {
					return err
				}
			}
			continue
		}
		types, err := applyLabel(ctx, tx, member{}, item, &label{ID: key.label}, false, map[string][]any{key.field: {want.choice}}, now)
		var full *apiError
		if errors.As(err, &full) {
			// The file has as many labels as one carries: it stays as it is.
			if _, err := tx.ExecContext(ctx, `DELETE FROM file_labels WHERE file_id = ? AND label_id = ?`, item.ID, key.label); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		if err := keepLabelSet(ctx, tx, item.ID, key, want); err != nil {
			return err
		}
		told(key, want.rule, types)
	}
	for key, had := range set {
		if _, stays := wanted[key]; stays {
			continue
		}
		types, title, err := takeLabelSet(ctx, tx, item, key, had, now)
		if err != nil {
			return err
		}
		titles[key.label] = title
		told(key, had.rule, types)
	}
	if len(changes) == 0 {
		return nil
	}
	if err := api.record(ctx, tx, member{}, item, "appliedLabelChange", map[string]any{"changes": changes}); err != nil {
		return err
	}
	return noteChange(ctx, tx, item.ID)
}

// labelsSet are the options rules set on a file before.
func labelsSet(ctx context.Context, q querier, fileID string) (map[labelKey]labelSet, error) {
	rows, err := q.QueryContext(ctx, `SELECT label_id, field_id, choice_id, rule_id, free FROM protection_labels WHERE file_id = ?`, fileID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	set := map[labelKey]labelSet{}
	for rows.Next() {
		var key labelKey
		var one labelSet
		if err := rows.Scan(&key.label, &key.field, &one.choice, &one.rule, &one.free); err != nil {
			return nil, err
		}
		set[key] = one
	}
	return set, rows.Err()
}

// labelsWanted are the options the rules ask for on a file now, with the
// labels' titles.
func labelsWanted(ctx context.Context, q querier, rules []*protectionRule, fileID string) (map[labelKey]labelSet, map[string]string, error) {
	found, err := idsOf(ctx, q, `SELECT rule_id FROM protection_findings WHERE file_id = ? AND holds = 1`, fileID)
	if err != nil {
		return nil, nil, err
	}
	wanted, titles := map[labelKey]labelSet{}, map[string]string{}
	for _, rule := range rules {
		if rule.Action.Type != actionLabel || !slices.Contains(found, rule.ID) {
			continue
		}
		for _, each := range rule.Action.Labels {
			body, err := publishedLabel(ctx, q, each.Label)
			if err != nil {
				return nil, nil, err
			}
			if body == nil || body.field(each.Field) == nil {
				continue
			}
			order := slices.IndexFunc(body.field(each.Field).Choices, func(choice labelChoice) bool { return choice.ID == each.Choice })
			key := labelKey{each.Label, each.Field}
			if before, asked := wanted[key]; order < 0 || asked && before.order <= order {
				continue
			}
			wanted[key], titles[each.Label] = labelSet{choice: each.Choice, rule: rule.ID, free: rule.Action.Free, order: order}, body.Title
		}
	}
	for key, want := range wanted {
		want.order = 0
		wanted[key] = want
	}
	return wanted, titles, nil
}

func keepLabelSet(ctx context.Context, tx *sql.Tx, fileID string, key labelKey, set labelSet) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO protection_labels (file_id, label_id, field_id, choice_id, rule_id, free) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (file_id, label_id, field_id) DO UPDATE SET choice_id = excluded.choice_id, rule_id = excluded.rule_id, free = excluded.free`,
		fileID, key.label, key.field, set.choice, set.rule, set.free)
	return err
}

// takeLabelSet takes off a file an option a rule set, with the label when
// nothing else of it is on the file; what a person set in its place stays.
func takeLabelSet(ctx context.Context, tx *sql.Tx, item *file, key labelKey, had labelSet, now string) (types []string, title string, err error) {
	if _, err := tx.ExecContext(ctx, `DELETE FROM protection_labels WHERE file_id = ? AND label_id = ? AND field_id = ?`, item.ID, key.label, key.field); err != nil {
		return nil, "", err
	}
	_ = tx.QueryRowContext(ctx, `SELECT r.body ->> '$.title' FROM labels l JOIN label_revisions r ON r.id = COALESCE(l.published_revision, l.draft_revision) WHERE l.id = ?`, key.label).Scan(&title)
	gone, err := tx.ExecContext(ctx, `DELETE FROM file_label_values WHERE file_id = ? AND label_id = ? AND field_id = ? AND value = ?`, item.ID, key.label, key.field, had.choice)
	if err != nil {
		return nil, "", err
	}
	if count, _ := gone.RowsAffected(); count == 0 {
		return nil, title, nil
	}
	var more bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM file_label_values WHERE file_id = ? AND label_id = ?)`, item.ID, key.label).Scan(&more); err != nil {
		return nil, "", err
	}
	if more {
		return []string{"LABEL_FIELD_VALUE_CHANGED"}, title, nil
	}
	types, err = applyLabel(ctx, tx, member{}, item, &label{ID: key.label}, true, nil, now)
	return types, title, err
}

// heldByRule refuses a change by hand of what a rule set on a file and keeps:
// taking its label off, or giving its list another option.
func heldByRule(ctx context.Context, q querier, item *file, one *label, remove bool, values map[string][]any) error {
	set, err := labelsSet(ctx, q, item.ID)
	if err != nil {
		return err
	}
	for key, had := range set {
		if key.label != one.ID || had.free {
			continue
		}
		given, changed := values[key.field]
		if remove || changed && (len(given) != 1 || given[0] != had.choice) {
			return forbidden("labelHeldByRule", "A data protection rule keeps the label "+one.body.Title+" on this file.")
		}
	}
	return nil
}

// ruleUsing is the name of a data protection rule that puts a label on files
// or asks for it in its condition, "" for none. Once there is a body, only a
// rule that uses an option the body no longer offers.
func (api *API) ruleUsing(ctx context.Context, id string, body *labelBody) (string, error) {
	rules, _, err := api.protections(ctx)
	if err != nil {
		return "", err
	}
	for _, rule := range rules {
		for _, each := range rule.Action.Labels {
			if each.Label == id && !body.offers(each.Field, each.Choice) {
				return rule.Name, nil
			}
		}
		if body.misses(id, rule.condition.Labels()) {
			return rule.Name, nil
		}
	}
	return "", nil
}

// offers says whether a label, nil for none any more, has an option to pick.
func (body *labelBody) offers(field, choice string) bool {
	if body == nil || field == "" {
		return false
	}
	of := body.field(field)
	return of != nil && of.State == "PUBLISHED" && of.choice(choice) != nil && of.choice(choice).State == "PUBLISHED"
}

// misses says whether some labels a condition asks for, as Expression.Labels
// has them, name the label id where its body no longer answers.
func (body *labelBody) misses(id string, asked []string) bool {
	return slices.ContainsFunc(asked, func(each string) bool {
		parts := strings.Split(each, "/")
		return parts[0] == id && (body == nil || len(parts) == 3 && !body.offers(parts[1], parts[2]))
	})
}

// retentionUsing is whom a retention rule is for that asks for a label in its
// condition, or counts its days from a date on one, "" for none; with a body,
// only a rule that uses what the body no longer has. Without its label such a
// rule would end with no word, and what it keeps could go.
func (api *API) retentionUsing(ctx context.Context, q querier, id string, body *labelBody) (string, error) {
	rules, err := vaultRules(ctx, q)
	if err != nil {
		return "", err
	}
	for _, rule := range rules {
		label, field, _ := strings.Cut(rule.LabelField, "/")
		dated := label == id && (body == nil || body.field(field) == nil || body.field(field).State != "PUBLISHED")
		if !dated && !body.misses(id, rule.condition.Labels()) {
			continue
		}
		switch rule.Scope {
		case ruleOfUnit:
			return "the org unit " + api.unitPath(ctx, rule.Unit), nil
		case ruleOfDrives:
			return "all shared drives", nil
		case ruleOfSome:
			names := []string{}
			for _, drive := range rule.Drives {
				names = append(names, api.driveName(ctx, drive))
			}
			return "the shared drives " + strings.Join(names, ", "), nil
		}
		return "all files", nil
	}
	return "", nil
}

// labelFree refuses a change to a label that a data protection rule
// (ruleUsing) or a retention rule (retentionUsing) uses, naming it.
func (api *API) labelFree(ctx context.Context, q querier, id string, body *labelBody) error {
	name, err := api.ruleUsing(ctx, id, body)
	if err != nil {
		return err
	}
	if name != "" {
		return forbidden("labelInRule", "The data protection rule "+name+" uses this label. Take it out of the rule first.")
	}
	whose, err := api.retentionUsing(ctx, q, id, body)
	if err == nil && whose != "" {
		err = forbidden("labelInRetention", "The retention rule for "+whose+" uses this label. Take it out of the rule first, or the files the rule keeps could go.")
	}
	return err
}

// checkRuleLabels says what is wrong with the labels a rule puts on, or asks
// for: each is an option of a list that takes one, of a label that is
// published, and a rule that asks for one puts none on.
func (api *API) checkRuleLabels(ctx context.Context, wanted *protectionRule) error {
	asked := wanted.condition.Labels()
	if len(asked) > 0 && wanted.Action.Type == actionLabel {
		return invalid("A rule that asks for a label in its condition can't put one on.")
	}
	check := func(id, field, choice string) error {
		body, err := publishedLabel(ctx, api.store.DB(), id)
		if err != nil {
			return err
		}
		if body == nil {
			return invalid("There is no published label " + id + ".")
		}
		if field == "" {
			return nil
		}
		of := body.field(field)
		if of == nil || of.Kind != "selection" || of.Most > 1 || of.State != "PUBLISHED" {
			return invalid("The label " + body.Title + " has no list of one option " + field + ".")
		}
		if picked := of.choice(choice); picked == nil || picked.State != "PUBLISHED" {
			return invalid("The list " + of.Name + " has no option " + choice + ".")
		}
		return nil
	}
	for _, each := range wanted.Action.Labels {
		if each.Field == "" {
			return invalid("A rule puts on a label by an option of one of its lists.")
		}
		if err := check(each.Label, each.Field, each.Choice); err != nil {
			return err
		}
	}
	for _, each := range asked {
		parts := strings.Split(each, "/")
		if len(parts) != 1 && len(parts) != 3 {
			return invalid("A label is asked for by its ID, or as label/field/option.")
		}
		if err := check(parts[0], strings.Join(parts[1:min(2, len(parts))], ""), parts[len(parts)-1]); err != nil {
			return err
		}
	}
	return nil
}

// labelsCarried are a file's labels as a condition asks for them: each label,
// and each of its values as label/field/value.
func labelsCarried(ctx context.Context, q querier, fileID string) ([]string, error) {
	return idsOf(ctx, q, `SELECT label_id FROM file_labels WHERE file_id = ?1
		UNION SELECT label_id || '/' || field_id || '/' || value FROM file_label_values WHERE file_id = ?1`, fileID)
}
