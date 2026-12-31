package app

import (
	"encoding/json"
	"maps"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/bringin"
)

// The files a step that came in shut gives. The page names the step by its ID
// alone, so no reference of the page's holds them (settings_file_references.go):
// once somebody turned the step on, it shows them to whom it would had it come
// in so — a button's to whoever reads the page it stands on, a button
// property's to those of them who are shown the property, an automation's to
// who may change it, as it runs as whoever turned it on. Shut, or taken off the
// page since, it shows them to nobody. Before, only who brought it in could press
// such a button.
//
// Which files they are isn't the file's word that was brought in: one named by
// anything but the archive's own name for it names none here
// (leaveFilesUnbrought).

// openedStepsGiving are the steps someone turned on that give the file: one of a
// deleted button, or taken out of its button, gives none.
func openedStepsGiving(app core.App, workspaceID, fileID string) ([]heldThing, error) {
	things, err := heldThingRows(app, `[[workspace_id]] = {:workspace} AND [[what]] = {:sends} AND [[state]] = {:open} AND [[page_id]] != ''
		AND instr([[value_json]], {:file}) > 0`,
		dbx.Params{"workspace": workspaceID, "sends": string(bringin.HeldSends), "open": string(bringin.HeldOpen), "file": fileID}, nil)
	giving := []heldThing{}
	for _, thing := range things {
		// Naming a file in a step's words gives it to nobody.
		if !slices.Contains(placedFileIDs(string(thing.Value)), fileID) {
			continue
		}
		stands, err := heldStands(app, thing)
		if err != nil {
			return nil, err
		}
		if stands {
			giving = append(giving, thing)
		}
	}
	return giving, err
}

// openedStepShowsFile is whether one of them shows it to the reader.
func openedStepShowsFile(app core.App, readerID, workspaceID, fileID string) (bool, error) {
	things, err := openedStepsGiving(app, workspaceID, fileID)
	if err != nil || len(things) == 0 {
		return false, err
	}
	reader := newHeldReader(app, readerID)
	for _, thing := range things {
		if _, err := authorizeReferencedFilePage(app, readerID, thing.PageID); isPermissionDenied(err) {
			continue
		} else if err != nil {
			return false, err
		}
		home, err := heldHome(app, thing)
		if err != nil {
			return false, err
		}
		shown := true
		switch home.At {
		case heldAtProperty:
			shown, err = recordPropertyShown(app, readerID, home.AtID)
		case heldAtAutomation:
			shown, err = reader.changes(home)
		}
		if err != nil || shown {
			return shown, err
		}
	}
	return false, nil
}

// heldStands is whether a thing is on its page still.
func heldStands(app core.App, thing heldThing) (bool, error) {
	places, err := pageHeldPlaces(app, thing.WorkspaceID, thing.PageID)
	return slices.ContainsFunc(places, func(place heldPlace) bool { return place.Thing.ID == thing.ID }), err
}

// leaveFilesUnbrought has a line of a file that is brought in, or a thing taken
// out of one, name none but the files that come with it: any other would name
// one that stands here already, by an ID somebody wrote in the file, and give it
// to whoever reads where the line goes. An icon is taken for a file's ID where it
// looks like one, whatever kind the file says it is, as whatever gives files
// takes it once it is said to be a picture.
func leaveFilesUnbrought(record map[string]any) (left bool) {
	left = leaveFileFieldsMisspelled(record)
	left = leaveIconsUnbrought(record) || left
	mapWorkspaceFileNames(record, func(name workspaceFileName) (string, bool) {
		if _, managed := name.fileID(); !managed || name.marked() {
			return name.Text, true
		}
		left = true
		return "", false
	})
	return left
}

// fileFieldsFolded are the fields that name a file, by the letters they fold into.
var fileFieldsFolded = foldedFieldNames(slices.Collect(maps.Keys(workspaceFileNameScopes)))

// leaveFileFieldsMisspelled takes out a field that names a file by its ID here
// under a file field's name in other letters: Leafen writes none so, and what
// reads a record takes it for the one it folds into.
func leaveFileFieldsMisspelled(value any) (left bool) {
	switch typed := value.(type) {
	case []any:
		for _, one := range typed {
			left = leaveFileFieldsMisspelled(one) || left
		}
	case map[string]any:
		for key, one := range typed {
			field := fileFieldsFolded[bringin.FoldedLetters(key)]
			if field != "" && field != key && namesFileUnbrought(field, one) {
				delete(typed, key)
				left = true
			} else if !broughtOthersFields[key] {
				left = leaveFileFieldsMisspelled(one) || left
			}
		}
	}
	return left
}

// leaveIconsUnbrought takes out an icon that names a file by its ID here, and
// says of it that there is none. No emoji and no icon of Leafen's own looks so.
func leaveIconsUnbrought(value any) (left bool) {
	switch typed := value.(type) {
	case []any:
		for _, one := range typed {
			left = leaveIconsUnbrought(one) || left
		}
	case map[string]any:
		for key, one := range typed {
			icon, _ := one.(string)
			if icon == "" || workspaceFileNameScopes[key] != "icons" || !namesFileUnbrought(key, icon) {
				left = leaveIconsUnbrought(one) || left
				continue
			}
			typed[key], left = "", true
			if _, said := typed[key+"Type"]; said {
				typed[key+"Type"] = graphDataSourceIconNone
			}
		}
	}
	return left
}

// namesFileUnbrought is whether what a field has, or one of a list there, names
// a file by anything but the archive's own name for it.
func namesFileUnbrought(field string, value any) bool {
	switch typed := value.(type) {
	case string:
		scope := workspaceFileNameScopes[field]
		name := workspaceFileName{Text: typed, Scope: scope, Look: scope != "uploads"}
		_, managed := name.fileID()
		return managed && !name.marked()
	case []any:
		return slices.ContainsFunc(typed, func(one any) bool { return namesFileUnbrought(field, one) })
	}
	return false
}

// withoutFilesUnbrought is leaveFilesUnbrought of a thing as it is kept.
func withoutFilesUnbrought(value json.RawMessage) (json.RawMessage, error) {
	record := map[string]any{}
	if json.Unmarshal(value, &record) != nil || !leaveFilesUnbrought(record) {
		return value, nil
	}
	return json.Marshal(record)
}

// withoutFilesNamed is what a thing was, naming none of the files of the
// workspace it left: words put on a page elsewhere bring no file with them.
func withoutFilesNamed(value json.RawMessage) (json.RawMessage, error) {
	record := map[string]any{}
	if json.Unmarshal(value, &record) != nil {
		return value, nil
	}
	left := false
	mapWorkspaceFileNames(record, func(name workspaceFileName) (string, bool) {
		if _, managed := name.fileID(); !managed && !name.marked() || name.Loose && !name.addressed() {
			return name.Text, true
		}
		left = true
		return "", false
	})
	if !left {
		return value, nil
	}
	return json.Marshal(record)
}
