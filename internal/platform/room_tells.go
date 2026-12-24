package platform

import (
	"context"
	"encoding/json"
	"slices"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"leafen.org/leafen/internal/appengine"
	"leafen.org/leafen/internal/approoms"
)

// leafen_room_tell: any run of an app says something in one of its rooms, to
// everyone there or to those it names alone. What it says is held to a pace,
// each room's and the app's, and to how much goes out for the app, so an app
// that tells of every change holds up no other. One past that is refused, for
// the worker to say again, but one with a key waits a moment instead, and of
// those waiting under one key only the last goes: how things stand, whichever
// of its changes was the last.

const (
	// A room is told so many a second, more at a stretch, and an app's rooms
	// together so many, and so many bytes counted for each connection they go to.
	roomTellsASecond = 20
	roomTellsAtOnce  = 60
	appTellsASecond  = 200
	appBytesASecond  = 2 << 20
	appBytesAtOnce   = 16 << 20
	// tellsRest is how long what waits rests between two looks, and
	// tellsWaitMost how many wait in a room, each under a key of its own.
	tellsRest     = 50 * time.Millisecond
	tellsWaitMost = 200
	// tellsForgotten is how long a room no one was told anything in is remembered.
	tellsForgotten = time.Minute
)

// tells are what the apps say in their rooms, by the room's name.
type tells struct {
	mu    sync.Mutex
	apps  map[string]*appTells
	rooms map[string]*roomTells
}

type appTells struct{ count, bytes *rate.Limiter }

type roomTells struct {
	app   *appTells
	count *rate.Limiter
	// waits are what wait, the first said first, and going says a look at them is due.
	waits []waitingTell
	going bool
	last  time.Time
}

// waitingTell is what waits under a key, for whom it goes to: everyone, or those named.
type waitingTell struct {
	key, text string
	everyone  bool
	who       []approoms.Sender
}

// same says another would take its place: the same key, to the same people.
func (each waitingTell) same(other waitingTell) bool {
	return each.key == other.key && each.everyone == other.everyone && slices.Equal(each.who, other.who)
}

// of is a room's tells, made as it is first told something.
func (all *tells) of(app, room string, now time.Time) *roomTells {
	if all.apps == nil {
		all.apps, all.rooms = map[string]*appTells{}, map[string]*roomTells{}
	}
	if len(all.rooms) > 1000 {
		for name, each := range all.rooms {
			if len(each.waits) == 0 && now.Sub(each.last) > tellsForgotten {
				delete(all.rooms, name)
			}
		}
	}
	held := all.rooms[room]
	if held == nil {
		of := all.apps[app]
		if of == nil {
			of = &appTells{count: rate.NewLimiter(appTellsASecond, appTellsASecond), bytes: rate.NewLimiter(appBytesASecond, appBytesAtOnce)}
			all.apps[app] = of
		}
		held = &roomTells{app: of, count: rate.NewLimiter(roomTellsASecond, roomTellsAtOnce)}
		all.rooms[room] = held
	}
	held.last = now
	return held
}

// admits takes what a message is held to, or nothing where there isn't enough of one of them.
func (held *roomTells) admits(bytes int, now time.Time) bool {
	bytes = min(bytes, appBytesAtOnce)
	if held.count.TokensAt(now) < 1 || held.app.count.TokensAt(now) < 1 || held.app.bytes.TokensAt(now) < float64(bytes) {
		return false
	}
	return held.count.AllowN(now, 1) && held.app.count.AllowN(now, 1) && held.app.bytes.AllowN(now, bytes)
}

// roomTeller is leafen_room_tell for a run.
func (service *Service) roomTeller(app *installed) appengine.HostFunc {
	return func(_ context.Context, payload []byte) ([]byte, error) {
		asked, err := readTell(payload)
		if err != nil {
			return nil, err
		}
		said := waitingTell{key: asked.Key, text: asked.Message, everyone: asked.To.Everyone}
		for _, each := range asked.To.Who {
			said.who = append(said.who, approoms.Sender{Person: each.Person, Guest: each.Guest})
		}
		reached, err := service.tellRoom(app.manifest.ID, approoms.Name(app.manifest.ID, "", asked.Room), said)
		if err != nil {
			return nil, err
		}
		return json.Marshal(roomTold{Reached: reached})
	}
}

// tellRoom says something in a room now, or has it wait where the pace holds
// it and it has a key; it answers how many connections there it is for.
func (service *Service) tellRoom(app, room string, said waitingTell) (int, error) {
	there := service.rooms.There(room, said.everyone, said.who)
	if there == 0 {
		return 0, nil
	}
	service.tells.mu.Lock()
	defer service.tells.mu.Unlock()
	held := service.tells.of(app, room, time.Now())
	if said.key != "" {
		if at := slices.IndexFunc(held.waits, said.same); at >= 0 {
			held.waits[at].text = said.text
			return there, nil
		}
	}
	if held.admits(len(said.text)*there, time.Now()) {
		return service.say(room, said), nil
	}
	if said.key == "" || len(held.waits) >= tellsWaitMost {
		no := saysNo(reasonTooMany, "The app says too much in its rooms: %d a second in one, %d in all of them.", roomTellsASecond, appTellsASecond)
		no.RetryAfter = 1
		return 0, no
	}
	held.waits = append(held.waits, said)
	if !held.going {
		held.going = true
		time.AfterFunc(tellsRest, func() { service.tellWaiting(room) })
	}
	return there, nil
}

// say sends a message to whom it is for: queued on their connections, it waits for none.
func (service *Service) say(room string, said waitingTell) int {
	if said.everyone {
		return service.rooms.TellAll(room, said.text)
	}
	return service.rooms.Tell(room, said.text, said.who)
}

// tellWaiting says what waits in a room, as many as its pace lets, and looks again for the rest.
func (service *Service) tellWaiting(room string) {
	defer guardedExit("telling a room what waited")
	service.tells.mu.Lock()
	defer service.tells.mu.Unlock()
	held := service.tells.rooms[room]
	for len(held.waits) > 0 {
		next := held.waits[0]
		if !held.admits(len(next.text)*service.rooms.There(room, next.everyone, next.who), time.Now()) {
			time.AfterFunc(tellsRest, func() { service.tellWaiting(room) })
			return
		}
		held.waits = held.waits[1:]
		service.say(room, next)
	}
	held.waits, held.going = nil, false
}
