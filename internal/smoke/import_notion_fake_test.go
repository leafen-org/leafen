package smoke

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeNotion answers Notion's API for a small workspace made up here, so a
// Notion import runs with no Notion account and no network: the server is
// pointed at it with LEAFEN_NOTION_API_BASE_URL. It answers lists two items
// at a time, so every longer list the import reads goes on over pages; asks
// the first read of the tasks' rows to wait a second, with a 429 as Notion
// does; and answers that it can't find a page the connection wasn't given.
// It answers both shapes of Notion's API that Leafen reads: databases with
// their properties, and since Notion-Version 2025-09-03 databases holding
// data sources.
type fakeNotion struct {
	origin string
	server *http.Server

	mu       sync.Mutex
	objects  map[string]map[string]any // pages, databases and data sources by ID
	children map[string][]map[string]any
	rows     map[string][]string // a data source's row pages
	sources  map[string]string   // a database's one data source
	hidden   map[string]bool     // what reading it answers 404 for
	unlisted map[string]bool     // what its parent's list leaves out too
	limited  bool
	picture  []byte
	// Whether Notion gives the lost picture's file again.
	lostGiven bool
	asked     []string
}

// Each page of every list holds this many items.
const fakeNotionPageItems = 2

// The made-up workspace's IDs.
const (
	handbookID  = "0f1e2d3c-4b5a-4968-8778-6a5b4c3d2e1f"
	plansID     = "1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d"
	lockedID    = "2b3c4d5e-6f7a-4b8c-9d0e-1f2a3b4c5d6e"
	absentID    = "3c5d7e9f-1a2b-4c3d-8e4f-5a6b7c8d9e0f"
	tasksDBID   = "3c4d5e6f-7a8b-4c9d-8e0f-2a3b4c5d6e7f"
	tasksDSID   = "4d5e6f7a-8b9c-4d0e-9f1a-3b4c5d6e7f80"
	projectDBID = "5e6f7a8b-9c0d-4e1f-8a2b-4c5d6e7f8091"
	projectDSID = "6f7a8b9c-0d1e-4f2a-9b3c-5d6e7f8091a2"
	authorID    = "7a8b9c0d-1e2f-4a3b-8c4d-6e7f8091a2b3"
	alphaID     = "8b9c0d1e-2f3a-4b4c-9d5e-7f8091a2b3c4"
	betaID      = "9c0d1e2f-3a4b-4c5d-8e6f-8091a2b3c4d5"
	outlineID   = "a0d1e2f3-4b5c-4d6e-9f7a-91a2b3c4d5e6"
	figuresID   = "b1e2f3a4-5c6d-4e7f-8a8b-a2b3c4d5e6f7"
	summaryID   = "c2f3a4b5-6d7e-4f8a-9b9c-b3c4d5e6f7a8"
	// The block of the picture whose file Notion no longer gives.
	lostPictureID = "d0000000-0000-4000-8000-000000000005"
	planTableID   = "d0000000-0000-4000-8000-000000000006"
)

const (
	handbookTitle = "Team handbook"
	lockedTitle   = "Locked notes"
	lockedText    = "What the locked notes say."
	absentTitle   = "Absent notes"
	// The picture whose file Notion no longer gives.
	lostPictureName    = "lost-picture.png"
	lostPictureCaption = "A picture that is gone"
	plansText          = "Plans for the quarter, kept here."
	outlineRowText     = "Notes on the outline, in its row's page."
	fakeEditedAt       = "2026-10-01T09:00:00.000Z"
)

// startFakeNotion serves the made-up workspace until the test ends.
func startFakeNotion(t *testing.T) *fakeNotion {
	t.Helper()
	listener := importListener(t)
	fake := &fakeNotion{origin: "http://" + listener.Addr().String(), picture: tinyPNG(t)}
	fake.build()
	fake.server = &http.Server{Handler: http.HandlerFunc(fake.serve), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = fake.server.Serve(listener) }()
	t.Cleanup(func() { _ = fake.server.Close() })
	return fake
}

// fakeText is a run of rich text; fakeMention, a mention of a page.
func fakeText(words string) map[string]any {
	return map[string]any{
		"type": "text", "text": map[string]any{"content": words, "link": nil}, "plain_text": words, "href": nil,
		"annotations": map[string]any{"bold": false, "italic": false, "strikethrough": false, "underline": false, "code": false, "color": "default"},
	}
}

func fakeMention(pageID, words string) map[string]any {
	run := fakeText(words)
	delete(run, "text")
	run["type"] = "mention"
	run["mention"] = map[string]any{"type": "page", "page": map[string]any{"id": pageID}}
	run["href"] = "https://www.notion.so/" + strings.ReplaceAll(pageID, "-", "")
	return run
}

// fakeStamps gives an object who made it and when, as every object has.
func fakeStamps(object map[string]any) map[string]any {
	object["created_time"], object["last_edited_time"] = fakeEditedAt, fakeEditedAt
	object["created_by"] = map[string]any{"object": "user", "id": authorID}
	object["last_edited_by"] = map[string]any{"object": "user", "id": authorID}
	object["archived"], object["in_trash"] = false, false
	object["icon"], object["cover"] = nil, nil
	return object
}

func fakePage(id string, parent map[string]any, properties map[string]any) map[string]any {
	return fakeStamps(map[string]any{
		"object": "page", "id": id, "parent": parent, "properties": properties,
		"url": "https://www.notion.so/" + strings.ReplaceAll(id, "-", ""),
	})
}

func fakeTitled(words string) map[string]any {
	return map[string]any{"title": map[string]any{"id": "title", "type": "title", "title": []any{fakeText(words)}}}
}

func fakeBlock(id, parentPage, kind string, body map[string]any, hasChildren bool) map[string]any {
	return fakeStamps(map[string]any{
		"object": "block", "id": id, "type": kind, kind: body, "has_children": hasChildren,
		"parent": map[string]any{"type": "page_id", "page_id": parentPage},
	})
}

// build makes the workspace: a top page holding a paragraph that mentions
// its sub-page, the sub-page, a picture, a picture whose file is gone, a
// database of tasks whose rows relate to a database of projects (a row with
// a page of its own), and two sub-pages the connection wasn't given: one its
// parent still lists, and one only the parent's Markdown gives away.
func (f *fakeNotion) build() {
	f.objects, f.children, f.rows = map[string]map[string]any{}, map[string][]map[string]any{}, map[string][]string{}
	f.hidden, f.unlisted = map[string]bool{lockedID: true, absentID: true}, map[string]bool{absentID: true}
	f.sources = map[string]string{}
	workspace := map[string]any{"type": "workspace", "workspace": true}
	underHandbook := map[string]any{"type": "page_id", "page_id": handbookID}
	f.objects[handbookID] = fakePage(handbookID, workspace, fakeTitled(handbookTitle))
	f.objects[plansID] = fakePage(plansID, underHandbook, fakeTitled(plansTitle))
	f.objects[lockedID] = fakePage(lockedID, underHandbook, fakeTitled(lockedTitle))
	f.objects[absentID] = fakePage(absentID, underHandbook, fakeTitled(absentTitle))
	f.children[handbookID] = []map[string]any{
		fakeBlock("d0000000-0000-4000-8000-000000000001", handbookID, "paragraph", map[string]any{
			"rich_text": []any{fakeText("Start here; the plans are in "), fakeMention(plansID, plansTitle), fakeText(".")}, "color": "default",
		}, false),
		fakeBlock(plansID, handbookID, "child_page", map[string]any{"title": plansTitle}, true),
		fakeBlock("d0000000-0000-4000-8000-000000000002", handbookID, "image", map[string]any{
			"type": "file", "caption": []any{fakeText("A small diagram")},
			"file": map[string]any{"url": f.origin + "/files/diagram.png", "expiry_time": "2099-01-01T00:00:00.000Z"},
		}, false),
		fakeBlock(lostPictureID, handbookID, "image", map[string]any{
			"type": "file", "caption": []any{fakeText(lostPictureCaption)},
			"file": map[string]any{"url": f.origin + "/files/" + lostPictureName, "expiry_time": "2099-01-01T00:00:00.000Z"},
		}, false),
		fakeBlock(tasksDBID, handbookID, "child_database", map[string]any{"title": tasksTitle}, false),
		fakeBlock(projectDBID, handbookID, "child_database", map[string]any{"title": "Projects"}, false),
		fakeBlock(absentID, handbookID, "child_page", map[string]any{"title": absentTitle}, true),
		fakeBlock(lockedID, handbookID, "child_page", map[string]any{"title": lockedTitle}, true),
	}
	f.children[lockedID] = []map[string]any{
		fakeBlock("d0000000-0000-4000-8000-000000000008", lockedID, "paragraph", map[string]any{"rich_text": []any{fakeText(lockedText)}, "color": "default"}, false),
	}
	// A table whose cells mention a page brought in and link outside.
	table := fakeBlock(planTableID, plansID, "table", map[string]any{"table_width": 2, "has_column_header": false, "has_row_header": false}, true)
	f.children[planTableID] = []map[string]any{fakeStamps(map[string]any{
		"object": "block", "id": "d0000000-0000-4000-8000-000000000007", "type": "table_row", "has_children": false,
		"parent":    map[string]any{"type": "block_id", "block_id": planTableID},
		"table_row": map[string]any{"cells": []any{[]any{fakeText("See "), fakeMention(handbookID, handbookTitle)}, []any{fakeText("Alone")}}},
	})}
	f.children[plansID] = []map[string]any{
		table,
		fakeBlock("d0000000-0000-4000-8000-000000000003", plansID, "paragraph", map[string]any{"rich_text": []any{fakeText(plansText)}, "color": "default"}, false),
	}
	f.database(projectDBID, projectDSID, "Projects", map[string]any{
		"Name": map[string]any{"id": "title", "name": "Name", "type": "title", "title": map[string]any{}},
	})
	f.database(tasksDBID, tasksDSID, tasksTitle, map[string]any{
		"Name":   map[string]any{"id": "title", "name": "Name", "type": "title", "title": map[string]any{}},
		"Done":   map[string]any{"id": "dOnE", "name": "Done", "type": "checkbox", "checkbox": map[string]any{}},
		"Points": map[string]any{"id": "pTs1", "name": "Points", "type": "number", "number": map[string]any{"format": "number"}},
		"Stage": map[string]any{"id": "sTg1", "name": "Stage", "type": "select", "select": map[string]any{"options": []any{
			map[string]any{"id": "open", "name": "Open", "color": "blue"}, map[string]any{"id": "closed", "name": "Closed", "color": "gray"},
		}}},
		"Project": map[string]any{"id": "pRj1", "name": "Project", "type": "relation", "relation": map[string]any{
			"database_id": projectDBID, "data_source_id": projectDSID, "type": "single_property", "single_property": map[string]any{},
		}},
	})
	f.row(projectDSID, projectDBID, alphaID, map[string]any{"Name": fakeTitled("Alpha")["title"]})
	f.row(projectDSID, projectDBID, betaID, map[string]any{"Name": fakeTitled("Beta")["title"]})
	task := func(id, name string, done bool, points int, stage, project string) {
		f.row(tasksDSID, tasksDBID, id, map[string]any{
			"Name":    fakeTitled(name)["title"],
			"Done":    map[string]any{"id": "dOnE", "type": "checkbox", "checkbox": done},
			"Points":  map[string]any{"id": "pTs1", "type": "number", "number": points},
			"Stage":   map[string]any{"id": "sTg1", "type": "select", "select": map[string]any{"id": stage, "name": strings.ToUpper(stage[:1]) + stage[1:], "color": "default"}},
			"Project": map[string]any{"id": "pRj1", "type": "relation", "relation": []any{map[string]any{"id": project}}, "has_more": false},
		})
	}
	task(outlineID, outlineTitle, true, 3, "open", alphaID)
	task(figuresID, figuresTitle, false, 5, "closed", betaID)
	task(summaryID, "Send the summary", false, 1, "open", alphaID)
	f.children[outlineID] = []map[string]any{
		fakeBlock("d0000000-0000-4000-8000-000000000004", outlineID, "paragraph", map[string]any{"rich_text": []any{fakeText(outlineRowText)}, "color": "default"}, false),
	}
}

func (f *fakeNotion) database(databaseID, sourceID, title string, properties map[string]any) {
	f.sources[databaseID] = sourceID
	f.objects[databaseID] = fakeStamps(map[string]any{
		"object": "database", "id": databaseID, "title": []any{fakeText(title)}, "description": []any{}, "is_inline": true,
		"parent":       map[string]any{"type": "page_id", "page_id": handbookID},
		"data_sources": []any{map[string]any{"id": sourceID, "name": title}},
		"url":          "https://www.notion.so/" + strings.ReplaceAll(databaseID, "-", ""),
	})
	f.objects[sourceID] = fakeStamps(map[string]any{
		"object": "data_source", "id": sourceID, "title": []any{fakeText(title)}, "description": []any{}, "properties": properties,
		"parent":          map[string]any{"type": "database_id", "database_id": databaseID},
		"database_parent": map[string]any{"type": "page_id", "page_id": handbookID},
	})
}

func (f *fakeNotion) row(sourceID, databaseID, id string, properties map[string]any) {
	f.objects[id] = fakePage(id, map[string]any{"type": "data_source_id", "data_source_id": sourceID, "database_id": databaseID}, properties)
	f.rows[sourceID] = append(f.rows[sourceID], id)
}

// shaped is an object as the Notion-Version asked for gives it: before data
// sources, a database with its source's properties and a row under its
// database.
func (f *fakeNotion) shaped(id string, newer bool) map[string]any {
	object := f.objects[id]
	if newer {
		return object
	}
	older := map[string]any{}
	for key, value := range object {
		older[key] = value
	}
	if source, isDatabase := f.sources[id]; isDatabase {
		delete(older, "data_sources")
		older["properties"] = f.objects[source]["properties"]
	}
	if parent, _ := object["parent"].(map[string]any); parent["type"] == "data_source_id" {
		older["parent"] = map[string]any{"type": "database_id", "database_id": parent["database_id"]}
	}
	return older
}

// fakeList answers a window of items from the cursor on, as Notion pages a list.
func fakeList(items []any, cursor string) map[string]any {
	at, _ := strconv.Atoi(cursor)
	end := min(at+fakeNotionPageItems, len(items))
	answer := map[string]any{"object": "list", "results": items[min(at, end):end], "has_more": end < len(items), "next_cursor": nil}
	if end < len(items) {
		answer["next_cursor"] = strconv.Itoa(end)
	}
	return answer
}

func fakeNotFound(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusNotFound)
	_, _ = io.WriteString(w, `{"object":"error","status":404,"code":"object_not_found","message":"Could not find the object. Make sure it is shared with the connection."}`)
}

func (f *fakeNotion) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.URL.Path == "/files/"+lostPictureName && !f.lostGiven {
		// A file Notion no longer gives, until giveLostPicture.
		f.asked = append(f.asked, r.Method+" "+r.URL.Path)
		fakeNotFound(w)
		return
	}
	if r.URL.Path == "/files/diagram.png" || r.URL.Path == "/files/"+lostPictureName {
		f.asked = append(f.asked, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(f.picture)
		return
	}
	if r.Header.Get("Authorization") != "Bearer "+fakeNotionToken {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"object":"error","status":401,"code":"unauthorized","message":"API token is invalid."}`)
		return
	}
	var body struct {
		StartCursor string `json:"start_cursor"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	cursor := r.URL.Query().Get("start_cursor") + body.StartCursor
	asked := r.Method + " " + r.URL.Path
	if cursor != "" {
		asked += " from " + cursor
	}
	f.asked = append(f.asked, asked)
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	id := ""
	if len(parts) > 2 {
		id = parts[2]
	}
	if f.hidden[id] {
		fakeNotFound(w)
		return
	}
	// Before data sources (Notion-Version 2025-09-03) a database held its
	// properties and was queried itself, and a row's parent was the database.
	newer := r.Header.Get("Notion-Version") >= "2025-09-03"
	var answer any
	switch {
	case r.URL.Path == "/v1/users/me":
		answer = map[string]any{"object": "user", "id": "e0000000-0000-4000-8000-0000000000b0", "type": "bot", "name": "Import walk",
			"bot": map[string]any{"owner": map[string]any{"type": "workspace", "workspace": true}, "workspace_name": "Made-up workspace"}}
	case len(parts) == 3 && parts[1] == "users" && id == authorID:
		answer = map[string]any{"object": "user", "id": authorID, "type": "person", "name": "Ada Example", "person": map[string]any{"email": "ada@example.invalid"}}
	case r.URL.Path == "/v1/search":
		items := []any{f.shaped(handbookID, newer), f.shaped(plansID, newer)}
		for database, source := range map[string]string{tasksDBID: tasksDSID, projectDBID: projectDSID} {
			if newer {
				items = append(items, f.shaped(source, newer))
			} else {
				items = append(items, f.shaped(database, newer))
			}
		}
		answer = fakeList(items, cursor)
	case len(parts) == 4 && parts[1] == "blocks" && parts[3] == "children":
		items := []any{}
		for _, child := range f.children[id] {
			if name, _ := child["id"].(string); !f.unlisted[name] {
				items = append(items, child)
			}
		}
		answer = fakeList(items, cursor)
	case len(parts) == 4 && parts[3] == "query" && (parts[1] == "data_sources" || parts[1] == "databases") && f.objects[id] != nil:
		source := id
		if parts[1] == "databases" {
			source = f.sources[id]
		}
		if source == tasksDSID && !f.limited {
			// Notion asks a connection reading too fast to wait.
			f.limited = true
			f.asked[len(f.asked)-1] += " (asked to wait)"
			w.Header().Set("Retry-After", "1")
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"object":"error","status":429,"code":"rate_limited","message":"Slow down."}`)
			return
		}
		items := []any{}
		for _, row := range f.rows[source] {
			items = append(items, f.shaped(row, newer))
		}
		answer = fakeList(items, cursor)
	case len(parts) == 4 && parts[1] == "data_sources" && parts[3] == "templates":
		answer = map[string]any{"object": "list", "templates": []any{}, "has_more": false, "next_cursor": nil}
	case len(parts) == 4 && parts[1] == "pages" && parts[3] == "markdown" && f.objects[id] != nil:
		answer = f.markdown(id)
	case r.URL.Path == "/v1/comments" || r.URL.Path == "/v1/views":
		answer = fakeList([]any{}, "")
	case len(parts) == 3 && slices.Contains([]string{"pages", "databases", "data_sources", "blocks"}, parts[1]) && f.objects[id] != nil:
		answer = f.shaped(id, newer)
	case len(parts) == 3 && parts[1] == "blocks":
		for _, children := range f.children {
			for _, child := range children {
				if child["id"] == id {
					answer = child
				}
			}
		}
	}
	if answer == nil {
		fakeNotFound(w)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(answer)
}

// markdown is a page as Notion writes it out: a block its list leaves out
// stands there as an unknown one, by its ID, and says nothing else.
func (f *fakeNotion) markdown(pageID string) map[string]any {
	lines, unknown := []string{}, []any{}
	for _, child := range f.children[pageID] {
		id, _ := child["id"].(string)
		address := strings.ReplaceAll(id, "-", "")
		body, _ := child[child["type"].(string)].(map[string]any)
		switch {
		case f.unlisted[id]:
			unknown = append(unknown, id)
			lines = append(lines, `<unknown url="https://app.notion.com/p/`+strings.ReplaceAll(pageID, "-", "")+"#"+address+`"/>`)
		case child["type"] == "child_page":
			lines = append(lines, fmt.Sprintf(`<page url="https://app.notion.com/p/%s">%s</page>`, address, body["title"]))
		case child["type"] == "child_database":
			lines = append(lines, fmt.Sprintf(`<database url="https://app.notion.com/p/%s" inline="true">%s</database>`, address, body["title"]))
		case child["type"] == "image":
			lines = append(lines, "![picture]("+f.origin+"/files/picture.png)")
		default:
			words := ""
			// A table, a divider and the like have no words of their own.
			runs, _ := body["rich_text"].([]any)
			for _, run := range runs {
				words += run.(map[string]any)["plain_text"].(string)
			}
			lines = append(lines, words)
		}
	}
	return map[string]any{
		"object": "page_markdown", "id": pageID, "markdown": strings.Join(lines, "\n"),
		"truncated": len(unknown) > 0, "unknown_block_ids": unknown,
	}
}

// open gives the connection what it wasn't given, as adding the connection
// to those pages in Notion does.
func (f *fakeNotion) open() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.hidden, f.unlisted = map[string]bool{}, map[string]bool{}
}

// fakeNotionToken is the connection's made-up token.
const fakeNotionToken = "ntn_" + "madeupforthewalk0000000000000000000000000000"

// giveLostPicture has Notion give the lost picture's file again.
func (f *fakeNotion) giveLostPicture() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lostGiven = true
}

// questions are the requests the import sent, in order.
func (f *fakeNotion) questions() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.asked)
}
