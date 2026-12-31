package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// How a database's pages are laid out comes back with its archive: the
// import names the properties, data sources and rows the layout names by
// their imported ones, holds it with the database's other settings, and
// writes it as the pages are let out, once every database is in, checked as
// the layout editor's is. A property the archive doesn't carry leaves its
// place, as one gone for good does. A tab whose data source isn't in the
// workspace — a page's archive holds only what is under it — goes, and a
// layout that doesn't read leaves the pages their original one; the import's
// result names both (workspace_import_archive_left_out.go). An archive made
// before layouts went into one carries none, and its pages keep the original
// layout as they did.

const (
	workspaceImportLeftOutPageLayout    = "pageLayout"
	workspaceImportLeftOutPageLayoutTab = "pageLayoutTab"
)

// workspaceImportStagedPageLayout is an imported data source's page layout by
// its imported names, or why it doesn't read, and its tabs that didn't.
type workspaceImportStagedPageLayout struct {
	Layout  *databasePageLayout      `json:"layout,omitempty"`
	Refused string                   `json:"refused,omitempty"`
	LeftOut []workspaceImportLeftOut `json:"leftOut,omitempty"`
}

// workspaceImportArchivePageLayout names what an archived page layout names
// by the imported ones; nil for a data source without one.
func workspaceImportArchivePageLayout(db *sql.DB, raw json.RawMessage) (*workspaceImportStagedPageLayout, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	if len(raw) > databasePageLayoutMaxBodyBytes {
		return &workspaceImportStagedPageLayout{Refused: fmt.Sprintf("It is over %d bytes", databasePageLayoutMaxBodyBytes)}, nil
	}
	layout := databasePageLayout{}
	if err := json.Unmarshal(raw, &layout); err != nil {
		return &workspaceImportStagedPageLayout{Refused: databasePageLayoutDecodeReason(err)}, nil
	}
	var failed error
	named := func(kind, id string) string {
		target, err := workspaceImportArchiveHeldName(db, kind, id)
		if failed == nil {
			failed = err
		}
		return target
	}
	layout.renameProperties(func(id string) string { return named(workspaceExportItemProperty, id) })
	staged := &workspaceImportStagedPageLayout{Layout: &layout}
	if err := layout.keepTabs(func(tab *databasePageLayoutTab) (bool, error) {
		if tab.RelationPropertyID != "" {
			if tab.RelationPropertyID = named(workspaceExportItemProperty, tab.RelationPropertyID); tab.RelationPropertyID == "" {
				staged.leaveTab(*tab, "it shows the pages of a relation the bundle doesn't hold")
				return false, nil
			}
		}
		// A data source the archive doesn't hold keeps its name, for the
		// publishing to look for in the workspace, as a button's does — but for
		// one that came from elsewhere, whose name of one here is nobody's.
		if source := named(workspaceExportItemDataSource, tab.DataSourceID); source != "" {
			tab.DataSourceID = source
		} else if failed == nil {
			tab.DataSourceID, failed = broughtOutsideName(db, tab.DataSourceID, true)
		}
		if tab.View == nil {
			return true, nil
		}
		config, err := workspaceImportArchivePageLayoutView(db, tab.View.Config)
		if err != nil {
			return false, err
		}
		tab.View = &databasePageLayoutTabView{Type: tab.View.Type, Config: config}
		return true, nil
	}); err != nil {
		return nil, err
	}
	return staged, failed
}

// leaveTab notes a tab left out, by its name.
func (staged *workspaceImportStagedPageLayout) leaveTab(tab databasePageLayoutTab, why string) {
	if tab.Name != "" {
		why = fmt.Sprintf("%q: %s", tab.Name, why)
	}
	staged.LeftOut = append(staged.LeftOut, workspaceImportLeftOut{ID: tab.ID, What: workspaceImportLeftOutPageLayoutTab, Why: why})
}

// workspaceImportArchiveHeldName is the imported name of what the archive
// holds of a kind, or "".
func workspaceImportArchiveHeldName(db *sql.DB, kind, id string) (string, error) {
	var target string
	err := db.QueryRow(`SELECT target_id FROM mappings WHERE source_id = ? AND kind = ?`, id, kind).Scan(&target)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", workspaceImportStorageError(err)
	}
	return target, nil
}

// workspaceImportArchivePageLayoutView is a tab's view settings by the
// imported names, those naming what the archive doesn't hold left out, as a
// database view's are.
func workspaceImportArchivePageLayoutView(db *sql.DB, config json.RawMessage) (json.RawMessage, error) {
	if len(config) == 0 {
		return json.RawMessage(`{}`), nil
	}
	encoded, err := json.Marshal(map[string]json.RawMessage{"config": config})
	if err != nil {
		return nil, workspaceImportInputError()
	}
	kept, err := workspaceImportArchiveSettingsThatRead(db, string(encoded))
	if err != nil {
		return nil, err
	}
	named, err := rewriteWorkspaceImportArchiveValue(db, "", kept)
	if err != nil {
		return nil, err
	}
	encoded, err = json.Marshal(named)
	if err != nil {
		return nil, workspaceImportInputError()
	}
	return encoded, nil
}

// publishWorkspaceArchivePageLayout writes a held page layout for a data
// source whose workspace is all in, and returns what of it couldn't be.
func publishWorkspaceArchivePageLayout(
	txApp core.App, authorization workspaceAuthorization, dataSourceID, pageID string,
	staged workspaceImportStagedPageLayout, now time.Time,
) ([]workspaceImportLeftOut, error) {
	refused := func(why string) []workspaceImportLeftOut {
		return []workspaceImportLeftOut{{PageID: pageID, ID: dataSourceID, What: workspaceImportLeftOutPageLayout, Why: why}}
	}
	if staged.Layout == nil {
		return refused(firstNonempty(staged.Refused, workspaceImportLeftOutUnread)), nil
	}
	layout := *staged.Layout
	// A property in Deleted properties keeps its place, for when it is back.
	properties, err := databasePageLayoutProperties(txApp, pageID, dataSourceID, "")
	if err != nil {
		return nil, err
	}
	related := map[string]bool{}
	for _, relation := range databasePageLayoutRelations(layout) {
		related[relation.PropertyID] = true
	}
	layout.renameProperties(func(id string) string {
		if kind := properties[id]; kind == "" || kind == graphValueTypeTitle || related[id] && kind != graphValueTypeRelation {
			return ""
		}
		return id
	})
	index := -1
	if err := layout.keepTabs(func(tab *databasePageLayoutTab) (bool, error) {
		index++
		err := checkDatabasePageLayoutTab(txApp, *tab, index, properties, pageID, dataSourceID, authorization.WorkspaceID)
		if errors.Is(err, errDatabasePageLayoutInvalid) {
			staged.leaveTab(*tab, refusalReason(err))
			return false, nil
		}
		return err == nil, err
	}); err != nil {
		return nil, err
	}
	layout, err = checkDatabasePageLayout(txApp, layout, properties, pageID, dataSourceID, authorization.WorkspaceID)
	if errors.Is(err, errDatabasePageLayoutInvalid) {
		return refused(refusalReason(err)), nil
	}
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(layout)
	if err != nil {
		return nil, err
	}
	// A run again of a bundle's move writes over what the last one did, but
	// the same layout.
	current, err := loadDatabasePageLayout(txApp, dataSourceID)
	if err != nil {
		return nil, err
	}
	if stored, err := storedDatabasePageLayoutText(txApp, dataSourceID); err != nil {
		return nil, err
	} else if stored != string(encoded) {
		if err := storeDatabasePageLayout(
			txApp, dataSourceID, authorization.WorkspaceID, encoded, current.Revision+1, authorization.PrincipalID, now.UnixMilli(),
		); err != nil {
			return nil, err
		}
	}
	for index, tab := range staged.LeftOut {
		staged.LeftOut[index].PageID, staged.LeftOut[index].ID = pageID, dataSourceID+"/"+tab.ID
	}
	return staged.LeftOut, nil
}
