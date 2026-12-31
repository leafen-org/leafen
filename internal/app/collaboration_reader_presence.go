package app

import (
	"encoding/json"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The awareness field the page's client keeps its presence in
// (web/src/lib/pagePresenceModel.ts PAGE_PRESENCE_AWARENESS_FIELD).
const pagePresenceAwarenessField = "leafenPresence"

// readerPresenceState is what the others in a page's room learn of someone
// who may only read or comment it: that someone with the page in sight is
// here, never who, nor where they look: while only a reader has the page
// open, its editor's bar shows their own face, and no reader's face is
// shown to anyone. The page, the sequence the client
// orders its states by, and whether the page is out of sight are kept; all
// else (the name, the person, the cursor) is dropped. A state that isn't the
// page's presence is dropped as removed.
func readerPresenceState(state []byte) []byte {
	var outer map[string]json.RawMessage
	if json.Unmarshal(state, &outer) != nil {
		return nil
	}
	raw, ok := outer[pagePresenceAwarenessField]
	if !ok {
		return nil
	}
	var presence struct {
		PageID   string  `json:"pageId"`
		Sequence float64 `json:"sequence"`
		Away     bool    `json:"away"`
	}
	if json.Unmarshal(raw, &presence) != nil || presence.PageID == "" || len(presence.PageID) > 512 {
		return nil
	}
	kept := map[string]any{"pageId": presence.PageID, "sequence": presence.Sequence, "reader": true}
	if presence.Away {
		kept["away"] = true
	}
	answer, err := json.Marshal(map[string]any{pagePresenceAwarenessField: kept})
	if err != nil {
		return nil
	}
	return answer
}

// namedPresenceState is what the others in a page's room learn of someone on
// it who may write it, or whom a lock or the trash holds off: who they are is
// the server's to say, as their connection signed in, whatever their screen
// wrote there — a screen of someone's own making drew another person's face
// and cursor on the page. Where they look and what they changed is the
// screen's to say. Only the page's presence goes on: what the room is told
// beside it (the page's new position, its comments' revision) is the server's
// own to tell (ygo_room_publication.go). The colour and the key of a face
// come of the person and the screen's client (pagePresenceModel.ts). One
// without a name goes with none, never by their address: the room holds
// guests, who aren't shown it, and each screen names them as it may.
func namedPresenceState(user *core.Record) func(state []byte) []byte {
	who := map[string]string{"userId": user.Id}
	if label := strings.TrimSpace(user.GetString("name")); label != "" {
		who["label"] = label
	}
	identity, _ := json.Marshal(who)
	return func(state []byte) []byte {
		var outer map[string]json.RawMessage
		if json.Unmarshal(state, &outer) != nil {
			return nil
		}
		var presence map[string]json.RawMessage
		if json.Unmarshal(outer[pagePresenceAwarenessField], &presence) != nil || presence == nil {
			return nil
		}
		// A reader's mark is the server's own to put (readerPresenceState).
		delete(presence, "reader")
		presence["identity"] = identity
		answer, err := json.Marshal(map[string]any{pagePresenceAwarenessField: presence})
		if err != nil {
			return nil
		}
		return answer
	}
}
