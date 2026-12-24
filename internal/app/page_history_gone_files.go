package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A version keeps the icon, cover and files values its page had then by the
// files' IDs, and a picture taken off its page goes minutes later. A version
// naming one gone since is restored without it, the rest as it was: before,
// it couldn't be restored at all — a page whose uploaded cover had been
// changed once could go back to no version from before the change.

// leavePageHistoryGoneLook empties an icon and a cover, as a version kept
// them, whose uploaded picture is gone.
func leavePageHistoryGoneLook(app core.App, workspaceID string, icon, iconType, cover *string) error {
	gone := func(value string) (bool, error) {
		fileID, managed := productFilePresentationID(value)
		if !managed {
			return false, nil
		}
		whole, err := availableGraphFileRecords(app, workspaceID, []string{fileID})
		return err == nil && len(whole) == 0, err
	}
	if icon != nil && iconType != nil && *iconType == graphDataSourceIconImage {
		if away, err := gone(*icon); err != nil {
			return err
		} else if away {
			*icon, *iconType = "", graphDataSourceIconNone
		}
	}
	if cover == nil {
		return nil
	}
	away, err := gone(*cover)
	if away {
		*cover = ""
	}
	return err
}

// leavePageHistoryGoneFiles leaves out of a database page's values the files
// gone since a version kept them.
func leavePageHistoryGoneFiles(app core.App, workspaceID string, values map[string]graphRowValue) error {
	for propertyID, value := range values {
		if value.Type != graphValueTypeFiles || graphRowValueIsCleared(value.Value) {
			continue
		}
		whole, some, err := databaseRowKeptFilesWhole(app, workspaceID, value.Value)
		if err != nil {
			return err
		}
		value.Value = whole
		if !some {
			value.Value = graphRowValueCleared
		}
		values[propertyID] = value
	}
	return nil
}

// leavePageHistoryGoneSettings empties what a view's or a property's
// settings, as a version kept them, name of the files gone since: a form's
// cover, an icon, a picture a button adds.
func leavePageHistoryGoneSettings(app core.App, workspaceID string, settings *json.RawMessage) error {
	named := recordNamedFileIDs(string(*settings))
	if len(named) == 0 {
		return nil
	}
	whole, err := availableGraphFileRecords(app, workspaceID, named)
	if err != nil {
		return err
	}
	config, err := databaseJSONObject(*settings)
	if err != nil {
		return err
	}
	mapWorkspaceFileNames(config, func(name workspaceFileName) (string, bool) {
		fileID, managed := name.fileID()
		if _, there := whole[fileID]; !managed || there || name.Loose && !name.addressed() {
			return name.Text, true
		}
		return "", false
	})
	*settings, err = json.Marshal(config)
	return err
}

// leavePageHistoryGoneInChanges is all of these, for the changes restoring a page's
// databases.
func leavePageHistoryGoneInChanges(app core.App, workspaceID string, operations []graphOperation) error {
	for _, operation := range operations {
		var err error
		switch {
		case operation.DataSource != nil:
			source := operation.DataSource
			err = leavePageHistoryGoneLook(app, workspaceID, source.Icon, source.IconType, source.Cover)
		case operation.View != nil:
			err = leavePageHistoryGoneSettings(app, workspaceID, &operation.View.Config)
		case operation.Property != nil:
			err = leavePageHistoryGoneSettings(app, workspaceID, &operation.Property.Config)
		case operation.Row != nil:
			err = leavePageHistoryGoneFiles(app, workspaceID, operation.Row.Values)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
