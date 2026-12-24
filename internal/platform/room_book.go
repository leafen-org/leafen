package platform

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"leafen.org/leafen/internal/appengine"
	"leafen.org/leafen/internal/approoms"
)

// What an app's worker says of a room and hears of it, beside its messages:
// whether the list of open rooms has it and the word it says of it there
// (leafen_room_listing), which the worker alone decides — no screen, and so no
// guest, can —, and who opened it (opener), the same until it closes, so the
// one who opened it is that when they come back. It works in a room's loop
// and in the action a room's messages run alike. How each room stands is
// written down in platform.db as it changes, for the rooms people come back
// to after the server starts again: they are in memory otherwise.

// roomOpener is who opened a room as a worker is told it: a person or a guest
// by their ID, as from names who sent a message, and whether they are there
// now — or were a moment ago, their place kept while their connection comes back.
type roomOpener struct {
	Person string `json:"person,omitempty"`
	Guest  string `json:"guest,omitempty"`
	Here   bool   `json:"here"`
}

// openerOf is a room's opener, nil for a room that closed meanwhile.
func openerOf(hub *approoms.Hub, name string) *roomOpener {
	who, here, stood := hub.Opener(name)
	if !stood {
		return nil
	}
	return &roomOpener{Person: who.Person, Guest: who.Guest, Here: here}
}

// roomListing is leafen_room_listing {"public", "about"}: whether the list of
// open rooms has the room, and what it says of it.
func roomListing(hub *approoms.Hub, name string) appengine.HostFunc {
	return func(_ context.Context, payload []byte) ([]byte, error) {
		request := struct {
			Public bool   `json:"public"`
			About  string `json:"about"`
		}{}
		if err := json.Unmarshal(payload, &request); err != nil {
			return nil, saysNo(reasonRequest, `leafen_room_listing takes {"public", "about"}`)
		}
		switch wait, err := hub.List(name, request.Public, request.About, appNow()); {
		case errors.Is(err, approoms.ErrListingBusy):
			no := saysNo(reasonTooMany, "The room's listing changed %d times this minute; it stays as it is. Try again later.", approoms.ListingsPerMinute)
			no.RetryAfter = int(wait/time.Second) + 1
			return nil, no
		case errors.Is(err, approoms.ErrAboutLong):
			return nil, saysNo(reasonSize, "What the list says of a room is at most %d characters.", approoms.AboutMost)
		case err != nil:
			return nil, saysNo(reasonGone, "The room closed.")
		}
		return json.Marshal(map[string]bool{"ok": true})
	}
}

// listRooms answers a person the app's open rooms with a place left for them:
// GET /a/<slug>/_/rooms.
func (service *Service) listRooms(response http.ResponseWriter, request *http.Request) {
	app, _, ok := service.allower(response, request)
	if !ok {
		return
	}
	rooms := []approoms.Listed{}
	if app.manifest.Realtime != nil {
		rooms = service.rooms.ListOf(app.manifest.ID, "", app.manifest.roomLimits(), false)
	}
	answer(response, map[string]any{"rooms": rooms})
}

// writeRoom writes down how a room stands now, or that it closed. Each write
// is of the room as it is then, so the last one written is how it is, whatever
// order they come in. Once the server's stop began, a room its people leave
// for that stays written: they come back to it.
func (service *Service) writeRoom(name string) {
	go guarded("a room written down", func() {
		service.roomBook.Lock()
		defer service.roomBook.Unlock()
		opening, db := service.openings.Now(), service.records()
		room, stands := service.rooms.Standing(name)
		switch {
		case db == nil:
		case stands:
			// dropped write: the room is as it stands in memory; only a server that starts again reads this
			_, _ = db.ExecContext(context.Background(), `INSERT INTO rooms_standing (name, app_id, room, opener_person, opener_guest, by_guest, listed, about, opened_at, run)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT (name) DO UPDATE SET opener_person = excluded.opener_person, opener_guest = excluded.opener_guest, by_guest = excluded.by_guest,
					listed = excluded.listed, about = excluded.about, opened_at = excluded.opened_at, run = excluded.run`,
				name, room.App, room.Room, room.Opener.Person, room.Opener.Guest, room.ByGuest, room.Listed, room.About, stamp(room.Opened), service.roomRun)
		case !opening.Over():
			// dropped write: one left is forgotten once the next start's wait is over (forgetRooms)
			_, _ = db.ExecContext(context.Background(), `DELETE FROM rooms_standing WHERE name = ?`, name)
		}
	})
}

// restoreRooms has the rooms that stood as the server stopped wait for those
// who come back to them.
func (service *Service) restoreRooms(ctx context.Context) error {
	rows, err := service.db.QueryContext(ctx, `SELECT app_id, room, opener_person, opener_guest, by_guest, listed, about, opened_at FROM rooms_standing`)
	if err != nil {
		return err
	}
	rooms := []approoms.Stands{}
	for rows.Next() {
		room, opened := approoms.Stands{}, ""
		if err := rows.Scan(&room.App, &room.Room, &room.Opener.Person, &room.Opener.Guest, &room.ByGuest, &room.Listed, &room.About, &opened); err != nil {
			_ = rows.Close()
			return err
		}
		room.Opened, _ = time.Parse(time.RFC3339, opened)
		rooms = append(rooms, room)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	service.roomRun, service.roomsForgottenAt = hookID(), appNow().Add(approoms.RoomsRestored)
	service.rooms.Restore(rooms, appNow())
	return nil
}

// forgetRooms forgets the rooms of before the server started that no one came
// back to in time.
func (service *Service) forgetRooms(ctx context.Context) {
	if appNow().Before(service.roomsForgottenAt) {
		return
	}
	service.roomBook.Lock()
	defer service.roomBook.Unlock()
	// dropped write: the next look is a moment away
	_, _ = service.records().ExecContext(ctx, `DELETE FROM rooms_standing WHERE run <> ?`, service.roomRun)
}
