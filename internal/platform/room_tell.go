package platform

import (
	"bytes"
	"encoding/json"
	"slices"
)

// What a worker says into its app's rooms and has of them, from any of its
// runs: leafen_room_tell says something to everyone in a room or to some of
// them alone, leafen_room_remove has someone leave or closes the room for
// good, and leafen_room_doc reads and changes the document of a room that is
// kept (the manifest's realtime.keep).

const (
	maxTellBytes = 64 << 10
	maxTellTo    = 200
	maxTellKey   = 200
)

// roomWho is someone in a room, as from and senders name them: a person by
// their ID, or a guest by their visit's.
type roomWho struct {
	Person string `json:"person,omitempty"`
	Guest  string `json:"guest,omitempty"`
}

func (who roomWho) named() bool { return (who.Person == "") != (who.Guest == "") }

// tellTo is whom something is said to: everyone in the room, by that word
// alone, or those named, and no one for an empty list of them. It is always
// said: left out, or null, it is refused rather than read as everyone.
type tellTo struct {
	Said     bool
	Everyone bool
	Who      []roomWho
}

func (to *tellTo) UnmarshalJSON(raw []byte) error {
	*to = tellTo{Said: !bytes.Equal(raw, []byte("null"))}
	word := ""
	if json.Unmarshal(raw, &word) == nil {
		to.Everyone = word == "everyone"
		to.Said = to.Everyone
		return nil
	}
	return json.Unmarshal(raw, &to.Who)
}

// tellAsked is what a worker sends leafen_room_tell. Of the messages waiting
// to go under one Key to the same people, only the last goes.
type tellAsked struct {
	Room    string `json:"room"`
	To      tellTo `json:"to"`
	Message string `json:"message"`
	Key     string `json:"key"`
}

// roomTold is its answer: how many connections it went to, 0 for a room no one is in.
type roomTold struct {
	Reached int `json:"reached"`
}

const tellTakes = `leafen_room_tell takes {"room", "to": "everyone" or [{"person"}, {"guest"}], "message", "key"}`

func readTell(payload []byte) (tellAsked, error) {
	asked := tellAsked{}
	if json.Unmarshal(payload, &asked) != nil || !anyRoomName(asked.Room) {
		return asked, saysNo(reasonRequest, tellTakes)
	}
	if !asked.To.Said {
		return asked, saysNo(reasonRequest, `say whom it goes to: "to": "everyone", or those named alone`)
	}
	if len(asked.To.Who) > maxTellTo {
		return asked, saysNo(reasonSize, "one call names at most %d to tell", maxTellTo)
	}
	for _, each := range asked.To.Who {
		if !each.named() {
			return asked, saysNo(reasonRequest, tellTakes)
		}
	}
	if len(asked.Message) > maxTellBytes || len(asked.Key) > maxTellKey {
		return asked, saysNo(reasonSize, "a message is at most %d KB, and its key %d bytes", maxTellBytes>>10, maxTellKey)
	}
	return asked, nil
}

// anyRoomName says a name is a room's: one joined by its name, or one only a pass opens.
func anyRoomName(name string) bool {
	return roomPattern.MatchString(name) || passedRoomPattern.MatchString(name)
}

// removeAsked is what a worker sends leafen_room_remove: whom to have leave,
// their passes not used and their place kept to come back to with them, or
// Drop to close the room and let go of what is kept of it. The answer is {}.
type removeAsked struct {
	Room string  `json:"room"`
	Who  roomWho `json:"who"`
	Drop bool    `json:"drop"`
}

func readRemove(payload []byte) (removeAsked, error) {
	asked := removeAsked{}
	if json.Unmarshal(payload, &asked) != nil || !anyRoomName(asked.Room) || asked.Drop == asked.Who.named() || asked.Drop && asked.Who != (roomWho{}) {
		return asked, saysNo(reasonRequest, `leafen_room_remove takes {"room", "who": {"person"} or {"guest"}}, or {"room", "drop": true}`)
	}
	return asked, nil
}

// roomDocAsked is what a worker sends leafen_room_doc, of a room only a pass
// opens: Read names the document's parts and what each is ("map", "array",
// "text", "xml"), answered as JSON by those names; Set puts values in its maps
// and is answered {}. A null value takes the key away.
type roomDocAsked struct {
	Room string            `json:"room"`
	Read map[string]string `json:"read"`
	Set  []roomDocSet      `json:"set"`
}

type roomDocSet struct {
	In    string          `json:"in"`
	Key   string          `json:"key"`
	Value json.RawMessage `json:"value"`
}

const maxRoomDocParts = 50

func readRoomDoc(payload []byte) (roomDocAsked, error) {
	asked := roomDocAsked{}
	if json.Unmarshal(payload, &asked) != nil || !passedRoomPattern.MatchString(asked.Room) || (len(asked.Read) == 0) == (len(asked.Set) == 0) {
		return asked, saysNo(reasonRequest, `leafen_room_doc takes {"room": "board:42", "read": {"shapes": "map"}}, or {"room", "set": [{"in", "key", "value"}]}`)
	}
	if len(asked.Read) > maxRoomDocParts || len(asked.Set) > maxBatch || len(asked.Set) > 0 && len(payload) > maxRoomDocSet {
		return asked, saysNo(reasonSize, "one call reads at most %d parts of a document, or sets %d values of %d KB in all", maxRoomDocParts, maxBatch, maxRoomDocSet>>10)
	}
	for name, kind := range asked.Read {
		if !docName(name) || !slices.Contains(roomDocKinds, kind) {
			return asked, saysNo(reasonRequest, `a part to read is named with its kind: "map", "array", "text" or "xml"`)
		}
	}
	for _, set := range asked.Set {
		// A value left out isn't a null, which takes the key away.
		if !docName(set.In) || !docName(set.Key) || set.Value == nil {
			return asked, saysNo(reasonRequest, `a value to set has "in", the map's name, "key" and "value", null to take the key away`)
		}
	}
	return asked, nil
}

// roomDocKinds are the kinds of a document's parts.
var roomDocKinds = []string{"map", "array", "text", "xml"}

func docName(name string) bool { return name != "" && len(name) <= maxRoomDocName }

// keptFor are the times realtime.keep takes, for the document of a room only
// a pass opens: a day or thirty after the last one left, or for good.
var keptFor = []string{"1d", "30d", "forever"}
