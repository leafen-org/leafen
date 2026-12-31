package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Once every source is applied, the import links what points across
// databases: it makes each relation property toward the imported database
// it relates to, pairs the two sides of a two-way relation as the relation
// pair authority keeps them (each naming the other in relatedPropertyId),
// makes each rollup over its relation, and sets each row's related rows. A
// relation to a database the import did not bring over is not made, and a
// related page it did not bring over is left out; both are reported.

type notionImportLinker struct {
	app           core.App
	job           storedJob
	payload       notionImportJobPayload
	resolver      *notionImportReferenceResolver
	mappings      *notionApplyMappings
	linked, pages map[string]string
	staged        map[string]*notionDatabasePropertyPlan
	objectRows    map[string]*notionObjectTitles
	documents     map[string]*structuralMutationBatch
	views         map[string]*notionImportViewPlan
	converters    map[string]*notionImportViewConverter
	// The plan the migration runs, for its merges; nil for an import on its own.
	run *notionMigrationRunPlan
	// Whether a merged database's relation stands for its target's column (notion_migration_shared_pairs.go).
	shared map[string]bool
	// A bundle's own word on its data sources' sub-items (notion_bundle_subitems.go).
	bundleSubitems map[string]*databaseSubitemPair
	// The row's relations as they are gathered, and what its columns held (notion_migration_relations_here.go).
	relations              notionImportRowRelations
	notionImportCorrecting // notion_import_corrections.go
}

// lookup returns what the import made from a Notion object, whether Notion
// wrote its ID with or without dashes.
func (linker *notionImportLinker) lookup(notionID, kind string) (string, error) {
	nativeID, err := linker.resolver.lookup(notionID, kind)
	if err != nil || nativeID != "" {
		return nativeID, err
	}
	compact := strings.ReplaceAll(notionID, "-", "")
	if compact != notionID {
		return linker.resolver.lookup(compact, kind)
	}
	if len(compact) == 32 {
		return linker.resolver.lookup(
			compact[:8]+"-"+compact[8:12]+"-"+compact[12:16]+"-"+compact[16:20]+"-"+compact[20:], kind,
		)
	}
	return "", nil
}

// property makes the relation or rollup property a staged property source
// stands for.
func (linker *notionImportLinker) property(source storedNotionSource) error {
	plan := notionDatabasePropertyPlan{}
	if err := json.Unmarshal([]byte(source.Text), &plan); err != nil {
		return err
	}
	if !plan.linked() {
		return nil
	}
	if made, err := linker.propertyMadeBefore(source, plan); err != nil || made {
		return err
	}
	// A relation the plan gathers into another (notion_migration_roles.go).
	if role, gathered := linker.run.roleColumn(source.SourceID); gathered {
		return linker.gatherRelation(source, role)
	}
	// A merged database's relation or rollup stands for its target's of the
	// same name, type and related database, or comes as a new column under
	// the plan's name (notion_migration_merge.go).
	if _, merged := linker.run.mergeTarget(source.ParentSourceID); merged {
		// The target's own column is made first when it isn't yet.
		targetID, column, err := notionMergeTargetProperty(linker.app, linker.job.ID, linker.run, source,
			func(candidate storedNotionSource, key string, own bool) (string, error) {
				nativeID, err := linker.propertyID(key)
				if err != nil || nativeID != "" || !own {
					return nativeID, err
				}
				if err := linker.property(candidate); err != nil {
					return "", err
				}
				return linker.propertyID(candidate.SourceID)
			})
		if err != nil {
			return err
		}
		if targetID != "" {
			linker.linked[source.SourceID] = targetID
			return linker.mappings.insert(source.SourceID, targetID, "property")
		}
		source.Title = column.Name
	}
	dataSourceID, err := linker.lookup(source.ParentSourceID, "data_source")
	if err != nil {
		return err
	}
	pageID, err := linker.dataSourcePage(dataSourceID)
	if err != nil {
		return err
	}
	config := maps.Clone(plan.Config)
	if config == nil {
		config = map[string]any{}
	}
	sources := map[string]graphEntityReference{}
	unresolved := func() error {
		return recordNotionImportPropertyIssue(
			linker.app, linker.job.ID, source.SourceID, notionImportIssuePropertyTargetUnresolved, false,
		)
	}
	if plan.Link == nil {
		return unresolved()
	}
	switch plan.Type {
	case graphValueTypeRelation:
		target, err := linker.relationTarget(*plan.Link)
		if err != nil {
			return err
		}
		if target == "" {
			return unresolved()
		}
		config["relationDatabaseId"] = target
		if plan.Link.SyncedPropertyID != "" {
			pair, err := linker.relationPair(source, plan)
			if err != nil {
				return err
			}
			if pair == "" {
				if err := recordNotionImportPropertyIssue(
					linker.app, linker.job.ID, source.SourceID, notionImportIssuePropertySettingOmitted, false,
				); err != nil {
					return err
				}
			} else {
				config["relatedPropertyId"] = pair
			}
		}
		references, err := loadGraphReferences(linker.app, "leafen_data_sources", map[string]struct{}{target: {}})
		if err != nil {
			return err
		}
		for id, reference := range references {
			if reference.Owner == linker.payload.AuthorityOwnerID {
				sources[id] = reference
			}
		}
	case graphValueTypeRollup:
		// One per status group takes its group from Notion's values (notion_import_rollup_group.go).
		if done, err := linker.rollupConfig(config, source.SourceID, *plan.Link, unresolved); done || err != nil {
			return err
		}
	}
	propertyID := notionImportLinkedPropertyID(linker.job.ID, source.SourceID)
	var taken int
	if err := linker.app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_database_properties}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": propertyID}).Row(&taken); err != nil {
		return err
	}
	if taken != 0 {
		return errors.New(errorCodeNotionImportCreateFailed)
	}
	encoded, err := json.Marshal(config)
	if err != nil {
		return err
	}
	batch, err := loadStructuralMutationBatch(linker.app, pageID, linker.documents)
	if err != nil {
		return err
	}
	operations := []graphOperation{{
		Kind: graphOperationKindUpsertProperty,
		Property: &graphProperty{
			ID: propertyID, DataSourceID: dataSourceID, Type: plan.Type, Name: source.Title,
			Position: fmt.Sprintf("p%010d", source.Position), Config: encoded,
		},
	}}
	if err := applyNotionGraphOperationsWith(
		linker.app, batch, linker.payload.AuthorityOwnerID, linker.job.WorkspaceID, pageID, linker.job.Owner,
		operations, notionGraphApplyReferences{sources: sources},
	); err != nil {
		return err
	}
	linker.linked[source.SourceID] = propertyID
	return linker.mappings.insert(source.SourceID, propertyID, "property")
}

// propertyID returns the property a staged property source became, or ""
// when the import has not made it.
func (linker *notionImportLinker) propertyID(sourceID string) (string, error) {
	if propertyID, found := linker.linked[sourceID]; found {
		return propertyID, nil
	}
	return linker.resolver.lookup(sourceID, "property")
}

// stagedProperty reads a staged property's plan, or nil when the import did
// not stage the property.
func (linker *notionImportLinker) stagedProperty(sourceID string) (*notionDatabasePropertyPlan, error) {
	if plan, found := linker.staged[sourceID]; found {
		return plan, nil
	}
	texts := []string{}
	if err := linker.app.DB().NewQuery(`
		SELECT [[text]] FROM {{leafen_notion_import_sources}}
		WHERE [[job_id]]={:jobId} AND [[source_id]]={:sourceId} AND [[kind]]='property'
	`).Bind(dbx.Params{"jobId": linker.job.ID, "sourceId": sourceID}).Column(&texts); err != nil {
		return nil, err
	}
	var plan *notionDatabasePropertyPlan
	if len(texts) == 1 {
		plan = &notionDatabasePropertyPlan{}
		if json.Unmarshal([]byte(texts[0]), plan) != nil {
			plan = nil
		}
	}
	linker.staged[sourceID] = plan
	return plan, nil
}

// relationPair returns the property on the other side of a two-way relation,
// when the import brings that side over pointing back at this one. Within
// one database both properties stay on that database, as the relation pair
// authority keeps them.
func (linker *notionImportLinker) relationPair(
	source storedNotionSource, plan notionDatabasePropertyPlan,
) (string, error) {
	pairSource, err := linker.keyedPropertySource(
		plan.Link.RelationDatabaseID, plan.Link.RelationDataSourceID, plan.Link.SyncedPropertyID,
	)
	if err != nil {
		return "", err
	}
	// The other side standing for another column, gathered or merged, isn't one.
	if aliased, err := linker.aliased(pairSource); err != nil || aliased {
		return "", err
	}
	pair, err := linker.stagedProperty(pairSource)
	if err != nil || pair == nil || pair.Type != graphValueTypeRelation || pair.Link == nil {
		return "", err
	}
	notionID, _ := plan.Config["notionPropertyId"].(string)
	// The other side points back at this property's database, and at its
	// data source when the database has several.
	databaseID, dataSourceID := notionImportKeyedIDs(source.ParentSourceID)
	if !notionImportSameID(pair.Link.RelationDatabaseID, databaseID) || pair.Link.SyncedPropertyID != notionID ||
		dataSourceID != "" && pair.Link.RelationDataSourceID != "" && !notionImportSameID(pair.Link.RelationDataSourceID, dataSourceID) {
		return "", nil
	}
	return notionImportLinkedPropertyID(linker.job.ID, pairSource), nil
}

// rollupReferences returns the relation a rollup reads through and the
// property it reads, or "" for either the import does not make.
func (linker *notionImportLinker) rollupReferences(link notionImportPropertyLink) (string, string, error) {
	relationID, err := linker.linkedPropertyID(link.RelationSourceID, 0)
	if err != nil || relationID == "" {
		return "", "", err
	}
	targetSource := link.TargetSourceID
	if link.RelationDataSourceID != "" && targetSource != "" {
		// The property it reads sits in the data source its relation names.
		_, propertyID, _ := strings.Cut(targetSource, ":property:")
		if targetSource, err = linker.keyedPropertySource(
			link.RelationDatabaseID, link.RelationDataSourceID, propertyID,
		); err != nil {
			return "", "", err
		}
	}
	targetID, err := linker.linkedPropertyID(targetSource, 0)
	return relationID, targetID, err
}

// linkedPropertyID returns the property a staged property source becomes,
// even before the link phase makes it, or "" when it will not exist.
func (linker *notionImportLinker) linkedPropertyID(sourceID string, depth int) (string, error) {
	if sourceID == "" || depth > 2 {
		return "", nil
	}
	if propertyID, err := linker.propertyID(sourceID); err != nil || propertyID != "" {
		return propertyID, err
	}
	plan, err := linker.stagedProperty(sourceID)
	if err != nil || plan == nil || !plan.linked() || plan.Link == nil {
		return "", err
	}
	switch plan.Type {
	case graphValueTypeRelation:
		target, err := linker.relationTarget(*plan.Link)
		if err != nil || target == "" {
			return "", err
		}
		// One standing for another column, gathered or merged, is that column, made now
		// (2026-11-24: a merged rollup before its relation read a relation no column was).
		if aliased, err := linker.aliased(sourceID); err != nil || aliased {
			source, found, err := notionImportStagedSource(linker.app, linker.job.ID, sourceID)
			if err != nil || !found {
				return "", err
			}
			if err := linker.property(source); err != nil {
				return "", err
			}
			return linker.propertyID(sourceID)
		}
	case graphValueTypeRollup:
		for _, reference := range []string{plan.Link.RelationSourceID, plan.Link.TargetSourceID} {
			resolved, err := linker.linkedPropertyID(reference, depth+1)
			if err != nil || resolved == "" {
				return "", err
			}
		}
	}
	return notionImportLinkedPropertyID(linker.job.ID, sourceID), nil
}

func (linker *notionImportLinker) dataSourcePage(dataSourceID string) (string, error) {
	if pageID, found := linker.pages[dataSourceID]; found {
		return pageID, nil
	}
	pageIDs := []string{}
	if dataSourceID != "" {
		if err := linker.app.DB().NewQuery(`
			SELECT [[page_id]] FROM {{leafen_data_sources}} WHERE [[id]]={:id} AND [[owner]]={:owner}
		`).Bind(dbx.Params{"id": dataSourceID, "owner": linker.payload.AuthorityOwnerID}).Column(&pageIDs); err != nil {
			return "", err
		}
	}
	if len(pageIDs) != 1 {
		return "", errors.New(errorCodeNotionImportCreateFailed)
	}
	linker.pages[dataSourceID] = pageIDs[0]
	return pageIDs[0], nil
}

// notionImportSameID reports whether two Notion IDs name the same object,
// with or without dashes.
func notionImportSameID(left, right string) bool {
	normalize := func(value string) string {
		return strings.ToLower(strings.ReplaceAll(strings.TrimSpace(value), "-", ""))
	}
	return left != "" && normalize(left) == normalize(right)
}
