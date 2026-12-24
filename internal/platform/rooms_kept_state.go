package platform

import (
	"encoding/json"
	"maps"
	"slices"
)

// How a kept room's document stands — whether what the room took is written,
// and whether it takes more — and how its screens are told of it as it
// changes: each says "saved" by it alone (sdk/platform/ui/leafen-doc.js).

// keptState is how a kept room's document stands, as its screens are told.
type keptState struct {
	// Saved says everything the room took is written.
	Saved bool `json:"saved"`
	// Takes says it takes what adds to the document; Why not, or why what it
	// took isn't written: size, disk_low, failed or gone.
	Takes bool   `json:"takes"`
	Why   string `json:"why,omitempty"`
	// Bytes is how large the document is once it nears Most, as it changes by a step.
	Bytes int64 `json:"bytes,omitzero"`
	Most  int64 `json:"most"`
}

// Takes says whether the room takes what adds to its document (approoms.Keeper).
func (kept *keptRooms) Takes(name string) bool {
	room := kept.open(name)
	if room == nil {
		return false
	}
	state := room.state()
	if !state.Takes {
		room.tell(false)
	}
	return state.Takes
}

// Came tells the room how its document stands as a screen that may write comes (approoms.Keeper).
func (kept *keptRooms) Came(name string) {
	if room := kept.open(name); room != nil {
		room.tell(true)
	}
}

// tellAll tells each open room whose document stands otherwise than it was
// told — the disk ran short, or has room again — how it does.
func (kept *keptRooms) tellAll() {
	kept.mu.Lock()
	rooms := slices.Collect(maps.Values(kept.rooms))
	kept.mu.Unlock()
	for _, room := range rooms {
		room.tell(false)
	}
}

// Edited tells it once an edit left it otherwise than it was told (approoms.Keeper).
func (kept *keptRooms) Edited(name string) {
	if room := kept.open(name); room != nil {
		room.tell(false)
	}
}

// state is how the room's document stands now.
func (room *keptRoom) state() keptState {
	low := room.kept.service.diskLow()
	room.mu.Lock()
	defer room.mu.Unlock()
	state := keptState{Saved: len(room.waiting) == 0 && !room.writing && !room.dropped, Takes: !room.full && !low && !room.dropped, Most: keptDocBytes}
	switch {
	case room.dropped:
		state.Why = reasonGone
	case room.failures > 0:
		state.Why = reasonFailed
	case room.full:
		state.Why = reasonSize
	case low:
		state.Why = reasonDiskLow
	}
	if size := room.sizeLocked(); size >= keptDocNear {
		state.Bytes = size / keptDocRoom * keptDocRoom
	}
	return state
}

// tell tells the room's screens how its document stands, where it isn't as they were told last.
func (room *keptRoom) tell(anyway bool) {
	room.telling.Lock()
	defer room.telling.Unlock()
	state := room.state()
	if state == room.told && !anyway {
		return
	}
	room.told = state
	how, _ := json.Marshal(state)
	room.kept.service.rooms.Say(room.name, string(how))
}
