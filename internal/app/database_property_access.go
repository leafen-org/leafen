package app

import (
	"encoding/json"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a database property shows a reader under its access rule ("속성 사용
// 권한", schema_baseline.json). Someone with full
// access to the database always edits every property. For anyone else the
// widest of the exceptions that name them — themselves, a group of theirs,
// their app account, or a person property that names them in that row —
// applies, or else the property's level for everyone; "inherit" follows
// their access to the database, which caps it too: who may only view the
// database views at most (database_source_role.go). A property no level shows
// is gone; one shown without its values shows "no access" in its cells.

const (
	propertyAccessInherit      = "inherit"
	propertyAccessEdit         = "edit"
	propertyAccessEditValues   = "edit_values"
	propertyAccessView         = "view"
	propertyAccessViewProperty = "view_property"
	propertyAccessNone         = "none"

	propertyAccessPrincipalUser        = "user"
	propertyAccessPrincipalGroup       = "group"
	propertyAccessPrincipalProperty    = "person_property"
	propertyAccessPrincipalIntegration = "integration"
	// The person property for "페이지 생성자": whoever made the row.
	propertyAccessPageCreator = "page_creator"
)

var propertyAccessRank = map[string]int{
	propertyAccessNone: 0, propertyAccessViewProperty: 1, propertyAccessView: 2, propertyAccessEditValues: 3, propertyAccessEdit: 4,
}

type storedDatabasePropertyAccessRule struct {
	DataSourceID string `db:"data_source_id" json:"-"`
	PropertyID   string `db:"property_id" json:"propertyId"`
	DefaultLevel string `db:"default_level" json:"defaultLevel"`
}

type storedDatabasePropertyAccessException struct {
	DataSourceID  string `db:"data_source_id" json:"-"`
	PropertyID    string `db:"property_id" json:"-"`
	WorkspaceID   string `db:"workspace_id" json:"-"`
	PrincipalType string `db:"principal_type" json:"principalType"`
	PrincipalID   string `db:"principal_id" json:"principalId"`
	Level         string `db:"level" json:"level"`
}

type databasePropertyAccessRule struct {
	storedDatabasePropertyAccessRule
	Exceptions []storedDatabasePropertyAccessException `json:"exceptions"`
}

// databasePropertyAccessRow is what a rule reads of a row: who made it and
// the people its person properties name.
type databasePropertyAccessRow struct {
	ID        string
	CreatedBy string
	People    func(propertyID string) []string
	// Made says the change asked about makes the row, which is its maker's to
	// fill whatever their role in its database (share_page_making.go).
	Made bool
}

// databasePropertyAccessReader applies the data sources' rules for one
// reader; nil where none of the data sources has a rule.
type databasePropertyAccessReader struct {
	app      core.App
	readerID string
	groups   map[workspaceGroupKey]bool
	rules    map[string]map[string]*databasePropertyAccessRule
	roles    map[string]databaseSourceRole
	// reads and derived: what formulas and rollups read, and those that
	// read a restricted property (database_property_access_computed.go).
	reads   map[string]map[string][]databasePropertyAccessRead
	derived map[string]map[string]bool
	// rows: the reader's role in the data sources' unlinked items
	// (database_row_unlinked_access.go), which stands for the database's.
	rows *databaseRowAccess
	// items: the items the read shows, where it shows some alone
	// (database_row_window_access.go).
	items []string
	// ownRows: the rows of a data source shared with the reader to edit
	// (roleOnOwnRow).
	ownRows map[string]map[string]bool
	// alone: the reader's role in a data source closed to them that a linked
	// view shows them by the items they open, none in any other (readsRowsAlone).
	alone map[string]databaseSourceRole
}

// loadDatabasePropertyAccessRules reads the data sources' rules.
func loadDatabasePropertyAccessRules(app core.App, dataSourceIDs []string) (map[string]map[string]*databasePropertyAccessRule, error) {
	rules := map[string]map[string]*databasePropertyAccessRule{}
	if len(dataSourceIDs) == 0 {
		return rules, nil
	}
	encoded, err := json.Marshal(dataSourceIDs)
	if err != nil {
		return nil, err
	}
	stored := []storedDatabasePropertyAccessRule{}
	if err := app.DB().NewQuery(`
		SELECT [[data_source_id]], [[property_id]], [[default_level]] FROM {{leafen_database_property_access}}
		WHERE [[data_source_id]] IN (SELECT [[value]] FROM json_each({:ids}))
		ORDER BY [[data_source_id]], [[property_id]]
	`).Bind(dbx.Params{"ids": string(encoded)}).All(&stored); err != nil || len(stored) == 0 {
		return rules, err
	}
	for _, rule := range stored {
		if rules[rule.DataSourceID] == nil {
			rules[rule.DataSourceID] = map[string]*databasePropertyAccessRule{}
		}
		rules[rule.DataSourceID][rule.PropertyID] = &databasePropertyAccessRule{storedDatabasePropertyAccessRule: rule,
			Exceptions: []storedDatabasePropertyAccessException{}}
	}
	exceptions := []storedDatabasePropertyAccessException{}
	if err := app.DB().NewQuery(`
		SELECT [[data_source_id]], [[property_id]], [[workspace_id]], [[principal_type]], [[principal_id]], [[level]]
		FROM {{leafen_database_property_access_exceptions}}
		WHERE [[data_source_id]] IN (SELECT [[value]] FROM json_each({:ids}))
		ORDER BY [[data_source_id]], [[property_id]], [[principal_type]], [[principal_id]]
	`).Bind(dbx.Params{"ids": string(encoded)}).All(&exceptions); err != nil {
		return nil, err
	}
	for _, exception := range exceptions {
		if rule := rules[exception.DataSourceID][exception.PropertyID]; rule != nil {
			rule.Exceptions = append(rule.Exceptions, exception)
		}
	}
	return rules, nil
}

// newDatabasePropertyAccessReader reads the rules of the data sources for
// one reader ("" for a visitor through a public link, who views); nil when
// none of them has a rule.
func newDatabasePropertyAccessReader(app core.App, readerID string, dataSourceIDs []string) (*databasePropertyAccessReader, error) {
	return newDatabasePropertyAccessReaderRows(app, readerID, dataSourceIDs, loadDatabaseRowAccess)
}

// newDatabasePropertyAccessReaderRows reads them with the reader's role in
// their items as rows reads it (database_row_window_access.go).
func newDatabasePropertyAccessReaderRows(app core.App, readerID string, dataSourceIDs []string,
	rows func(core.App, string, []string) (*databaseRowAccess, error),
) (*databasePropertyAccessReader, error) {
	sources, err := loadDatabasePropertyAccessSources(app, dataSourceIDs)
	if err != nil {
		return nil, err
	}
	rules, err := loadDatabasePropertyAccessRules(app, sources)
	if err != nil || len(rules) == 0 {
		return nil, err
	}
	reads, err := loadDatabasePropertyAccessReads(app, sources)
	if err != nil {
		return nil, err
	}
	reader, err := newDatabasePropertyAccessReaderWith(app, readerID, rules)
	if err != nil {
		return nil, err
	}
	reader.setReads(reads)
	if reader.rows, err = rows(app, readerID, sources); err != nil {
		return nil, err
	}
	return reader, nil
}

// newDatabasePropertyAccessReaderWith applies the given rules for one reader.
func newDatabasePropertyAccessReaderWith(app core.App, readerID string, rules map[string]map[string]*databasePropertyAccessRule) (*databasePropertyAccessReader, error) {
	reader := &databasePropertyAccessReader{app: app, readerID: readerID, rules: rules,
		roles: map[string]databaseSourceRole{}}
	if readerID != "" {
		var err error
		if reader.groups, err = loadPersonWorkspaceGroups(app, readerID); err != nil {
			return nil, err
		}
	}
	return reader, nil
}

// restricted is whether the data source's property has a rule, or reads one that has.
func (reader *databasePropertyAccessReader) restricted(dataSourceID, propertyID string) bool {
	return reader != nil && (reader.rules[dataSourceID][propertyID] != nil || reader.derived[dataSourceID][propertyID])
}

// role is the reader's access to the data source's database
// (databaseSourceRoleOf), or to the row where the row is unlinked from it or
// the database itself isn't open to them: a row shared on its own, or given
// them by a page rule. Asked of such a database as a whole (no rowID), it is
// the widest of theirs in the items the read shows, whose properties they are,
// or in all they open of one a linked view shows them so (readsRowsAlone).
func (reader *databasePropertyAccessReader) role(dataSourceID, rowID string) (databaseSourceRole, error) {
	if reader.readerID == "" {
		return databaseSourceRole{Role: pageAccessRoleView}, nil
	}
	if role, unlinked := reader.rows.role(rowID); unlinked {
		return databaseSourceRole{Role: role}, nil
	}
	if alone := reader.alone[dataSourceID]; alone.Role > pageAccessRoleNone && rowID == "" {
		return alone, nil
	}
	role, err := reader.kept(dataSourceID, func() (databaseSourceRole, error) {
		return databaseSourceRoleOf(reader.app, reader.readerID, dataSourceID)
	})
	if err != nil || role.Role > pageAccessRoleNone || rowID == "" && len(reader.items) == 0 {
		if err == nil && rowID != "" && role.Role < pageAccessRoleEdit {
			return reader.roleOnOwnRow(dataSourceID, rowID, role)
		}
		return role, err
	}
	return reader.kept(dataSourceID+"\x00"+rowID, func() (databaseSourceRole, error) {
		if rowID != "" {
			onRow, err := pageRoleDespiteHold(reader.app, reader.readerID, rowID)
			return databaseSourceRole{Role: onRow}, err
		}
		return reader.widestShown(dataSourceID)
	})
}

// roleOnOwnRow is the reader's access to a row of a database they read only:
// to change its values where the row is theirs to edit by a share of its own
// — one they made there, or were given —, as whoever the database itself is
// closed to has in it, but never past its values: the properties stay the
// database's. The rows their shares give are found once for a data source.
func (reader *databasePropertyAccessReader) roleOnOwnRow(dataSourceID, rowID string, role databaseSourceRole) (databaseSourceRole, error) {
	if reader.ownRows == nil {
		reader.ownRows = map[string]map[string]bool{}
	}
	rows, known := reader.ownRows[dataSourceID]
	if !known {
		var err error
		if rows, err = rowsSharedToEdit(reader.app, reader.readerID, dataSourceID); err != nil {
			return role, err
		}
		reader.ownRows[dataSourceID] = rows
	}
	if !rows[rowID] {
		return role, nil
	}
	return reader.kept(dataSourceID+"\x00"+rowID, func() (databaseSourceRole, error) {
		onRow, err := pageRoleDespiteHold(reader.app, reader.readerID, rowID)
		if err != nil || onRow < pageAccessRoleEdit {
			return role, err
		}
		return databaseSourceRole{Role: pageAccessRoleEdit, ContentOnly: true}, nil
	})
}

// kept is a role decided once for the reader.
func (reader *databasePropertyAccessReader) kept(key string, decide func() (databaseSourceRole, error)) (databaseSourceRole, error) {
	role, known := reader.roles[key]
	if known {
		return role, nil
	}
	role, err := decide()
	if err == nil {
		reader.roles[key] = role
	}
	return role, err
}

// level is what the property shows the reader in the row (nil row: in the
// database as a whole, which names nobody through a person property).
func (reader *databasePropertyAccessReader) level(dataSourceID, propertyID string, row *databasePropertyAccessRow) (string, error) {
	level, err := reader.ownLevel(dataSourceID, propertyID, row)
	if err != nil || !propertyAccessShowsValues(level) {
		return level, err
	}
	hidden, err := reader.readsHidden(dataSourceID, propertyID, row, false)
	if err != nil {
		return "", err
	}
	if hidden {
		return propertyAccessViewProperty, nil
	}
	return level, nil
}

func (reader *databasePropertyAccessReader) ownLevel(dataSourceID, propertyID string, row *databasePropertyAccessRow) (string, error) {
	rule := reader.rules[dataSourceID][propertyID]
	if rule == nil && !reader.derived[dataSourceID][propertyID] {
		return propertyAccessEdit, nil
	}
	if rule == nil {
		rule = &databasePropertyAccessRule{storedDatabasePropertyAccessRule: storedDatabasePropertyAccessRule{DefaultLevel: propertyAccessInherit}}
	}
	rowID := ""
	if row != nil {
		rowID = row.ID
	}
	role, err := reader.role(dataSourceID, rowID)
	if err != nil || role.Role == pageAccessRoleNone {
		return propertyAccessNone, err
	}
	if row != nil && row.Made && role.Role < pageAccessRoleEdit {
		role = databaseSourceRole{Role: pageAccessRoleEdit, ContentOnly: true}
	}
	if role.Role >= pageAccessRoleFullAccess {
		return propertyAccessEdit, nil
	}
	best := -1
	for _, exception := range rule.Exceptions {
		if reader.names(exception, row) && propertyAccessRank[exception.Level] > best {
			best = propertyAccessRank[exception.Level]
		}
	}
	level := rule.DefaultLevel
	if best >= 0 {
		for name, rank := range propertyAccessRank {
			if rank == best {
				level = name
			}
		}
	}
	if level == propertyAccessInherit {
		level = propertyAccessView
		if role.Role >= pageAccessRoleEdit {
			level = propertyAccessEdit
		}
	}
	// Who may only view or comment on the database changes nothing in it, and
	// who edits its content alone changes its values, not its properties.
	if role.Role < pageAccessRoleEdit && propertyAccessRank[level] > propertyAccessRank[propertyAccessView] {
		level = propertyAccessView
	}
	if role.ContentOnly && level == propertyAccessEdit {
		level = propertyAccessEditValues
	}
	return level, nil
}

// names is whether an exception names the reader (in the row, for a person property).
func (reader *databasePropertyAccessReader) names(exception storedDatabasePropertyAccessException, row *databasePropertyAccessRow) bool {
	if reader.readerID == "" {
		return false
	}
	switch exception.PrincipalType {
	case propertyAccessPrincipalUser, propertyAccessPrincipalIntegration:
		return exception.PrincipalID == reader.readerID
	case propertyAccessPrincipalGroup:
		return reader.groups[workspaceGroupKey{exception.WorkspaceID, exception.PrincipalID}]
	case propertyAccessPrincipalProperty:
		if row == nil {
			return false
		}
		if exception.PrincipalID == propertyAccessPageCreator {
			return row.CreatedBy == reader.readerID
		}
		if row.People == nil {
			return false
		}
		for _, person := range row.People(exception.PrincipalID) {
			if person == reader.readerID {
				return true
			}
		}
	}
	return false
}

// propertyShown is whether the property's column shows at all: some row may
// show it, through a person property that may name the reader.
func (reader *databasePropertyAccessReader) propertyShown(dataSourceID, propertyID string) (bool, error) {
	level, err := reader.level(dataSourceID, propertyID, nil)
	if err != nil || level != propertyAccessNone {
		return err == nil, err
	}
	role, err := reader.role(dataSourceID, "")
	if err != nil || role.Role == pageAccessRoleNone {
		return false, err
	}
	if rule := reader.rules[dataSourceID][propertyID]; rule != nil {
		for _, exception := range rule.Exceptions {
			if exception.PrincipalType == propertyAccessPrincipalProperty && exception.Level != propertyAccessNone {
				return true, nil
			}
		}
	}
	return false, nil
}

func propertyAccessShowsValues(level string) bool {
	return propertyAccessRank[level] >= propertyAccessRank[propertyAccessView]
}

func propertyAccessEditsValues(level string) bool {
	return propertyAccessRank[level] >= propertyAccessRank[propertyAccessEditValues]
}

// peopleInValue reads the people a person value names: their IDs, an
// imported person's as their record keeps it — a value may hold both.
func peopleInValue(raw []byte) []string {
	people, items := []string{}, []any{}
	if json.Unmarshal(raw, &items) != nil {
		return people
	}
	for _, item := range items {
		switch typed := item.(type) {
		case string:
			people = append(people, typed)
		case map[string]any:
			if id, _ := typed["id"].(string); id != "" {
				people = append(people, id)
			}
		}
	}
	return people
}

// databasePropertyAccessUnrestrictable is whether a property can take no
// rule: the title, an ID, who made or last edited a row and
// when, and the Parent item and Sub-items.
func databasePropertyAccessUnrestrictable(propertyType, propertyID string) bool {
	switch propertyType {
	case "title", "unique_id", "created_by", "created_time", "last_edited_by", "last_edited_time":
		return true
	}
	return propertyType == "relation" && strings.HasPrefix(propertyID, "subitems-")
}
