package app

import (
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func remapPageDuplicationPageFiles(
	app core.App,
	jobID string,
	source *core.Record,
) (string, string, error) {
	icon := source.GetString("icon")
	cover := source.GetString("cover")
	iconID, iconManaged := productFilePresentationID(icon)
	iconManaged = iconManaged && source.GetString("icon_type") == "image"
	coverID, coverManaged := productFilePresentationID(cover)
	ids := []string{}
	if iconManaged {
		ids = append(ids, iconID)
	}
	if coverManaged {
		ids = append(ids, coverID)
	}
	mappings, err := pageDuplicationReferenceMappings(app, jobID, "file", ids)
	if err != nil {
		return "", "", err
	}
	// The top of a copy exists before its files are known; it takes them when
	// its turn comes (refreshPageDuplicationCopyTop).
	if iconManaged {
		if mappings[iconID] == "" {
			icon = ""
		} else {
			icon = productFilePresentationWithID(icon, mappings[iconID])
		}
	}
	if coverManaged {
		if mappings[coverID] == "" {
			cover = ""
		} else {
			cover = productFilePresentationWithID(cover, mappings[coverID])
		}
	}
	// A workspace emoji icon names the one a copy into another workspace
	// brings (page_duplication_custom_emoji.go).
	icon, err = pageDuplicationCustomEmojiIcon(app, jobID, icon, source.GetString("icon_type"))
	return icon, cover, err
}

// takeCopiedButtonFiles gives a copied button the files it names, those the
// copy brings from another workspace before they are there.
func takeCopiedButtonFiles(app core.App, job storedPageDuplicationJob, pageID, blockID string, content []byte) error {
	taken, err := buttonTakenFiles(app, fileGiver{PrincipalID: job.ActorID, WorkspaceID: job.WorkspaceID, PageID: pageID}, false, content, nil)
	if err != nil || len(taken) == 0 {
		return err
	}
	files := make(graphFilesValue, len(taken))
	for index, fileID := range taken {
		files[index] = graphFileValueItem{FileID: fileID}
	}
	return insertProductFileReferences(app, job.WorkspaceID, pageID, productFileReferenceOwnerBlock, blockID, "", files)
}

func recordPageDuplicationBlockFileReferences(
	app core.App,
	job storedPageDuplicationJob,
	pageID string,
	blocks []pageDuplicationSourceBlock,
) error {
	items := map[string]struct{}{}
	owners := [][2]string{} // block and file
	for _, block := range blocks {
		candidate := &graphBlock{Type: block.Type, Content: []byte(block.Content)}
		if block.Type == graphBlockTypeButton {
			if err := takeCopiedButtonFiles(app, job, pageID, block.TargetID, candidate.Content); err != nil {
				return err
			}
			continue
		}
		if graphBlockCarriesManagedFileReference(candidate) {
			if _, err := parseGraphFileBlockContent([]byte(block.Content)); err != nil {
				return err
			}
		}
		// A file block's file was copied for the copy; a callout's or a
		// database's uploaded icon is the same picture, kept by both blocks
		// (block_kept_file.go).
		kept, err := graphBlockKeptFileIDs(app, job.WorkspaceID, candidate)
		if err != nil {
			return err
		}
		for _, fileID := range kept {
			items[fileID] = struct{}{}
			owners = append(owners, [2]string{block.TargetID, fileID})
		}
	}
	fileIDs := make([]string, 0, len(items))
	for fileID := range items {
		fileIDs = append(fileIDs, fileID)
	}
	if len(fileIDs) == 0 {
		return nil
	}
	if _, err := loadGraphFileAuthorityRecords(app, job.WorkspaceID, fileIDs); err != nil {
		return err
	}
	params := dbx.Params{
		"workspaceId": job.WorkspaceID, "pageId": pageID,
		"ownerKind": productFileReferenceOwnerBlock,
	}
	values := make([]string, 0, len(owners))
	for index, owner := range owners {
		params[fmt.Sprintf("owner%d", index)] = owner[0]
		params[fmt.Sprintf("file%d", index)] = owner[1]
		values = append(values, fmt.Sprintf(
			"({:workspaceId},{:pageId},{:ownerKind},{:owner%d},'',{:file%d})", index, index,
		))
	}
	if _, err := app.DB().NewQuery(`
		INSERT OR IGNORE INTO {{leafen_file_references}}
			([[workspace_id]],[[page_id]],[[owner_kind]],[[owner_id]],[[property_id]],[[file_id]])
		VALUES ` + strings.Join(values, ","),
	).Bind(params).Execute(); err != nil {
		return err
	}
	return reconcileProductFileReferenceLifecycle(app, job.WorkspaceID, fileIDs)
}
