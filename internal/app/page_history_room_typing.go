package app

import (
	"context"
	"encoding/json"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Before the server changes a page in a way its history keeps, the typing its
// open room holds is stored first (storeRoomTypingAhead), so the change's
// version comes after what was typed before it. The room gathers typing for
// 2–10 s before it stores it: a change stored meanwhile without this made a
// version without the words typed before it, and those words came as a
// version after it.

// storeRoomTypingBeforeWrite stores the typing the open rooms of the pages a
// write changes hold, before the write, whoever makes it: the app, a
// connection through the public API, an agent's tools, a job.
//
// A change of a page's blocks, or of its databases' pages' values, passes
// applyContentGraphMutationContext, which calls it before it opens its
// transaction (storeRoomTypingBeforeGraphWrite). A change of a page's
// details — its title, icon, cover, look, lock or place — has its one writer
// (applyPageMetadataTransactionWithLock) inside the transaction its road
// opens, so every road that changes a page's details for a person, a
// connection or an agent calls it ahead of that transaction: the app's page
// details, a database page's look and lock and a page turned into a
// teamspace, the public API's page update (a page, a database page),
// database update (a full-page database's page, an inline database's page)
// and page move (into a database or out of one too), the MCP tools' page
// properties and page move, and the sub-pages a page's Markdown renames by
// their tags once its body's change is made (renameNotionMarkdownTagPages).
// Left to the app's editor's road alone, a title a connection or an agent
// wrote, or a value of a database page, a moment after someone typed in the
// page made a version without those words (2026-12-15).
//
// Nothing is stored ahead of a change made inside a transaction, which holds
// the write the room's store waits for, nor of one made while a room stores
// what it took — its store's own follow-ups (roomStoreContext): the store
// asked of that room's worker would wait on the worker itself, and a store
// waiting on another room's could wait on one waiting on it.
func storeRoomTypingBeforeWrite(ctx context.Context, app core.App, pageIDs ...string) {
	if !storesRoomTypingAhead(ctx, app) {
		return
	}
	for _, pageID := range pageIDs {
		storeRoomTypingAhead(ctx, app, pageID)
	}
}

func storesRoomTypingAhead(ctx context.Context, app core.App) bool {
	return !madeByRoomStore(ctx) && app.TxInfo() == nil
}

// storeRoomTypingBeforeGraphWrite stores, before a change of a page's blocks
// or its databases' rows, the typing of the page's open room, of those of
// the pages whose details it changes (PagesAhead: the sub-pages its Markdown
// renames), and of those of the database pages it writes: the rows its
// operations name, and — when it decides inside its transaction what it
// writes (Prepare, PrepareInput), as a database page's values written from
// its own page, through the public API or an agent's tools, or by a button
// do — every database page of the page's databases open now, which are all
// it can write.
func storeRoomTypingBeforeGraphWrite(
	ctx context.Context, app core.App, pageID string, input graphMutationInput, hooks contentGraphMutationHooks,
) {
	if !storesRoomTypingAhead(ctx, app) {
		return
	}
	pages := append(append([]string{pageID}, graphMutationRowIDs(input.Operations)...), hooks.PagesAhead...)
	if hooks.Prepare != nil || hooks.PrepareInput != nil {
		pages = append(pages, openDatabasePagesOf(app, pageID, pages)...)
	}
	storeRoomTypingBeforeWrite(ctx, app, pages...)
}

// storeWorkspaceRoomsTyping stores the typing all of a workspace's open rooms
// hold, before what makes something of many of its pages' words as they are
// stored begins — a page's duplicate, with the pages under it, an export: left
// to the rooms, it lacked what was typed in the seconds before it was asked for
// (2026-12-24). What is typed once it goes on is after it.
func storeWorkspaceRoomsTyping(ctx context.Context, app core.App, workspaceID string) {
	authorization, ok := app.Store().Get(ygoRoomAuthorizationStoreKey).(*ygoRoomAuthorization)
	if !ok || authorization.server == nil || !storesRoomTypingAhead(ctx, app) {
		return
	}
	storeRoomTypingBeforeWrite(ctx, app, authorization.openRoomsOf(workspaceID)...)
}

// typingStoredKey marks the context of a change planned on text read just now
// with its rooms' typing stored: stored again as the change reads the text for
// itself, a letter typed in between would be a page changed since.
type typingStoredKey struct{}

// storeTypingBeforePageRead stores, ahead of a change planned on a page's
// Markdown, the typing the page's open room holds, and those of the pages its
// synced copies show, whose text the Markdown gives as well: an agent and the
// public API read what was typed last (readPageText), and write by it. The
// context it gives has the change's own read of the page not store it again.
func storeTypingBeforePageRead(ctx context.Context, app core.App, pageID string) context.Context {
	if !storesRoomTypingAhead(ctx, app) {
		return ctx
	}
	if stored, _ := ctx.Value(typingStoredKey{}).(string); stored == pageID {
		return ctx
	}
	pages := []string{}
	// dropped read: stores typing ahead only; unread, those rooms store theirs as before
	if err := app.DB().NewQuery(`
		SELECT DISTINCT [[original]].[[page_id]] FROM {{leafen_blocks}} AS [[copy]]
		CROSS JOIN {{leafen_blocks}} AS [[original]] ON [[original]].[[id]] =
			CASE WHEN json_valid([[copy]].[[content]]) THEN json_extract([[copy]].[[content]], '$.syncedBlockId') END
		WHERE [[copy]].[[page_id]] = {:pageId} AND [[copy]].[[type]] = {:type}
	`).Bind(dbx.Params{"pageId": pageID, "type": graphBlockTypeSyncedBlock}).Column(&pages); err != nil {
		pages = nil
	}
	storeRoomTypingBeforeWrite(ctx, app, append(pages, pageID)...)
	return context.WithValue(ctx, typingStoredKey{}, pageID)
}

// openDatabasePagesOf names the pages of page's databases whose rooms are
// open, but those named already.
func openDatabasePagesOf(app core.App, pageID string, named []string) []string {
	authorization, ok := app.Store().Get(ygoRoomAuthorizationStoreKey).(*ygoRoomAuthorization)
	if !ok || authorization.server == nil {
		return nil
	}
	open := slices.DeleteFunc(authorization.server.Rooms(), func(room string) bool { return slices.Contains(named, room) })
	if len(open) == 0 {
		return nil
	}
	encoded, err := json.Marshal(open)
	if err != nil {
		return nil
	}
	rows := []string{}
	// dropped read: stores typing ahead only; unread, those rooms store theirs as before
	if err := app.DB().NewQuery(`
		SELECT [[row_id]] FROM {{leafen_database_row_pages}}
		WHERE [[row_id]] IN (SELECT [[value]] FROM json_each({:rooms})) AND +[[container_page_id]]={:pageId}
	`).Bind(dbx.Params{"rooms": string(encoded), "pageId": pageID}).Column(&rows); err != nil {
		return nil
	}
	return rows
}

// roomStoreKey marks the context a room's store runs with.
type roomStoreKey struct{}

// roomStoreContext is the context a room stores what it took with, marked so
// a change made with it stores no typing ahead (storeRoomTypingBeforeWrite).
func roomStoreContext(ctx context.Context) context.Context {
	return context.WithValue(ctx, roomStoreKey{}, true)
}

func madeByRoomStore(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	marked, _ := ctx.Value(roomStoreKey{}).(bool)
	return marked
}

// A lock set or taken off for everyone keeps the same order, as a restore
// does (page_history.go): its version comes after what was typed before it,
// showing the lines typed a moment before. Held in the room past the lock,
// the typing reached no version until the next typing after it, and the
// lock's version showed those lines empty (2026-11-16). Its roads are among
// the page details' above; the app's and an agent's inline database lock
// are a change of the page's blocks.

// storeRoomTypingBeforeRevert stores the typing a page's room took and hasn't
// stored yet before a revert of a connection's changes, as a restore's is
// (page_history.go): replacing the page's text over a room that still held
// someone's typing, the typing merged back after it. Stored typing is a newer
// version, which the revert goes ahead over (revertPageHistoryChanges).
func storeRoomTypingBeforeRevert(event *core.RequestEvent, pageID string) {
	storeRoomTypingAhead(event.Request.Context(), event.App, pageID)
}
