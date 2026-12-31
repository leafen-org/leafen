package app

import (
	"net/http"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"

	"leafen.org/leafen/internal/keptroom"
)

// keptRoomName is the folder whose room is kept, which stays with this machine's
// disk (scheduledBackupMachineOnly, restoreStaysPut).
const keptRoomName = keptroom.Name

// keepRoomForDeleting goes on with a server's start that has the data folder in
// hand, before anything in it opens, keeping a little of its disk for what makes
// room there (internal/keptroom) until its databases have closed. The start is
// the first to be given it on a full disk, which refuses the databases the files
// they open with: a server that stopped on one never started again, and no one
// could sign in to delete anything.
func keepRoomForDeleting(event *core.BootstrapEvent) error {
	app := event.App
	room, started := keptroom.Keep(app.DataDir(), dataDiskSpace, func(message string, args ...any) { app.Logger().Warn(message, args...) })
	app.OnServe().Bind(&hook.Handler[*core.ServeEvent]{
		Id: "leafenKeptRoomStarted",
		// Around every other, so that it is over once all of them began their work.
		Priority: -100_000,
		Func: func(event *core.ServeEvent) error {
			defer started()
			registerRoomForDeleting(event)
			return event.Next()
		},
	})
	app.OnBootstrapClear().Bind(&hook.Handler[*core.BootstrapEvent]{
		Id: "leafenKeptRoomEnd", Priority: -100_000,
		Func: func(event *core.BootstrapEvent) error {
			defer room.Close()()
			return event.Next()
		},
	})
	err := event.Next()
	if err != nil {
		room.Close()()
	}
	return err
}

// deletingWords are the words of a route's path that say it deletes.
var deletingWords = []string{"trash", "purge", "delete", "permanent", "permanently", "deletion", "remove", "cleanup", "empty"}

// deletesByRoute says whether a route deletes something, by its pattern as the
// server's routes are named: its method, or a word of its path — but for one
// that takes something back out.
func deletesByRoute(pattern string) bool {
	method, path, found := strings.Cut(pattern, " ")
	if !found || method == http.MethodGet || method == http.MethodHead {
		return false
	}
	return method == http.MethodDelete || slices.ContainsFunc(strings.Split(path, "/"), func(part string) bool {
		return !strings.HasPrefix(part, "{") && slices.ContainsFunc(strings.Split(part, "-"), func(word string) bool {
			return slices.Contains(deletingWords, word)
		})
	})
}

// registerRoomForDeleting has every route of the documents' APIs that deletes
// something use the kept room while it runs, those to come as well. It comes after
// the routes' boundary, which a caller it turns away never passes. What deletes
// by its body — a page's trash among its other fields — asks for it where it
// does so, and so does what each service deletes.
func registerRoomForDeleting(event *core.ServeEvent) {
	event.Router.Bind(&hook.Handler[*core.RequestEvent]{
		Id: "leafenRoomForDeleting", Priority: 20,
		Func: func(request *core.RequestEvent) error {
			if deletesByRoute(request.Request.Pattern) {
				defer keptroom.MakingRoom()()
			}
			return request.Next()
		},
	})
}
