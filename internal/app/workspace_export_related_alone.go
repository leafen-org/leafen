package app

import "errors"

// A relation to a database closed to the person exporting names the pages of
// it that open for them alone, as its cell does on their screen
// (data_source_page_names_alone.go): by its title and address, the export
// holding no file of it. The other pages of the database stay out of the
// value.

// relatedPartAlone is a related row's page the export holds no row of, as a
// value names it where the exporter may open it by itself.
func (document *workspaceExportDocument) relatedPartAlone(id string) (workspaceExportCellPart, bool) {
	names := document.names
	if names == nil || names.failed != nil {
		return workspaceExportCellPart{}, false
	}
	authority, err := loadDatabaseRowPageAuthority(names.app, id)
	if err != nil {
		if !errors.Is(err, errDatabaseRowPageNotFound) {
			names.failed = err
		}
		return workspaceExportCellPart{}, false
	}
	// One in the trash is in no relation, nor is one now in a database no relation here leads to.
	if authority.TrashedAt != 0 || !document.closedRelationTarget(authority.DataSourceID) {
		return workspaceExportCellPart{}, false
	}
	title, named := names.page(id)
	if !named {
		return workspaceExportCellPart{}, false
	}
	return workspaceExportCellPart{Text: workspaceExportTitle(title, document.untitled()), RowID: id, Related: true}, true
}

// closedRelationTarget is whether a relation of the document leads to the
// data source, which the document doesn't hold.
func (document *workspaceExportDocument) closedRelationTarget(dataSourceID string) bool {
	if document.DataSources[dataSourceID] != nil {
		return false
	}
	names := document.names
	if names.relationTargets == nil {
		names.relationTargets = map[string]bool{}
		for _, properties := range document.Properties {
			for _, property := range properties {
				if property.Type == graphValueTypeRelation {
					names.relationTargets[mapString(property.Config, "relationDatabaseId")] = true
				}
			}
		}
	}
	return names.relationTargets[dataSourceID]
}
