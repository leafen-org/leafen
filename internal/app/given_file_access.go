package app

import (
	"encoding/json"
	"net/http"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A write gives a place a file — a block, a button's step, a files value, an
// icon, a cover, a form's picture, a custom emoji, a site's picture — and from then on whoever reads the place
// reads the file (product_file_read_authorization.go). So a person, and an
// agent or an app working as them, gives only a file they may read already,
// or one the place holds, as a comment's attachments are
// (authorizeCommentAttachmentFiles). What a person does with a file they see
// stays as it was: copying, pasting, moving and undoing name files they read,
// files their page holds (in its history and block trash too), or files a
// write let go of minutes ago (released_file_places.go). Writes of what is
// already stored — copies, imports, restores, the system's own — and forms,
// which take their own uploads, don't come here.

// fileGiver is who gives a file and where to: a page's blocks, look and
// databases (PageID), or a database page's own values and look (RowID, with
// PageID its database's page). No one is the server itself.
type fileGiver struct {
	PrincipalID string
	WorkspaceID string
	PageID      string
	RowID       string
}

// checkFileGives refuses the first file the giver may not give, by its ID.
// One gone, or never the workspace's, gives nothing to read: the write's other
// checks say what they refuse of it, and a block keeps naming a picture gone
// since (block_kept_file.go).
func checkFileGives(app core.App, giver fileGiver, fileIDs ...string) error {
	for _, fileID := range uniqueStrings(fileIDs) {
		if fileID == "" {
			continue
		}
		// Asked before whether the file is there: what a place holds, as most
		// writes name, takes one look.
		given, err := mayGiveFile(app, giver, fileID)
		if err != nil {
			return err
		}
		if given {
			continue
		}
		whole, err := availableGraphFileRecords(app, giver.WorkspaceID, []string{fileID})
		if err != nil {
			return err
		}
		if _, there := whole[fileID]; there {
			return refusedFor(http.StatusBadRequest, errorCodeGraphReferenceInvalid, "Check the file link: file "+fileID+
				" isn't one you can open. Upload the file, or copy it from a page you can open.")
		}
	}
	return nil
}

func mayGiveFile(app core.App, giver fileGiver, fileID string) (bool, error) {
	if giver.PrincipalID == "" {
		return true, nil
	}
	// Most writes name what the place holds already.
	held, err := placeHoldsFile(app, giver, fileID)
	if err != nil || held {
		return held, err
	}
	if _, _, err := authorizeWorkspaceFile(app, giver.PrincipalID, fileID, permissionWorkspaceRead); err == nil {
		return true, nil
	} else if !isPermissionDenied(err) {
		return false, err
	}
	// Whoever changes a page may bring back what its history and block trash
	// keep, a guest too (a member reads those already).
	kept := []readableProductFileReference{}
	if err := app.DB().NewQuery(`SELECT DISTINCT [[owner_kind]], CASE WHEN [[owner_id]] = {:versions} THEN [[owner_id]] ELSE '' END AS [[owner_id]], [[page_id]]
		FROM {{leafen_file_references}}
		WHERE [[file_id]] = {:file} AND +[[workspace_id]] = {:workspace} AND [[owner_kind]] IN ({:history}, {:trash})`).
		Bind(dbx.Params{"file": fileID, "workspace": giver.WorkspaceID, "versions": pageHistoryNamedFilesOwner,
			"history": productFileReferenceOwnerPageHistory, "trash": productFileReferenceOwnerBlockTrash}).
		All(&kept); err != nil {
		return false, err
	}
	sight := newDatabaseValueSight(app, giver.PrincipalID)
	for _, reference := range kept {
		if _, err := authorizePageBody(app, giver.PrincipalID, reference.PageID, permissionWorkspaceWrite); isPermissionDenied(err) {
			continue
		} else if err != nil {
			return false, err
		}
		if shown, err := referencedFileShown(sight, reference.PageID, fileID, reference); err != nil || shown {
			return shown, err
		}
	}
	return releasedFileReadable(app, giver.PrincipalID, giver.WorkspaceID, fileID)
}

// placeHoldsFile is whether the place already shows the file: for a database
// page's own, what that page and its database's templates hold, never another
// database page's, and what it kept while it was a page (a value it takes
// back, whoever turns it back); else what the page itself shows, its
// databases' and templates' with it, never its database pages'. A template's
// uploaded icon is referenced on its template page, not on the database's
// page, so the templates' records are asked too. What its versions only name
// it doesn't show, nor to the giver a value they don't see there
// (product_file_closed_values.go).
func placeHoldsFile(app core.App, giver fileGiver, fileID string) (bool, error) {
	params := dbx.Params{"file": fileID, "workspace": giver.WorkspaceID, "page": giver.PageID, "row": giver.RowID,
		"address":  productFilePresentationWithID(productFilePresentationPrefix, fileID),
		"rowValue": productFileReferenceOwnerRow, "rowIcon": productFileReferenceOwnerDatabaseRowPageIcon,
		"template": productFileReferenceOwnerTemplate, "comment": productFileReferenceOwnerComment,
		"named": productFileReferenceOwnerPageHistoryNamed}
	// Found by the file, which few places hold (+: a database's page holds the
	// files of thousands of its pages).
	condition := `+[[page_id]] = {:page} AND [[owner_kind]] NOT IN ({:rowValue}, {:rowIcon}, {:comment})`
	if giver.RowID != "" {
		condition = `([[owner_id]] = {:row} AND [[owner_kind]] IN ({:rowValue}, {:rowIcon})
			OR [[page_id]] = {:row} AND [[owner_kind]] != {:comment}
			OR [[page_id]] = {:page} AND [[owner_kind]] = {:template})`
	}
	kept := ""
	if giver.RowID != "" {
		kept = ` OR ` + databaseRowKeptFileSQL("{:file}", "{:workspace}", ` AND [[kept]].[[page_id]] = {:row}`)
	}
	// What a property's access rule may keep from the giver is asked apart.
	ruled := `([[owner_kind]] IN ({:rowValue}, {:template}) OR [[owner_kind]] = {:history} AND [[owner_id]] = {:versions})`
	params["history"], params["versions"] = productFileReferenceOwnerPageHistory, pageHistoryNamedFilesOwner
	references := `FROM {{leafen_file_references}}
			WHERE [[file_id]] = {:file} AND +[[workspace_id]] = {:workspace} AND [[owner_kind]] != {:named} AND (` + condition + `)`
	held := 0
	err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 ` + references + ` AND NOT ` + ruled + `)
		OR EXISTS (SELECT 1 FROM {{leafen_database_templates}}
			WHERE [[page_id]] = {:page} AND [[icon]] IN ({:file}, {:address}))` + kept).
		Bind(params).Row(&held)
	if err != nil || held == 1 {
		return held == 1, err
	}
	values := []readableProductFileReference{}
	if err := app.DB().NewQuery(`SELECT DISTINCT [[owner_kind]], [[owner_id]], [[page_id]], [[property_id]] ` + references + ` AND ` + ruled + `
		ORDER BY [[owner_kind]], [[owner_id]], [[page_id]], [[property_id]]`).Bind(params).All(&values); err != nil {
		return false, err
	}
	if giver.PrincipalID == "" {
		return len(values) > 0, nil
	}
	sight := newDatabaseValueSight(app, giver.PrincipalID)
	for _, reference := range values {
		if shown, err := referencedFileShown(sight, reference.PageID, fileID, reference); err != nil || shown {
			return shown, err
		}
	}
	return false, nil
}

// checkGraphFileGives checks the files a content change's blocks, database
// pages' values and databases name, each against its own place.
func checkGraphFileGives(app core.App, principalID, workspaceID, pageID string, operations []graphOperation) error {
	page := fileGiver{PrincipalID: principalID, WorkspaceID: workspaceID, PageID: pageID}
	pageFiles := []string{}
	for _, operation := range operations {
		switch {
		case operation.Kind == graphOperationKindUpsertBlock && operation.Block != nil:
			pageFiles = append(pageFiles, graphBlockNamedFileIDs(operation.Block)...)
			if operation.Block.Type == graphBlockTypeButton {
				files, err := buttonGivenFileIDs(app, workspaceID, operation.Block)
				if err != nil {
					return err
				}
				pageFiles = append(pageFiles, files...)
			}
		case operation.Kind == graphOperationKindUpsertDataSource && operation.DataSource != nil:
			source := operation.DataSource
			if source.Icon != nil || source.IconType != nil {
				stored, err := storedDataSourceLook(app, source.ID)
				if err != nil {
					return err
				}
				icon := givenImageIcon("dataSource.icon", source.Icon, source.IconType, stored.Icon, stored.IconType)
				if fileID, managed := productFilePresentationID(icon.Value); managed && icon.File {
					pageFiles = append(pageFiles, fileID)
				}
			}
			if source.Cover != nil {
				if fileID, managed := productFilePresentationID(*source.Cover); managed {
					pageFiles = append(pageFiles, fileID)
				}
			}
		case operation.Kind == graphOperationKindUpsertView && operation.View != nil:
			files, err := settingsGivenFileIDs(app, "leafen_database_views", workspaceID, operation.View.ID, operation.View.Config)
			if err != nil {
				return err
			}
			pageFiles = append(pageFiles, files...)
		case operation.Kind == graphOperationKindUpsertProperty && operation.Property != nil:
			files, err := settingsGivenFileIDs(app, "leafen_database_properties", workspaceID, operation.Property.ID, operation.Property.Config)
			if err != nil {
				return err
			}
			pageFiles = append(pageFiles, files...)
		case operation.Kind == graphOperationKindUpsertRow && operation.Row != nil:
			row := page
			row.RowID = operation.Row.ID
			files := []string{}
			for _, value := range operation.Row.Values {
				if value.Type != graphValueTypeFiles || graphRowValueIsCleared(value.Value) {
					continue
				}
				items, err := parseGraphFileValueItemsOf(value.Value, true)
				if err != nil {
					return err
				}
				for _, item := range items {
					files = append(files, item.FileID)
				}
			}
			if err := checkFileGives(app, row, files...); err != nil {
				return err
			}
		}
	}
	return checkFileGives(app, page, pageFiles...)
}

// graphBlockNamedFileIDs are the stored files a block's content names as its
// own: a file block's, a callout's icon and a database block's icons.
func graphBlockNamedFileIDs(block *graphBlock) []string {
	if graphBlockCarriesManagedFileReference(block) {
		if content, err := parseGraphFileBlockContentOf(block.Content, true); err == nil {
			return []string{content.FileID}
		}
		return nil
	}
	if fileID := graphCalloutIconFileID(block.Type, block.Content); fileID != "" {
		return []string{fileID}
	}
	if block.Type != graphBlockTypeInlineDatabase {
		return nil
	}
	content := map[string]any{}
	if json.Unmarshal(block.Content, &content) != nil {
		return nil
	}
	files := []string{}
	for _, fileID := range graphDatabaseBlockIconFiles(block.Type, content) {
		files = append(files, fileID)
	}
	return files
}

// authorizeEmojiFile is the file a person makes a custom emoji of: one of a
// workspace they write that they may give, as everyone in it reads an emoji.
func authorizeEmojiFile(app core.App, principalID, fileID string) (*core.Record, workspaceAuthorization, error) {
	record, authorization, err := authorizeWorkspaceFile(app, principalID, fileID, permissionWorkspaceWrite)
	if err != nil {
		return nil, workspaceAuthorization{}, err
	}
	given, err := mayGiveFile(app, fileGiver{PrincipalID: principalID, WorkspaceID: authorization.WorkspaceID}, fileID)
	if err == nil && !given {
		err = permissionDenied()
	}
	if err != nil {
		return nil, workspaceAuthorization{}, err
	}
	return record, authorization, nil
}

// databaseTemplateFileGiver is who changes a database's template: its files
// are the database page's.
func databaseTemplateFileGiver(authority databaseToolbarConfigAuthority, state *databaseToolbarMutationState) fileGiver {
	return fileGiver{PrincipalID: state.ActorID, WorkspaceID: authority.WorkspaceID, PageID: authority.PageID}
}

// checkTemplateValueFileGives checks the files a database template presets in
// its files properties.
func checkTemplateValueFileGives(app core.App, giver fileGiver, properties string) error {
	return checkFileGives(app, giver, templateValueFileIDs(properties)...)
}

// templateValueFileIDs are the files a template's values name, as its
// references read them (database_template_file_references.go).
func templateValueFileIDs(properties string) []string {
	values := map[string]json.RawMessage{}
	if json.Unmarshal([]byte(properties), &values) != nil {
		return nil
	}
	files := []string{}
	for _, raw := range values {
		value := struct {
			Value json.RawMessage `json:"value"`
		}{}
		if json.Unmarshal(raw, &value) == nil && len(value.Value) > 0 {
			raw = value.Value
		}
		items := []struct {
			FileID string `json:"fileId"`
		}{}
		if json.Unmarshal(raw, &items) != nil {
			continue
		}
		for _, item := range items {
			if item.FileID != "" {
				files = append(files, item.FileID)
			}
		}
	}
	return files
}
