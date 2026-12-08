package app

import (
	"encoding/json"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A linked view in a page's body — a block showing another database's
// source — is listed under its page among the databases the body holds, as
// Notion's sidebar lists it (seen 2026-12-08 in Chrome at 1440, dpr 1, two
// tabs at different times): by its own name, or while it has none by its
// source's name marked linked, which the app names "〈원본〉 보기" in its
// reader's language (untitledDatabaseSourcesName), the way its page, path
// and window name it opened alone; and by its own icon, the table glyph
// while it has none — never its source's, which Notion's row doesn't take.
// One whose source the reader may not read is not listed, as its page's
// body doesn't show it to them (content_graph_window.go).

// inlineDatabaseContainer is a database a page's body holds as the sidebar's
// list reads it: a linked view's source and, of the block, what names it.
type inlineDatabaseContainer struct {
	ID                string `db:"id"`
	PageID            string `db:"page_id"`
	BlockID           string `db:"block_id"`
	WorkspaceID       string `db:"workspace_id"`
	Kind              string `db:"kind"`
	SourceContainerID string `db:"source_container_id"`
	SourcePageID      string `db:"source_page_id"`
	LinkedContent     string `db:"linked_content"`
	ViewBlock         bool   `db:"view_block"`
	Archived          bool   `db:"archived"`
}

// sidebarLinkedViewsReadable keeps of the databases read those the reader
// may see (linkedViewSourceReadable).
func sidebarLinkedViewsReadable(app core.App, readerID string, containers []inlineDatabaseContainer) ([]inlineDatabaseContainer, error) {
	kept := containers[:0]
	pages := map[string]bool{}
	for _, container := range containers {
		readable, err := linkedViewSourceReadable(app, readerID, container, pages)
		if err != nil {
			return nil, err
		}
		if readable {
			kept = append(kept, container)
		}
	}
	return kept, nil
}

// linkedViewSourceReadable is whether the reader may see a database a page's
// body holds by its source: each of its own, and a linked view whose source
// sits on the same page, on a page open to the reader, or is shared with them
// alone (database_share_access.go), as its page's body shows it to them
// (authorizeLinkedDatabaseReadScope); pages keeps a source page's answer for
// the others on it. The lists ask who has the source, so its page held a
// while — its blocks being moved — keeps the view listed (page_visit_holds.go).
func linkedViewSourceReadable(app core.App, readerID string, container inlineDatabaseContainer, pages map[string]bool) (bool, error) {
	if container.Kind != databaseContainerKindLinked || container.SourcePageID != "" && container.SourcePageID == container.PageID {
		return true, nil
	}
	if readerID == "" || container.SourcePageID == "" || container.SourceContainerID == "" {
		return false, nil
	}
	allowed, checked := pages[container.SourcePageID]
	if !checked {
		authorized, err := pageAccessDespiteHold(authorizePageAccessRole(app, readerID, container.SourcePageID, pageAccessRoleView))
		if storageFailure(err) {
			return false, err
		}
		allowed = err == nil && authorized.Workspace.WorkspaceID == container.WorkspaceID
		pages[container.SourcePageID] = allowed
	}
	if allowed {
		return true, nil
	}
	shared, err := pageAccessDespiteHold(authorizeInlineDatabase(app, readerID, container.SourcePageID, container.SourceContainerID, pageAccessRoleView))
	if storageFailure(err) {
		return false, err
	}
	return err == nil && shared.Workspace.WorkspaceID == container.WorkspaceID, nil
}

// sidebarLinkedViewNamed names a linked view's row by its own name and
// icon (linkedViewOwnHead).
func sidebarLinkedViewNamed(row *inlineDatabaseProjection, container inlineDatabaseContainer, closer func() searchMentionCloser) {
	own := linkedViewOwnHead(closer, container.LinkedContent)
	row.Title, row.TitleSpans, row.Icon, row.IconType = own.Name.Title, own.Name.Spans, own.Icon, own.IconType
}

// linkedViewHead is what a linked view's block keeps of its own: its name
// with its formatting, as a reader reads it, "" for none, and its icon, ""
// for none.
type linkedViewHead struct {
	Name     databaseNameRead
	Icon     string
	IconType string
}

// linkedViewOwnHead reads a linked view's own name and icon off its block.
func linkedViewOwnHead(closer func() searchMentionCloser, content string) linkedViewHead {
	fields := struct {
		Title    string `json:"linkedTitle"`
		Icon     string `json:"linkedIcon"`
		IconType string `json:"linkedIconType"`
	}{}
	_ = json.Unmarshal([]byte(content), &fields)
	head := linkedViewHead{}
	if icon, iconType, ok := linkedDatabaseIcon(fields.Icon, fields.IconType); ok {
		head.Icon, head.IconType = icon, iconType
	}
	if title := strings.TrimSpace(fields.Title); title != "" {
		head.Name = databaseNameSpansAsRead(closer, title, blockPageNameSpans([]byte(content), "linkedTitleSpans"))
	}
	return head
}

// linkedViewOwnHeads reads the own names and icons of the linked views among
// the databases listed by their containers' IDs (linkedViewOwnHead); the
// others aren't listed.
func linkedViewOwnHeads(app core.App, closer func() searchMentionCloser, containerIDs []string) (map[string]linkedViewHead, error) {
	heads := map[string]linkedViewHead{}
	encoded, err := json.Marshal(containerIDs)
	if len(containerIDs) == 0 || err != nil {
		return heads, err
	}
	rows := []struct {
		ID      string `db:"id"`
		Content string `db:"content"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[container]].[[id]], COALESCE([[block]].[[content]], '') AS [[content]]
		FROM {{leafen_database_containers}} [[container]]
		LEFT JOIN {{leafen_blocks}} [[block]] ON [[block]].[[id]] = [[container]].[[block_id]]
		WHERE [[container]].[[id]] IN (SELECT [[value]] FROM json_each({:ids})) AND [[container]].[[kind]] = {:linked}
	`).Bind(dbx.Params{"ids": string(encoded), "linked": databaseContainerKindLinked}).All(&rows); err != nil {
		return nil, err
	}
	for _, row := range rows {
		heads[row.ID] = linkedViewOwnHead(closer, row.Content)
	}
	return heads, nil
}
