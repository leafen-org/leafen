package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A file in a database page's "Files & media" property is put back the same
// way as a block's file, by an agent (leafen_replace_file) or by the app a
// person opened it with: named by the page, the property and the file's ID
// in it, its base version its content. Only that file of the property
// changes; the property's other files stay as they are, and a copy goes in
// right after it.

// rowFileTarget is one stored file of a database page's files property, and
// where it stands among the property's files.
type rowFileTarget struct {
	Row          databaseRowPageAuthority
	PropertyID   string
	PropertyName string
	Items        graphFilesValue
	// Index is the file's place in Items, -1 when the property no longer
	// holds it (rowFileMissing).
	Index int
}

func (target rowFileTarget) content() graphFileBlockContent {
	item := target.Items[target.Index]
	return graphFileBlockContent{FileID: item.FileID, Name: item.Name, Size: item.Size, ContentType: item.ContentType, SHA256: item.SHA256}
}

// rowFileMissing says why a page's files property holds no such stored file.
type rowFileMissing struct {
	Property, FileID string
	// NoProperty is a page with no one files property of that name or ID.
	NoProperty bool
}

func (missing rowFileMissing) Error() string {
	if missing.NoProperty {
		return fmt.Sprintf("the page has no one files property %q", missing.Property)
	}
	return fmt.Sprintf("%q holds no stored file %s", missing.Property, missing.FileID)
}

// rowFileIn finds a stored file in a row's files property, the property named
// by its ID or name. A property that no longer holds the file answers its
// files with Index -1 and rowFileMissing.
func rowFileIn(app core.App, readerID string, row databaseRowPageAuthority, property, fileID string) (rowFileTarget, error) {
	properties := []struct {
		ID   string `db:"id"`
		Name string `db:"name"`
		Type string `db:"type"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[name]], [[type]] FROM {{leafen_database_properties}}
		WHERE [[data_source_id]] = {:source} AND ([[id]] = {:property} OR [[name]] = {:property})
			AND ` + databasePropertyNotTrashedSQL("[[id]]"),
	).Bind(dbx.Params{"source": row.DataSourceID, "property": property}).All(&properties); err != nil {
		return rowFileTarget{}, err
	}
	if len(properties) != 1 || properties[0].Type != graphValueTypeFiles {
		return rowFileTarget{}, rowFileMissing{Property: property, FileID: fileID, NoProperty: true}
	}
	if shown, err := databaseValueShown(app, readerID, row.RowID, properties[0].ID); err != nil {
		return rowFileTarget{}, err
	} else if !shown {
		return rowFileTarget{}, rowFileMissing{Property: property, FileID: fileID, NoProperty: true}
	}
	target := rowFileTarget{Row: row, PropertyID: properties[0].ID, PropertyName: properties[0].Name, Index: -1}
	values, err := loadGraphRowValuesByIDs(app, row.OwnerID, []string{row.RowID})
	if err != nil {
		return rowFileTarget{}, err
	}
	for _, value := range values {
		if value.PropertyID != target.PropertyID || value.Value == "" {
			continue
		}
		if target.Items, err = parseGraphFileValueItems(json.RawMessage(value.Value)); err != nil {
			return rowFileTarget{}, err
		}
	}
	for index, item := range target.Items {
		if item.FileID == fileID {
			target.Index = index
		}
	}
	if target.Index < 0 {
		return target, rowFileMissing{Property: target.PropertyName, FileID: fileID}
	}
	return target, nil
}

// rowFilePut is a stored file put in a row's files property: in place of
// the file there (base its version) or, as a copy, right after it — at the
// property's end when the file is no longer there — under name when given,
// numbered as numbered says ("{n}") when another file of the property has
// that name.
type rowFilePut struct {
	Record      *core.Record
	BaseVersion string
	AsCopy      bool
	Name        string
	Numbered    string
	// Earlier is the files this same copy was asked for with before: the one
	// made of any is this one, where Reaches has it (page_file_copy_again.go).
	Earlier    []string
	Reaches    func(fileID string) bool
	MutationID string
	// Authorize checks the writer inside the change; Again finds the file
	// there now.
	Authorize func(core.App) (pageAuthorization, error)
	Again     func(core.App) (rowFileTarget, error)
}

// putRowFile writes a rowFilePut. A file changed since its base version
// answers mcpFileVersionConflict, and nothing changes; a file no longer in
// the property answers Again's rowFileMissing unless it is put as a copy.
func putRowFile(ctx context.Context, app core.App, principalID string, target rowFileTarget, put rowFilePut) (graphFileBlockContent, error) {
	persistence, ok := app.Store().Get(ygoPersistenceStoreKey).(*pocketBaseYgoPersistence)
	if !ok || persistence == nil {
		return graphFileBlockContent{}, fmt.Errorf("no content store")
	}
	next := canonicalGraphFileContent(put.Record)
	var written graphFileBlockContent
	_, err := persistence.applyContentGraphMutationContext(
		ctx, principalID, target.Row.ContainerPageID, graphMutationInput{MutationID: put.MutationID},
		pageFileWrite(contentGraphMutationHooks{
			Authorize: put.Authorize,
			Prepare: func(txApp core.App, _ pageAuthorization, _ *crdt.Doc) (contentGraphMutationPreparation, error) {
				current, err := put.Again(txApp)
				_, gone := err.(rowFileMissing)
				if err != nil && !(put.AsCopy && gone && current.PropertyID != "") {
					return contentGraphMutationPreparation{}, err
				}
				if !put.AsCopy {
					if was := current.content(); mcpFileBaseVersion(was) != put.BaseVersion {
						return contentGraphMutationPreparation{}, mcpFileVersionConflict{current: was, savedBy: pageFileSavedBy(txApp, was.FileID)}
					}
				}
				if made := earlierRowFileCopy(current, []string{next.FileID}, func(string) bool { return true }); put.AsCopy && made >= 0 {
					current.Index = made
					written = current.content()
					return contentGraphMutationPreparation{}, errPageFileThere
				}
				item := graphFileValueItem{FileID: next.FileID, Name: next.Name, Size: next.Size, ContentType: next.ContentType, SHA256: next.SHA256}
				if put.AsCopy && put.Name != "" {
					item.Name = rowFileFreeName(current.Items, put.Name, put.Numbered)
				}
				items := append(graphFilesValue{}, current.Items...)
				if again := earlierRowFileCopy(current, put.Earlier, put.Reaches); put.AsCopy && again >= 0 {
					item.Name = items[again].Name
					items[again] = item
				} else if put.AsCopy {
					after := current.Index
					if after < 0 {
						after = len(items) - 1
					}
					items = append(items[:after+1], append(graphFilesValue{item}, current.Items[after+1:]...)...)
				} else {
					items[current.Index] = item
				}
				encoded, err := json.Marshal(items)
				if err != nil {
					return contentGraphMutationPreparation{}, err
				}
				written = next
				written.Name = item.Name
				return contentGraphMutationPreparation{Operations: []graphOperation{{
					Kind: graphOperationKindUpsertRow,
					Row: &graphDatabaseRow{
						ID: current.Row.RowID, DataSourceID: current.Row.DataSourceID,
						SubitemParentID: optionalDatabaseRowParent(current.Row.SubitemParentID), Position: current.Row.Position,
						Values: map[string]graphRowValue{current.PropertyID: {Type: graphValueTypeFiles, Value: encoded}},
					},
				}}}, nil
			},
		}),
	)
	if errors.Is(err, errPageFileThere) {
		err = nil
	}
	return written, err
}

// rowFileFreeName is a name no other file of the property has: the name
// itself, else the numbered one with the first free number from 2 ("{n}" in
// it), as a block's copy is named among the page's files (pageFileFreeName).
func rowFileFreeName(items graphFilesValue, name, numbered string) string {
	taken := make(map[string]bool, len(items))
	for _, item := range items {
		taken[strings.ToLower(item.Name)] = true
	}
	if !taken[strings.ToLower(name)] || !strings.Contains(numbered, "{n}") {
		return name
	}
	for n := 2; n < 10000; n++ {
		next := strings.ReplaceAll(numbered, "{n}", strconv.Itoa(n))
		if !taken[strings.ToLower(next)] {
			return next
		}
	}
	return name
}
