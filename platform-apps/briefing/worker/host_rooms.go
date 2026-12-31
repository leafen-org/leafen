//go:build wasip1

package main

import "encoding/json"

// Rooms, the passes and links people come in by, and the documents rooms keep,
// as host.go has the rest of the SDK.

//go:wasmimport extism:host/user leafen_room_next
func leafenRoomNext(offset uint64) uint64

//go:wasmimport extism:host/user leafen_room_send
func leafenRoomSend(offset uint64) uint64

//go:wasmimport extism:host/user leafen_room_listing
func leafenRoomListing(offset uint64) uint64

//go:wasmimport extism:host/user leafen_pass
func leafenPass(offset uint64) uint64

//go:wasmimport extism:host/user leafen_room_tell
func leafenRoomTell(offset uint64) uint64

//go:wasmimport extism:host/user leafen_room_remove
func leafenRoomRemove(offset uint64) uint64

//go:wasmimport extism:host/user leafen_room_doc
func leafenRoomDoc(offset uint64) uint64

//go:wasmimport extism:host/user leafen_link
func leafenLink(offset uint64) uint64

//go:wasmimport extism:host/user leafen_guest_link
func leafenGuestLink(offset uint64) uint64

//go:wasmimport extism:host/user leafen_place_card
func leafenPlaceCard(offset uint64) uint64

// roomHeard is what a room's loop hears (the manifest's realtime.loop): the
// messages its people sent since, with who sent each — a person by their ID,
// a guest by their visit's — whether to stop now, how many are in the room,
// and who opened it.
type roomHeard struct {
	Messages []string     `json:"messages"`
	Senders  []roomSender `json:"senders"`
	Stop     bool         `json:"stop"`
	Peers    int          `json:"peers"`
	Opener   roomOpener   `json:"opener"`
}

// roomOpener is who opened a room — a person or a guest by the ID roomSender
// has —, the same until the room closes, and whether they are there: a moment
// after their connection dropped too, while it comes back. Both are empty from
// a Leafen before 0.10.3.
type roomOpener struct {
	Person string `json:"person"`
	Guest  string `json:"guest"`
	Here   bool   `json:"here"`
}

// roomSender is someone in a room, by their ID. Name is a person's, "" where
// the app isn't told it (told.From): draw a number of your own then, or what
// they wrote to be called.
type roomSender struct {
	Person string `json:"person,omitempty"`
	Guest  string `json:"guest,omitempty"`
	Name   string `json:"name,omitempty"`
}

// roomNext waits up to waitMs milliseconds (30 seconds at most) for what the
// room's people send, in the room's loop alone.
func roomNext(waitMs int) (roomHeard, error) {
	heard := roomHeard{}
	err := ask(leafenRoomNext, map[string]any{"waitMs": waitMs}, &heard)
	return heard, err
}

// roomSend tells everyone in the room, from the room's loop alone.
func roomSend(message string) error {
	return ask(leafenRoomSend, map[string]any{"message": message}, &struct{}{})
}

// roomListing puts the room in the list the app's screens read (listRooms in
// ui/leafen.js), or takes it out, those in it staying; about is what the list
// says of it, up to 200 characters, which strangers read: no one's name. A
// room starts out of the list. It is for the room's loop, or the action its
// messages run, and takes 60 changes a minute. A worker that calls it runs on
// Leafen 0.10.3 or later alone: name that in the manifest's minLeafen.
func roomListing(public bool, about string) error {
	return ask(leafenRoomListing, map[string]any{"public": public, "about": about}, &struct{}{})
}

// passRoomGiven is a room's pass: put it in the action's answer as it is, and
// the screen gives it to joinRoom.
type passRoomGiven struct {
	Room string `json:"room"`
	Pass string `json:"pass"`
	May  string `json:"may"`
}

// passRoom gives a pass into a room, to "read" or to "write" there. A room
// whose name has a ":" ("board:42") takes no one without one.
func passRoom(room, may string) (passRoomGiven, error) {
	given := passRoomGiven{}
	err := ask(leafenPass, map[string]string{"room": room, "may": may}, &given)
	return given, err
}

// passFile is a file with its pass: put it in the action's answer as it is,
// and the screen gives it to fileURL or save.
type passFile struct {
	File string `json:"file"`
	Pass string `json:"pass"`
	Name string `json:"name"`
	Type string `json:"type"`
	Size int64  `json:"size"`
}

// passFiles gives passes to up to 500 of the app's files, to see or, with
// save, to keep too; one that isn't there any more is left out.
func passFiles(save bool, files ...string) ([]passFile, error) {
	answer := struct {
		Files []passFile `json:"files"`
	}{}
	err := ask(leafenPass, map[string]any{"files": files, "save": save}, &answer)
	return answer.Files, err
}

// roomTell says something to those named in a room, and no one else there,
// from any action of the app's; it answers how many connections it went to. To
// none, nil or empty, it goes to no one: roomTellAll is for everyone in the
// room. Of the messages waiting under one key, "" for none, only the last goes.
func roomTell(room, message, key string, to []roomSender) (int, error) {
	named := []map[string]string{}
	for _, each := range to {
		if each.Person != "" {
			named = append(named, map[string]string{"person": each.Person})
		} else {
			named = append(named, map[string]string{"guest": each.Guest})
		}
	}
	return roomSays(room, message, key, named)
}

// roomTellAll says something to everyone in a room.
func roomTellAll(room, message, key string) (int, error) {
	return roomSays(room, message, key, "everyone")
}

func roomSays(room, message, key string, to any) (int, error) {
	request := map[string]any{"room": room, "to": to, "message": message}
	if key != "" {
		request["key"] = key
	}
	answer := struct {
		Reached int `json:"reached"`
	}{}
	err := ask(leafenRoomTell, request, &answer)
	return answer.Reached, err
}

// roomRemove has someone leave a room, their passes not used gone with them;
// roomDrop closes a room and lets go of what is kept of it.
func roomRemove(room string, who roomSender) error {
	left := map[string]string{"person": who.Person}
	if who.Person == "" {
		left = map[string]string{"guest": who.Guest}
	}
	return ask(leafenRoomRemove, map[string]any{"room": room, "who": left}, &struct{}{})
}

func roomDrop(room string) error {
	return ask(leafenRoomRemove, map[string]any{"room": room, "drop": true}, &struct{}{})
}

// roomDocRead reads the document of a room that is kept into answer, by the
// names of its parts and what each is ("map", "array", "text"); roomDocSet
// puts values in its maps, nil taking a key away.
func roomDocRead(room string, parts map[string]string, answer any) error {
	if parts["error"] == "" {
		return ask(leafenRoomDoc, map[string]any{"room": room, "read": parts}, answer)
	}
	// A text of the document's named error looks as a refusal does. A part no
	// one has, asked for beside it, is only in an answer that is the document.
	const itself = "leafen:the document"
	read := map[string]string{itself: "map"}
	for name, kind := range parts {
		read[name] = kind
	}
	data, err := answerOf(leafenRoomDoc, map[string]any{"room": room, "read": read})
	if err != nil {
		return err
	}
	found := map[string]json.RawMessage{}
	if err := json.Unmarshal(data, &found); err != nil {
		return err
	}
	if found[itself] == nil {
		return refusalIn(data)
	}
	delete(found, itself)
	if data, err = json.Marshal(found); err != nil {
		return err
	}
	return json.Unmarshal(data, answer)
}

type roomDocValue struct {
	In    string `json:"in"`
	Key   string `json:"key"`
	Value any    `json:"value"`
}

func roomDocSet(room string, values ...roomDocValue) error {
	return ask(leafenRoomDoc, map[string]any{"room": room, "set": values}, &struct{}{})
}

// linkOpen is the address that opens the app at a place in it, for its people.
func linkOpen(open string) (string, error) {
	answer := struct {
		URL string `json:"url"`
	}{}
	err := ask(leafenLink, map[string]string{"open": open}, &answer)
	return answer.URL, err
}

// endpointLink is where one of the app's own endpoints is: public once it
// answers anyone, and short the short address the administrator gave it, "" for none.
// Path and ShortPath are what of the two comes after the server's own address, such as
// "/tv"; a Leafen before 1.0.2 says neither.
type endpointLink struct {
	URL       string `json:"url"`
	Public    bool   `json:"public"`
	Short     string `json:"short"`
	Path      string `json:"path"`
	ShortPath string `json:"shortPath"`
}

// linkEndpoint is the address of an endpoint of the app's, by its key. On a server
// whose administrator set no address it is refused, not_set, and what is known is
// answered beside that: Path, ShortPath and Public.
func linkEndpoint(key string) (endpointLink, error) {
	answer := endpointLink{}
	data, err := answerOf(leafenLink, map[string]string{"endpoint": key})
	if err != nil {
		return answer, err
	}
	err = json.Unmarshal(data, &answer)
	if refused := refusalIn(data); refused != nil {
		err = refused
	}
	return answer, err
}

// guestLinkGiven is a link that lets in someone with no account, and opens the app at a place.
type guestLinkGiven struct {
	ID      string `json:"id"`
	URL     string `json:"url"`
	Expires string `json:"expires"`
}

// guestLinkMake makes one that stands so many days, a year at most, and
// guestLinkDrop takes one back. Never put what a guest wrote in open as it is.
// It is 200 bytes at most, and 120 where files are locked by it (appProperties.open).
func guestLinkMake(open string, days int) (guestLinkGiven, error) {
	given := guestLinkGiven{}
	err := ask(leafenGuestLink, map[string]any{"open": open, "days": days}, &given)
	return given, err
}

func guestLinkDrop(id string) error {
	return ask(leafenGuestLink, map[string]any{"id": id, "drop": true}, &struct{}{})
}

// placeCard is what a link to one of your guests' places says where it is
// pasted, and what the tab is called there: Title up to 80 characters, with the
// app's name after it, and Text up to 200. NoSearch keeps the place out of
// search engines, as said of a beginning it does every place that begins so but
// one that says Search itself. Place is one that guests.places in the manifest holds, or a
// beginning with "/" at its end, "book/", for whatever the places that begin so
// don't say themselves.
type placeCard struct {
	Place    string
	Title    string
	Text     string
	NoSearch bool
	// Search lets search engines list a place whose beginning is kept out.
	Search bool
}

// placeCardKeep keeps it, in place of what was there, and placeCardDrop lets go
// of it. Anyone who tries the address reads it, so it says that the place is
// there: drop it as the place is closed or takes a password, and put no one's
// name in it but as they wrote it for this. A run someone with no account set
// going is refused (guests), and so is an action that only reads. From Leafen
// 1.0.2 on; an earlier one refuses it as not_here, and the app goes on without.
//
//	err := placeCardKeep(placeCard{Place: "book/" + page, Title: name, Text: "Pick a time for a visit"})
func placeCardKeep(card placeCard) error {
	request := map[string]any{"place": card.Place, "title": card.Title, "text": card.Text}
	if card.NoSearch || card.Search {
		request["search"] = !card.NoSearch
	}
	return ask(leafenPlaceCard, request, &struct{}{})
}

func placeCardDrop(place string) error {
	return ask(leafenPlaceCard, map[string]any{"place": place, "drop": true}, &struct{}{})
}
