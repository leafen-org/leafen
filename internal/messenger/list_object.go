package messenger

import (
	"cmp"
	"context"
	"encoding/json"
	"maps"
	"strconv"

	"leafen.org/leafen/internal/messenger/listdoc"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/richtext"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A list and its items as the Web API answers them, in the shapes of their
// contract (contracts/messenger-lists-wire.json).

// listFacts are what a list's object has beside its file's: what the caller
// may do with it, its columns and views, and how many items it has and the
// most it may.
func (w *web) listFacts(ctx context.Context, open openList, people map[int64]store.Person) (listFactsWire, error) {
	items, archived, err := open.me.data.ListCounts(ctx, open.file.PK)
	if err != nil {
		return listFactsWire{}, err
	}
	description := []any{}
	if open.list.Description != "" {
		_ = json.Unmarshal([]byte(open.list.Description), &description)
	}
	columns, views := filled(open.list.Columns), filled(open.list.Views)
	facts := listFactsWire{Access: open.access, Updated: open.list.EditedAt, OrgOrWorkspaceAccess: cmp.Or(open.file.Everyone, "none")}
	if person, ok := people[open.list.EditedBy]; ok {
		facts.LastEditor = person.ID
	}
	facts.ListMetadata = listMetadataWire{Schema: columns, SubtaskSchema: columns, Views: views, Description: richtext.Words(open.list.Description),
		DescriptionBlocks: filled(description), TodoMode: open.list.Tasks, IsTemplate: open.list.Template}
	if open.list.CopiedFrom != "" {
		facts.ListMetadata.CreationSource = &listCreationSourceWire{Type: "copy_from_list", ReferenceID: open.list.CopiedFrom}
	}
	facts.ListLimits = listLimitsWire{RowCount: items, ArchivedRowCount: archived, RowCountLimit: listdoc.MostRows, OverRowMaximum: items+archived >= listdoc.MostRows,
		ColumnCount: len(columns), ColumnCountLimit: listdoc.MostColumns, OverColumnMaximum: len(columns) >= listdoc.MostColumns,
		ViewCount: len(views), ViewCountLimit: listdoc.MostViews, OverViewMaximum: len(views) >= listdoc.MostViews, MaxAttachmentsPerCell: listdoc.MostFiles}
	return facts, nil
}

// listObject is a list as the Web API answers it: its file's object
// (fileRecord) with its facts beside.
func (w *web) listObject(ctx context.Context, open openList, people map[int64]store.Person, facts listFactsWire) map[string]any {
	object := w.fileObject(ctx, open.file, people)
	maps.Copy(object, slackapi.Answer(facts))
	return object
}

// filled is a list as a record inside an answer writes it: empty, never
// null.
func filled[T any](list []T) []T {
	if list == nil {
		return []T{}
	}
	return list
}

// itemObject is an item as the Web API answers it.
func itemObject(list string, columns []listdoc.Column, item listdoc.Item) listRecordWire {
	fields := []listdoc.Field{}
	for _, column := range columns {
		if value := item.Cell(column); len(value) > 0 {
			fields = append(fields, column.Cell(value))
		}
	}
	return listRecordWire{ID: item.ID, ListID: list, DateCreated: item.CreatedAt, CreatedBy: item.CreatedBy, UpdatedBy: item.UpdatedBy,
		UpdatedTimestamp: strconv.FormatInt(item.UpdatedAt, 10), Fields: fields, ParentRecordID: item.Parent, Archived: item.Archived}
}

func itemObjects(list string, columns []listdoc.Column, items []listdoc.Item) []listRecordWire {
	objects := make([]listRecordWire, 0, len(items))
	for _, item := range items {
		objects = append(objects, itemObject(list, columns, item))
	}
	return objects
}

// listEvent is what the live line tells of a list: its items as the list
// keeps them, written as listdoc writes them.
func listEvent(record any) realtime.Event {
	return realtime.Event(slackapi.Answer(record))
}
