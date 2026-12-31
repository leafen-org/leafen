package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/google/uuid"
)

// storedVerificationSource is what a data source names for its pages'
// verification (schema_baseline.json).
type storedVerificationSource struct {
	ID           string `db:"id"`
	Wiki         bool   `db:"wiki"`
	Verification string `db:"wiki_verification_property_id"`
	Owner        string `db:"wiki_owner_property_id"`
}

// propertiesTrashedKey carries the properties a change sends to Deleted
// properties once it is applied, apart from its operations, as the
// Notion-compatible API and MCP remove one (withPropertiesTrashed).
type propertiesTrashedKey struct{}

// withPropertiesTrashed names the properties the change planned in ctx
// sends to Deleted properties, which its planning fills in: a Verification
// or Owner among them names nothing for the change's new Verification.
func withPropertiesTrashed(ctx context.Context, trashed *[]string) context.Context {
	return context.WithValue(ctx, propertiesTrashedKey{}, trashed)
}

// propertiesTrashedBy is the properties the change planned in ctx sends to
// Deleted properties once it is applied (withPropertiesTrashed).
func propertiesTrashedBy(ctx context.Context) map[string]bool {
	ids := map[string]bool{}
	if ctx == nil {
		return ids
	}
	if trashed, ok := ctx.Value(propertiesTrashedKey{}).(*[]string); ok && trashed != nil {
		for _, id := range *trashed {
			ids[id] = true
		}
	}
	return ids
}

type verificationSourceLink struct {
	source, verification, owner string
	// backfill: the source was there before the change, so its pages
	// verified one by one carry their verification into the new values.
	backfill bool
	// replaces is the data source's own Verification in Deleted properties
	// that the new one brings back, and ownerBack its Owner coming back from
	// there with it (database_verification_pair_return.go).
	replaces, ownerBack *deletedPairMember
	// ownerConfig is the settings of an Owner made with it, "" for one kept.
	ownerConfig string
	// wiki: the data source is a wiki's.
	wiki bool
	// named: the data source names the pair.
	named bool
	// carried is how many pages' own verification or owners became values.
	carried int
}

// planDatabaseVerificationProperties gives a database's new Verification
// property what it comes with: the data source names it and an Owner
// property — the one it names already, or a new one named "Owner" whatever
// the language of the person adding it (generatedNames) — so its
// pages' verification follows the values. A page
// verified on its own before keeps its verification and owners, now as the
// values. Removing the named Verification or Owner property unnames it;
// neither takes another type (refuseKeptPropertyType). A database naming a Verification property out of
// Deleted properties keeps that one, a wiki's as any; another is a plain
// property — the second of two a change makes too, so a data source has one
// Owner (2026-11-12: two made at once took "Owner" and "Owner 1"). One whose
// own is in Deleted properties brings it back in the new one, with its Owner
// (database_verification_pair_return.go).
// A Verification or Owner the same change removes or retypes names nothing.
// The data source names the pair as soon as the change has made it and before
// it writes the data source's rows, so a page the same change makes or
// verifies is verified as one of a later change is (databaseVerificationLinks).
func planDatabaseVerificationProperties(
	ctx context.Context, app core.App, principalID string, operations []graphOperation,
) ([]graphOperation, *databaseVerificationLinks, error) {
	sources := map[string]*storedVerificationSource{}
	loadSource := func(id string) (*storedVerificationSource, error) {
		if source, known := sources[id]; known {
			return source, nil
		}
		source := &storedVerificationSource{}
		err := app.DB().NewQuery(`
			SELECT [[id]], [[wiki]], [[wiki_verification_property_id]], [[wiki_owner_property_id]]
			FROM {{leafen_data_sources}} WHERE [[id]] = {:id}
		`).Bind(dbx.Params{"id": id}).One(source)
		if errors.Is(err, sql.ErrNoRows) {
			source = nil
		} else if err != nil {
			return nil, err
		}
		sources[id] = source
		return source, nil
	}
	// A property in the trash names nothing: a Verification added after its
	// named one was deleted takes an Owner of its own (2026-11-04: the new one
	// stayed unnamed, its Owner never made).
	propertyType := func(id string) (string, error) {
		var current string
		err := app.DB().NewQuery(`
			SELECT [[type]] FROM {{leafen_database_properties}}
			WHERE [[id]] = {:id} AND NOT EXISTS (SELECT 1 FROM {{leafen_database_property_trash}} WHERE [[property_id]] = {:id})
		`).Bind(dbx.Params{"id": id}).Row(&current)
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil
		}
		return current, err
	}

	// unnamed is each property the change removes or makes another type,
	// which names nothing once it is applied; verifications is each one it
	// makes a Verification.
	unnamed := []string{}
	gone := propertiesTrashedBy(ctx)
	verifications := []*graphProperty{}
	for _, operation := range operations {
		switch {
		case operation.Kind == graphOperationKindDeleteProperty && operation.PropertyDeletion != nil:
			unnamed = append(unnamed, operation.PropertyDeletion.ID)
			gone[operation.PropertyDeletion.ID] = true
		case operation.Kind == graphOperationKindUpsertProperty && operation.Property != nil:
			property := operation.Property
			current, err := propertyType(property.ID)
			if err != nil {
				return nil, nil, err
			}
			if current != "" && current != property.Type {
				unnamed = append(unnamed, property.ID)
				gone[property.ID] = true
			}
			if property.Type == graphValueTypeVerification && current != graphValueTypeVerification {
				verifications = append(verifications, property)
			}
		}
	}
	// named is a property the data source names that stays the type it
	// names it as.
	named := func(id, wanted string) (bool, error) {
		if id == "" || gone[id] {
			return false, nil
		}
		current, err := propertyType(id)
		return current == wanted, err
	}
	links := []verificationSourceLink{}
	linked := map[string]bool{}
	added := []graphOperation{}
	for _, property := range verifications {
		if linked[property.DataSourceID] {
			continue
		}
		source, err := loadSource(property.DataSourceID)
		if err != nil {
			return nil, nil, err
		}
		if source != nil && source.Verification != property.ID {
			if kept, err := named(source.Verification, graphValueTypeVerification); err != nil {
				return nil, nil, err
			} else if kept {
				continue
			}
		}
		linked[property.DataSourceID] = true
		link := verificationSourceLink{
			source: property.DataSourceID, verification: property.ID, backfill: source != nil, wiki: source != nil && source.Wiki,
		}
		if source != nil {
			if kept, err := named(source.Owner, graphValueTypePerson); err != nil {
				return nil, nil, err
			} else if kept {
				link.owner = source.Owner
			}
		}
		if link, err = verificationPairComingBack(app, link, source, gone); err != nil {
			return nil, nil, err
		}
		// A new Owner reads as each page's creator until it names someone
		// ("기본값: 생성자"), the creator showing in every row at once. A wiki's is
		// named as its own was made, "소유자" on a Korean screen, where another
		// database's is "Owner" in every language.
		if link.owner == "" {
			names := generatedNamesFor(ctx, app, principalID)
			name := names.VerificationOwner
			if source != nil && source.Wiki {
				name = names.Wiki.Owner
			}
			link.owner, link.ownerConfig = uuid.NewString(), `{"defaultCreator":true}`
			added = append(added, graphOperation{Kind: graphOperationKindUpsertProperty, Property: &graphProperty{
				ID: link.owner, DataSourceID: property.DataSourceID, Type: graphValueTypePerson,
				Name: name, Position: property.Position + "耀",
				Config: json.RawMessage(link.ownerConfig),
			}})
		}
		// The Verification property says which is its Owner, so the app fills
		// the owner as the server does, at once.
		config := map[string]any{}
		if len(property.Config) > 0 && json.Unmarshal(property.Config, &config) != nil {
			config = map[string]any{}
		}
		config["ownerPropertyId"] = link.owner
		encoded, err := json.Marshal(config)
		if err != nil {
			return nil, nil, err
		}
		property.Config = encoded
		links = append(links, link)
	}
	if len(links) == 0 && len(unnamed) == 0 {
		return operations, nil, nil
	}
	operations, err := placeReturningVerificationPairs(app, operations, links)
	if err != nil {
		return nil, nil, err
	}
	showVerificationOwners(operations, links)
	operations = append(operations, added...)
	return verificationPairsBeforeRows(operations, links), &databaseVerificationLinks{
		links: links, unnamed: unnamed, principalID: principalID,
	}, nil
}

// verifiedDatabasePage is a database's page verified, or given owners, one
// by one.
type verifiedDatabasePage struct {
	RowID       string `db:"row_id"`
	Owner       string `db:"owner"`
	WorkspaceID string `db:"workspace_id"`
	PageID      string `db:"page_id"`
	VerifiedAt  string `db:"verified_at"`
	VerifiedBy  string `db:"verified_by"`
	ExpiresAt   string `db:"verification_expires_at"`
	// Later: the value says it was verified after the page was, on its own.
	Later bool `db:"later"`
	// Owned is the Owner value, "" for none.
	Owned string `db:"owned"`
}

// carryPageVerificationIntoValues writes the verification and owners of a
// database's pages verified one by one as its new Verification and Owner
// values, which the page then follows, and drops the page's own owners. Where
// a value says verified too, as in a database brought before it named its
// pair, the later of the two stands, the page's own when the times don't tell;
// and whoever an Owner value names stays, the page's own owners after them.
func carryPageVerificationIntoValues(app core.App, link *verificationSourceLink) error {
	pages := []verifiedDatabasePage{}
	if err := app.DB().NewQuery(`
		SELECT [[row]].[[id]] AS [[row_id]], [[row]].[[owner]], [[row]].[[workspace_id]], [[row]].[[page_id]],
			[[page]].[[verified_at]], [[page]].[[verified_by]], [[page]].[[verification_expires_at]],
			COALESCE([[page]].[[verified_at]] != '' AND json_extract([[cell]].[[value]], '$.state') = 'verified'
				AND unixepoch(` + verificationCellStart("[[cell]]") + `, 'subsec') > unixepoch([[page]].[[verified_at]], 'subsec'), FALSE) AS [[later]],
			COALESCE([[owned]].[[value]], '') AS [[owned]]
		FROM {{leafen_database_rows}} AS [[row]]
		JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = [[row]].[[id]]
		LEFT JOIN {{leafen_database_row_values}} AS [[cell]] ON [[cell]].[[row_id]] = [[row]].[[id]] AND [[cell]].[[property_id]] = {:verification}
		LEFT JOIN {{leafen_database_row_values}} AS [[owned]] ON [[owned]].[[row_id]] = [[row]].[[id]] AND [[owned]].[[property_id]] = {:owner}
		WHERE ` + databaseSourceRowsSQL("[[row]]", "{:source}") + ` AND ([[page]].[[verified_at]] != '' OR EXISTS (
			SELECT 1 FROM {{leafen_wiki_page_owners}} AS [[owners]]
			WHERE [[owners]].[[page_id]] = [[row]].[[id]] AND [[owners]].[[data_source_id]] = ''))
	`).Bind(dbx.Params{"source": link.source, "verification": link.verification, "owner": link.owner}).All(&pages); err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	write := func(page verifiedDatabasePage, propertyID, valueType string, value []byte) error {
		_, err := app.DB().NewQuery(`
			INSERT INTO {{leafen_database_row_values}}
				([[owner]], [[workspace_id]], [[page_id]], [[row_id]], [[property_id]], [[type]], [[value]], [[created]], [[updated]])
			VALUES ({:owner}, {:workspace}, {:page}, {:row}, {:property}, {:type}, {:value}, {:now}, {:now})
			ON CONFLICT ([[row_id]], [[property_id]]) DO UPDATE SET [[type]] = excluded.[[type]], [[value]] = excluded.[[value]],
				[[updated]] = excluded.[[updated]]
		`).Bind(dbx.Params{
			"owner": page.Owner, "workspace": page.WorkspaceID, "page": page.PageID, "row": page.RowID,
			"property": propertyID, "type": valueType, "value": string(value), "now": now,
		}).Execute()
		return err
	}
	for _, page := range pages {
		owners := []string{}
		if err := app.DB().NewQuery(`SELECT [[user_id]] FROM {{leafen_wiki_page_owners}}
			WHERE {:property} != '' AND [[page_id]] = {:page} AND [[data_source_id]] = '' ORDER BY [[position]], [[user_id]]`).
			Bind(dbx.Params{"page": page.RowID, "property": link.owner}).Column(&owners); err != nil {
			return err
		}
		// A value of one person alone may be that person, out of a list.
		held, one := []any{}, ""
		if json.Unmarshal([]byte(page.Owned), &one) == nil && one != "" {
			held = append(held, one)
		} else if json.Unmarshal([]byte(page.Owned), &held) != nil || held == nil {
			held = []any{}
		}
		encoded, err := json.Marshal(held)
		if err != nil {
			return err
		}
		named := peopleInValue(encoded)
		owners = slices.DeleteFunc(owners, func(owner string) bool { return slices.Contains(named, owner) })
		if len(owners) > 0 {
			people, err := verificationOwnersValue(app, owners)
			if err != nil {
				return err
			}
			value, err := json.Marshal(append(held, people...))
			if err != nil {
				return err
			}
			if err := write(page, link.owner, graphValueTypePerson, value); err != nil {
				return err
			}
		}
		if page.VerifiedAt != "" && !page.Later {
			var end any
			if page.ExpiresAt != "" {
				end = page.ExpiresAt
			}
			value, err := json.Marshal(map[string]any{
				"state": "verified", "verified_by": page.VerifiedBy,
				"date": map[string]any{"start": page.VerifiedAt, "end": end, "time_zone": nil},
			})
			if err != nil {
				return err
			}
			if err := write(page, link.verification, graphValueTypeVerification, value); err != nil {
				return err
			}
		}
		if page.VerifiedAt != "" && !page.Later || len(owners) > 0 {
			link.carried++
		}
		// One naming no Owner has no value to keep the page's owners in.
		if _, err := app.DB().NewQuery(`DELETE FROM {{leafen_wiki_page_owners}}
			WHERE {:property} != '' AND [[page_id]] = {:page} AND [[data_source_id]] = ''`).Bind(dbx.Params{"page": page.RowID, "property": link.owner}).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// showVerificationOwners shows a new Verification's Owner right after it in
// the views the same change makes show the Verification: a view that lists the
// properties it shows would otherwise hide the Owner the server added; an
// Owner coming back from Deleted properties moves there from its old place. A view
// the change makes hide the Verification — another table of the database
// that set what it shows, or the table a view in another layout left behind
// (database_new_property_hiding.go) — hides its Owner with it.
func showVerificationOwners(operations []graphOperation, links []verificationSourceLink) {
	for index, operation := range operations {
		if operation.Kind != graphOperationKindUpsertView || operation.View == nil {
			continue
		}
		config := map[string]any{}
		if json.Unmarshal(operation.View.Config, &config) != nil {
			continue
		}
		changed := placeVerificationOwners(config, links)
		if table := databaseViewKeptTable(config); table != nil && placeVerificationOwners(table, links) {
			changed = true
		}
		if !changed {
			continue
		}
		encoded, err := json.Marshal(config)
		if err != nil {
			continue
		}
		view := *operation.View
		view.Config = encoded
		operations[index].View = &view
	}
}

// placeVerificationOwners puts each Owner where the settings have its
// Verification — right after it in the properties they list, hidden where it
// hides — and tells whether it moved any.
func placeVerificationOwners(config map[string]any, links []verificationSourceLink) bool {
	changed := false
	for _, link := range links {
		for _, key := range []string{"visibleProperties", "propertyOrder"} {
			listed, ok := config[key].([]any)
			if !ok {
				continue
			}
			at, owned := -1, -1
			for position, id := range listed {
				if id == link.verification {
					at = position
				}
				if id == link.owner {
					owned = position
				}
			}
			// One kept from before, an Owner coming back, moves there too.
			if at < 0 || owned >= 0 && (owned == at+1 || link.ownerBack == nil) {
				continue
			}
			next := make([]any, 0, len(listed)+1)
			for position, id := range listed {
				if position != owned {
					next = append(next, id)
				}
				if position == at {
					next = append(next, link.owner)
				}
			}
			config[key] = next
			changed = true
		}
		if hidden, ok := config["hiddenProperties"].([]any); ok && slices.Contains(hidden, any(link.verification)) &&
			!slices.Contains(hidden, any(link.owner)) {
			config["hiddenProperties"], changed = append(hidden, link.owner), true
		}
	}
	return changed
}
