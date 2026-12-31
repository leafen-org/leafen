package app

import (
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database page's icon, cover and lock come over as an ordinary page's do
// (notion_import_presentation.go): what Leafen stores directly rides among
// the row's staged values, and an image Notion hosts is a file source named
// after the row (#page-icon, #page-cover), copied with the import's other
// files. What was locked comes locked, a page or a database: before, it came
// open to whoever may edit it, and nothing said so. Whoever imports makes
// it, and may lock it as anyone who edits it may. A run again makes none of
// them, so one unlocked here since stays so.

// notionImportRowCoverKey carries a row's external cover among its staged
// values; no property source ID has its form.
const notionImportRowCoverKey = "leafen:row-cover"

// notionImportRowLockedKey says among a row's staged values that its page was
// locked.
const notionImportRowLockedKey = "leafen:row-locked"

// stageNotionImportRowPresentation puts among a row's staged values the icon
// and the cover Leafen stores directly, and its lock.
func stageNotionImportRowPresentation(values map[string]notionDatabaseRowValuePlan, row notionProviderObject) {
	if icon := notionImportPresentationValue(row.Icon, "emoji", "external", nativeIconType); icon != nil {
		values[notionImportRowIconKey] = notionDatabaseRowValuePlan{Type: "icon", Value: icon}
	}
	if cover := notionImportPresentationValue(row.Cover, "external"); cover != nil {
		values[notionImportRowCoverKey] = notionDatabaseRowValuePlan{Type: "cover", Value: cover}
	}
	if row.IsLocked {
		values[notionImportRowLockedKey] = notionDatabaseRowValuePlan{Type: "locked", Value: true}
	}
}

// lockNotionImportRow locks a new row's page where it was locked.
func lockNotionImportRow(app core.App, rowID, workspaceID string, values map[string]notionDatabaseRowValuePlan) error {
	if _, locked := values[notionImportRowLockedKey]; !locked {
		return nil
	}
	_, err := app.DB().NewQuery(`UPDATE {{leafen_pages}} SET [[is_locked]] = TRUE WHERE [[id]] = {:id} AND [[workspace]] = {:workspace}`).
		Bind(dbx.Params{"id": rowID, "workspace": workspaceID}).Execute()
	return err
}

// notionImportRowCover takes a row's cover out of its staged values and
// returns the cover the imported row takes: a copied hosted image, or the
// external one Leafen stores directly; "" for none.
func notionImportRowCover(
	app core.App, job storedJob, rowSourceID string, values map[string]notionDatabaseRowValuePlan,
) (string, error) {
	cover := ""
	if stored, found := values[notionImportRowCoverKey]; found {
		delete(values, notionImportRowCoverKey)
		encoded, err := json.Marshal(stored.Value)
		if err != nil {
			return "", err
		}
		if presentation, err := notionPagePresentation(nil, encoded); err == nil && presentation.Cover != nil &&
			!presentation.CoverManaged {
			cover = *presentation.Cover
		}
	}
	fileID, err := notionImportCopiedPresentationFile(app, job.ID, job.WorkspaceID, rowSourceID+notionPresentationPageCover)
	if err != nil {
		return "", err
	}
	if fileID != "" {
		cover = fileID
	}
	return cover, nil
}

// applyNotionImportRowCover sets an imported row's cover on its page record,
// by the person importing or recovering it, as a cover set through the API
// is (notion_database_row_page_presentation.go), with its copied image kept
// by the page.
func applyNotionImportRowCover(app core.App, rowID, workspaceID, actorID, cover string) error {
	found, err := setRowPageRecordCover(app, rowID, workspaceID, actorID, cover, nil)
	if err != nil {
		return err
	}
	if !found {
		return errors.New(errorCodeNotionImportCreateFailed)
	}
	return replaceProductFilePageReferences(app, workspaceID, rowID, "", "none", cover)
}

// notionImportRowIconKey carries a row's directly stored icon, and
// notionImportRowArchivedKey whether Notion has the row archived, among its
// staged values; no property source ID has either form.
const (
	notionImportRowIconKey     = "leafen:row-icon"
	notionImportRowArchivedKey = "leafen:row-archived"
)

// notionImportRowArchived takes the archive mark out of a row's staged
// values and reports it.
func notionImportRowArchived(values map[string]notionDatabaseRowValuePlan) bool {
	_, archived := values[notionImportRowArchivedKey]
	delete(values, notionImportRowArchivedKey)
	return archived
}

// notionImportRowIcon returns the icon an imported row takes: a copied hosted
// image, or the icon Leafen stores directly (its cover: notionImportRowCover).
func notionImportRowIcon(
	app core.App, job storedJob, rowSourceID string, values map[string]notionDatabaseRowValuePlan,
) (string, string, error) {
	icon, iconType := "", ""
	if stored, found := values[notionImportRowIconKey]; found {
		delete(values, notionImportRowIconKey)
		encoded, err := json.Marshal(stored.Value)
		if err != nil {
			return "", "", err
		}
		if presentation, err := notionPagePresentation(encoded, nil); err == nil && presentation.Icon != nil &&
			presentation.IconType != nil && !presentation.IconManaged && !presentation.IconCustomEmoji {
			icon, iconType = *presentation.Icon, *presentation.IconType
		}
	}
	fileID, err := notionImportCopiedPresentationFile(app, job.ID, job.WorkspaceID, rowSourceID+notionPresentationPageIcon)
	if err != nil {
		return "", "", err
	}
	if fileID != "" {
		icon, iconType = fileID, "image"
	}
	return icon, iconType, nil
}
