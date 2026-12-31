package app

import (
	"strings"

	"leafen.org/leafen/internal/bringin"
)

// One place reads what a file from elsewhere says of itself, before anything
// else of the import has seen it: a line of what is in it here, and a line of
// its list of files in broughtAs. What they let by has one name for each field,
// no field nobody wrote down (saidFields), and of each what the file may say;
// whatever comes after may take it as it stands. A second reader beside them
// would be a second answer: a file's name was put right in one place and its
// kind told by the name it had before in another, so a page of its own came in
// as one nobody had to turn on.

// hears has a line say what a file from elsewhere is believed of, and nothing
// more. It answers false for a line that doesn't come, and what a page or a
// database said of itself that it isn't here (workspaceImportLeftOut.Lost).
func (gate broughtGate) hears(entity workspaceImportArchiveEntity) (comes bool, lost []string, err error) {
	if !gate.Shut {
		return true, nil, nil
	}
	nameBroughtLine(entity)
	leaveFilesUnbrought(entity.Value)
	if peoplesAutomation(entity) {
		return false, nil, nil
	}
	if gate.Share {
		if comes, err := sharedPartLine(entity); err != nil || !comes {
			return false, nil, err
		}
	} else if saysVerified(entity.Value) {
		lost = append(lost, workspaceImportLostVerification)
	}
	for field := range entity.Value {
		if !gate.believes(saidFields[entity.Kind][field]) {
			delete(entity.Value, field)
		}
	}
	if entity.Kind == workspaceExportItemRow {
		// Somebody there vouched for it, and nobody here has.
		withoutVerification(entity.Value["values"])
	}
	return true, lost, nil
}

// believes is whether a file's word is taken for a field.
func (gate broughtGate) believes(said saidBy) bool {
	switch said {
	case saidShared, saidAlike, saidReading:
		return true
	case saidArchived:
		return !gate.Share
	case saidHere:
		return !gate.Shut
	}
	return false
}

// saysVerified is whether a line says somebody found it right, or whose it is
// so: of itself, or, of a database page, by its database's property.
func saysVerified(line map[string]any) bool {
	if own, _ := line["verification"].(map[string]any); len(own) > 0 {
		return true
	}
	values, _ := line["values"].(map[string]any)
	for _, raw := range values {
		cell, _ := raw.(map[string]any)
		value, _ := cell["value"].(map[string]any)
		if mapString(cell, "type") == graphValueTypeVerification && mapString(value, "state") == "verified" {
			return true
		}
	}
	return false
}

// broughtLost is where a line's page or database lost what it said of itself,
// as the import's answer tells it.
func broughtLost(entity workspaceImportArchiveEntity, idSalt string, lost []string) workspaceImportLeftOut {
	id, title := mapString(entity.Value, "id"), ""
	left := workspaceImportLeftOut{
		ID: workspaceImportArchiveMappedID(idSalt, entity.Kind, id), What: entity.Kind, Lost: lost,
		Why: "The file is from another server: whoever checks it here says so here",
	}
	left.PageID = left.ID
	if entity.Kind == workspaceExportItemDataSource {
		left.PageID, title = workspaceImportArchiveMappedID(idSalt, workspaceExportItemPage, mapString(entity.Value, "pageId")), mapString(entity.Value, "title")
	}
	left.Name = strings.TrimSpace(title)
	return left
}

// peoplesAutomation is whether a line is an automation on the workspace's
// people: it would run on the people here, whoever wrote it.
func peoplesAutomation(entity workspaceImportArchiveEntity) bool {
	return entity.Kind == workspaceExportItemDatabaseAutomation && strings.HasPrefix(mapString(entity.Value, "pageId"), peopleArchiveSourcePrefix)
}

// sharedPartLine is whether a shared part brings a line: what was deleted and
// what was said stay behind (docs/bundle.md, what a shared part leaves out), and
// so does a page document, which holds words taken out of it since. A file's
// names in it are as they are seen, and an icon is plainly one.
func sharedPartLine(entity workspaceImportArchiveEntity) (bool, error) {
	switch entity.Kind {
	case workspaceExportItemYgo, workspaceExportItemBlockTrash, workspaceExportItemRowBlockTrash, workspaceExportItemComment:
		return false, nil
	case workspaceExportItemPage, workspaceExportItemRow, workspaceExportItemTemplate, workspaceExportItemDataSource:
		// Leafen puts nothing of the trash in one, so what it holds isn't what it
		// says: all that hangs on it would have to go with it.
		if entity.Value["inTrash"] == true || mapString(entity.Value, "trashedAt") != "" || entity.Value["deletedDatabase"] != nil ||
			entity.Kind == workspaceExportItemTemplate && mapString(entity.Value, "deletedAt") != "" {
			return false, workspaceImportInvalid("a page, a row or a template in the trash isn't shared")
		}
	}
	showFileNames(entity.Value)
	plainBroughtIcons(entity.Value)
	return true, nil
}

// showFileNames names each file a line places by its name as it is seen.
func showFileNames(value any) {
	switch typed := value.(type) {
	case []any:
		for _, one := range typed {
			showFileNames(one)
		}
	case map[string]any:
		for _, one := range typed {
			showFileNames(one)
		}
		if _, placed := typed["fileId"].(string); placed {
			if name := mapString(typed, "name"); name != "" {
				typed["name"] = bringin.ShownName(name)
			}
		}
	}
}

// broughtAs is one of the files of what somebody shares as it is kept here:
// called what it is seen as, with no letters that hide how its name ends, and of
// the kind a file of that name is here, whatever its line says.
func (file workspaceImportArchiveFile) broughtAs() (workspaceImportArchiveFile, error) {
	kept, err := keptArchiveFile(bringin.ShownName(file.Name), file.Bytes, file.ContentType)
	if err != nil {
		return workspaceImportArchiveFile{}, err
	}
	file.Name, file.ContentType = kept.Name, kept.ContentType
	return file, nil
}

// keptArchiveFile is a file an archive lists as an upload of it is taken: its
// name, and the kind Leafen keeps for a file of that name.
func keptArchiveFile(name string, bytes int64, contentType string) (fileUploadPrepareInput, error) {
	input := fileUploadPrepareInput{
		RequestID: "archive-file", WorkspaceID: "archive-workspace", Name: name, Size: bytes, ContentType: contentType,
	}
	if normalizeProductFileUploadInput(&input) != nil {
		return input, workspaceImportInvalid("contentType isn't the type Leafen keeps for a file of that name")
	}
	return input, nil
}
