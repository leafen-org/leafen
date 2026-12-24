package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A data source keeps one Verification pair, one property of each kind: a
// Verification made while the data source's own is in Deleted
// properties brings that one back rather than making a second pair. Its
// pages' verification comes back in it, the name typed for it or its type's
// its own; its Owner, in Deleted properties or not, comes back with it, its
// name and values its own, right after it; and Deleted properties hold no
// copy of it, so deleting the pair again leaves one pair there. The new
// Verification keeps the ID the screen gave it, so its column and settings,
// open on it, stay; the one it replaces is deleted for good once its values
// are in the new one.

// deletedPairMember is a Verification or Owner a data source names that is
// in Deleted properties, as stored.
type deletedPairMember struct {
	ID       string `db:"id"`
	PageID   string `db:"page_id"`
	Name     string `db:"name"`
	Position string `db:"position"`
	Config   string `db:"config"`
}

// loadDeletedPairMember is the property, still of the kind, when it is in
// Deleted properties and not being deleted for good; nil otherwise.
func loadDeletedPairMember(app core.App, id, kind string) (*deletedPairMember, error) {
	if id == "" {
		return nil, nil
	}
	member := &deletedPairMember{}
	err := app.DB().NewQuery(`
		SELECT [[property]].[[id]], [[property]].[[page_id]], [[property]].[[name]], [[property]].[[position]], [[property]].[[config]]
		FROM {{leafen_database_properties}} AS [[property]]
		JOIN {{leafen_database_property_trash}} AS [[trash]] ON [[trash]].[[property_id]] = [[property]].[[id]]
		WHERE [[property]].[[id]] = {:id} AND [[property]].[[type]] = {:kind} AND [[trash]].[[deleting]] = 0
	`).Bind(dbx.Params{"id": id, "kind": kind}).One(member)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return member, err
}

// verificationPairComingBack names, for a new Verification, the data
// source's own in Deleted properties that it replaces and the Owner that
// comes back with it, the one it has out of Deleted properties first.
func verificationPairComingBack(
	app core.App, link verificationSourceLink, source *storedVerificationSource, gone map[string]bool,
) (verificationSourceLink, error) {
	if source == nil || source.Verification == link.verification || gone[source.Verification] {
		return link, nil
	}
	replaced, err := loadDeletedPairMember(app, source.Verification, graphValueTypeVerification)
	if err != nil || replaced == nil {
		return link, err
	}
	// Its pages' verification was carried in when it was made.
	link.replaces, link.backfill = replaced, false
	if link.owner == "" && !gone[source.Owner] {
		owner, err := loadDeletedPairMember(app, source.Owner, graphValueTypePerson)
		if err != nil {
			return link, err
		}
		if owner != nil {
			link.owner, link.ownerBack = owner.ID, owner
		}
	}
	return link, nil
}

// placeReturningVerificationPairs adds to a change what bringing its pairs
// back changes before it applies: each Owner coming back right after its
// Verification among the data source's properties, out of the order of the
// page's views that don't list the Verification (which then show it right
// after it, viewPropertyOrder.ts), and the views off the Verification it
// replaces, as deleting that one for good takes them (withDatabaseViewsOffProperties).
func placeReturningVerificationPairs(
	app core.App, operations []graphOperation, links []verificationSourceLink,
) ([]graphOperation, error) {
	for _, link := range links {
		if link.replaces == nil {
			continue
		}
		if owner := link.ownerBack; owner != nil {
			position := owner.Position
			for _, operation := range operations {
				if operation.Kind == graphOperationKindUpsertProperty && operation.Property != nil && operation.Property.ID == link.verification {
					position = operation.Property.Position + "耀"
				}
			}
			operations = append(operations, graphOperation{Kind: graphOperationKindUpsertProperty, Property: &graphProperty{
				ID: owner.ID, DataSourceID: link.source, Type: graphValueTypePerson, Name: owner.Name, Position: position,
				Config: json.RawMessage(owner.Config),
			}})
			unlisted, err := viewsUnlistingVerificationOwner(app, link.replaces.PageID, link, operations)
			if err != nil {
				return nil, err
			}
			operations = append(operations, unlisted...)
		}
		var err error
		if operations, err = withDatabaseViewsOffProperties(app, link.replaces.PageID, []string{link.replaces.ID}, operations); err != nil {
			return nil, err
		}
	}
	return operations, nil
}

// viewsUnlistingVerificationOwner takes a returning Owner out of the order of
// the page's views of its data source that the change doesn't write, where
// it kept its old place; a view the change writes takes it right after the
// Verification (showVerificationOwners).
func viewsUnlistingVerificationOwner(
	app core.App, pageID string, link verificationSourceLink, operations []graphOperation,
) ([]graphOperation, error) {
	written := map[string]bool{}
	for _, operation := range operations {
		if operation.Kind == graphOperationKindUpsertView && operation.View != nil {
			written[operation.View.ID] = true
		}
	}
	views, err := loadDatabaseViewRecords(app, pageID)
	if err != nil {
		return nil, err
	}
	ids := []string{}
	for id, view := range views {
		if view.DataSourceID == link.source && !written[id] {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	unlisted := []graphOperation{}
	for _, id := range ids {
		view := views[id]
		order, _ := view.Config["propertyOrder"].([]any)
		if !slices.Contains(order, any(link.owner)) || slices.Contains(order, any(link.verification)) {
			continue
		}
		config := map[string]any{}
		for key, value := range view.Config {
			config[key] = value
		}
		config["propertyOrder"] = slices.DeleteFunc(slices.Clone(order), func(item any) bool { return item == any(link.owner) })
		encoded, err := json.Marshal(config)
		if err != nil {
			return nil, err
		}
		unlisted = append(unlisted, graphOperation{Kind: graphOperationKindUpsertView, View: &graphDatabaseView{
			ID: id, DataSourceID: view.DataSourceID, ContainerID: view.ContainerID, Type: view.Type,
			Name: view.Name, Position: view.Position, Config: encoded,
		}})
	}
	return unlisted, nil
}

// bringVerificationPairBack, once the change is applied, carries the replaced
// Verification's values into the new one, takes its Owner out of Deleted
// properties and deletes the replaced one for good.
func bringVerificationPairBack(app core.App, link verificationSourceLink, actorID string) error {
	if _, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_database_row_values}}
			([[owner]], [[workspace_id]], [[page_id]], [[row_id]], [[property_id]], [[type]], [[value]], [[created]], [[updated]], [[spans]])
		SELECT [[owner]], [[workspace_id]], [[page_id]], [[row_id]], {:verification}, [[type]], [[value]], [[created]], {:now}, [[spans]]
		FROM {{leafen_database_row_values}} AS [[cell]] WHERE ` + databasePropertyValuesSQL("[[cell]]", "{:replaced}") + `
		ON CONFLICT ([[row_id]], [[property_id]]) DO NOTHING
	`).Bind(dbx.Params{
		"verification": link.verification, "replaced": link.replaces.ID, "now": time.Now().UnixMilli(),
	}).Execute(); err != nil {
		return err
	}
	if owner := link.ownerBack; owner != nil {
		if _, err := app.DB().NewQuery(`
			DELETE FROM {{leafen_database_property_trash}} WHERE [[property_id]] = {:id} AND [[deleting]] = 0
		`).Bind(dbx.Params{"id": owner.ID}).Execute(); err != nil {
			return err
		}
		if err := distinguishDatabaseSourcePropertyNames(app, link.source, owner.ID); err != nil {
			return err
		}
	}
	return deleteDatabasePropertyPermanently(app, link.replaces.PageID, link.replaces.ID, actorID)
}
