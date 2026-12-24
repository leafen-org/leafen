package app

import (
	"encoding/json"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A block keeps a stored file when it is a file block naming one
// (graphBlockCarriesManagedFileReference) or a callout whose icon is a picture
// uploaded for it: iconType "image" with the file's ID as its icon, as a page's
// uploaded icon is (2026-11-07 — the callout picker uploads one). The file
// is the block's as a file block's is: the block's reference holds it, block
// trash and page history keep it, and it goes when the last of them does.
// A database block keeps the pictures uploaded for its icons the same way:
// its own, for a database of several sources, and a linked database's
// (database_own_icon.go). graphBlockKeptFileID and graphDatabaseBlockIconFiles
// are where a block's files are told; everything that records, trashes, keeps
// in history or copies them reads these, and page history's triggers hold the
// callout and database icon halves in SQL
// (leafen_page_history_callout_icon_references_*, from the schema baseline,
// and leafen_page_history_database_icon_references_INSERT).
const graphCalloutIconTypeImage = "image"

// graphDatabaseIconKeys are a database block's content keys of an uploaded
// icon picture, each with the key of the icon's kind.
var graphDatabaseIconKeys = [][2]string{
	{databaseOwnIconKey, databaseOwnIconTypeKey}, {"linkedIcon", "linkedIconType"},
}

// databaseIconField is whether a field holds a database block's uploaded
// icon, which archives carry as they carry an icon.
func databaseIconField(field string) bool {
	return field == databaseOwnIconKey || field == "linkedIcon"
}

// graphDatabaseBlockIconFiles are the stored files a database block's
// uploaded icons name, by content key; none for another block.
func graphDatabaseBlockIconFiles(blockType string, content map[string]any) map[string]string {
	files := map[string]string{}
	if blockType != graphBlockTypeInlineDatabase {
		return files
	}
	for _, keys := range graphDatabaseIconKeys {
		value, _ := content[keys[0]].(string)
		if fileID, managed := productFilePresentationID(value); managed && content[keys[1]] == graphDataSourceIconImage {
			files[keys[0]] = fileID
		}
	}
	return files
}

// renameDatabaseBlockIconFiles points a copied database block's uploaded
// icons at the copies files names, keeping each value's form; one with no
// copy stays as it was. It reports whether it changed any.
func renameDatabaseBlockIconFiles(blockType string, content map[string]any, files map[string]string) bool {
	changed := false
	for key, fileID := range graphDatabaseBlockIconFiles(blockType, content) {
		if target := files[fileID]; target != "" && target != fileID {
			value, _ := content[key].(string)
			content[key], changed = productFilePresentationWithID(value, target), true
		}
	}
	return changed
}

// collectDatabaseBlockIconFiles adds to fileIDs the files the copied
// database blocks' uploaded icons name.
func collectDatabaseBlockIconFiles(blocks []pageDuplicationSourceBlock, fileIDs map[string]struct{}) error {
	for _, block := range blocks {
		if block.Type != graphBlockTypeInlineDatabase {
			continue
		}
		content := map[string]any{}
		if err := json.Unmarshal([]byte(block.Content), &content); err != nil {
			return err
		}
		for _, fileID := range graphDatabaseBlockIconFiles(block.Type, content) {
			fileIDs[fileID] = struct{}{}
		}
	}
	return nil
}

// renameDatabaseBlockIcons points the copied database blocks' uploaded icons
// at the copies files names (renameDatabaseBlockIconFiles).
func renameDatabaseBlockIcons(blocks []pageDuplicationSourceBlock, files map[string]string) error {
	for index := range blocks {
		if blocks[index].Type != graphBlockTypeInlineDatabase {
			continue
		}
		content := map[string]any{}
		if err := json.Unmarshal([]byte(blocks[index].Content), &content); err != nil {
			return err
		}
		if !renameDatabaseBlockIconFiles(blocks[index].Type, content, files) {
			continue
		}
		encoded, err := json.Marshal(content)
		if err != nil {
			return err
		}
		blocks[index].Content = string(encoded)
	}
	return nil
}

// graphBlockKeptFileIDs are the stored files a block keeps: its own
// (graphBlockKeptFileID), or the files a database block's icons name that are
// whole in the workspace. One gone, being deleted or never there keeps none,
// and the block is written as any other.
func graphBlockKeptFileIDs(app core.App, workspaceID string, block *graphBlock) ([]string, error) {
	if fileID := graphBlockKeptFileID(block); fileID != "" {
		return []string{fileID}, nil
	}
	if block == nil || block.Type != graphBlockTypeInlineDatabase {
		return nil, nil
	}
	content := map[string]any{}
	if json.Unmarshal(block.Content, &content) != nil {
		return nil, nil
	}
	named := []string{}
	for _, fileID := range graphDatabaseBlockIconFiles(block.Type, content) {
		if !slices.Contains(named, fileID) {
			named = append(named, fileID)
		}
	}
	if len(named) == 0 {
		return nil, nil
	}
	slices.Sort(named)
	whole, err := availableGraphFileRecords(app, workspaceID, named)
	if err != nil {
		return nil, err
	}
	kept := []string{}
	for _, fileID := range named {
		if _, there := whole[fileID]; !there {
			continue
		}
		deleting := 0
		if err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_file_reference_cleanups}}
			WHERE [[file_id]] = {:id} AND [[status]] = {:status}`).
			Bind(dbx.Params{"id": fileID, "status": fileReferenceCleanupStatusCleanupPending}).Row(&deleting); err != nil {
			return nil, err
		}
		if deleting == 0 {
			kept = append(kept, fileID)
		}
	}
	return kept, nil
}

// recoverableBlockTrashManagedFiles are the files a trashed block's snapshot
// keeps until it is deleted for good.
func recoverableBlockTrashManagedFiles(
	app core.App, workspaceID, pageID string, snapshot recoverableBlockTrashSnapshot,
) (graphFilesValue, error) {
	files := graphFilesValue{}
	seen := map[string]struct{}{}
	for _, stored := range snapshot.Blocks {
		block := &graphBlock{ID: stored.ID, Type: stored.Type, Content: stored.Content}
		if graphBlockCarriesManagedFileReference(block) {
			if _, err := parseGraphFileBlockContent(stored.Content); err != nil {
				return nil, err
			}
		}
		fileIDs, err := graphBlockKeptFileIDs(app, workspaceID, block)
		if block.Type == graphBlockTypeButton {
			fileIDs, err = settingsHeldFiles(app, workspaceID, pageID, productFileReferenceOwnerBlock, block.ID)
		}
		if err != nil {
			return nil, err
		}
		for _, fileID := range fileIDs {
			if _, duplicate := seen[fileID]; duplicate {
				continue
			}
			seen[fileID] = struct{}{}
			files = append(files, graphFileValueItem{FileID: fileID})
		}
	}
	return files, nil
}

// graphBlockKeptFileID is the stored file a block keeps, or "".
func graphBlockKeptFileID(block *graphBlock) string {
	if block == nil {
		return ""
	}
	if graphBlockCarriesManagedFileReference(block) {
		content, err := parseGraphFileBlockContent(block.Content)
		if err != nil {
			return ""
		}
		return content.FileID
	}
	return graphCalloutIconFileID(block.Type, block.Content)
}

// graphCalloutIconFileID is the uploaded picture a callout keeps as its icon, or "".
func graphCalloutIconFileID(blockType string, content json.RawMessage) string {
	if blockType != graphBlockTypeCallout {
		return ""
	}
	var icon struct {
		Icon     string `json:"icon"`
		IconType string `json:"iconType"`
	}
	if json.Unmarshal(content, &icon) != nil || icon.IconType != graphCalloutIconTypeImage {
		return ""
	}
	if fileID := strings.TrimSpace(icon.Icon); workspaceExportFileRecordIDPattern.MatchString(fileID) {
		return fileID
	}
	return ""
}

// graphCalloutIconFileIDOf is graphCalloutIconFileID over decoded content.
func graphCalloutIconFileIDOf(blockType string, content map[string]any) string {
	if blockType != graphBlockTypeCallout || content["iconType"] != graphCalloutIconTypeImage {
		return ""
	}
	icon, _ := content["icon"].(string)
	if fileID := strings.TrimSpace(icon); workspaceExportFileRecordIDPattern.MatchString(fileID) {
		return fileID
	}
	return ""
}

// validateGraphCalloutIcon refuses a callout whose picture icon names no stored file.
func validateGraphCalloutIcon(block *graphBlock) error {
	if block.Type != graphBlockTypeCallout {
		return nil
	}
	var icon struct {
		IconType string `json:"iconType"`
	}
	if json.Unmarshal(block.Content, &icon) == nil && icon.IconType == graphCalloutIconTypeImage &&
		graphCalloutIconFileID(block.Type, block.Content) == "" {
		return graphContentRefused("Check the callout's icon file.", `content.icon is the ID of a picture uploaded to this workspace, as content.iconType is "image"`)
	}
	return nil
}
