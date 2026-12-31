package platform

import (
	"bytes"
	"encoding/json"
	"slices"
)

// Which apps start with guest links allowed: the box of an install's review
// ("Allow invite links") stands ticked only for a version
// Leafen's own list reviewed whose manifest says nothing beyond what
// guestFields names — a game, a quiz: its own screen, worker, rooms and
// store. It is a list of what is allowed, never of what isn't: a part the
// list doesn't name, one a later Leafen adds to the manifest among them,
// leaves the box for the administrator to tick themself. Such a version may
// open to anyone with the app's address too (guests.byAddress): the box then
// says so, beside it.

// guestFields are the manifest's parts by their name in the file, and
// whether an app that has them may start with guest links allowed. What
// reaches nothing past the app's own screen, worker, rooms and store may,
// and so may the parts that only say what the app is. The parts left out
// reach past it: the services it uses, outside addresses and logins, calls
// and events that come in, pages, the drive, set times and long runs, what
// people or the administrator give it, notices, and what it gives their
// agents. TimeoutSeconds and MemoryMB are left out as they aren't among what
// was allowed: a run up to a minute, for one that waits on something
// elsewhere, and more of the server's memory.
var guestFields = map[string]bool{
	// Who it is, in words and pictures alone.
	"schema": true, "id": true, "slug": true, "version": true, "minLeafen": true, "name": true, "description": true,
	"developer": true,
	"icon":      true, "license": true, "changes": true,
	// Why says why it uses each service, and optional which parts it goes
	// without: the parts themselves are what counts.
	"why": true, "optional": true,
	// Its own screen, worker, rooms and store.
	"screen": true, "worker": true, "actions": true, "reads": true, "realtime": true, "guests": true, "kv": true,
	"storage": true, "devices": true, "device": true,
	// What reaches past them.
	"agent": false, "uses": false, "forApps": false, "notices": false, "schedules": false, "pages": false, "drive": false, "network": false,
	"settings": false, "credentials": false, "timeoutSeconds": false, "memoryMb": false, "webhooks": false, "endpoints": false, "tables": false,
	"events": false, "longRunning": false, "jobs": false, "files": false, "units": false, "people": false, "plugins": false, "share": false,
}

// guestParts are, for the parts guestFields allows that hold parts of their
// own, each of those and whether it is allowed, as guestFields says of a part:
// rooms with peer connections (webrtc) reach past the server.
var guestParts = map[string]map[string]bool{
	"realtime": {"maxParticipants": true, "maxRooms": true, "action": true, "loop": true, "keep": true, "webrtc": false, "reaches": false},
	"guests":   {"maxPerRoom": true, "names": true, "byAddress": true, "embed": true, "places": true, "files": false, "actions": false},
	"kv":       {"maxBytes": true, "maxTtlSeconds": true},
	"storage":  {"migrations": true},
}

// guestDevices are the browser's features such an app's screen may ask for.
var guestDevices = []string{"fullscreen", "clipboard-write"}

// startsWithGuests says whether an app's version starts with guest links
// allowed: one Leafen's own list reviewed, as the server found it when it
// fetched the package (source), that takes guests in its rooms and whose
// manifest, raw as its package's file or as it is kept, has nothing but what
// guestFields allows. Every screen and route that asks goes by this alone.
func startsWithGuests(raw []byte, from source) bool {
	if from.Kind != sourceCatalog || !from.Reviewed {
		return false
	}
	// A part the manifest's type doesn't know, wherever it is, is not allowed.
	manifest := Manifest{}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&manifest) != nil || manifest.Guests == nil || manifest.Realtime == nil {
		return false
	}
	// What it has is what the type keeps of it: an empty part is none.
	kept, err := json.Marshal(manifest)
	fields := map[string]json.RawMessage{}
	if err != nil || json.Unmarshal(kept, &fields) != nil {
		return false
	}
	for field, value := range fields {
		if !guestFields[field] {
			return false
		}
		allowed, held := guestParts[field]
		if !held {
			continue
		}
		parts := map[string]json.RawMessage{}
		if json.Unmarshal(value, &parts) != nil {
			return false
		}
		for part := range parts {
			if !allowed[part] {
				return false
			}
		}
	}
	return !slices.ContainsFunc(manifest.Device, func(device string) bool { return !slices.Contains(guestDevices, device) })
}

// startsWithGuests is startsWithGuests for the version of an app installed.
func (app *installed) startsWithGuests() bool {
	raw, err := json.Marshal(app.whole)
	return err == nil && startsWithGuests(raw, app.source)
}
