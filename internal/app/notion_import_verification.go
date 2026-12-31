package app

import (
	"encoding/json"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database moved from Notion is as verified as it was there: its values say
// who verified each page, from when and until when, and its pages follow them
// as they are published, by the rule an archive's do
// (workspace_archive_verification.go). Before, the cells alone said a page was
// verified, by no one, and one that had run out held a state Leafen writes
// nowhere: the page's own mark, the list of verified pages and the reminder
// as one runs out had nothing of it.

// notionImportVerificationValue reads a Notion verification into the value
// Leafen keeps, and whether nothing of it was left: who verified by the ID a
// person value names them by (notionProviderUserReference), whom the plan then
// makes a member or keeps by name, and one that ran out as verified until
// then, which it reads as run out by.
func notionImportVerificationValue(raw json.RawMessage) (map[string]any, bool) {
	verification := struct {
		State      string              `json:"state"`
		VerifiedBy *notionProviderUser `json:"verified_by"`
		Date       *struct {
			Start string  `json:"start"`
			End   *string `json:"end"`
		} `json:"date"`
	}{}
	if json.Unmarshal(raw, &verification) != nil {
		return nil, false
	}
	switch verification.State {
	case "verified", "unverified", "expired":
	default:
		return nil, false
	}
	value, complete := map[string]any{"state": verification.State}, true
	if verification.State == "unverified" {
		return value, complete
	}
	if verification.Date != nil {
		date, end, err := notionDatabaseRowPageVerificationDateValue(&notionDatabaseRowPageVerificationDate{
			Start: verification.Date.Start, End: verification.Date.End,
		})
		if err != nil {
			complete = false
		} else {
			value["date"] = date
			if end != nil {
				value["state"] = "verified"
			}
		}
	}
	if verification.VerifiedBy != nil && strings.TrimSpace(verification.VerifiedBy.ID) != "" {
		value["verified_by"] = notionMigrationKeptID(verification.VerifiedBy.ID)
	}
	return value, complete
}

// nameNotionImportVerifications has each database an import made name its
// Verification property and that one's Owner, as the job's pages are
// published, and its pages follow their values (database_verification_naming.go).
// A bundle's own say theirs (notion_bundle_verification.go). A run again
// leaves a database that names one already, whose pages follow what it writes.
func nameNotionImportVerifications(app core.App, job storedJob, payload notionImportJobPayload, now time.Time) error {
	if staging, err := notionBundleStagingID(app, payload.ConnectionID); err != nil || staging != "" {
		return err
	}
	unnamed, err := unnamedVerifications(app, `[[source]].[[id]] IN (SELECT [[native_id]] FROM {{leafen_notion_import_mappings}}
		WHERE [[job_id]] = {:jobId} AND [[kind]] = 'data_source')`, dbx.Params{"jobId": job.ID})
	if err != nil {
		return err
	}
	for _, found := range unnamed {
		if err := found.follow(app, now); err != nil {
			return err
		}
	}
	return nil
}

// notionVerificationStagedBefore is whether a row's staged value now is the
// verification an earlier version staged as before: from and until the same
// times, without who verified it, and as run out once it had. The source
// didn't change it, so what was changed of it here stays, and who verified it
// is told where it wasn't (tellNotionVerifiers).
func notionVerificationStagedBefore(before, now json.RawMessage) bool {
	was, is := stagedNotionVerification{}, stagedNotionVerification{}
	return json.Unmarshal(before, &was) == nil && json.Unmarshal(now, &is) == nil &&
		was.Type == graphValueTypeVerification && is.Type == graphValueTypeVerification && was.Value.VerifiedBy == "" &&
		(was.Value.State == is.Value.State || was.Value.State == "expired" && is.Value.State == "verified") && was.Value.sameTimes(is.Value)
}

// stagedNotionVerification is a row's staged Verification value.
type stagedNotionVerification struct {
	Type  string                  `json:"type"`
	Value storedVerificationValue `json:"value"`
}

// tellNotionVerifiers has the values an earlier version's run wrote say who
// verified them, and that they were, where each is still as that run left it.
func tellNotionVerifiers(app core.App, job storedJob, payload notionImportJobPayload) error {
	if payload.MigrationRerunSince <= 0 {
		return nil
	}
	cells := []struct {
		RowID      string `db:"row_id"`
		PropertyID string `db:"property_id"`
		Staged     string `db:"staged"`
		Here       string `db:"here"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[cell]].[[row_id]], [[cell]].[[property_id]], [[given]].[[value]] AS [[staged]], [[cell]].[[value]] AS [[here]]
		FROM {{leafen_notion_import_sources}} AS [[source]]
		JOIN {{leafen_notion_import_mappings}} AS [[row]] ON [[row]].[[job_id]] = [[source]].[[job_id]]
			AND [[row]].[[source_id]] = [[source]].[[source_id]] AND [[row]].[[kind]] = 'row'
		JOIN json_each([[source]].[[text]]) AS [[given]] ON json_extract([[given]].[[value]], '$.type') = '` + graphValueTypeVerification + `'
			AND json_extract([[given]].[[value]], '$.value.state') = 'verified'
		JOIN {{leafen_notion_import_mappings}} AS [[property]] ON [[property]].[[job_id]] = [[source]].[[job_id]]
			AND [[property]].[[source_id]] = [[given]].[[key]] AND [[property]].[[kind]] = 'property'
		JOIN {{leafen_database_row_values}} AS [[cell]] ON [[cell]].[[row_id]] = [[row]].[[native_id]]
			AND [[cell]].[[property_id]] = [[property]].[[native_id]]
		WHERE [[source]].[[job_id]] = {:jobId} AND [[source]].[[kind]] = 'row' AND json_valid([[source]].[[text]])
			AND json_extract([[cell]].[[value]], '$.verified_by') IS NULL
		ORDER BY [[cell]].[[row_id]], [[cell]].[[property_id]]
	`).Bind(dbx.Params{"jobId": job.ID}).All(&cells); err != nil {
		return err
	}
	for _, cell := range cells {
		staged, here := stagedNotionVerification{}, storedVerificationValue{}
		if json.Unmarshal([]byte(cell.Staged), &staged) != nil || json.Unmarshal([]byte(cell.Here), &here) != nil ||
			here.State == "unverified" || !staged.Value.sameTimes(here) {
			continue
		}
		value := map[string]any{"state": staged.Value.State, "date": staged.Value.Date}
		if staged.Value.VerifiedBy != "" {
			value["verified_by"] = staged.Value.VerifiedBy
		} else if here.State == staged.Value.State {
			continue
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			return err
		}
		if _, err := app.DB().NewQuery(`UPDATE {{leafen_database_row_values}} SET [[value]] = {:value} WHERE [[row_id]] = {:row} AND [[property_id]] = {:property}`).
			Bind(dbx.Params{"value": string(encoded), "row": cell.RowID, "property": cell.PropertyID}).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// leaveOutNotionVerifiers takes out of the values an import wrote those who
// verified them that its plan leaves out, as their person values go.
func leaveOutNotionVerifiers(app core.App, job storedJob, run *notionMigrationRunPlan) error {
	if run == nil {
		return nil
	}
	left := []string{}
	for id, choice := range run.choices {
		if choice == notionMigrationChoiceClear {
			left = append(left, notionMigrationKeptID(id))
		}
	}
	if len(left) == 0 {
		return nil
	}
	encoded, err := json.Marshal(left)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`
		UPDATE {{leafen_database_row_values}} SET [[value]] = json_remove([[value]], '$.verified_by')
		WHERE [[type]] = '` + graphValueTypeVerification + `' AND [[row_id]] IN (
				SELECT [[native_id]] FROM {{leafen_notion_import_mappings}} WHERE [[job_id]] = {:jobId} AND [[kind]] = 'row')
			AND json_extract([[value]], '$.verified_by') IN (SELECT [[value]] FROM json_each({:left}))
	`).Bind(dbx.Params{"jobId": job.ID, "left": string(encoded)}).Execute()
	return err
}
