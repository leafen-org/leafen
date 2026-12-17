package slackapi

import (
	"net/http"
	"strings"
	"sync"
)

// effects are what the methods added say of themselves, by their names.
var effects sync.Map

// Changes says whether a request to the messenger may change what it keeps,
// for the server's guards that refuse changes: at a server that takes none of
// its own (a standby, one whose data moved, a primary waiting for its backup
// place), and by a key that only reads. A Web API method's call changes
// unless the method said it only reads (Effect), whether it comes by GET or
// by POST, as every method takes both, and a canvas's connection may; the
// messenger's other paths — its screens, its live line — change only by a
// method other than GET, HEAD or OPTIONS. It reads the path alone, before
// the method's handler runs.
func Changes(request *http.Request) bool {
	name, api := strings.CutPrefix(request.URL.Path, "/messenger/api/")
	if !api {
		// People write in a canvas over its connection, opened by a GET.
		if strings.HasPrefix(request.URL.Path, "/messenger/canvases/") {
			return true
		}
		return request.Method != http.MethodGet && request.Method != http.MethodHead && request.Method != http.MethodOptions
	}
	effect, known := effects.Load(name)
	return !known || effect != Reading
}

// MethodChanges says whether a method there is said it changes what the
// messenger keeps (Effect); false for one that only reads, and for a name no
// method has.
func MethodChanges(name string) bool {
	effect, known := effects.Load(name)
	return known && effect == Changing
}
