package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A formula names the properties of its own data source and, on a page a
// relation gives, those of that page's, and the check tells each by its name
// and type. So it reads only what whoever writes the formula sees: a data
// source they can't open has no property for them, nor is a property there
// that shows them nothing, not even its name. Each such name is answered as
// one that was never there, word for word, or a formula tried and refused
// would tell what a closed database holds.

// notionFormulaWriter is who writes a formula, through the public API or an
// agent's tool.
type notionFormulaWriter struct {
	app         core.App
	principalID string
	// opens is whether they open a data source, as their door tells.
	opens func(dataSourceID string) (bool, error)
	// sight is what they see of what settings name, as they read them.
	sight *settingsSight
	// held are the closed properties the formulas they write named before, by
	// the IDs they read them by: a formula of theirs goes on naming those.
	held map[string]bool
	// err is a read that failed: what was checked since can't be told, and
	// the request is answered with it (checked).
	err error
}

// notionFormulaAPIWriter writes through the public API: what its connection
// reads there is what it opens.
func notionFormulaAPIWriter(app core.App, identity notionOAuthBearerIdentity) *notionFormulaWriter {
	return &notionFormulaWriter{app: app, principalID: identity.PrincipalID, sight: connectionSettingsSight(app, identity), opens: func(dataSourceID string) (bool, error) {
		return notionConnectionOpens(app, identity, dataSourceID, false)
	}}
}

// notionConnectionOpens is whether a connection reaches a data source, with
// anyTrash one in the trash too.
func notionConnectionOpens(app core.App, identity notionOAuthBearerIdentity, dataSourceID string, anyTrash bool) (bool, error) {
	_, err := authorizeNotionDataSourceParentReach(app, identity, dataSourceID, permissionWorkspaceRead, anyTrash)
	if errors.Is(err, errDatabaseRowPageNotFound) || isPermissionDenied(err) {
		return false, nil
	}
	return err == nil, err
}

// connectionSettingsSight is what a connection to the public API sees of what
// settings name: what its account does, in the databases it reaches.
func connectionSettingsSight(app core.App, identity notionOAuthBearerIdentity) *settingsSight {
	sight := newSettingsSight(app, identity.PrincipalID)
	sight.opens = eachTableOpening(func(dataSourceID string) (bool, error) {
		return notionConnectionOpens(app, identity, dataSourceID, true)
	})
	return sight
}

// agentSettingsSight is connectionSettingsSight for an agent's tools.
func agentSettingsSight(app core.App, authority mcpAuthority) *settingsSight {
	sight := newSettingsSight(app, authority.PrincipalID)
	sight.opens = eachTableOpening(func(dataSourceID string) (bool, error) {
		return mcpSourceOpensNow(app, authority, dataSourceID)
	})
	return sight
}

// notionFormulaAgentWriter writes through an agent's tools.
func notionFormulaAgentWriter(app core.App, authority mcpAuthority) *notionFormulaWriter {
	return &notionFormulaWriter{app: app, principalID: authority.PrincipalID, sight: agentSettingsSight(app, authority), opens: func(dataSourceID string) (bool, error) {
		return mcpSourceOpensNow(app, authority, dataSourceID)
	}}
}

// closed is whether a property shows the writer nothing, its name neither.
func (writer *notionFormulaWriter) closed(propertyID string) bool {
	if writer == nil {
		return false
	}
	if writer.err != nil {
		return true
	}
	closed, err := writer.sight.propertyClosed(propertyID, unnamed)
	if err != nil {
		writer.err = err
		return true
	}
	return closed
}

// related is another data source's properties as the writer may name them.
func (writer *notionFormulaWriter) related(dataSourceID string) []notionFormulaCheckProperty {
	if writer.err != nil {
		return nil
	}
	opens, err := writer.opens(dataSourceID)
	if err != nil {
		writer.err = err
	}
	if err != nil || !opens {
		return nil
	}
	rows := []struct {
		ID     string `db:"id"`
		Name   string `db:"name"`
		Type   string `db:"type"`
		Config string `db:"config"`
	}{}
	if err := writer.app.DB().NewQuery(`
		SELECT [[id]], [[name]], [[type]], [[config]] FROM {{leafen_database_properties}}
		WHERE [[data_source_id]] = {:source} AND ` + databasePropertyNotTrashedSQL("[[id]]") + `
		ORDER BY [[position]], [[id]]
	`).Bind(dbx.Params{"source": dataSourceID}).All(&rows); err != nil {
		writer.err = err
		return nil
	}
	properties := make([]notionFormulaCheckProperty, 0, len(rows))
	for _, row := range rows {
		properties = append(properties, notionFormulaCheckProperty{ID: row.ID, Name: row.Name, Type: row.Type, Config: row.Config})
	}
	return properties
}

// checked is what a check answers: its own error, or the read that failed
// under it.
func (writer *notionFormulaWriter) checked(err error) error {
	if writer.err != nil {
		return writer.err
	}
	return err
}
