package app

import (
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What each of the check's differences speaks of, as it is kept with it to be
// told only to those who may see all of it (notion_migration_told_verify.go).

// viewNamed is what a view's difference names: the page that holds the view
// and the database it shows; for a view that wasn't made, the database it is
// of.
func (v *notionMigrationVerifier) viewNamed(view notionMigrationVerifyView, key string) (*notionMigrationVerifyAbout, error) {
	source := view.SourcePage
	if source == "" {
		var err error
		if source, err = v.databasePage(key); err != nil {
			return nil, err
		}
	}
	return notionMigrationVerifyPageNamed(view.HolderID, source), nil
}

// naming is what a view's difference speaks of when it names properties too.
func (about *notionMigrationVerifyAbout) naming(more *notionMigrationVerifyAbout) *notionMigrationVerifyAbout {
	if about == nil || more == nil {
		return about
	}
	named := *about
	named.Names = append(slices.Clone(about.Names), more.Names...)
	return &named
}

// databasePage is the page of the database a staged key names, or of the one
// the plan merges it into; "" for one the run didn't make.
func (v *notionMigrationVerifier) databasePage(key string) (string, error) {
	source, made := v.sources[key]
	if into := v.merged[notionMigrationVerifyDatabase(key)]; !made && into != "" {
		for other, id := range v.sources {
			if notionMigrationSourceKey(other) == into {
				source = id
			}
		}
	}
	return v.sourcePage(source)
}

func (v *notionMigrationVerifier) sourcePage(dataSourceID string) (string, error) {
	pageID := ""
	_, err := queryRow(v.app.DB().NewQuery(`SELECT [[page_id]] FROM {{leafen_data_sources}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": dataSourceID}), &pageID)
	return pageID, err
}

// databaseComputedOtherSources are the other data sources each formula and
// rollup of a data source reads rows of, however far: what a rollup rolls up,
// and the pages a relation a formula reads leads to.
func databaseComputedOtherSources(app core.App, dataSourceID string) (map[string][]string, error) {
	sources, err := loadDatabasePropertyAccessSources(app, []string{dataSourceID})
	if err != nil {
		return nil, err
	}
	properties, err := loadDatabasePropertyAccessComputedSources(app, sources, databasePropertyNotTrashedSQL("[[property]].[[id]]"))
	if err != nil {
		return nil, err
	}
	bySource := map[string][]databasePropertyAccessComputedSource{}
	byKey := map[databasePropertyAccessKey]databasePropertyAccessComputedSource{}
	for _, property := range properties {
		bySource[property.DataSourceID] = append(bySource[property.DataSourceID], property)
		byKey[databasePropertyAccessKey{property.DataSourceID, property.ID}] = property
	}
	others := map[string][]string{}
	for _, property := range bySource[dataSourceID] {
		seen, pending := map[databasePropertyAccessKey]bool{}, []databasePropertyAccessKey{{dataSourceID, property.ID}}
		for len(pending) > 0 {
			key := pending[len(pending)-1]
			pending = pending[:len(pending)-1]
			if seen[key] {
				continue
			}
			seen[key] = true
			at := byKey[key]
			if at.Target.Valid && at.Target.String != "" && !slices.Contains(others[property.ID], at.Target.String) {
				others[property.ID] = append(others[property.ID], at.Target.String)
			}
			for _, read := range databasePropertyAccessComputedReads(at, bySource[at.DataSourceID], bySource) {
				pending = append(pending, databasePropertyAccessKey{read.DataSourceID, read.PropertyID})
			}
		}
	}
	return others, nil
}
