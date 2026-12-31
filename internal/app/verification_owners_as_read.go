package app

import (
	"context"
	"database/sql"
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// verificationOwnersAsRead is the Owner value of a page its data source's
// Verification property verifies (page_verification_way.go), as it reads
// (databaseValueAsRead), as a JSON list of people: the owners its "인증됨"
// menu, the verified pages list and its expiry's reminders name, as its
// Owner cell, filters and notion-fetch show them. An Owner that defaults to
// the creator — the one added beside a Verification property comes so,
// "기본값: 생성자" — is the page's creator while it names no one. A data source
// that names no Owner, as one brought from elsewhere may, has a page verified
// before on its own keep the owners that page names.
// It is sql.ErrNoRows where the page is no row of a data source its
// Verification property verifies.
func verificationOwnersAsRead(ctx context.Context, app core.App, pageID string) (string, error) {
	stored := struct {
		Owners  sql.NullString `db:"owners"`
		Type    sql.NullString `db:"type"`
		Config  sql.NullString `db:"config"`
		Creator string         `db:"creator"`
	}{}
	err := app.DB().NewQuery(`
		SELECT CASE WHEN [[source]].[[wiki_owner_property_id]] != '' THEN [[value]].[[value]] ELSE (
				SELECT json_group_array([[own]].[[user_id]]) FROM (SELECT [[user_id]] FROM {{leafen_wiki_page_owners}}
					WHERE [[page_id]] = [[page]].[[id]] AND [[data_source_id]] = '' ORDER BY [[position]], [[user_id]]) AS [[own]]) END AS [[owners]], [[property]].[[type]], [[property]].[[config]],
			[[page]].[[created_by]] AS [[creator]]
		FROM {{leafen_pages}} AS [[page]]
		JOIN {{leafen_data_sources}} AS [[source]] ON [[source]].[[id]] = [[page]].[[data_source_id]]
			AND ([[source]].[[wiki]] = 1 OR [[source]].[[wiki_verification_property_id]] != '')
		LEFT JOIN {{leafen_database_properties}} AS [[property]] ON [[property]].[[data_source_id]] = [[source]].[[id]]
			AND [[property]].[[id]] = [[source]].[[wiki_owner_property_id]]
		LEFT JOIN {{leafen_database_row_values}} AS [[value]]
			ON [[value]].[[row_id]] = [[page]].[[id]] AND [[value]].[[property_id]] = [[source]].[[wiki_owner_property_id]]
		WHERE [[page]].[[id]] = {:pageId}
	`).WithContext(ctx).Bind(dbx.Params{"pageId": pageID}).One(&stored)
	if err != nil {
		return "[]", err
	}
	owners := databaseValueAsRead(stored.Type.String, stored.Config.String, json.RawMessage(stored.Owners.String), stored.Creator)
	if !json.Valid(owners) {
		return "[]", nil
	}
	return string(owners), nil
}
