package app

import (
	"fmt"
	"sort"
)

// row sets an imported row's related rows; on a run again, those the source
// changed since, emptied ones too (notion_migration_relation_pairs.go): one it
// left as it was keeps what it holds here (notion_migration_relations_here.go).
func (linker *notionImportLinker) row(source storedNotionSource) error {
	if err := linker.relationsOf(source); err != nil {
		return err
	}
	values, err := linker.rowValues(source)
	if err != nil {
		return err
	}
	propertySources := []string{}
	for propertySource, value := range values {
		if (value.Type == graphValueTypeRelation || linker.run.linkedLater(propertySource)) && !notionImportRowSpecialKey(propertySource) {
			propertySources = append(propertySources, propertySource)
		}
	}
	if len(propertySources) == 0 {
		return nil
	}
	sort.Strings(propertySources)
	rowID, err := linker.lookup(source.SourceID, "row")
	if err != nil || rowID == "" {
		return err
	}
	// A row a split sent elsewhere has its relations in its columns there
	// (notion_migration_split.go).
	dataSourceID, split, err := linker.rowPlace(source, rowID)
	if err != nil {
		return err
	}
	pageID, err := linker.dataSourcePage(dataSourceID)
	if err != nil {
		return err
	}
	rowValues := map[string]graphRowValue{}
	externalRows := map[string]graphEntityReference{}
	// The rows each column holds for another property (notion_migration_shared_pairs.go).
	sharedTargets := map[string][]string{}
	for _, propertySource := range propertySources {
		linker.relations.reading = propertySource
		// A property the plan turns into objects (notion_migration_objects.go).
		if entry, object := linker.run.objectColumn(propertySource); object {
			if left, err := linker.objectLeftAsItWas(entry, propertySource, values[propertySource]); err != nil || left {
				if err != nil {
					return err
				}
				continue
			}
			if err := linker.objectValues(source, entry, propertySource, values[propertySource], dataSourceID, split, rowValues, externalRows); err != nil {
				return err
			}
			continue
		}
		// A gathered relation's values go into its role column (notion_migration_roles.go).
		holder, column, propertyID, shared, err := linker.relationColumnFor(propertySource, dataSourceID, split)
		if err != nil {
			return err
		}
		plan, err := linker.stagedProperty(propertySource)
		if err != nil {
			return err
		}
		if propertyID == "" || plan == nil || plan.Link == nil {
			// The relation was not made; the property's issue says why.
			continue
		}
		targetDataSourceID, err := linker.relationTarget(*plan.Link)
		if err != nil {
			return err
		}
		related, _ := values[propertySource].Value.([]any)
		candidates := map[string]struct{}{}
		ordered := []string{}
		unresolved := false
		for _, value := range related {
			notionID, _ := value.(string)
			nativeID, err := linker.lookup(notionID, "row")
			if err != nil {
				return err
			}
			if nativeID == "" {
				unresolved = true
				continue
			}
			if _, duplicate := candidates[nativeID]; !duplicate {
				candidates[nativeID] = struct{}{}
				ordered = append(ordered, nativeID)
			}
		}
		references, err := loadGraphReferences(linker.app, "leafen_database_rows", candidates)
		if err != nil {
			return err
		}
		targets := make([]string, 0, len(ordered))
		// A related row a split sent to another data source is kept in a
		// column beside this one, relating there.
		elsewhere, places := map[string][]string{}, []string{}
		for _, nativeID := range ordered {
			reference, found := references[nativeID]
			if !found || reference.Owner != linker.payload.AuthorityOwnerID {
				unresolved = true
				linker.relations.unplaced[nativeID] = true
				continue
			}
			if reference.DataSourceID != targetDataSourceID {
				if !linker.run.hasSecondPass() {
					unresolved = true
					linker.relations.unplaced[nativeID] = true
					continue
				}
				if elsewhere[reference.DataSourceID] == nil {
					places = append(places, reference.DataSourceID)
				}
				elsewhere[reference.DataSourceID] = append(elsewhere[reference.DataSourceID], nativeID)
				externalRows[nativeID] = reference
				continue
			}
			targets = append(targets, nativeID)
			externalRows[nativeID] = reference
		}
		if shared {
			sharedTargets[propertyID] = append(sharedTargets[propertyID], targets...)
		}
		if err := linker.siblingValues(rowValues, holder, column, dataSourceID, places, elsewhere); err != nil {
			return err
		}
		if unresolved {
			if err := recordNotionImportPropertyIssue(
				linker.app, linker.job.ID, propertySource, notionImportIssueRelationValueUnresolved, false,
			); err != nil {
				return err
			}
		}
		if err := linker.relationValue(rowValues, propertyID, targets); err != nil {
			return err
		}
	}
	if len(rowValues) == 0 {
		return linker.keepRelations(rowID)
	}
	batch, err := loadStructuralMutationBatch(linker.app, pageID, linker.documents)
	if err != nil {
		return err
	}
	operations := []graphOperation{{
		Kind: graphOperationKindUpsertRow,
		Row: &graphDatabaseRow{
			ID: rowID, DataSourceID: dataSourceID,
			Position: fmt.Sprintf("p%010d", source.Position), KeepsPlace: true, Values: rowValues,
		},
	}}
	// A run again's two-way relations change both sides (notion_migration_relation_pairs.go),
	// and a first run's those a column holds for another property.
	return linker.writeRow(batch, pageID, source, operations, externalRows, sharedTargets)
}
