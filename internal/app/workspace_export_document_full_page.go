package app

// A full-page database in a readable export: its page is its database.

// fullPageSource is the database a full-page database's page is, as the
// export writes one ("작업 트래커 <id>.csv" and its "_all" file beside
// "작업 트래커/" of its database pages, and no file of the page's own; the
// HTML export the database's table in the page's place): the page's own one
// database with its container, or nil for
// any other page and in a printable export, which keeps the page.
func (document *workspaceExportDocument) fullPageSource(page *workspaceExportDocPage) (*workspaceExportDocDataSource, *workspaceExportDocContainer) {
	source, container := document.fullPageDatabase(page)
	if source == nil || source.CSVPath != "" {
		return nil, nil
	}
	return source, container
}

// fullPageDatabase is a full-page database's page's own one database and its
// container, placed or not (fullPageSource).
func (document *workspaceExportDocument) fullPageDatabase(page *workspaceExportDocPage) (*workspaceExportDocDataSource, *workspaceExportDocContainer) {
	if page.Kind != pageKindDatabase || len(page.Children) > 0 || workspaceExportDocumentMode(document.Payload) == workspaceExportModePrint {
		return nil, nil
	}
	containers := document.pageContainers(page.ID)
	if len(containers) != 1 || containers[0].Kind != databaseContainerKindSource || len(containers[0].DataSourceIDs) != 1 {
		return nil, nil
	}
	source := document.DataSources[containers[0].DataSourceIDs[0]]
	if source == nil || source.External || source.PageID != page.ID {
		return nil, nil
	}
	return source, containers[0]
}

// fullPageContainers are the exported full-page databases' own containers
// by their databases (fullPageDatabase).
func (document *workspaceExportDocument) fullPageContainers() map[string]*workspaceExportDocContainer {
	containers := map[string]*workspaceExportDocContainer{}
	for _, page := range document.Pages {
		if page.Listed || page.Trashed {
			continue
		}
		if source, container := document.fullPageDatabase(page); source != nil {
			containers[source.ID] = container
		}
	}
	return containers
}
