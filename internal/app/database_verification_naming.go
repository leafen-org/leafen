package app

import (
	"encoding/json"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database that came with a Verification property its data source doesn't
// name: its cells say verified and its pages don't. A move from Notion has it
// name its pair as it publishes (notion_import_verification.go), what earlier
// versions brought does once (database_verification_follow.go), and what is in
// a file does as it comes in (workspace_archive_verification.go, and
// workspace_import_archive_wiki.go for a wiki).

// unnamedVerification is such a data source, with the Verification property
// to name and that one's Owner, "" for none.
type unnamedVerification struct {
	ID           string `db:"id"`
	OwnerID      string `db:"owner_id"`
	PageID       string `db:"page_id"`
	Wiki         bool   `db:"wiki"`
	Verification string `db:"verification"`
	Owner        string `db:"owner_property"`
}

// unnamedVerifications are the data sources, among those a condition on
// [[source]] picks, whose Verification property isn't named. Its Owner is the
// one its settings name, as a Leafen file's do, or the data source names still,
// a Verification of its own having been deleted for good, or else the person
// property of the name one is made with: Notion's API doesn't say which it is,
// and one renamed is named by nobody. A wiki without one is left out, its pages
// being verified by their owners alone.
func unnamedVerifications(app core.App, among string, params dbx.Params) ([]unnamedVerification, error) {
	owners := []string{}
	for _, names := range generatedNamesByLanguage {
		owners = append(owners, names.Wiki.Owner, names.VerificationOwner)
	}
	slices.Sort(owners)
	encoded, err := json.Marshal(slices.Compact(owners))
	if err != nil {
		return nil, err
	}
	property := func(alias, kind string) string {
		return `{{leafen_database_properties}} AS [[` + alias + `]] ON [[` + alias + `]].[[owner]] = [[source]].[[owner]]
			AND [[` + alias + `]].[[page_id]] = [[source]].[[page_id]] AND [[` + alias + `]].[[data_source_id]] = [[source]].[[id]]
			AND [[` + alias + `]].[[type]] = '` + kind + `'
			AND NOT EXISTS (SELECT 1 FROM {{leafen_database_property_trash}} WHERE [[property_id]] = [[` + alias + `]].[[id]])`
	}
	const settings = `CASE WHEN json_valid([[verification]].[[config]]) THEN json_extract([[verification]].[[config]], '$.ownerPropertyId') END`
	const named = `COALESCE(` + settings + `, NULLIF([[source]].[[wiki_owner_property_id]], ''))`
	bound := dbx.Params{"owners": string(encoded)}
	for key, value := range params {
		bound[key] = value
	}
	found := []unnamedVerification{}
	if err := app.DB().NewQuery(`
		SELECT [[source]].[[id]], [[source]].[[owner]] AS [[owner_id]], [[source]].[[page_id]], [[source]].[[wiki]],
			[[verification]].[[id]] AS [[verification]], COALESCE([[owned]].[[id]], '') AS [[owner_property]]
		FROM {{leafen_data_sources}} AS [[source]]
		JOIN ` + property("verification", graphValueTypeVerification) + `
		LEFT JOIN ` + property("owned", graphValueTypePerson) + ` AND CASE WHEN ` + named + ` IS NOT NULL THEN [[owned]].[[id]] = ` + named + `
			ELSE [[owned]].[[name]] IN (SELECT [[value]] FROM json_each({:owners})) END
		WHERE [[source]].[[wiki_verification_property_id]] = '' AND (` + among + `)
		ORDER BY [[source]].[[id]], ` + settings + ` IS NULL, [[verification]].[[position]], [[verification]].[[id]], [[owned]].[[position]], [[owned]].[[id]]
	`).Bind(bound).All(&found); err != nil {
		return nil, err
	}
	first := found[:0]
	for _, one := range found {
		if (len(first) == 0 || first[len(first)-1].ID != one.ID) && (!one.Wiki || one.Owner != "") {
			first = append(first, one)
		}
	}
	return first, nil
}

// name has the data source name its pair, its pages verified, or given owners,
// on their own keeping that as their values (carryPageVerificationIntoValues),
// as when a Verification property is added to a database, and gives how many
// did. Its Verification says which its Owner is, as one made here does, but for
// a wiki's: so a file brings the two back, and a page's menu changes its owners.
func (found unnamedVerification) name(app core.App) (int, error) {
	link := verificationSourceLink{source: found.ID, verification: found.Verification, owner: found.Owner, backfill: true}
	if err := link.name(app); err != nil || found.Owner == "" || found.Wiki {
		return link.carried, err
	}
	_, err := app.DB().NewQuery(`
		UPDATE {{leafen_database_properties}}
		SET [[config]] = json_set(CASE WHEN json_valid([[config]]) AND json_type([[config]]) = 'object' THEN [[config]] ELSE '{}' END, '$.ownerPropertyId', {:owner})
		WHERE [[id]] = {:verification}
	`).Bind(dbx.Params{"owner": found.Owner, "verification": found.Verification}).Execute()
	return link.carried, err
}

// follow has the data source name its pair, and its pages be as verified as
// their values say.
func (found unnamedVerification) follow(app core.App, now time.Time) error {
	if err := settleEarlierVerifications(app, found.OwnerID, found.PageID, found.Verification, "", ""); err != nil {
		return err
	}
	if _, err := found.name(app); err != nil {
		return err
	}
	return publishWorkspaceArchiveWikiVerification(app, found.OwnerID, found.PageID, found.Verification, now)
}

// verificationCellStart is when a Verification value says its page was
// verified from, its cell aliased. A database that names no pair kept one that
// said it was verified and not from when, as the Notion-compatible API's
// without a date did: it was from when the value was written.
func verificationCellStart(alias string) string {
	return `COALESCE(NULLIF(json_extract(` + alias + `.[[value]], '$.date.start'), ''), strftime('%Y-%m-%dT%H:%M:%fZ', ` + alias + `.[[updated]] / 1000.0, 'unixepoch'))`
}

// settleEarlierVerifications writes the values of a database that named no
// pair the way Leafen keeps them in one that does, of the rows after one
// through another, or of all with neither: one an earlier version brought from
// Notion as run out, which its end says, as verified until then, and one that
// doesn't say from when (verificationCellStart) saying it.
func settleEarlierVerifications(app core.App, ownerID, pageID, propertyID, after, through string) error {
	rows := ""
	if through != "" {
		rows = ` AND [[row_id]] > {:after} AND [[row_id]] <= {:through}`
	}
	among := ` WHERE [[owner]] = {:ownerId} AND [[page_id]] = {:pageId} AND [[property_id]] = {:propertyId}` + rows
	for _, settled := range []string{
		`SET [[value]] = json_set([[value]], '$.state', 'verified')` + among + `
			AND json_extract([[value]], '$.state') = 'expired' AND unixepoch(json_extract([[value]], '$.date.end')) <= unixepoch()`,
		`SET [[value]] = json_set([[value]], '$.date', json_object('start', ` + verificationCellStart("{{leafen_database_row_values}}") + `,
				'end', json_extract([[value]], '$.date.end'), 'time_zone', json_extract([[value]], '$.date.time_zone')))` + among + `
			AND json_extract([[value]], '$.state') = 'verified' AND COALESCE(json_extract([[value]], '$.date.start'), '') = ''`,
	} {
		if _, err := app.DB().NewQuery(`UPDATE {{leafen_database_row_values}} ` + settled).Bind(dbx.Params{
			"ownerId": ownerID, "pageId": pageID, "propertyId": propertyID, "after": after, "through": through,
		}).Execute(); err != nil {
			return err
		}
	}
	return nil
}
