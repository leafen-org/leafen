package platform

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/appengine"
	"leafen.org/leafen/internal/approoms"
)

// The passes to the rooms only a pass opens ("board:42"), and who is taken
// out of one. The app's action decides who comes in and what they may do
// there, and hands its screen a pass (leafen_pass); the screen gives it for a
// ticket, once and within ten minutes, as the person the action ran for: a
// pass is worth nothing to anyone else. Nothing a screen says makes it more
// than the action let it be. A screen that comes back after its connection
// dropped runs the action again, so what changed meanwhile holds.
//
// Someone taken out of a room (leafen_room_remove) is out as it answers:
// their connections, the passes and tickets they haven't used, and the place
// kept for them to come back to. An action that began before that and answers
// a pass after it, having read how things stood before, is refused it.

// roomPassed is what a pass opens: a room of an app's, to whom, and whether only to read.
type roomPassed struct {
	app, room string
	who       approoms.Sender
	reads     bool
}

// roomRun is a run as its passes know it: when it began.
type roomRun struct{ began time.Time }

// removedFromRooms is who was taken out of which room lately, held while a
// pass is made or given for a ticket.
type removedFromRooms struct {
	mu  sync.Mutex
	who map[string]removedOne
}

type removedOne struct {
	at time.Time
	by *roomRun
}

// removedRemembered is how long someone taken out is remembered: longer than a run that makes passes lasts.
const removedRemembered = 10 * time.Minute

// everyone is who was taken out of a room let go of.
const everyone = "*"

func (removed *removedFromRooms) noteLocked(room, whose string, by *roomRun, now time.Time) {
	if removed.who == nil {
		removed.who = map[string]removedOne{}
	}
	for key, each := range removed.who {
		if now.Sub(each.at) > removedRemembered {
			delete(removed.who, key)
		}
	}
	removed.who[room+"\x00"+whose] = removedOne{at: now, by: by}
}

// sinceLocked says someone was taken out of a room since a run began, by another than it.
func (removed *removedFromRooms) sinceLocked(room, whose string, run *roomRun) bool {
	for _, key := range []string{whose, everyone} {
		if each, held := removed.who[room+"\x00"+key]; held && each.by != run && each.at.After(run.began) {
			return true
		}
	}
	return false
}

// whom is whose screen a run's answer goes to: its person, or its guest; no one for the app's own.
func (run performance) whom() approoms.Sender {
	guest, isGuest := strings.CutPrefix(run.person.UserID, "guest:")
	switch {
	case run.guest != nil:
		return approoms.Sender{Guest: run.guest.ID}
	case isGuest:
		return approoms.Sender{Guest: guest}
	}
	return approoms.Sender{Person: run.person.UserID, Name: run.person.Name}
}

// passer is leafen_pass: {"room", "may"}, or {"files", "save"} (file_passes.go).
func (service *Service) passer(run performance, began *roomRun) appengine.HostFunc {
	return func(ctx context.Context, payload []byte) ([]byte, error) {
		asked, err := readPass(payload)
		if err != nil {
			return nil, err
		}
		if asked.Room == "" {
			return service.passFiles(ctx, run, asked)
		}
		who := run.whom()
		whose := approoms.WaitingKey(who.Person, who.Guest)
		switch {
		case run.app.manifest.Realtime == nil:
			return nil, saysNo(reasonNotDeclared, "The manifest has no realtime: the app has no rooms.")
		case !approoms.Passed(asked.Room):
			return nil, saysNo(reasonRequest, `%q is joined by its name, by anyone who may use the app: a room only a pass opens has a ":" in its name, such as board:42`, asked.Room)
		case whose == "":
			return nil, saysNo(reasonRequest, "a pass is for whoever's screen ran the action, and no one's did this one")
		}
		raw := make([]byte, 24)
		_, _ = rand.Read(raw)
		pass := "lrp_" + base64.RawURLEncoding.EncodeToString(raw)
		most := approoms.PersonTickets
		if who.Guest != "" {
			most = approoms.GuestTickets
		}
		name := approoms.Name(run.app.manifest.ID, "", asked.Room)
		service.removed.mu.Lock()
		defer service.removed.mu.Unlock()
		if service.removed.sinceLocked(name, whose, began) {
			return nil, saysNo(reasonGone, "They were taken out of the room while this ran.")
		}
		service.passes.Keep(pass, run.app.manifest.ID+"\x00"+whose, most,
			roomPassed{app: run.app.manifest.ID, room: asked.Room, who: who, reads: asked.May == mayRead}, appNow())
		return json.Marshal(roomPass{Room: asked.Room, Pass: pass, May: asked.May})
	}
}

// remover is leafen_room_remove: {"room", "who"}, or {"room", "drop": true}.
func (service *Service) remover(run performance, began *roomRun) appengine.HostFunc {
	return func(ctx context.Context, payload []byte) ([]byte, error) {
		asked, err := readRemove(payload)
		if err != nil {
			return nil, err
		}
		if run.app.manifest.Realtime == nil {
			return nil, saysNo(reasonNotDeclared, "The manifest has no realtime: the app has no rooms.")
		}
		name, whose := approoms.Name(run.app.manifest.ID, "", asked.Room), everyone
		if !asked.Drop {
			whose = approoms.WaitingKey(asked.Who.Person, asked.Who.Guest)
		}
		service.removed.mu.Lock()
		service.removed.noteLocked(name, whose, began, appNow())
		service.passes.Drop(func(pass roomPassed) bool {
			return pass.app == run.app.manifest.ID && pass.room == asked.Room && (asked.Drop || approoms.WaitingKey(pass.who.Person, pass.who.Guest) == whose)
		})
		if !asked.Drop {
			service.rooms.Remove(name, approoms.Sender{Person: asked.Who.Person, Guest: asked.Who.Guest})
		}
		service.removed.mu.Unlock()
		if !asked.Drop {
			return []byte("{}"), nil
		}
		if run.app.manifest.keeps(asked.Room) {
			err = service.kept.drop(ctx, run.app, asked.Room)
		} else {
			err = service.rooms.CloseRoom(name)
		}
		if err != nil {
			return nil, saysNo(reasonBusy, "The room couldn't be closed just now; try again.")
		}
		return []byte("{}"), nil
	}
}

// passedTicket answers a ticket to a room only a pass opens, for the pass its
// screen was handed.
func (service *Service) passedTicket(response http.ResponseWriter, request *http.Request, app *installed, grant approoms.Grant, asked roomWanted) {
	if app.manifest.Realtime == nil || !passedRoomPattern.MatchString(grant.Room) {
		refuse(response, http.StatusNotFound, "room_not_found", "The app has no such room.")
		return
	}
	if service.restarts(response) {
		return
	}
	if !app.runs() {
		status, code, message := pausedRefusal(app)
		refuse(response, status, code, message)
		return
	}
	whose := approoms.WaitingKey(grant.Sender.Person, grant.Sender.Guest)
	passed, held := service.passes.Grant(asked.Pass)
	if !held || passed.app != grant.App || passed.room != grant.Room || approoms.WaitingKey(passed.who.Person, passed.who.Guest) != whose {
		refuse(response, http.StatusForbidden, reasonGone, "The pass to the room was used, ran out or isn't yours: the app gives another.")
		return
	}
	name := approoms.Name(grant.App, grant.Space, grant.Room)
	grant.Reads, grant.Kept = passed.reads, app.manifest.keeps(grant.Room)
	// The pass lets them in, whoever was in the room before; the ticket they had only gives them their place back.
	if grant.Again != "" && !service.rooms.Returns(name, grant) {
		grant.Again = ""
	}
	if reason := service.rooms.RefusalFor(name, grant, app.manifest.roomLimits()); reason != "" {
		refuse(response, http.StatusServiceUnavailable, "room_full", reason)
		return
	}
	if grant.Kept {
		life, err := service.kept.ready(request.Context(), app, grant.Room)
		switch {
		case errors.Is(err, errKeptFull):
			refuse(response, http.StatusConflict, "room_full", err.Error())
			return
		case errors.Is(err, errKeptHeavy):
			response.Header().Set("Retry-After", "30")
			refuse(response, http.StatusServiceUnavailable, "room_full", err.Error())
			return
		case err != nil:
			response.Header().Set("Retry-After", "2")
			refuse(response, http.StatusServiceUnavailable, "room_failed", "The room couldn't be opened just now; try again.")
			return
		case asked.Life != "" && asked.Life != life:
			refuse(response, http.StatusConflict, "room_renewed", "The room's document was replaced while the screen was away.")
			return
		}
		grant.Life = life
	}
	// Used once, and given for a ticket in one step with who is taken out of the room.
	service.removed.mu.Lock()
	if _, held = service.passes.Take(asked.Pass, appNow()); !held {
		service.removed.mu.Unlock()
		refuse(response, http.StatusForbidden, reasonGone, "The pass to the room was used, ran out or isn't yours: the app gives another.")
		return
	}
	ticket, expires := service.rooms.Issue(grant, appNow())
	service.removed.mu.Unlock()
	service.answerTicket(response, request, name, ticket, expires, map[string]any{"life": grant.Life, "may": map[bool]string{true: mayRead, false: mayWrite}[grant.Reads]})
}
