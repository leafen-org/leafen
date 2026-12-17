package v3

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/directory"
	"leafen.org/leafen/internal/drive/dlp"
)

// What is kept from going for good, as Google Vault keeps Drive's files, is
// decided here alone (keeper). A hold keeps the files of the people it names,
// or of a unit's, without end: those they own, those shared with them, and
// where it says so those of the shared drives they are members of. A
// retention rule keeps files for its days from when they were made, changed
// or trashed, or from a date on a label: the rules of a file's owner, or of
// its shared drive, with the default rule where none holds; those of the
// people it is shared with only lengthen that. A rule for what is trashed
// stands before the others of its owner, and a hold before all.
//
// Everything that lets a file's bytes go for good asks: what was deleted 25
// days ago (forget), a shared drive deleted as long (purgeDrives), versions
// that come due or are deleted (vault_revisions), and an account that goes.
// A person still deletes as they like: what is kept leaves their drive, and
// stands where the administrators' matters find it. An editor's automatic save
// written over the one before it, in the same sitting (editor_saves.go), doesn't
// ask: the two are one version, as Google's history has them, and what is put
// aside is versions.

// vaultHold is a hold of a matter that isn't deleted.
type vaultHold struct {
	accounts []string
	unit     string
	shared   bool
}

// vaultRule is a retention rule; days is 0 for one without end.
type vaultRule struct {
	ID         string   `json:"id"`
	Scope      string   `json:"scope"`
	Unit       string   `json:"orgUnitId,omitempty"`
	Drives     []string `json:"sharedDriveIds,omitempty"`
	Shared     bool     `json:"includeSharedDrives,omitempty"`
	Condition  string   `json:"labelCondition,omitempty"`
	Days       int      `json:"retentionDays,omitempty"`
	Starts     string   `json:"startOfPeriod,omitempty"`
	LabelField string   `json:"labelDateField,omitempty"`
	ExpireAll  bool     `json:"purgeAll,omitempty"`
	Created    string   `json:"createTime"`
	Updated    string   `json:"updateTime"`

	condition dlp.Expression
}

// The scopes of a rule, and where its days start.
const (
	ruleDefault    = "DEFAULT"
	ruleOfUnit     = "ORG_UNIT"
	ruleOfDrives   = "ALL_SHARED_DRIVES"
	ruleOfSome     = "SHARED_DRIVES"
	startsCreated  = "CREATED"
	startsModified = "MODIFIED"
	startsTrashed  = "TRASHED"
	startsLabel    = "LABEL"
)

// keeper decides what is kept, with what it has read once: the holds, the
// rules and whom a shared drive's members are.
type keeper struct {
	api           *API
	q             querier
	units         directory.Units
	holds         []vaultHold
	rules         []*vaultRule
	collaborators bool
	members       map[string][]string
	groups        map[string][]string
	// in are the units people are in, each with those above it (unitsOf).
	in map[string][]string
}

// keptFile is a file as a keeper looks at it, there or deleted.
type keptFile struct {
	id, owner, drive           string
	created, modified, trashed string
}

// forever is the end of what is kept without one.
var forever = time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)

// keeper reads the holds and the rules, nil when there are none: nothing is
// kept then, and nothing more is asked.
func (api *API) keeper(ctx context.Context, q querier) (*keeper, error) {
	deciding := &keeper{api: api, q: q, members: map[string][]string{}, groups: map[string][]string{}, in: map[string][]string{}}
	rows, err := q.QueryContext(ctx, `SELECT h.accounts, h.unit_id, h.shared FROM vault_holds h JOIN vault_matters m ON m.id = h.matter_id WHERE m.state <> 'DELETED'`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var one vaultHold
		var accounts string
		if err := rows.Scan(&accounts, &one.unit, &one.shared); err != nil {
			rows.Close()
			return nil, err
		}
		if err := json.Unmarshal([]byte(accounts), &one.accounts); err != nil {
			rows.Close()
			return nil, err
		}
		deciding.holds = append(deciding.holds, one)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if deciding.rules, err = vaultRules(ctx, q); err != nil {
		return nil, err
	}
	if len(deciding.holds)+len(deciding.rules) == 0 {
		return nil, nil
	}
	if err := q.QueryRowContext(ctx, `SELECT collaborators FROM vault_state WHERE id = 1`).Scan(&deciding.collaborators); err != nil {
		return nil, err
	}
	deciding.units, err = api.directory.Units(ctx)
	return deciding, err
}

func vaultRules(ctx context.Context, q querier) ([]*vaultRule, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, scope, unit_id, drives, shared, condition, COALESCE(days, 0), starts, label_field, expire_all, created_time, updated_time
		FROM vault_rules ORDER BY scope = 'DEFAULT' DESC, created_time, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rules := []*vaultRule{}
	for rows.Next() {
		one, drives := &vaultRule{}, ""
		if err := rows.Scan(&one.ID, &one.Scope, &one.Unit, &drives, &one.Shared, &one.Condition, &one.Days, &one.Starts, &one.LabelField, &one.ExpireAll,
			&one.Created, &one.Updated); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(drives), &one.Drives); err != nil {
			return nil, err
		}
		if one.condition, err = dlp.Parse(one.Condition); err != nil {
			return nil, err
		}
		rules = append(rules, one)
	}
	return rules, rows.Err()
}

// until is when a file may go for good: the zero time for one nothing
// keeps, forever for one held or kept without end. held says a hold does.
func (deciding *keeper) until(ctx context.Context, item keptFile) (when time.Time, held bool, err error) {
	var people []string
	lengthens := deciding.collaborators && slices.ContainsFunc(deciding.rules, func(rule *vaultRule) bool { return rule.Scope == ruleOfUnit })
	if len(deciding.holds) > 0 || lengthens {
		if people, err = deciding.sharedWith(ctx, item); err != nil {
			return when, false, err
		}
	}
	if held, err = deciding.held(ctx, item, people); err != nil || held {
		return forever, held, err
	}
	labels := sync.OnceValues(func() ([]string, error) { return labelsKept(ctx, deciding.q, item.id) })
	when, err = deciding.ownRules(ctx, item, labels)
	if err != nil || !lengthens {
		return when, false, err
	}
	// Those it is shared with only lengthen it.
	for _, rule := range deciding.rules {
		if rule.Scope != ruleOfUnit || rule.Starts == startsTrashed || item.drive != "" && !rule.Shared {
			continue
		}
		in, err := deciding.anyIn(ctx, people, rule.Unit)
		if err != nil {
			return when, false, err
		}
		if !in {
			continue
		}
		end, covers, err := rule.ends(item, labels)
		if err != nil {
			return when, false, err
		}
		if covers && end.After(when) {
			when = end
		}
	}
	return when, false, nil
}

// ownRules is when the rules of a file's owner, or of its shared drive, let
// it go.
func (deciding *keeper) ownRules(ctx context.Context, item keptFile, labels func() ([]string, error)) (time.Time, error) {
	latest, _, err := deciding.governing(ctx, item, labels)
	return latest, err
}

// governing are the rules of a file's owner, or of its shared drive, that say
// what becomes of it, and when they let it go: those for what is trashed
// where the file is and one covers it, else the others, else the default
// rule — never one of a kind that another stands before —, and of those the
// ones that keep it longest.
func (deciding *keeper) governing(ctx context.Context, item keptFile, labels func() ([]string, error)) (time.Time, []*vaultRule, error) {
	var own []*vaultRule
	for _, rule := range deciding.rules {
		covers, err := deciding.owns(ctx, rule, item)
		if err != nil {
			return time.Time{}, nil, err
		}
		if covers {
			own = append(own, rule)
		}
	}
	for _, kind := range []func(*vaultRule) bool{
		func(rule *vaultRule) bool { return rule.Starts == startsTrashed && rule.Days > 0 },
		func(rule *vaultRule) bool { return rule.Starts != startsTrashed && rule.Scope != ruleDefault },
		func(rule *vaultRule) bool { return rule.Starts != startsTrashed && rule.Scope == ruleDefault },
	} {
		var latest time.Time
		var longest []*vaultRule
		for _, rule := range own {
			if !kind(rule) {
				continue
			}
			end, covers, err := rule.ends(item, labels)
			if err != nil {
				return time.Time{}, nil, err
			}
			switch {
			case !covers:
			case len(longest) == 0 || end.After(latest):
				latest, longest = end, []*vaultRule{rule}
			case end.Equal(latest):
				longest = append(longest, rule)
			}
		}
		if len(longest) > 0 {
			return latest, longest, nil
		}
	}
	return time.Time{}, nil, nil
}

// owns says whether a rule is one of a file's owner, or of its shared drive.
func (deciding *keeper) owns(ctx context.Context, rule *vaultRule, item keptFile) (bool, error) {
	switch rule.Scope {
	case ruleDefault:
		return true, nil
	case ruleOfDrives:
		return item.drive != "", nil
	case ruleOfSome:
		return slices.Contains(rule.Drives, item.drive), nil
	}
	if item.drive != "" {
		return false, nil
	}
	return deciding.anyIn(ctx, []string{item.owner}, rule.Unit)
}

// ends is when a rule lets a file go, and whether it covers it at all: its
// labels are those the rule asks for, and it has the date the rule counts
// from.
func (rule *vaultRule) ends(item keptFile, labels func() ([]string, error)) (time.Time, bool, error) {
	var carried []string
	if rule.Condition != "" || rule.Starts == startsLabel {
		var err error
		if carried, err = labels(); err != nil {
			return time.Time{}, false, err
		}
	}
	if rule.Condition != "" {
		if met, _ := rule.condition.Matches(dlp.Content{Labels: carried}, nil); !met {
			return time.Time{}, false, nil
		}
	}
	if rule.Days == 0 {
		return forever, true, nil
	}
	from := map[string]string{startsCreated: item.created, startsModified: item.modified, startsTrashed: item.trashed}[rule.Starts]
	if rule.Starts == startsLabel {
		at := slices.IndexFunc(carried, func(each string) bool { return strings.HasPrefix(each, rule.LabelField+"/") })
		if at < 0 {
			return time.Time{}, false, nil
		}
		from = carried[at][len(rule.LabelField)+1:] + "T00:00:00.000Z"
	}
	start, err := time.Parse(time.RFC3339, from)
	if err != nil {
		return time.Time{}, false, nil
	}
	return start.AddDate(0, 0, rule.Days), true, nil
}

// held says whether a hold keeps a file.
func (deciding *keeper) held(ctx context.Context, item keptFile, people []string) (bool, error) {
	for _, hold := range deciding.holds {
		if item.drive != "" && !hold.shared {
			continue
		}
		whose := people
		if item.drive == "" {
			whose = append([]string{item.owner}, people...)
		}
		in := slices.ContainsFunc(whose, func(person string) bool { return slices.Contains(hold.accounts, person) })
		if !in && hold.unit != "" {
			var err error
			if in, err = deciding.anyIn(ctx, whose, hold.unit); err != nil {
				return false, err
			}
		}
		if in {
			return true, nil
		}
	}
	return false, nil
}

// anyIn says whether one of some people is in a unit, or below it.
func (deciding *keeper) anyIn(ctx context.Context, people []string, unit string) (bool, error) {
	for _, person := range people {
		if person == "" {
			continue
		}
		in, err := deciding.unitsOf(ctx, person)
		if err != nil {
			return false, err
		}
		if slices.Contains(in, unit) {
			return true, nil
		}
	}
	return false, nil
}

func (deciding *keeper) unitsOf(ctx context.Context, person string) ([]string, error) {
	if in, read := deciding.in[person]; read {
		return in, nil
	}
	in, err := deciding.api.unitsOf(ctx, deciding.q, deciding.units, person)
	if err == nil {
		deciding.in[person] = in
	}
	return in, err
}

// unitsOf are the unit a person is in and those above it: for one whose
// account went, those they were in then (KeepUnits), which nothing the
// administrators do with the units since takes from them.
func (api *API) unitsOf(ctx context.Context, q querier, units directory.Units, person string) ([]string, error) {
	var left string
	err := q.QueryRowContext(ctx, `SELECT left_units FROM members WHERE user_id = ? AND left_units <> '[]'`, person).Scan(&left)
	if errors.Is(err, sql.ErrNoRows) {
		unit, err := api.directory.UnitOf(ctx, person)
		return units.UpFrom(unit), err
	}
	if err != nil {
		return nil, err
	}
	in := []string{}
	if err := json.Unmarshal([]byte(left), &in); err != nil {
		return nil, err
	}
	// The whole organization is everyone's, whatever was kept of them.
	if top := units.Top().ID; !slices.Contains(in, top) {
		in = append(in, top)
	}
	return in, nil
}

// KeepUnits keeps which units a person is in as their account goes, the
// first time it is asked: it may be asked again once the directory has let go
// of them.
func KeepUnits(ctx context.Context, db querier, shared *directory.Directory, person string) error {
	unit, err := shared.UnitOf(ctx, person)
	if err != nil {
		return err
	}
	units, err := shared.Units(ctx)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `UPDATE members SET left_units = ? WHERE user_id = ? AND left_units = '[]'`, listed(units.UpFrom(unit)), person)
	return err
}

// sharedWith are the people a file is shared with by name, on itself and on
// the folders above it, with the members of its shared drive: not whom a
// group or the organization lets in to a person's file.
func (deciding *keeper) sharedWith(ctx context.Context, item keptFile) ([]string, error) {
	people, err := idsOf(ctx, deciding.q, `WITH RECURSIVE up(id, parent, shut, depth) AS (
		SELECT id, parent_id, inherited_permissions_disabled, 0 FROM files WHERE id = ?1
		UNION ALL SELECT id, parent_id, inherited_permissions_disabled, 0 FROM purged_files WHERE id = ?1
		UNION ALL SELECT f.id, f.parent_id, f.inherited_permissions_disabled, up.depth + 1 FROM up JOIN files f ON f.id = up.parent WHERE up.shut = 0 AND up.depth < 100
		UNION ALL SELECT f.id, f.parent_id, f.inherited_permissions_disabled, up.depth + 1 FROM up JOIN purged_files f ON f.id = up.parent WHERE up.shut = 0 AND up.depth < 100)
		SELECT p.user_id FROM up CROSS JOIN permissions p ON p.file_id = up.id WHERE p.user_id IS NOT NULL
		UNION SELECT p.user_id FROM up CROSS JOIN purged_permissions p ON p.file_id = up.id WHERE p.user_id IS NOT NULL`, item.id)
	if err != nil || item.drive == "" {
		return people, err
	}
	members, read := deciding.members[item.drive]
	if !read {
		if members, err = deciding.membersOf(ctx, item.drive); err != nil {
			return nil, err
		}
		deciding.members[item.drive] = members
	}
	return append(people, members...), nil
}

// membersOf are the people of a shared drive: those it is given to, and those
// in the groups it is.
func (deciding *keeper) membersOf(ctx context.Context, drive string) ([]string, error) {
	members, err := idsOf(ctx, deciding.q, `SELECT user_id FROM permissions WHERE drive_id = ? AND user_id IS NOT NULL`, drive)
	if err != nil {
		return nil, err
	}
	groups, err := idsOf(ctx, deciding.q, `SELECT group_id FROM permissions WHERE drive_id = ? AND group_id IS NOT NULL`, drive)
	if err != nil {
		return nil, err
	}
	for _, group := range groups {
		in, read := deciding.groups[group]
		if !read {
			found, err := deciding.api.directory.Members(ctx, group)
			if err != nil {
				return nil, err
			}
			for _, one := range found {
				in = append(in, one.UserID)
			}
			deciding.groups[group] = in
		}
		members = append(members, in...)
	}
	return members, nil
}

// labelsKept are the labels of a file as a condition asks for them, there or
// deleted (purged_rows).
func labelsKept(ctx context.Context, q querier, fileID string) ([]string, error) {
	labels, err := labelsCarried(ctx, q, fileID)
	if err != nil || len(labels) > 0 {
		return labels, err
	}
	return idsOf(ctx, q, `SELECT kept ->> '$.label_id' FROM purged_rows WHERE file_id = ?1 AND source = 'file_labels'
		UNION SELECT (kept ->> '$.label_id') || '/' || (kept ->> '$.field_id') || '/' || (kept ->> '$.value') FROM purged_rows WHERE file_id = ?1 AND source = 'file_label_values'`, fileID)
}

// keptFileOf reads a file as a keeper looks at it, there or deleted for good.
func keptFileOf(ctx context.Context, q querier, id string) (keptFile, bool, error) {
	one := keptFile{id: id}
	err := q.QueryRowContext(ctx, `SELECT COALESCE(f.owner_id, ''), COALESCE(f.drive_id, ''), f.created_time, f.modified_time,
		COALESCE(CASE WHEN f.trashed THEN f.trashed_time END, d.deleted_time, '') FROM files f LEFT JOIN drives d ON d.id = f.drive_id WHERE f.id = ?1
		UNION ALL SELECT COALESCE(f.owner_id, ''), COALESCE(f.drive_id, ''), f.created_time, f.modified_time, COALESCE(f.trashed_time, f.purged_time)
		FROM purged_files f WHERE f.id = ?1 LIMIT 1`, id).Scan(&one.owner, &one.drive, &one.created, &one.modified, &one.trashed)
	if errors.Is(err, sql.ErrNoRows) {
		return one, false, nil
	}
	return one, err == nil, err
}

// HeldAccount says whether a hold names a person, themselves or by their
// unit: the server doesn't delete their account while one does.
func (api *API) HeldAccount(ctx context.Context, userID string) (bool, error) {
	deciding, err := api.keeper(ctx, api.store.DB())
	if err != nil || deciding == nil {
		return false, err
	}
	for _, hold := range deciding.holds {
		in := slices.Contains(hold.accounts, userID)
		if !in && hold.unit != "" {
			if in, err = deciding.anyIn(ctx, []string{userID}, hold.unit); err != nil {
				return false, err
			}
		}
		if in {
			return true, nil
		}
	}
	return false, nil
}
