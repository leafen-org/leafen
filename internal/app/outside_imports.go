package app

import (
	"fmt"
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What an agent has a job do is asked about as its call comes in, where the
// answer can say the question: an import's own words and pictures, a batch's
// before its files are sent, and what a move or a button puts on a page people
// elsewhere read (settleOutside). The job then does all of it. One nobody was
// asked about stops where it would send, with nothing said to its agent but
// that it failed.

var outsideSaysBatch = mcpWords{"파일 %d개를 가져옵니다. 그 안의 그림과 임베드가 다른 사이트의 것이면, 글을 여는 화면이 그 주소를 부릅니다.",
	"Imports %d files. Where a picture or an embed in them is of another site, the screen that opens the page asks its address."}

// importReaches is an import's items, noting the addresses a screen or the
// server asks by itself for what is in them.
func importReaches(items workspaceImportItemSource, reached *[]string) workspaceImportItemSource {
	return func(emit func(workspaceImportStagedItem) error) error {
		return items(func(item workspaceImportStagedItem) error {
			if len(item.Content) > 0 {
				*reached = append(*reached, addressesReached(item.Content, item.Type)...)
			}
			if item.Operation != nil {
				*reached = append(*reached, operationReaches(*item.Operation)...)
			}
			return emit(item)
		})
	}
}

// settleImport is an import's call asked about what its job will put where, what
// the rows it adds to a database set off there, mergeRows of a CSV's, and where
// the names of the columns a CSV adds to it are told.
func settleImport(app core.App, workspaceID string, admission workspaceImportAdmission, reached []string, mergeRows int) error {
	goings, err := goesToReached(app, admission.TargetPageID, reached)
	if err != nil {
		return err
	}
	databaseID := firstNonempty(admission.MergeDataSourceID, admission.Input.DataSourceID)
	readers, err := importReaders(app, workspaceID, admission.TargetPageID, admission.Input.ParentPageID, databaseID)
	if err != nil {
		return err
	}
	if admission.MergeDataSourceID != "" && mergeRows > workspaceImportCSVMergeAutomationRows {
		databaseID = "" // They set none off (contentGraphMutationHooks.SetsOffNoAutomations).
	}
	setOff, err := databaseSetsOffOutside(app, databaseID)
	if err != nil {
		return err
	}
	named := map[string]string{}
	for _, column := range admission.MergeNewProperties {
		named[column.ID] = column.Name
	}
	told, err := webhooksTold(app, workspaceID, admission.TargetPageID, named)
	if err != nil {
		return err
	}
	return settleOutside(app, slices.Concat(goings, readers, setOff, told)...)
}

// settleImportBatch is that for a batch, whose files come after: it is asked
// about as the batch is made, and as files come where it wasn't by then.
func settleImportBatch(app core.App, workspaceID, requestHash string, files int, parentPageID, dataSourceID string) error {
	if holds, err := readsOutsideHeld(app); err != nil || !holds {
		return err
	}
	readers, err := importReaders(app, workspaceID, "", parentPageID, dataSourceID)
	if err != nil {
		return err
	}
	setOff, err := databaseSetsOffOutside(app, dataSourceID)
	if err != nil {
		return err
	}
	return settleOutside(app, slices.Concat([]outsideGoing{{Kind: outsideWeb, Tool: "imports", Places: []string{requestHash},
		Says: mcpWords{fmt.Sprintf(outsideSaysBatch[0], files), fmt.Sprintf(outsideSaysBatch[1], files)}}}, readers, setOff)...)
}

// importReaders are those elsewhere who read where an import goes: into a
// page, under one, or among a database's rows, whose columns it adds to, on the
// page of each that is open by itself too.
func importReaders(app core.App, workspaceID, targetPageID, parentPageID, dataSourceID string) ([]outsideGoing, error) {
	pageID := firstNonempty(targetPageID, parentPageID)
	if pageID == "" && dataSourceID != "" {
		var err error
		if pageID, err = dataSourcePageNow(app, dataSourceID, ""); err != nil {
			return nil, err
		}
	}
	if dataSourceID == "" {
		return goesToReaders(app, workspaceID, pageID)
	}
	readers, err := goesToReaders(app, workspaceID, pageID, dataSourceID)
	if err != nil {
		return nil, err
	}
	rows, err := rowsReaders(app, workspaceID, nil, []string{dataSourceID})
	return append(readers, rows...), err
}

// settleWriting is a call asked about what its job writes on a page people
// elsewhere read, and what the rows it writes, or adds to the database named,
// set off.
func settleWriting(app core.App, workspaceID, pageID, dataSourceID string, operations []graphOperation) error {
	setOff := []outsideGoing{}
	if holds, err := readsOutsideHeld(app); err != nil {
		return err
	} else if holds {
		rows, err := rowsSetOffOutside(app, operations)
		if err != nil {
			return err
		}
		added, err := databaseSetsOffOutside(app, dataSourceID)
		if err != nil {
			return err
		}
		setOff = append(rows, added...)
		if dataSourceID != "" {
			readers, err := goesToReaders(app, workspaceID, "", dataSourceID)
			if err != nil {
				return err
			}
			setOff = append(setOff, readers...)
		}
	}
	if err := refuseGraphGoingOutside(app, workspaceID, pageID, graphMutationInput{Operations: operations}, setOff...); err != nil {
		return err
	}
	return settleOutside(app)
}
