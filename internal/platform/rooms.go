package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/appengine"
	"leafen.org/leafen/internal/approoms"
)

// Realtime rooms (docs/platform-apps.md "Rooms"), as a page plugin's and on
// the same hub (internal/approoms): the screen asks for a ticket to a room —
// room(name) in the screen module — and joins it with y-websocket at the
// address it is given, or joinRoom(name) for the room's messages alone. A
// room seats the people the manifest says; a message to the server runs the
// action realtime names as the app's own, and what it answers goes to the
// whole room — or, with "loop", that action is the room's loop, a game's
// referee: it runs while people are in the room, reading what they send
// with leafen_room_next and telling everyone with leafen_room_send.

// RoomsPrefix is where the rooms' sockets are, and roomSocketRoute the
// route a screen opens one at, by its ticket.
const (
	RoomsPrefix     = ownPrefix + "rooms/"
	roomSocketRoute = "GET " + RoomsPrefix + "{room}"
)

var roomPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// realtimePart is what an app declares of its rooms.
type realtimePart struct {
	MaxParticipants int    `json:"maxParticipants"`
	MaxRooms        int    `json:"maxRooms,omitzero"`
	Action          string `json:"action,omitempty"`
	Loop            bool   `json:"loop,omitzero"`
	// WebRTC keeps peer connections in its screen, which signal through its rooms (devices.go).
	WebRTC bool `json:"webrtc,omitzero"`
}

func (manifest Manifest) checkRealtime() error {
	realtime := manifest.Realtime
	if realtime == nil {
		return nil
	}
	if realtime.MaxParticipants < 1 || realtime.MaxParticipants > 200 || realtime.MaxRooms < 0 || realtime.MaxRooms > 500 {
		return errors.New("realtime takes maxParticipants 1–200 and maxRooms 1–500")
	}
	if realtime.Action != "" && !slices.Contains(manifest.Actions, realtime.Action) || realtime.Loop && realtime.Action == "" {
		return errors.New("realtime action must name one of the app's actions, and a loop needs one")
	}
	return nil
}

// roomLimits are an app's rooms' bounds.
func (manifest Manifest) roomLimits() approoms.Limits {
	limits := approoms.Limits{People: manifest.Realtime.MaxParticipants, Rooms: manifest.Realtime.MaxRooms, Loop: manifest.Realtime.Loop}
	if limits.Rooms == 0 {
		limits.Rooms = 50
	}
	if manifest.Guests != nil {
		limits.Guests = manifest.Guests.MaxPerRoom
	}
	return limits
}

// roomTicket answers a ticket to one of the app's rooms for its person:
// POST /a/<slug>/_/rooms/<room>.
func (service *Service) roomTicket(response http.ResponseWriter, request *http.Request) {
	app, identity, ok := service.allower(response, request)
	if !ok {
		return
	}
	service.issueRoom(response, request, app, approoms.Grant{App: app.manifest.ID, Room: request.PathValue("room"),
		Sender: approoms.Sender{Person: identity.UserID, Name: identity.Name}})
}

// issueRoom answers a ticket for a grant, or why the room can't take it.
func (service *Service) issueRoom(response http.ResponseWriter, request *http.Request, app *installed, grant approoms.Grant) {
	if app.manifest.Realtime == nil || !roomPattern.MatchString(grant.Room) {
		refuse(response, http.StatusNotFound, "room_not_found", "The app has no such room.")
		return
	}
	name := approoms.Name(grant.App, grant.Space, grant.Room)
	if reason := service.rooms.Refusal(name, grant.App, app.manifest.roomLimits(), grant.GuestLink != ""); reason != "" {
		refuse(response, http.StatusServiceUnavailable, "room_full", reason)
		return
	}
	ticket, expires := service.rooms.Issue(grant, time.Now())
	origin, err := service.origin(request)
	if err != nil {
		refuse(response, http.StatusInternalServerError, "room_failed", "The room's address isn't known.")
		return
	}
	socket := strings.Replace(strings.Replace(origin, "https://", "wss://", 1), "http://", "ws://", 1) + RoomsPrefix
	answer(response, map[string]any{"ticket": ticket, "serverUrl": strings.TrimSuffix(socket, "/"), "roomName": name,
		"url": socket + name + "?ticket=" + ticket, "expires": expires.UTC().Format(time.RFC3339)})
}

// serveRoom admits a socket into a room by its ticket: GET /a/_platform/rooms/<room>.
func (service *Service) serveRoom(response http.ResponseWriter, request *http.Request) {
	// The app's frame has no origin; the ticket in the address is what admits it.
	if origin := request.Header.Get("Origin"); origin != "" && origin != "null" && !service.ownOrigin(request, origin) {
		refuse(response, http.StatusForbidden, "room_refused", "The room can't be opened from that page.")
		return
	}
	err := service.rooms.Serve(response, request, request.PathValue("room"), func(grant approoms.Grant) (approoms.Limits, error) {
		app := service.appByID(grant.App)
		if app == nil || !app.runs() || app.manifest.Realtime == nil {
			return approoms.Limits{}, fmt.Errorf("%w: the app has no rooms now", approoms.ErrRefused)
		}
		if grant.GuestLink != "" && !service.guestLinkStands(request.Context(), app, grant.GuestLink) {
			return approoms.Limits{}, fmt.Errorf("%w: the guest link doesn't stand now", approoms.ErrRefused)
		}
		if grant.GuestLink == "" {
			if may, err := service.mayStay(request.Context(), app, grant.Sender.Person); err != nil || !may {
				return approoms.Limits{}, fmt.Errorf("%w: the app isn't given to you now", approoms.ErrRefused)
			}
		}
		return app.manifest.roomLimits(), nil
	})
	switch {
	case errors.Is(err, approoms.ErrTooMany):
		response.Header().Set("Retry-After", "30")
		refuse(response, http.StatusTooManyRequests, "room_limited", "You hold as many room connections as you may; try again once one closes.")
	case err != nil:
		refuse(response, http.StatusForbidden, "room_refused", strings.TrimPrefix(err.Error(), approoms.ErrRefused.Error()+": "))
	}
}

// ownOrigin says a page's origin is the server's own address.
func (service *Service) ownOrigin(request *http.Request, origin string) bool {
	own, err := service.origin(request)
	return err == nil && strings.EqualFold(own, origin)
}

// heard puts a message a room sent the server in its app's line, where it
// waits its turn as long as a person's call waits for a place (appCallWait).
func (service *Service) heard(name string, grant approoms.Grant, message approoms.Message) {
	came := time.Now()
	service.inbox.Take(approoms.Waiting{App: grant.App, Room: name, Bytes: len(message.Text),
		Over:   func() bool { return service.config.Engine != nil && service.config.Engine.WaitedOut(came, appCallWait) },
		Answer: func() { service.answerRoom(name, grant, message) }})
}

// messagesLost logs the messages an app's rooms sent faster than it answers.
func (service *Service) messagesLost(app string, messages int) {
	panicLog.Warn("leafen app room messages let go: they came faster than the app answers", "service", Name, "app", app, "messages", messages)
}

// answerRoom runs the app's realtime action for a message a room sent the
// server, and sends what it answers to the whole room.
func (service *Service) answerRoom(name string, grant approoms.Grant, message approoms.Message) {
	guarded("a room's message", func() {
		app := service.appByID(grant.App)
		if app == nil || !app.runs() || app.manifest.Realtime == nil || app.manifest.Realtime.Action == "" || app.manifest.Realtime.Loop {
			return
		}
		ctx := service.openings.Now()
		output, err := service.perform(ctx, performance{app: app, action: app.manifest.Realtime.Action, wait: appCallWait,
			told: map[string]any{"room": grant.Room, "message": message.Text, "from": message.From}})
		if err != nil || len(output) == 0 || string(output) == "null" {
			return
		}
		text := string(output)
		var plain string
		if json.Unmarshal(output, &plain) == nil {
			text = plain
		}
		_ = service.rooms.Broadcast(name, text)
	})
}

// roomLoopRest is how long a room's loop rests once a run of it came back, done
// or failed, before it runs again: one that comes back at once holds no
// child and no core while people are in the room.
const roomLoopRest = 5 * time.Second

// began starts a room's loop when its app has one, and runs it again while
// people are in the room. Each loop runs in a child of its own (the engine
// for loops has one for each the hub opens): a room in play holds back no
// other room's loop and no app's long run. Its place is the one the room's
// first person took as they came in (approoms Serve); a room no loop starts
// for gives it back. Someone who comes back to a room whose loop was told
// to stop as it emptied, before the loop ended, takes that loop back: it
// goes on for them, rather than the room being left with none until
// everyone leaves again.
func (service *Service) began(name string, grant approoms.Grant) {
	app := service.appByID(grant.App)
	looped := app != nil && app.manifest.Realtime != nil && app.manifest.Realtime.Loop
	service.loopsMu.Lock()
	defer service.loopsMu.Unlock()
	if stop, running := service.loops[name]; running {
		if looped {
			stop.takeBack()
		}
		return
	}
	ctx := service.openings.Now()
	var queue chan approoms.Message
	opened := false
	if looped && !ctx.Over() {
		queue, opened = service.rooms.OpenLoop(name)
	}
	if !opened {
		service.rooms.CloseLoop(name)
		return
	}
	stop := newRunStop()
	service.loops[name] = stop
	ctx.Go("a room's loop", func() {
		for !service.loopEnds(name, stop, ctx.Over()) {
			guarded("a room's loop", func() {
				_, _ = service.perform(ctx, performance{app: app, action: app.manifest.Realtime.Action, long: stop, loop: true,
					told:  map[string]any{"room": grant.Room, "loop": true},
					hosts: map[string]appengine.HostFunc{"leafen_room_next": roomNext(service.rooms, name, queue, stop), "leafen_room_send": roomSend(service.rooms, name)}})
			})
			told, _ := stop.now()
			pause := time.NewTimer(roomLoopRest)
			select {
			case <-pause.C:
			case <-told:
				pause.Stop()
			}
		}
	})
}

// loopEnds says whether a room's loop ends now — told to stop and not taken
// back, or the server stopping — and lets it go if so, under the lock
// someone coming back takes it back under: the room has its loop again, or
// a new one in the place it keeps for them (approoms LoopEnded).
func (service *Service) loopEnds(name string, stop *runStop, over bool) bool {
	service.loopsMu.Lock()
	defer service.loopsMu.Unlock()
	if _, stopped := stop.now(); !stopped && !over {
		return false
	}
	if service.loops[name] == stop {
		delete(service.loops, name)
		service.rooms.LoopEnded(name)
	}
	return true
}

// emptied tells a room's loop to stop once its last person left — unless
// someone came in meanwhile, whose coming the room heard first.
func (service *Service) emptied(name string, _ approoms.Grant) {
	service.loopsMu.Lock()
	defer service.loopsMu.Unlock()
	if stop, running := service.loops[name]; running && service.rooms.Peers(name) == 0 {
		stop.tell()
	}
}

// roomNext is leafen_room_next {waitMs}: the messages waiting, up to 64,
// after waiting up to 30 seconds for the first, with who sent each; whether
// to stop, as it stands when it answers; and how many are in the room.
func roomNext(hub *approoms.Hub, name string, queue chan approoms.Message, stop *runStop) appengine.HostFunc {
	return func(ctx context.Context, payload []byte) ([]byte, error) {
		request := struct {
			WaitMs int64 `json:"waitMs"`
		}{}
		_ = json.Unmarshal(payload, &request)
		messages, senders := []string{}, []approoms.Sender{}
		timer := time.NewTimer(min(max(time.Duration(request.WaitMs)*time.Millisecond, 0), 30*time.Second))
		defer timer.Stop()
		if told, stopped := stop.now(); !stopped {
			select {
			case message := <-queue:
				messages, senders = append(messages, message.Text), append(senders, message.From)
			case <-timer.C:
			case <-told:
			case <-ctx.Done():
			}
		}
	drain:
		for len(messages) < approoms.LoopBatch {
			select {
			case message := <-queue:
				messages, senders = append(messages, message.Text), append(senders, message.From)
			default:
				break drain
			}
		}
		_, stopped := stop.now()
		if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) < longRunWaitMax {
			stopped = true
		}
		return json.Marshal(map[string]any{"messages": messages, "senders": senders, "stop": stopped || ctx.Err() != nil, "peers": hub.Peers(name)})
	}
}

// outsideRoom is leafen_room_next and leafen_room_send in a run that isn't a room's loop.
func outsideRoom(context.Context, []byte) ([]byte, error) {
	return nil, errors.New("leafen_room_next and leafen_room_send are for the action of a room's loop (realtime.loop)")
}

// roomSend is leafen_room_send {message}: to everyone in the room.
func roomSend(hub *approoms.Hub, name string) appengine.HostFunc {
	return func(_ context.Context, payload []byte) ([]byte, error) {
		request := struct {
			Message string `json:"message"`
		}{}
		if err := json.Unmarshal(payload, &request); err != nil || len(request.Message) > 64<<10 {
			return nil, errors.New(`leafen_room_send takes {"message"} of up to 64 KB`)
		}
		return json.Marshal(map[string]bool{"ok": hub.Broadcast(name, request.Message) == nil})
	}
}

// closeRooms cuts an app's sockets, as it is stopped or removed.
func (service *Service) closeRooms(appID string) {
	service.rooms.Close(func(grant approoms.Grant) bool { return grant.App == appID })
}

var _ = account.Identity{}

// deviceKinds are what a screen may ask the browser for, as a page plugin's
// manifest names them (device): the frame lets it ask for those alone.
var deviceKinds = []string{"camera", "clipboard-write", "fullscreen", "geolocation", "microphone"}

func (manifest Manifest) checkDevice() error {
	for _, device := range manifest.Device {
		if !slices.Contains(deviceKinds, device) {
			return fmt.Errorf("device %q isn't one of %s", device, strings.Join(deviceKinds, ", "))
		}
	}
	return nil
}

// deviceAllowed are the browser's features the app's frame lets its screen ask for.
func (manifest Manifest) deviceAllowed() []string {
	return append([]string{}, manifest.Device...)
}

// keepsWebRTC says the app's screen keeps peer connections, which signal through its rooms.
func (manifest Manifest) keepsWebRTC() bool {
	return manifest.Realtime != nil && manifest.Realtime.WebRTC
}
