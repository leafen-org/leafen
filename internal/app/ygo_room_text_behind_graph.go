package app

import (
	"encoding/base64"
	"encoding/json"
	"sync"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Text a transaction brings into a page's open room along with a change of
// the page's blocks — the words written with the change, or the text the
// server changed with it, such as a deleted line's words taken out — is told
// to the room first, with the graph position the change reached, in a frame
// only the server sends (ygoGraphChangeFrame, kind "words"). A page standing
// before that position keeps the text until it reads the change, so a line
// and its words come together (web lib/roomWordsBehindBlocks.ts); brought in
// alone, a line deleted elsewhere stood emptied on a page whose read of the
// change was late (2026-11-29: a line removed with a line under it, or by an
// agent, which the room isn't told block by block). Clients that don't know
// the frame take the text as it comes, as before.

// roomGraphPositions are, per transaction under way, the graph positions its
// changes reached, by room.
var roomGraphPositions transactionKept[*roomGraphReached]

type roomGraphReached struct {
	mu      sync.Mutex
	reached map[string]int
}

// roomGraphReachedIn is the positions the transaction's changes reach, kept
// till it ends: what is told after it holds them.
func roomGraphReachedIn(transaction *core.TxAppInfo) *roomGraphReached {
	positions, _ := roomGraphPositions.keep(transaction, &roomGraphReached{reached: map[string]int{}})
	return positions
}

func (positions *roomGraphReached) reach(room string, cursor int) {
	positions.mu.Lock()
	defer positions.mu.Unlock()
	positions.reached[room] = max(positions.reached[room], cursor)
}

func (positions *roomGraphReached) at(room string) int {
	positions.mu.Lock()
	defer positions.mu.Unlock()
	return positions.reached[room]
}

// roomGraphFrameWords is the frame that tells a room the text a change at
// cursor brings, ahead of the text.
type roomGraphFrameWords struct {
	Kind   string `json:"kind"`
	Cursor int    `json:"cursor"`
	Words  string `json:"words"`
}

// updateNamesAnyMention reports an update about to come into a page's open
// room whose words are a page or database mention's, by its own formats or by
// those the room's text has where the words go (collaborationUpdateMentions).
func updateNamesAnyMention(app core.App, room string, update []byte) bool {
	targets, _ := collaborationUpdateMentions(openPageTextRoom(app, room), update)
	return len(targets) > 0
}

// tellRoomTextBehindGraph tells the page's open room, if any, of text about
// to come into it with the change that reached cursor; none when the
// transaction changed no blocks of it, the text is too large to tell twice,
// or it names a page or database — the room's socket closes those to each
// reader apart (collaborationReaderUpdates), which a frame told to all can't
// — and that text comes as before.
func tellRoomTextBehindGraph(app core.App, room string, cursor int, update []byte) {
	if cursor <= 0 || len(update) == 0 || len(update) > pageWordsMaxBytes || updateNamesAnyMention(app, room, update) {
		return
	}
	authorization, ok := app.Store().Get(ygoRoomAuthorizationStoreKey).(*ygoRoomAuthorization)
	if !ok || authorization.server == nil {
		return
	}
	payload, err := json.Marshal(roomGraphFrameWords{Kind: "words", Cursor: cursor, Words: base64.StdEncoding.EncodeToString(update)})
	if err != nil {
		return
	}
	// A room that isn't open has no one to tell.
	_ = authorization.server.SendServerFrame(room, ygoGraphChangeFrame, string(payload))
}
