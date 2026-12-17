package smoke

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"
)

// TestCommentListWithCellAndCaptionDiscussions leaves discussions on the
// words of a paragraph, a table cell and an image's caption, on a page and
// on a database row's page, and reads each comment list: it answers with
// every discussion, none of them taken for one that lost its words, since
// they are all still there.
func TestCommentListWithCellAndCaptionDiscussions(t *testing.T) {
	t.Parallel()
	b := newBackupWalk(t)
	var rowID string
	walkBackup(t, []backupStep{
		{"ServeEmptyFolder", b.serveEmptyFolder},
		{"FirstSetupByCommand", b.firstSetupByCommand},
		{"AgentConnectsAfterYes", b.agentConnectsAfterYes},
		{"PageThroughAPI", b.pageThroughAPI},
		{"OnAPage", func(t *testing.T) {
			b.discussionsListed(t, b.pageID, "/pages/"+b.pageID+"/comments")
		}},
		{"ADatabaseRow", func(t *testing.T) {
			rowID = b.databaseRow(t)
		}},
		{"OnADatabaseRowsPage", func(t *testing.T) {
			b.discussionsListed(t, rowID, "/database-rows/"+rowID+"/comments")
		}},
	})
}

// discussionsListed writes a paragraph, a table and an image with a caption
// into a page's body (room), leaves a discussion on words of each through
// the comments path, and reads that path's list.
func (b *backupWalk) discussionsListed(t *testing.T, room, comments string) {
	t.Helper()
	paragraph, table, header, row, image := newID(t), newID(t), newID(t), newID(t), newID(t)
	cells := func(texts ...string) map[string]any {
		listed := []any{}
		for _, text := range texts {
			listed = append(listed, []any{map[string]any{"text": text}})
		}
		return map[string]any{"cells": listed}
	}
	upsert := func(id, parent, position, kind string, content map[string]any) map[string]any {
		block := map[string]any{"id": id, "parentId": nil, "afterId": nil, "position": position, "type": kind, "content": content}
		if parent != "" {
			block["parentId"] = parent
		}
		return map[string]any{"kind": "upsertBlock", "block": block}
	}
	var receipt mutationReceipt
	api(t, b.server.origin, b.key, http.MethodPost, "/pages/"+room+"/content-graph/mutations", map[string]any{
		"mutationId": "comment-places-" + paragraph,
		"operations": []any{
			upsert(paragraph, "", "a0", "paragraph", map[string]any{}),
			upsert(table, "", "a1", "table", map[string]any{"tableWidth": 2, "hasColumnHeader": true}),
			upsert(header, table, "a0", "table_row", cells("Item", "Note")),
			upsert(row, table, "a1", "table_row", cells("First item", "A note to discuss")),
			upsert(image, "", "a2", "image", map[string]any{"caption": []any{map[string]any{"text": "A caption to discuss"}}}),
		},
		"textUpdates": []any{map[string]any{"blockId": paragraph, "spans": []any{map[string]any{"text": "Words to discuss here."}}}},
	}, &receipt, http.StatusCreated, http.StatusOK)
	if receipt.Counts.Blocks != 5 {
		t.Fatalf("the body's mutation wrote %d blocks", receipt.Counts.Blocks)
	}
	// Each discussion is on the word "discuss": in the paragraph's text, in
	// the row's second cell and in the image's caption.
	places := []struct {
		name, block string
		body        map[string]any
	}{
		{"paragraph", paragraph, map[string]any{"quote": "discuss", "quoteStart": 9, "quoteEnd": 16}},
		{"cell", row, map[string]any{"quote": "discuss", "quoteStart": 10, "quoteEnd": 17, "quoteField": "cell:1"}},
		{"caption", image, map[string]any{"quote": "discuss", "quoteStart": 13, "quoteEnd": 20, "quoteField": "caption"}},
	}
	made := map[string]string{}
	for _, place := range places {
		place.body["rich"] = []any{map[string]any{"text": "On the " + place.name + "'s words."}}
		var comment struct {
			Comment struct {
				ID string `json:"id"`
			} `json:"comment"`
		}
		id := newID(t)
		api(t, b.server.origin, b.key, http.MethodPost, comments, map[string]any{
			"id": id, "requestId": "comment-" + id, "blockId": place.block, "body": place.body,
		}, &comment, http.StatusCreated, http.StatusOK)
		made[id] = place.name
	}
	var list struct {
		Items []struct {
			ID           string          `json:"id"`
			BlockID      string          `json:"blockId"`
			Body         json.RawMessage `json:"body"`
			OriginalGone bool            `json:"originalGone"`
		} `json:"items"`
	}
	api(t, b.server.origin, b.key, http.MethodGet, comments, nil, &list, http.StatusOK)
	listed := []string{}
	for _, item := range list.Items {
		if name, ours := made[item.ID]; ours {
			listed = append(listed, name)
			if item.OriginalGone {
				t.Fatalf("the discussion on the %s's words, still there, is listed as one that lost them", name)
			}
		}
	}
	slices.Sort(listed)
	if !slices.Equal(listed, []string{"caption", "cell", "paragraph"}) {
		t.Fatalf("GET %s listed the discussions %q of the three left", comments, listed)
	}
}

// databaseRow makes a database in the walk's page with one row, and answers
// the row's ID.
func (b *backupWalk) databaseRow(t *testing.T) string {
	t.Helper()
	block, source, view, title, row := newID(t), newID(t), newID(t), newID(t), newID(t)
	var receipt mutationReceipt
	api(t, b.server.origin, b.key, http.MethodPost, "/pages/"+b.pageID+"/content-graph/mutations", map[string]any{
		"mutationId": "comment-database-" + block,
		"operations": []any{
			map[string]any{"kind": "upsertBlock", "block": map[string]any{
				"id": block, "parentId": nil, "afterId": nil, "position": "a5", "type": "inline_database",
				"content": map[string]any{"dataSourceId": source, "viewId": view},
			}},
			map[string]any{"kind": "upsertDataSource", "dataSource": map[string]any{"id": source, "title": "Discussed rows"}},
			map[string]any{"kind": "upsertView", "view": map[string]any{
				"id": view, "dataSourceId": source, "type": "table", "name": "Table", "position": "a0",
				"config": map[string]any{"rowOrder": []any{}},
			}},
			map[string]any{"kind": "upsertProperty", "property": map[string]any{
				"id": title, "dataSourceId": source, "type": "title", "name": "Name", "position": "a0", "config": map[string]any{},
			}},
			map[string]any{"kind": "upsertRow", "row": map[string]any{
				"id": row, "dataSourceId": source, "subitemParentId": nil, "position": "a0",
				"values": map[string]any{title: map[string]any{"type": "title", "value": "A discussed row"}},
			}},
		},
	}, &receipt, http.StatusCreated, http.StatusOK)
	if receipt.Counts.Rows != 1 {
		t.Fatalf("the database's mutation wrote %+v", receipt.Counts)
	}
	return row
}
