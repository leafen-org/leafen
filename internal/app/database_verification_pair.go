package app

import (
	"database/sql"
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A data source's Verification and the Owner it names are a pair, a wiki's
// as any database's: deleting either asks once and sends
// both to Deleted properties at the same moment; undoing that deletion
// brings both back, while restoring one from Deleted properties brings that
// one alone; and while either is out of Deleted properties the database
// takes no other Verification. The data source keeps naming both while they
// are in Deleted properties, so a pair restored works as before.

// verificationPairNames is what a data source names for its pages'
// verification: its Verification and its Owner, each kept only while it is
// still that kind in that data source and isn't being deleted for good.
type verificationPairNames struct {
	Source       string `db:"id"`
	Verification string `db:"verification"`
	Owner        string `db:"owner"`
}

// verificationPairSQL reads the pairs of the data sources named in
// {:sources}, a JSON list.
const verificationPairSQL = `
	SELECT [[source]].[[id]],
		CASE WHEN EXISTS (` + verificationPairMemberSQL + `
			AND [[member]].[[id]] = [[source]].[[wiki_verification_property_id]] AND [[member]].[[type]] = 'verification')
			THEN [[source]].[[wiki_verification_property_id]] ELSE '' END AS [[verification]],
		CASE WHEN EXISTS (` + verificationPairMemberSQL + `
			AND [[member]].[[id]] = [[source]].[[wiki_owner_property_id]] AND [[member]].[[type]] = 'person')
			THEN [[source]].[[wiki_owner_property_id]] ELSE '' END AS [[owner]]
	FROM {{leafen_data_sources}} AS [[source]]
	WHERE [[source]].[[id]] IN (SELECT [[value]] FROM json_each({:sources}))
		AND [[source]].[[wiki_verification_property_id]] != '' AND [[source]].[[wiki_owner_property_id]] != ''`

const verificationPairMemberSQL = `SELECT 1 FROM {{leafen_database_properties}} AS [[member]]
	WHERE [[member]].[[data_source_id]] = [[source]].[[id]]
		AND NOT EXISTS (SELECT 1 FROM {{leafen_database_property_trash}} AS [[going]]
			WHERE [[going]].[[property_id]] = [[member]].[[id]] AND [[going]].[[deleting]] = 1)`

func loadVerificationPairs(app core.App, sources []string) (map[string]verificationPairNames, error) {
	pairs := map[string]verificationPairNames{}
	if len(sources) == 0 {
		return pairs, nil
	}
	encoded, err := json.Marshal(sources)
	if err != nil {
		return nil, err
	}
	stored := []verificationPairNames{}
	if err := app.DB().NewQuery(verificationPairSQL).Bind(dbx.Params{"sources": string(encoded)}).All(&stored); err != nil {
		return nil, err
	}
	for _, pair := range stored {
		if pair.Verification != "" && pair.Owner != "" {
			pairs[pair.Source] = pair
		}
	}
	return pairs, nil
}

// other is the other of the pair a property is in, or "".
func (pair verificationPairNames) other(propertyID string) string {
	switch propertyID {
	case "":
		return ""
	case pair.Verification:
		return pair.Owner
	case pair.Owner:
		return pair.Verification
	}
	return ""
}

// verificationPartnerOf is the other of the pair a property of a data
// source is in, in Deleted properties or not, or "".
func verificationPartnerOf(app core.App, dataSourceID, propertyID string) (string, error) {
	pairs, err := loadVerificationPairs(app, []string{dataSourceID})
	if err != nil {
		return "", err
	}
	return pairs[dataSourceID].other(propertyID), nil
}

// errVerificationPairTypeKept refuses giving either of a pair another type,
// as both are locked ("유형 🔒 인증", "유형 🔒 사람", and no "유형 변경" in
// either column's menu).
var errVerificationPairTypeKept = graphInputError(errorCodeGraphInvalid, "A Verification and its Owner keep their type.")

// refuseKeptPropertyType refuses changing the type of a property that keeps
// it: a task database's own (databaseTaskRoleTypeLocked) and either of a
// Verification pair, a wiki's as any database's, in Deleted properties or
// not. Every way a type changes — the screen, the Notion-compatible API, an
// agent — comes through here (recordDatabasePropertyConversion).
func refuseKeptPropertyType(app core.App, dataSourceID, propertyID, from, to string) error {
	if locked, err := databaseTaskRoleTypeLocked(app, dataSourceID, propertyID, from, to); err != nil {
		return err
	} else if locked {
		return graphInputError(errorCodeGraphInvalid, "This property belongs to the database's type, so its type can't change.")
	}
	if partner, err := verificationPartnerOf(app, dataSourceID, propertyID); err != nil {
		return err
	} else if partner != "" {
		return errVerificationPairTypeKept
	}
	return nil
}

// verificationPartnerTaken is the other of a deleted property's pair that
// its deletion takes along: one out of Deleted properties that the person
// may change and that isn't one of a task database's own properties, which
// stay; "" for none.
func verificationPartnerTaken(app core.App, target databasePropertyTrashTarget, actorID string) (string, error) {
	partner, err := verificationPartnerOf(app, target.DataSourceID, target.ID)
	if err != nil || partner == "" {
		return "", err
	}
	var trashed int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_database_property_trash}} WHERE [[property_id]] = {:id}`).
		Bind(dbx.Params{"id": partner}).Row(&trashed); err != nil || trashed != 0 {
		return "", err
	}
	if role, err := databaseTaskRoleProperty(app, target.DataSourceID, partner); err != nil || role {
		return "", err
	}
	// One kept from this person stays as it is, its deletion theirs alone.
	if actorID != "" {
		if err := refuseRestrictedPropertyEdit(app, actorID, partner); err != nil {
			if storageFailure(err) {
				return "", err
			}
			return "", nil
		}
	}
	return partner, nil
}

// verificationPartnerDeletedWith is the other of a deleted property's pair
// when it went to Deleted properties at the same moment and is still there,
// which undoing the deletion brings back with it; "" otherwise.
func verificationPartnerDeletedWith(app core.App, target databasePropertyTrashTarget) (string, error) {
	partner, err := verificationPartnerOf(app, target.DataSourceID, target.ID)
	if err != nil || partner == "" {
		return "", err
	}
	var deletedAt int64
	err = app.DB().NewQuery(`
		SELECT [[deleted_at]] FROM {{leafen_database_property_trash}} WHERE [[property_id]] = {:id} AND [[deleting]] = 0
	`).Bind(dbx.Params{"id": partner}).Row(&deletedAt)
	if errors.Is(err, sql.ErrNoRows) || err == nil && deletedAt != target.DeletedAt {
		return "", nil
	}
	return partner, err
}

// markVerificationPairs tells a read, on each Verification and Owner of a
// pair, the other one ("verificationPair"), in Deleted properties or not:
// the app takes the other off the screen with the one deleted, names it in
// the question, and offers no other Verification while either is out of
// Deleted properties.
func markVerificationPairs(app core.App, items []graphReadItem) error {
	sources := []string{}
	for _, item := range items {
		if item.Kind != graphReadKindProperty {
			continue
		}
		if source, _ := item.Value["dataSourceId"].(string); source != "" && !containsString(sources, source) {
			sources = append(sources, source)
		}
	}
	pairs, err := loadVerificationPairs(app, sources)
	if err != nil || len(pairs) == 0 {
		return err
	}
	for _, item := range items {
		if item.Kind != graphReadKindProperty {
			continue
		}
		source, _ := item.Value["dataSourceId"].(string)
		id, _ := item.Value["id"].(string)
		if other := pairs[source].other(id); other != "" {
			item.Value["verificationPair"] = other
		}
	}
	return nil
}
