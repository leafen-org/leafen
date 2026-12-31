package app

import (
	"maps"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Every place a workspace's record names an uploaded file in, in one list:
// an icon, a database block's icons and a cover, by the file's ID or its
// address, and the fields that hold a file's ID alone — a file block's and a
// files value's, a comment's attachments. An export gathers its files by it
// and names them in the archive by it, an import reads the names back by it
// and a copy into another workspace names its own copies by it, wherever in a record they stand: a page, a database page's values, a
// template, a view's settings, a button's action. Before, the names were
// rewritten wherever they stood while the files were gathered from the kinds
// of records known to have them, so a form's cover went out by name alone and
// its workspace's archive couldn't be brought back at all.

// workspaceFileNameScopes are the fields and what their file is.
var workspaceFileNameScopes = map[string]string{
	"icon": "icons", databaseOwnIconKey: "icons", "linkedIcon": "icons", "cover": "covers",
	"fileId": "uploads", "uploadId": "uploads", "fileUploadId": "uploads", "attachmentIds": "uploads",
}

// workspaceFileNameField is whether a field may name a file.
func workspaceFileNameField(field string) bool { return workspaceFileNameScopes[field] != "" }

// workspaceFileName is a place that names a file. One an archive marks as a
// file's name is a place wherever it stands, with no scope outside the fields.
type workspaceFileName struct {
	Text  string
	Scope string
	// Look: an icon or a cover, which may name its file by its address.
	Look bool
	// Loose: an icon with no kind beside it (a template's, a form's, a view's),
	// whose words may only look like a file's ID.
	Loose bool
}

// fileID is the file the place names on this server, if it names one.
func (name workspaceFileName) fileID() (string, bool) {
	if name.Look {
		return productFilePresentationID(name.Text)
	}
	id := strings.TrimSpace(name.Text)
	return id, workspaceExportFileRecordIDPattern.MatchString(id)
}

// marked is whether it is an archive's own name for one of its files.
func (name workspaceFileName) marked() bool {
	return strings.HasPrefix(name.Text, workspaceImportArchiveFileMarkerPrefix)
}

// addressed is whether the text can only be a file's name: its address here.
func (name workspaceFileName) addressed() bool {
	return !name.Look || strings.HasPrefix(strings.TrimSpace(name.Text), productFilePresentationPrefix)
}

// mapWorkspaceFileNames puts, in every place of a record that may name a
// file, what named answers for it: other text, or with false nothing. A place
// left with nothing is as if it never had a file: no icon, no cover, an empty
// file block with its caption, a list without the entry.
func mapWorkspaceFileNames(record map[string]any, named func(workspaceFileName) (string, bool)) {
	mapWorkspaceFileNamesIn(record, "", nil, named)
}

func mapWorkspaceFileNamesIn(
	value any, field string, holder map[string]any, named func(workspaceFileName) (string, bool),
) (next any, emptied bool) {
	switch typed := value.(type) {
	case string:
		scope, marked := workspaceFileNameScopes[field], strings.HasPrefix(typed, workspaceImportArchiveFileMarkerPrefix)
		if !marked && (scope == "" || strings.TrimSpace(typed) == "") {
			return value, false
		}
		place := workspaceFileName{Text: typed, Scope: scope, Look: scope != "uploads"}
		if scope == "icons" {
			// An emoji's or a built-in icon's words are no file's name; a
			// workspace emoji's icon is its picture's address, or its ID.
			kind, kept := holder[field+"Type"].(string)
			if !marked && kept && kind != graphDataSourceIconImage && !(kind == "custom_emoji" && strings.Contains(typed, "/")) {
				return value, false
			}
			place.Loose = !kept
		}
		text, there := named(place)
		if !there {
			return "", true
		}
		return text, false
	case []any:
		kept := typed[:0]
		for _, child := range typed {
			child, gone := mapWorkspaceFileNamesIn(child, field, holder, named)
			if !gone {
				kept = append(kept, child)
			}
		}
		return kept, false
	case map[string]any:
		file := false
		for key, child := range typed {
			next, gone := mapWorkspaceFileNamesIn(child, key, typed, named)
			typed[key] = next
			if !gone {
				continue
			}
			if kind := key + "Type"; workspaceFileNameScopes[key] == "icons" && typed[kind] != nil {
				typed[kind] = graphDataSourceIconNone
			}
			file = file || key == "fileId"
		}
		if file {
			for key := range typed {
				if key != "caption" {
					delete(typed, key)
				}
			}
		}
		return typed, file
	}
	return value, false
}

// workspaceFileIDsNamed adds the files a record names to ids.
func workspaceFileIDsNamed(record map[string]any, ids map[string]struct{}) {
	mapWorkspaceFileNames(record, func(name workspaceFileName) (string, bool) {
		if fileID, managed := name.fileID(); managed {
			ids[fileID] = struct{}{}
		}
		return name.Text, true
	})
}

// dropWorkspaceFileNames empties what names one of the files left out, and
// says whether anything did.
func dropWorkspaceFileNames(record map[string]any, out map[string]struct{}) bool {
	dropped := false
	mapWorkspaceFileNames(record, func(name workspaceFileName) (string, bool) {
		if fileID, managed := name.fileID(); managed {
			if _, left := out[fileID]; left {
				dropped = true
				return "", false
			}
		}
		return name.Text, true
	})
	return dropped
}

// rewriteWorkspaceExportReferencesV2 names an archived record's files as the
// archive does.
func rewriteWorkspaceExportReferencesV2(value any, _ string) any {
	if record, ok := value.(map[string]any); ok {
		mapWorkspaceFileNames(record, func(name workspaceFileName) (string, bool) {
			if fileID, managed := name.fileID(); managed {
				return workspaceImportArchiveFileMarkerPrefix + fileID, true
			}
			return name.Text, true
		})
	}
	return value
}

// nameWorkspaceExportArchiveFiles names a record's files as the archive does,
// in what is written to it: a file it doesn't hold is named nowhere, whatever
// left it out, as an archive naming one couldn't be brought back.
// It notes them all in seen too.
func nameWorkspaceExportArchiveFiles(app core.App, jobID string, record map[string]any, seen map[string]struct{}) error {
	named := map[string]struct{}{}
	workspaceFileIDsNamed(record, named)
	maps.Copy(seen, named)
	if len(named) == 0 {
		return nil
	}
	held, err := workspaceExportFilesHeld(app, jobID, referenceIDs(named))
	if err != nil {
		return err
	}
	mapWorkspaceFileNames(record, func(name workspaceFileName) (string, bool) {
		fileID, managed := name.fileID()
		if !managed {
			return name.Text, true
		}
		if _, there := held[fileID]; there {
			return workspaceImportArchiveFileMarkerPrefix + fileID, true
		}
		return name.Text, name.Loose && !name.addressed()
	})
	return nil
}
