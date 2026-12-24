package platform

import (
	"errors"
	"net/http"
	"time"

	"leafen.org/leafen/internal/account"
)

// The kept rooms of an app for the server's administrator, in Server admin ›
// Apps: each one's name, size and times, not what is in it, which is in the
// app's data as it is taken out (takeout_rooms.go), and its copies, one of
// which the room may be taken back to.

// roomsOf reads which app a request about kept rooms names, answering the refusal itself.
func (service *Service) roomsOf(response http.ResponseWriter, id string) (*installed, bool) {
	slug, _ := appSlug(id)
	app, held := service.app(slug)
	if !held || app.data == nil || partOf(app.manifest.Realtime).Keep == "" {
		refuse(response, http.StatusNotFound, "app_not_found", "No such app that keeps rooms.")
		return nil, false
	}
	return app, true
}

// adminRooms lists an app's kept rooms, the last changed first:
// GET /a/_platform/api/admin/rooms?app=app:<slug>&words=<part of a name>.
func (service *Service) adminRooms(response http.ResponseWriter, request *http.Request) {
	if _, ok := service.administrator(response, request); !ok {
		return
	}
	app, ok := service.roomsOf(response, request.URL.Query().Get("app"))
	if !ok {
		return
	}
	rooms, more, err := service.keptList(request.Context(), app, request.URL.Query().Get("words"))
	if err != nil {
		refuse(response, http.StatusServiceUnavailable, "rooms_unread", "The kept rooms couldn't be read; try again.")
		return
	}
	answer(response, map[string]any{"rooms": rooms, "more": more, "shows": keptRoomsShown})
}

// adminTakeRoomBack takes a room back to one of its copies, by when what the
// copy has last changed: POST /a/_platform/api/admin/rooms {"app", "room", "copy"}.
// What the room has now is kept as a copy too. Those in it are cut off, and
// their screens open anew.
func (service *Service) adminTakeRoomBack(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administratorThemself(response, request)
	if !ok {
		return
	}
	asked := struct {
		App  string `json:"app"`
		Room string `json:"room"`
		Copy int64  `json:"copy"`
	}{}
	if err := readJSON(request, &asked); err != nil || !passedRoomPattern.MatchString(asked.Room) || asked.Copy <= 0 {
		refuse(response, http.StatusBadRequest, "room_invalid", `Taking a room back takes {"app": "app:<slug>", "room": "…", "copy": <when, as its list has it>}.`)
		return
	}
	app, ok := service.roomsOf(response, asked.App)
	if !ok {
		return
	}
	switch err := service.kept.takeBack(request.Context(), app, asked.Room, asked.Copy); {
	case errors.Is(err, errNoCopy):
		refuse(response, http.StatusNotFound, "room_copy_gone", "The room has no such copy now.")
		return
	case err != nil:
		panicLog.Error("leafen app room not restored from a copy", "service", Name, "app", app.manifest.ID, "error", err)
		refuse(response, http.StatusServiceUnavailable, "room_not_restored", "The room wasn't restored; try again.")
		return
	}
	service.noted(request.Context(), identity.UserID, account.Administered{What: account.AppRoomRestored, App: app.audited(),
		From: time.UnixMilli(asked.Copy).UTC().Format(time.RFC3339), To: asked.Room})
	service.didWithHanded(request.Context(), managedAs(app), didRoom, identity.UserID, managedNote{})
	answer(response, map[string]any{"ok": true})
}
