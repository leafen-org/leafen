package app

import (
	"net/http"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Every write that gives an icon or a cover an uploaded file — a page's
// (PATCH /pages/{id}/metadata), a database page's (its presentation, and its
// page's metadata), a database's (a content change of its data source), a
// template's icon and a person's profile cover — checks the file by one
// rule, the body's (content_graph_given_body_files.go): one uploaded whole
// into the workspace (availableGraphFileRecords) and, as an image block's
// and a callout icon's file, a picture (notionManagedFileContentCompatible
// with graphBlockTypeImage), which its giver may give (given_file_access.go;
// a content change's databases are checked with its other files). Before (2026-11-26) these writes checked only
// that the file was whole, and a page's cover kept a text file. Only what a
// write changes is checked: a look stored before stays as it is, read back
// as it was written (the screen's cover, the file as its background picture,
// draws none for it), through the page's other changes until it is changed. Copies and
// imports write looks already stored and don't come here; a workspace's, a
// teamspace's and a group's icon keep their own stricter rule, raster
// pictures only (checkHeldIconFile).
//
// A cover, and an icon of a picture's kind, that names no file holds where
// the picture is: an image address (http, https, a data: image, a path on
// this server, as the gallery's covers are) or, for a cover, one of the
// gallery's colors (a linear-gradient). Anything else shows nothing: before
// (2026-11-29) a database page took a cover "not-a-real-id" with 200 and its
// picture went blank.

// givenLookFile is one icon or cover a write gives: the request's field, the
// value given and the one stored, and whether the value may name a file (a
// cover always; an icon when its kind is a picture).
type givenLookFile struct {
	Field, Value, Stored string
	File                 bool
	// Picture: the value shows a picture, so a file or a picture's address.
	Picture bool
}

// givenCover is a cover a write gives, nil when it gives none.
func givenCover(field string, value *string, stored string) givenLookFile {
	if value == nil {
		return givenLookFile{}
	}
	return givenLookFile{Field: field, Value: *value, Stored: stored, File: true, Picture: true}
}

// givenImageIcon is an icon as a write leaves it, of the kind it leaves it,
// none when it changes neither. An icon stored under another kind shows no
// file whatever it says, so a write that makes a picture of it, its kind
// alone changed too, gives the file it names: before, a file's ID kept as an
// emoji became a picture unasked, and opened the file to whoever wrote it.
func givenImageIcon(field string, value, kind *string, stored, storedKind string) givenLookFile {
	if value == nil && kind == nil {
		return givenLookFile{}
	}
	left, leftKind, shown := stored, storedKind, stored
	if value != nil {
		left = *value
	}
	if kind != nil {
		leftKind = *kind
	}
	if storedKind != graphDataSourceIconImage {
		shown = ""
	}
	picture := leftKind == graphDataSourceIconImage
	return givenLookFile{Field: field, Value: left, Stored: shown, File: picture, Picture: picture && value != nil && kind != nil}
}

// checkGivenLookFiles refuses a changed icon or cover showing an uploaded
// file that isn't a picture uploaded whole into the workspace, naming the
// field, the file and what to give instead, or one the giver may not give.
func checkGivenLookFiles(app core.App, giver fileGiver, looks ...givenLookFile) error {
	workspaceID, changed, elsewhere := giver.WorkspaceID, []string{}, []any{}
	for _, look := range looks {
		if look.Value != look.Stored {
			elsewhere = append(elsewhere, look.Value)
		}
		// The file stored, in either of its forms, is no change.
		fileID, managed := productFilePresentationID(look.Value)
		field := apiErrorField{Name: look.Field, Problem: "not a picture uploaded into this workspace"}
		if look.Picture && !managed && look.Value != look.Stored && !pictureAddress(look.Value) {
			none := ""
			if strings.HasSuffix(look.Field, "cover") {
				none = `, or "" for none`
			}
			return refusedFor(http.StatusBadRequest, errorCodeGraphReferenceInvalid, "Check "+look.Field+": "+strconv.Quote(look.Value)+
				" is no file uploaded into this workspace and no image address. Give an uploaded picture's file ID or an image address "+
				"(https://…)"+none+".", field)
		}
		if !managed {
			// An app's, read outside as someone opens the page, whatever kind of icon it says it is (app_pictures_outside.go).
			if err := holdAppLookOutside(app, look.Value, look.Stored); err != nil {
				return err
			}
		}
		if storedID, _ := productFilePresentationID(look.Stored); !look.File || !managed || storedID == fileID {
			continue
		}
		files, err := availableGraphFileRecords(app, workspaceID, []string{fileID})
		if err != nil {
			return err
		}
		file, whole := files[fileID]
		if !whole {
			return refusedFor(http.StatusBadRequest, errorCodeGraphReferenceInvalid, "Check "+look.Field+": file "+fileID+
				" isn't one uploaded whole into this workspace. Finish its upload, or upload the picture into this workspace and give the new one.", field)
		}
		if !notionManagedFileContentCompatible(graphBlockTypeImage, file) {
			kind := strings.TrimSpace(strings.SplitN(file.ContentType, ";", 2)[0])
			if kind == "" {
				kind = "of no type"
			}
			return refusedFor(http.StatusBadRequest, errorCodeGraphReferenceInvalid, "Check "+look.Field+": an icon or a cover "+
				"shows a picture (image/…), and "+graphFileNamed(file)+" is "+kind+". Upload a picture and give it, or an image address.", field)
		}
		changed = append(changed, fileID)
	}
	// A picture elsewhere an agent gives waits for its person, where it read what came from outside (outside_goings.go).
	if err := refuseLookGoingOutside(app, giver.PageID, elsewhere...); err != nil {
		return err
	}
	return checkFileGives(app, giver, changed...)
}

// checkGraphDataSourceLookFiles is checkGivenLookFiles for the databases a
// content change writes: each data source's new icon and cover, against the
// ones it keeps.
func checkGraphDataSourceLookFiles(app core.App, workspaceID string, operations []graphOperation) error {
	for _, operation := range operations {
		source := operation.DataSource
		if operation.Kind != graphOperationKindUpsertDataSource || source == nil || (source.Icon == nil && source.IconType == nil && source.Cover == nil) {
			continue
		}
		stored, err := storedDataSourceLook(app, source.ID)
		if err != nil {
			return err
		}
		if err := checkGivenLookFiles(app, fileGiver{WorkspaceID: workspaceID},
			givenImageIcon("dataSource.icon", source.Icon, source.IconType, stored.Icon, stored.IconType),
			givenCover("dataSource.cover", source.Cover, stored.Cover),
		); err != nil {
			return err
		}
	}
	return nil
}

// dataSourceLook is a data source's icon and cover as it keeps them.
type dataSourceLook struct {
	Icon     string `db:"icon"`
	IconType string `db:"icon_type"`
	Cover    string `db:"cover"`
}

func storedDataSourceLook(app core.App, dataSourceID string) (dataSourceLook, error) {
	stored := dataSourceLook{}
	_, err := queryOne(app.DB().NewQuery(`SELECT [[icon]], [[icon_type]], [[cover]] FROM {{leafen_data_sources}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": dataSourceID}), &stored)
	return stored, err
}

// pictureAddress is whether a look's value, naming no file, says where a
// picture is: none at all, an address of one, or a gallery color.
func pictureAddress(value string) bool {
	value = strings.TrimSpace(value)
	lower := strings.ToLower(value)
	for _, start := range []string{"https://", "http://", "data:image/", "linear-gradient("} {
		if strings.HasPrefix(lower, start) {
			return true
		}
	}
	return value == "" || strings.HasPrefix(value, "/") && !strings.HasPrefix(value, "//")
}
