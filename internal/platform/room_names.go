package platform

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"time"

	"leafen.org/leafen/internal/appengine"
	"leafen.org/leafen/internal/approoms"
)

// What a room's loop and the action its messages run are told of who said
// something: whom by, and the person's name — but not in an app that may take
// people no one who uses it invited. What such a worker says goes to everyone
// in the room, so it is never told a name it could say to them by mistake.
// An app that takes guests by the invite links of its people alone is told
// the names, as every such app has been from the first.

// TakesStrangers says the version may take people no one who uses the app
// invited: by its address, or by links of its own, which only the parts an app
// from before didn't know bring. It is the version's word, whatever the
// administrator opened of it, so a worker finds the same on every server.
func (manifest Manifest) TakesStrangers() bool {
	guests := partOf(manifest.Guests)
	return guests.ByAddress || len(guests.Actions) > 0
}

// toldSender is who said something in a room as a worker is told it. Name isn't
// there at all where the app isn't told names, rather than an empty one, which
// is what a guest or someone who never gave one has.
type toldSender struct {
	Person string  `json:"person,omitempty"`
	Guest  string  `json:"guest,omitempty"`
	Name   *string `json:"name,omitempty"`
}

// roomNames is what one run of a room's is told of names. Another version may
// be installed while it goes: from then on it is told by that one's word, and
// where it was told a name already it says nothing more to a room that a
// stranger came into meanwhile.
type roomNames struct {
	service *Service
	app     *installed
	room    string
	told    atomic.Bool
}

// of is a sender as the run is told of them.
func (names *roomNames) of(from approoms.Sender) toldSender {
	sender := toldSender{Person: from.Person, Guest: from.Guest}
	now := names.service.appByID(names.app.manifest.ID)
	if now == nil || now.whole.TakesStrangers() || names.service.rooms.Strangers(names.room) {
		return sender
	}
	if from.Person != "" && strings.TrimSpace(from.Name) != "" {
		names.told.Store(true)
	}
	sender.Name = &from.Name
	return sender
}

// kept says the run was told a name and a stranger is in the room, so what it
// says stays unsaid.
func (names *roomNames) kept() bool {
	return names.told.Load() && names.service.rooms.Strangers(names.room)
}

// renewLoops has each loop of an app's rooms begin anew, as a version is
// installed that is told names where the one before wasn't, or no longer is:
// what a loop has in its memory is what it was told. It answers what it told.
func (service *Service) renewLoops(appID string) (told []*runStop) {
	service.loopsMu.Lock()
	defer service.loopsMu.Unlock()
	for name, stop := range service.loops {
		if strings.HasPrefix(name, approoms.Name(appID, "", "")) {
			stop.renew()
			told = append(told, stop)
		}
	}
	return told
}

// roomNext is leafen_room_next {waitMs}: the messages waiting, up to 64,
// after waiting up to 30 seconds for the first, with who sent each; whether
// to stop, as it stands when it answers; how many are in the room; and who
// opened it (roomOpener).
func roomNext(hub *approoms.Hub, names *roomNames, queue chan approoms.Message, stop *runStop) appengine.HostFunc {
	return func(ctx context.Context, payload []byte) ([]byte, error) {
		request := struct {
			WaitMs int64 `json:"waitMs"`
		}{}
		_ = json.Unmarshal(payload, &request)
		messages, senders := []string{}, []toldSender{}
		timer := time.NewTimer(min(max(time.Duration(request.WaitMs)*time.Millisecond, 0), 30*time.Second))
		defer timer.Stop()
		if told, stopped := stop.now(); !stopped {
			select {
			case message := <-queue:
				messages, senders = append(messages, message.Text), append(senders, names.of(message.From))
			case <-timer.C:
			case <-told:
			case <-ctx.Done():
			}
		}
	drain:
		for len(messages) < approoms.LoopBatch {
			select {
			case message := <-queue:
				messages, senders = append(messages, message.Text), append(senders, names.of(message.From))
			default:
				break drain
			}
		}
		_, stopped := stop.now()
		if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) < longRunWaitMax {
			stopped = true
		}
		return json.Marshal(map[string]any{"messages": messages, "senders": senders, "stop": stopped || ctx.Err() != nil,
			"peers": hub.Peers(names.room), "opener": openerOf(hub, names.room)})
	}
}

// roomSend is leafen_room_send {message}: to everyone in the room.
func roomSend(hub *approoms.Hub, names *roomNames) appengine.HostFunc {
	return func(_ context.Context, payload []byte) ([]byte, error) {
		request := struct {
			Message string `json:"message"`
		}{}
		if err := json.Unmarshal(payload, &request); err != nil || len(request.Message) > 64<<10 {
			return nil, errors.New(`leafen_room_send takes {"message"} of up to 64 KB`)
		}
		return json.Marshal(map[string]bool{"ok": !names.kept() && hub.Broadcast(names.room, request.Message) == nil})
	}
}
