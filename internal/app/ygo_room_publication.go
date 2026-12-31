package app

import (
	"context"
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	ygowebsocket "github.com/reearth/ygo/provider/websocket"
)

// Text the server writes itself — through the public API, MCP, automations,
// imports, people mapping, history restore or a block move — is stored in the
// page's or database page's collaborative text. Once it is committed, an open
// room takes the change too, so everyone with the page open sees it without
// reconnecting; a room that is not open reads it when it opens.

// publishStoredYgoUpdateAfterCommit brings a stored text change into its
// room once the change is committed, told first with the graph position a
// change of the page's blocks in the same transaction reached
// (ygo_room_text_behind_graph.go).
func publishStoredYgoUpdateAfterCommit(app core.App, room string, update []byte) {
	if room == "" || len(update) == 0 {
		return
	}
	stored := append([]byte(nil), update...)
	if transaction := app.TxInfo(); transaction != nil {
		positions := roomGraphReachedIn(transaction)
		transaction.OnComplete(func(err error) error {
			if err == nil {
				tellRoomTextBehindGraph(app, room, positions.at(room), stored)
				applyStoredYgoUpdateToRoom(app, room, stored)
			}
			return nil
		})
		return
	}
	applyStoredYgoUpdateToRoom(app, room, stored)
}

// applyStoredYgoUpdateToRoom brings a committed text change into its room,
// if it is open, now.
func applyStoredYgoUpdateToRoom(app core.App, room string, update []byte) {
	publicPagesHearText(app, room)
	authorization, ok := app.Store().Get(ygoRoomAuthorizationStoreKey).(*ygoRoomAuthorization)
	if !ok || authorization.server == nil {
		return
	}
	// The change is already stored; a room that cannot take it now reads
	// it when it next loads.
	_ = authorization.server.ApplyStored(context.Background(), room, update)
}

// storeRoomTypingAhead stores what a page's open room took of its text and
// hasn't stored yet ahead of a change of its blocks, whoever makes it
// (storeRoomTypingBeforeWrite): the room gathers typing for 2–10 s before it
// stores it, while the change is stored as it comes. Stored after the
// changes typed after it — an Enter, and the words that go with one
// (content_graph_mutation_words.go), which build on it — the typing was
// missing from the page's versions in between: a version of the minute
// before showed the lines typed in it empty, and the page's updates put a
// first line last (2026-11-13). One more write when the room holds typing;
// the editor showed the change already, and only the change's answer waits
// for it. Run before the change's transaction, which holds the write the
// room's store waits for; what the room couldn't store it stores later, as
// before.
func storeRoomTypingAhead(ctx context.Context, app core.App, pageID string) {
	authorization, ok := app.Store().Get(ygoRoomAuthorizationStoreKey).(*ygoRoomAuthorization)
	if !ok || authorization.server == nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	authorization.server.FlushRoom(ctx, pageID)
}

// A page's blocks — made, moved or removed by anyone — change in its content
// graph, not its collaborative text. Once such a change is committed, an open
// room is told the graph's new position through the server's own awareness
// state, which is not stored; the pages open there read the graph again when
// they are behind it, so another session's blocks show within a moment.

// announceGraphCursorAfterCommit tells the page's open room, if any, the
// graph position a committed change reached.
func announceGraphCursorAfterCommit(app core.App, room string, cursor int) {
	if room == "" || cursor <= 0 {
		return
	}
	// The text the transaction brings into the room is told with it (ygo_room_text_behind_graph.go).
	if transaction := app.TxInfo(); transaction != nil {
		roomGraphReachedIn(transaction).reach(room, cursor)
	}
	announceRoomStateAfterCommit(app, room, "leafenGraph", map[string]any{"cursor": cursor})
	// The items of this page open alone are told by the graph readers
	// (ygo_room_graph_readers.go, "leafenRows").
}

// A change committed while its page's room is not open tells no one, and a
// page whose read came before the change but whose room opens after it would
// stay behind it till the next change: a row made from a template, its body
// read as the server copied the template's body into it and its room opened
// a moment later, showed an empty body and the template list till reloaded
// (2026-11-20, NAS condition with the tab's CPU slowed: 8 of 112 tries). So a
// room opening for its first peer is told the position its page's graph has
// reached, as a commit tells an open room; a page behind it reads what
// changed since, and one that isn't reads nothing.

// announceGraphCursorOnRoomOpen tells a room opening for its first peer the
// position its page's graph has reached, if it has changed at all.
func announceGraphCursorOnRoomOpen(app core.App, workspaceID, room string) {
	workspace, err := findRecordRemembered(app, workspacesCollection, workspaceID)
	if err != nil {
		return
	}
	var cursor int
	// dropped read: announces a cursor only; unread, the room reads it at its first change
	if err := app.DB().NewQuery(`
		SELECT COALESCE(MAX([[cursor]]), 0) FROM {{leafen_graph_changes}}
		WHERE [[owner]] = {:owner} AND [[page_id]] = {:pageId}
	`).Bind(dbx.Params{"owner": workspace.GetString("owner"), "pageId": room}).Row(&cursor); err != nil {
		return
	}
	announceGraphCursorAfterCommit(app, room, cursor)
}

// ygoGraphChangeFrame is the tag of the frame that tells a room the blocks a
// change made, with its text (content_graph_room_change.go): one only the
// server sends, never carried on from a peer (ygo's SendServerFrame).
const ygoGraphChangeFrame = ygowebsocket.ServerFrameTagMin

// sendGraphRoomChangeAfterCommit tells the page's open room, if any, of a
// block change once it is committed, with what payload then gives, ahead of
// what the change publishes after it was asked: its text and the graph's new
// position. An empty payload tells nothing.
func sendGraphRoomChangeAfterCommit(app core.App, room string, payload func() string) {
	send := func() {
		authorization, ok := app.Store().Get(ygoRoomAuthorizationStoreKey).(*ygoRoomAuthorization)
		told := payload()
		if !ok || authorization.server == nil || told == "" {
			return
		}
		// A room that isn't open has no one to tell.
		_ = authorization.server.SendServerFrame(room, ygoGraphChangeFrame, told)
	}
	if transaction := app.TxInfo(); transaction != nil {
		transaction.OnComplete(func(err error) error {
			if err == nil {
				send()
			}
			return nil
		})
		return
	}
	send()
}

// Comments — posted, edited, resolved, reacted to or removed by anyone —
// live outside the page's text too. Once such a change is committed, an open
// room is told the page's comment revision the same way, and the pages open
// there read their comments again, so another person's comment shows at
// once.

// announceCommentRevisionAfterCommit tells the page's open room, if any, the
// comment revision a committed change reached.
func announceCommentRevisionAfterCommit(app core.App, room string, revision int) {
	if room == "" || revision <= 0 {
		return
	}
	announceRoomStateAfterCommit(app, room, "leafenComments", map[string]any{"revision": revision})
	// A database item's comments are kept with the page holding its
	// database, while the item's own page — open alone or in a peek — is a
	// room of its own that reads them by that page's revision: the items of
	// that page open now are told too, so another person's comment on an
	// item shows at once where it is open (2026-11-06: it showed only after
	// the window was left and come back to).
	for _, row := range openRowRoomsOf(app, room) {
		announceRoomStateAfterCommit(app, row, "leafenComments", map[string]any{"revision": revision})
	}
}

// openRowRoomsOf are the rooms open now that are the pages of rows of a
// database page.
func openRowRoomsOf(app core.App, pageID string) []string {
	authorization, ok := app.Store().Get(ygoRoomAuthorizationStoreKey).(*ygoRoomAuthorization)
	if !ok || authorization.server == nil {
		return nil
	}
	rooms := authorization.server.Rooms()
	if len(rooms) == 0 {
		return nil
	}
	encoded, err := json.Marshal(rooms)
	if err != nil {
		return nil
	}
	rows := []string{}
	// dropped read: which rooms hear a change only; unread, the rows' rooms read it at their next look
	if err := app.DB().NewQuery(`
		SELECT [[id]] FROM {{leafen_database_rows}}
		WHERE ` + databaseReadPageSQL("[[data_source_id]]", "[[page_id]]") + ` = {:pageId}
			AND [[id]] IN (SELECT [[value]] FROM json_each({:rooms}))
	`).Bind(dbx.Params{"pageId": pageID, "rooms": string(encoded)}).Column(&rows); err != nil {
		return nil
	}
	return rows
}

// announceRoomStateAfterCommit sets one part of the server's awareness state
// in a page's open room once the current change is committed, keeping its
// other parts.
//
// Only a room open and loaded at that moment is told, and nothing waits for
// one (SetOwnState): the announcement runs while the change still holds its
// page's write order (mutateRoomDocumentContext), which a room's load takes
// too. Told through the room server's inject, a room closed in between — its
// last tab reloaded as the tab's last change committed — was opened and
// loaded again by the announcement itself, under that order: it waited for
// good, the page's writes after it waited with it, each holding a write turn,
// and once the turns were all held every write of the server's was refused
// as busy (2026-12-20, pages reloaded one after another under load). A room
// closed has no one to tell, and one still opening no peer that read its
// states yet: its first peer is told the graph's position as it joins
// (announceGraphCursorOnRoomOpen).
func announceRoomStateAfterCommit(app core.App, room, key string, value map[string]any) {
	announce := func() {
		authorization, ok := app.Store().Get(ygoRoomAuthorizationStoreKey).(*ygoRoomAuthorization)
		if !ok || authorization.server == nil {
			return
		}
		authorization.server.SetOwnState(room, func(state map[string]any) map[string]any {
			next := map[string]any{}
			for name, part := range state {
				next[name] = part
			}
			next[key] = value
			return next
		})
	}
	if transaction := app.TxInfo(); transaction != nil {
		transaction.OnComplete(func(err error) error {
			if err == nil {
				announce()
			}
			return nil
		})
		return
	}
	announce()
}
