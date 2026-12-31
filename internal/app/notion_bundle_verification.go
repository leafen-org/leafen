package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
)

// A bundle moved into a workspace that has pages brings what it says is
// verified, as one put whole into an empty workspace does
// (workspace_archive_verification.go). The engine reads a database's
// Verification values without who verified each, and nothing of a page or a
// database verified on its own; the staged workspace has them all. Before,
// a moved database's cells said its pages were verified, and none was.
//
// Its people are the plan's: a member it maps them to, or their kept name.

// notionBundleVerifiedKey is what the last run wrote of a page's or a
// database's own verification, by the ID the engine was shown for it.
const notionBundleVerifiedKey = "verification:"

// verifications brings the staged workspace's verifications over.
func (mover *notionBundleMover) verifications() error {
	if err := mover.verificationValues(); err != nil {
		return err
	}
	return mover.ownVerifications()
}

// verificationValues has each moved database name its Verification property
// and that one's Owner, and its values say who verified them.
func (mover *notionBundleMover) verificationValues() error {
	names := mover.names
	stored := []struct {
		ID           string `db:"id"`
		Verification string `db:"verification"`
		Owner        string `db:"owner_property"`
	}{}
	if err := names.app.DB().NewQuery(`
		SELECT [[id]], [[wiki_verification_property_id]] AS [[verification]], [[wiki_owner_property_id]] AS [[owner_property]]
		FROM {{leafen_data_sources}} WHERE [[workspace_id]] = {:workspace} AND [[wiki_verification_property_id]] != '' ORDER BY [[id]]
	`).Bind(dbx.Params{"workspace": names.ids.stagingID}).All(&stored); err != nil {
		return err
	}
	for _, held := range stored {
		source, err := names.source(held.ID)
		if err != nil {
			return err
		}
		// A database joined to another goes by that one's settings.
		if _, joined := mover.run.mergeTarget(source.Database); source.Native == "" || joined {
			continue
		}
		link := verificationSourceLink{source: source.Native}
		if link.verification, err = names.property(source, held.ID, held.Verification); err != nil {
			return err
		}
		if link.owner, err = names.property(source, held.ID, held.Owner); err != nil {
			return err
		}
		if link.verification == "" {
			continue
		}
		if err := mover.verifiers(held.ID, held.Verification, link); err != nil {
			return err
		}
		named, found, err := loadVerificationSourceProperties(names.app, source.Native)
		if err != nil {
			return err
		}
		if found && named.Verification != "" {
			continue
		}
		pageID, err := notionMigrationDataSourcePage(names.app, source.Native)
		if err != nil {
			return err
		}
		if err := link.name(names.app); err != nil {
			return err
		}
		if err := publishWorkspaceArchiveWikiVerification(names.app, mover.authorization.OwnerID, pageID, link.verification, mover.now); err != nil {
			return err
		}
	}
	return nil
}

// verifiers has a moved database's Verification values say who verified them
// and that they were, where each is still as the bundle's: the engine reads
// one that ran out as expired, which is no value Leafen writes.
func (mover *notionBundleMover) verifiers(stagedID, stagedProperty string, link verificationSourceLink) error {
	app := mover.names.app
	cells := []struct {
		Row   string `db:"row_id"`
		Value string `db:"value"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[cell]].[[row_id]], [[cell]].[[value]] FROM {{leafen_data_sources}} AS [[source]]
		JOIN {{leafen_database_row_values}} AS [[cell]] ON [[cell]].[[owner]] = [[source]].[[owner]]
			AND [[cell]].[[page_id]] = [[source]].[[page_id]] AND [[cell]].[[property_id]] = {:property}
		WHERE [[source]].[[id]] = {:source} ORDER BY [[cell]].[[row_id]]
	`).Bind(dbx.Params{"source": stagedID, "property": stagedProperty}).All(&cells); err != nil {
		return err
	}
	for _, cell := range cells {
		staged := storedVerificationValue{}
		if json.Unmarshal([]byte(cell.Value), &staged) != nil || staged.State != "verified" {
			continue
		}
		rowID, _, err := mover.names.became("row", cell.Row, stagedID)
		if err != nil {
			return err
		}
		if rowID == "" {
			continue
		}
		var current string
		if found, err := queryRow(app.DB().NewQuery(`SELECT [[value]] FROM {{leafen_database_row_values}} WHERE [[row_id]] = {:row} AND [[property_id]] = {:property}`).
			Bind(dbx.Params{"row": rowID, "property": link.verification}), &current); err != nil {
			return err
		} else if !found {
			continue
		}
		here := storedVerificationValue{}
		if json.Unmarshal([]byte(current), &here) != nil || here.VerifiedBy != "" || here.State == "unverified" || !staged.sameTimes(here) {
			continue
		}
		value := map[string]any{"state": staged.State, "date": staged.Date}
		verifier, err := mover.person(staged.VerifiedBy)
		if err != nil {
			return err
		}
		if verifier != "" {
			value["verified_by"] = verifier
		} else if here.State == staged.State {
			continue
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			return err
		}
		if _, err := app.DB().NewQuery(`UPDATE {{leafen_database_row_values}} SET [[value]] = {:value} WHERE [[row_id]] = {:row} AND [[property_id]] = {:property}`).
			Bind(dbx.Params{"value": string(encoded), "row": rowID, "property": link.verification}).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// storedVerificationValue is a Verification value as it is kept.
type storedVerificationValue struct {
	State      string                                 `json:"state"`
	VerifiedBy string                                 `json:"verified_by"`
	Date       *notionDatabaseRowPageVerificationDate `json:"date"`
}

// sameTimes is whether two values are of one verification: from and until the
// same times, however each writes them.
func (value storedVerificationValue) sameTimes(other storedVerificationValue) bool {
	times := func(value storedVerificationValue) [2]int64 {
		read, date := [2]int64{}, value.Date
		if date == nil {
			return read
		}
		if at, err := time.Parse(time.RFC3339Nano, date.Start); err == nil {
			read[0] = at.UnixMilli()
		}
		if date.End != nil {
			if at, err := time.Parse(time.RFC3339Nano, *date.End); err == nil {
				read[1] = at.UnixMilli()
			}
		}
		return read
	}
	return times(value) == times(other)
}

// person is who someone of the staged workspace is here: the member the plan
// gives them, or the name they are kept by; "" for one the plan leaves out.
func (mover *notionBundleMover) person(stagedID string) (string, error) {
	if stagedID = strings.TrimSpace(stagedID); stagedID == "" {
		return "", nil
	}
	shown := stagedID
	if !validImportedPeopleSourceID(stagedID) {
		var err error
		if shown, err = notionCompatibleUserID(stagedID); err != nil {
			return "", err
		}
	}
	if member := mover.run.member(shown); member != "" {
		return member, nil
	}
	kept := mover.run.plate(shown)
	if kept == "" {
		return "", nil
	}
	// Named as the staged workspace names them: they may be on nothing else moved.
	profiles, err := readCanonicalActorProfiles(mover.names.app, []string{stagedID})
	if err != nil {
		return "", err
	}
	for _, profile := range profiles {
		if err := keepWorkspaceImportArchivePersonName(mover.names.app, mover.authorization.WorkspaceID,
			map[string]any{"id": kept, "displayName": profile.DisplayName}); err != nil {
			return "", err
		}
	}
	return kept, nil
}

// ownVerifications brings the verifications pages and databases keep on their
// own. A run again takes what the bundle changed since, but where one was
// verified or unverified here meanwhile.
func (mover *notionBundleMover) ownVerifications() error {
	names, app := mover.names, mover.names.app
	stored := []struct {
		Page         string `db:"page"`
		Row          string `db:"row_source"`
		Source       string `db:"source"`
		Verification string `db:"verification"`
	}{}
	line := func(alias, page, source string) string {
		return `json_extract(` + workspaceExportVerificationPatch(alias, page, source, "TRUE") + `, '$.verification')`
	}
	if err := app.DB().NewQuery(`
		SELECT * FROM (
			SELECT [[page]].[[id]] AS [[page]], [[page]].[[data_source_id]] AS [[row_source]], '' AS [[source]],
				COALESCE(` + line("[[page]]", "[[page]].[[id]]", "''") + `, '') AS [[verification]]
			FROM {{leafen_pages}} AS [[page]]
			LEFT JOIN {{leafen_data_sources}} AS [[verifying]] ON [[verifying]].[[id]] = [[page]].[[data_source_id]]
			WHERE [[page]].[[workspace]] = {:workspace} AND [[page]].[[in_trash]] = FALSE AND COALESCE([[verifying]].[[wiki_verification_property_id]], '') = ''
			UNION ALL
			SELECT [[held]].[[page_id]], '', [[held]].[[id]], COALESCE(` + line("[[held]]", "[[held]].[[page_id]]", "[[held]].[[id]]") + `, '')
			FROM {{leafen_data_sources}} AS [[held]] WHERE [[held]].[[workspace_id]] = {:workspace}
		) WHERE [[verification]] != '' ORDER BY [[page]], [[source]]
	`).Bind(dbx.Params{"workspace": names.ids.stagingID}).All(&stored); err != nil {
		return err
	}
	brought := map[string]bool{}
	for _, held := range stored {
		target, err := mover.verified(held.Page, held.Row, held.Source)
		if err != nil {
			return err
		}
		if target.PageID == "" {
			continue
		}
		given, read := archiveVerification{}, &archiveVerification{}
		if err := json.Unmarshal([]byte(held.Verification), &given); err != nil {
			return err
		}
		read.VerifiedAt, read.ExpiresAt = given.VerifiedAt, given.ExpiresAt
		if read.VerifiedBy, err = mover.person(given.VerifiedBy); err != nil {
			return err
		}
		for _, owner := range given.Owners {
			person, err := mover.person(owner)
			if err != nil {
				return err
			}
			if person != "" && !slices.Contains(read.Owners, person) {
				read.Owners = append(read.Owners, person)
			}
		}
		brought[wikiVerificationSubject(target.PageID, target.DataSourceID)] = true
		if err := mover.keepOwnVerification(target, read, held.Verification); err != nil {
			return err
		}
	}
	return mover.takeOwnVerifications(brought)
}

// verified is what a staged page or database that is verified on its own
// became here; the zero target for one that didn't move.
func (mover *notionBundleMover) verified(pageID, rowSource, dataSourceID string) (verificationTarget, error) {
	var err error
	target := verificationTarget{}
	switch {
	case dataSourceID != "":
		source, sourceErr := mover.names.source(dataSourceID)
		if _, joined := mover.run.mergeTarget(source.Database); sourceErr != nil || source.Native == "" || joined {
			return target, sourceErr
		}
		target.DataSourceID = source.Native
		target.PageID, err = notionMigrationDataSourcePage(mover.names.app, source.Native)
	case rowSource != "":
		target.PageID, _, err = mover.names.became("row", pageID, rowSource)
	default:
		target.PageID, err = mover.names.page(pageID)
	}
	return target, err
}

// keepOwnVerification gives a moved page or database the bundle's
// verification, said as it was read (text): the first time where it has none,
// and again as the bundle's changes, while it is verified from and until when
// the last run left it.
func (mover *notionBundleMover) keepOwnVerification(target verificationTarget, brought *archiveVerification, text string) error {
	app := mover.names.app
	version := notionBundleSettingVersion{ids: mover.names.ids, key: notionBundleVerifiedKey + wikiVerificationSubject(target.PageID, target.DataSourceID)}
	last, err := version.last()
	if err != nil {
		return err
	}
	stored, way, err := loadStoredVerification(app, target)
	if errors.Is(err, sql.ErrNoRows) || way.ByProperty {
		return nil
	}
	if err != nil {
		return err
	}
	bundle, here, _ := strings.Cut(last, " ")
	standing := func(stored storedPageVerification) string {
		return notionBundleSettingHash(stored.VerifiedAt + "\n" + stored.ExpiresAt)
	}
	if last == "" && stored.VerifiedAt != "" || last != "" && (bundle == notionBundleSettingHash(text) || here != standing(stored)) {
		return nil
	}
	if err := keepWorkspaceImportVerification(app, target, mover.authorization.PrincipalID, brought, mover.now); err != nil {
		return err
	}
	if stored, _, err = loadStoredVerification(app, target); err != nil {
		return err
	}
	return version.keep(notionBundleSettingHash(text)+" "+standing(stored), mover.now)
}

// takeOwnVerifications takes away those an earlier run brought that the
// bundle has no more.
func (mover *notionBundleMover) takeOwnVerifications(brought map[string]bool) error {
	subjects, err := mover.settingsKept(notionBundleVerifiedKey)
	if err != nil {
		return err
	}
	for _, subject := range subjects {
		if brought[subject] {
			continue
		}
		target := verificationTarget{}
		target.PageID, target.DataSourceID, _ = strings.Cut(subject, ":")
		if err := mover.keepOwnVerification(target, &archiveVerification{}, ""); err != nil {
			return err
		}
	}
	return nil
}

// notionBundleVerifiersApart takes who verified a page out of an answer's
// Verification values: the engine, which can't name them, would report each
// as left behind, and verifiers brings them.
func notionBundleVerifiersApart(value any) {
	notionBundleObjects(value, func(object map[string]any) {
		if verification, ok := object[graphValueTypeVerification].(map[string]any); ok && object["type"] == graphValueTypeVerification {
			delete(verification, "verified_by")
		}
	})
}
