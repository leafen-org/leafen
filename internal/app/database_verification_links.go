package app

import (
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// databaseVerificationLinks are the Verification pairs a change makes for its
// data sources to name, and the properties it takes from those they name.
type databaseVerificationLinks struct {
	links       []verificationSourceLink
	unnamed     []string
	principalID string
}

// verificationPairsBeforeRows puts each new pair ahead of the first row the
// change writes in its data source: a row's verification and owners are its
// page's where the data source names the properties they are the values of.
func verificationPairsBeforeRows(operations []graphOperation, links []verificationSourceLink) []graphOperation {
	for _, link := range links {
		first := slices.IndexFunc(operations, func(operation graphOperation) bool {
			return operation.Kind == graphOperationKindUpsertRow && operation.Row != nil && operation.Row.DataSourceID == link.source
		})
		if first < 0 {
			continue
		}
		pair, rest := []graphOperation{}, []graphOperation{}
		for _, operation := range operations[first:] {
			if operation.Kind == graphOperationKindUpsertProperty && operation.Property != nil &&
				(operation.Property.ID == link.verification || operation.Property.ID == link.owner) {
				pair = append(pair, operation)
			} else {
				rest = append(rest, operation)
			}
		}
		if len(pair) > 0 {
			operations = slices.Concat(operations[:first], pair, rest)
		}
	}
	return operations
}

// pairOf is the pair the change makes for a data source, as its pages' values
// go by it, with the settings of the Owner made with it.
func (planned *databaseVerificationLinks) pairOf(sourceID string) (verificationSourceProperties, string, bool) {
	if planned != nil {
		for _, link := range planned.links {
			if link.source == sourceID {
				return verificationSourceProperties{
					wikiSourceProperties: wikiSourceProperties{Owner: link.owner, Verification: link.verification}, Wiki: link.wiki,
				}, link.ownerConfig, true
			}
		}
	}
	return verificationSourceProperties{}, "", false
}

// beforeRow has a data source name its new pair before a row of it is
// written, its pages verified one by one carrying their verification into the
// new values.
func (planned *databaseVerificationLinks) beforeRow(app core.App, sourceID string) error {
	if planned == nil {
		return nil
	}
	for index := range planned.links {
		if link := &planned.links[index]; link.source == sourceID {
			return link.name(app)
		}
	}
	return nil
}

func (link *verificationSourceLink) name(app core.App) error {
	if link.named {
		return nil
	}
	link.named = true
	if _, err := app.DB().NewQuery(`
		UPDATE {{leafen_data_sources}}
		SET [[wiki_verification_property_id]] = {:verification}, [[wiki_owner_property_id]] = {:owner}
		WHERE [[id]] = {:source}
	`).Bind(dbx.Params{"source": link.source, "verification": link.verification, "owner": link.owner}).Execute(); err != nil {
		return err
	}
	if !link.backfill {
		return nil
	}
	return carryPageVerificationIntoValues(app, link)
}

// unnameVerificationProperty has a data source that isn't a wiki's name a
// property no more that it is losing, its Verification or its Owner: naming one
// that is gone, it had its pages verified by nothing, their own refused.
func unnameVerificationProperty(app core.App, id string) error {
	_, err := app.DB().NewQuery(`
		UPDATE {{leafen_data_sources}} SET [[wiki_verification_property_id]] = ''
		WHERE [[wiki]] = 0 AND [[wiki_verification_property_id]] = {:id};
		UPDATE {{leafen_data_sources}} SET [[wiki_owner_property_id]] = ''
		WHERE [[wiki]] = 0 AND [[wiki_owner_property_id]] = {:id};
	`).Bind(dbx.Params{"id": id}).Execute()
	return err
}

// finish, once the change is applied, unnames what it took, has the data
// sources it wrote no rows in name their new pairs, and brings back what comes
// back from Deleted properties in them.
func (planned *databaseVerificationLinks) finish(app core.App) error {
	if planned == nil {
		return nil
	}
	for _, id := range planned.unnamed {
		if err := unnameVerificationProperty(app, id); err != nil {
			return err
		}
	}
	for index := range planned.links {
		link := &planned.links[index]
		if err := link.name(app); err != nil {
			return err
		}
		if link.replaces != nil {
			if err := bringVerificationPairBack(app, *link, planned.principalID); err != nil {
				return err
			}
		}
	}
	return nil
}
