package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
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
	// Keep is how long the document of a room only a pass opens is kept after
	// the last one left it (keptFor), "" for as long as someone is there.
	Keep string `json:"keep,omitempty"`
	// Reaches are those of network.relay a run a guest's message set going may call.
	Reaches []string `json:"reaches,omitempty"`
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
//
// {"again"} is the ticket the same screen came in by before its connection
// dropped, to come back to the room it was in.
func (service *Service) roomTicket(response http.ResponseWriter, request *http.Request) {
	app, identity, ok := service.allower(response, request)
	if !ok {
		return
	}
	asked := roomAsked(request)
	grant := approoms.Grant{App: app.manifest.ID, Room: request.PathValue("room"), Again: asked.Again, Sender: approoms.Sender{Person: identity.UserID, Name: identity.Name}}
	if approoms.Passed(grant.Room) {
		service.passedTicket(response, request, app, grant, asked)
		return
	}
	service.issueRoom(response, request, app, grant)
}

// roomWanted is what a request for a room's ticket says beside who asks.
type roomWanted struct {
	Room  string `json:"room"`
	Again string `json:"again"`
	// Pass opens a room only a pass does (room_passes.go), and Life is the
	// kept document the screen knew before (rooms_kept.go).
	Pass string `json:"pass"`
	Life string `json:"life"`
}

// roomAsked reads it; a screen module from before it says nothing.
func roomAsked(request *http.Request) roomWanted {
	asked := roomWanted{}
	_ = readJSON(request, &asked)
	return asked
}

// issueRoom answers a ticket for a grant, or why the room can't take it. One
// open to a guest by the app's address (grant.Open) gets theirs without a
// look at the room, which would tell them whether it is there.
func (service *Service) issueRoom(response http.ResponseWriter, request *http.Request, app *installed, grant approoms.Grant) {
	if app.manifest.Realtime == nil || !roomPattern.MatchString(grant.Room) {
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
	name := approoms.Name(grant.App, grant.Space, grant.Room)
	if grant.Again != "" && !service.rooms.Returns(name, grant) {
		refuse(response, http.StatusGone, "room_over", "The room closed while you were away.")
		return
	}
	if !grant.Open {
		if reason := service.rooms.RefusalFor(name, grant, app.manifest.roomLimits()); reason != "" {
			refuse(response, http.StatusServiceUnavailable, "room_full", reason)
			return
		}
	}
	ticket, expires := service.rooms.Issue(grant, appNow())
	service.answerTicket(response, request, name, ticket, expires, nil)
}

// answerTicket answers a room's ticket with where its socket is opened, and more of it.
func (service *Service) answerTicket(response http.ResponseWriter, request *http.Request, name, ticket string, expires time.Time, more map[string]any) {
	origin, err := service.origin(request)
	if err != nil {
		refuse(response, http.StatusInternalServerError, "room_failed", "The room's address isn't known.")
		return
	}
	socket := strings.Replace(strings.Replace(origin, "https://", "wss://", 1), "http://", "ws://", 1) + RoomsPrefix
	told := map[string]any{"ticket": ticket, "serverUrl": strings.TrimSuffix(socket, "/"), "roomName": name,
		"url": socket + name + "?ticket=" + ticket, "expires": expires.UTC().Format(time.RFC3339)}
	maps.Copy(told, more)
	answer(response, told)
}

// serveRoom admits a socket into a room by its ticket: GET /a/_platform/rooms/<room>.
func (service *Service) serveRoom(response http.ResponseWriter, request *http.Request) {
	// The app's frame has no origin; the ticket in the address is what admits it.
	if origin := request.Header.Get("Origin"); origin != "" && origin != "null" && !service.ownOrigin(request, origin) {
		refuse(response, http.StatusForbidden, "room_refused", "The room can't be opened from that page.")
		return
	}
	if service.restarts(response) {
		return
	}
	open := false
	err := service.rooms.Serve(response, request, request.PathValue("room"), func(grant approoms.Grant) (approoms.Limits, error) {
		open = grant.Open
		app := service.appByID(grant.App)
		if app == nil || !app.runs() || app.manifest.Realtime == nil || grant.Kept != app.manifest.keeps(grant.Room) {
			return approoms.Limits{}, fmt.Errorf("%w: the app has no rooms now", approoms.ErrRefused)
		}
		if grant.Guest() {
			if !service.visitStands(request.Context(), app, grant.GuestLink) || !service.siteStands(request.Context(), app, grant.Site) ||
				grant.Open && !service.opensByAddress(request.Context(), app) {
				return approoms.Limits{}, fmt.Errorf("%w: the guest's visit doesn't stand now", approoms.ErrRefused)
			}
		} else {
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
	case err != nil && open:
		// The same whatever stood in the way: a full room, or as many rooms as guests open.
		refuse(response, http.StatusForbidden, "room_full", guestRoomSaid)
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
		names := &roomNames{service: service, app: app, room: name}
		told := map[string]any{"room": grant.Room, "message": message.Text, "from": names.of(message.From)}
		if opener := openerOf(service.rooms, name); opener != nil {
			told["opener"] = opener
		}
		// Whoever said it, the run is no person's: what a guest said reaches what it may (who_runs.go).
		guest, line := (*toldGuest)(nil), attended
		if message.From.Guest != "" {
			guest = service.guestIn(ctx, app, grant.GuestLink, message.From.Guest)
			if len(partOf(app.manifest.Guests).Actions) > 0 {
				line = guestRun
			}
		}
		output, err := service.perform(ctx, performance{app: app, action: app.manifest.Realtime.Action, by: byRoom, guest: guest, reaches: app.manifest.Realtime.Reaches,
			line: line, wait: appCallWait, guests: guest != nil, told: told,
			hosts: map[string]appengine.HostFunc{"leafen_room_listing": roomListing(service.rooms, name)}})
		if err != nil || len(output) == 0 || string(output) == "null" || names.kept() {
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

// roomLoopRest is how long a room's loop rests before it runs again once a
// run of it failed, or came back sooner than that: one that comes back at
// once holds no child and no core while people are in the room. One that ran
// longer and came back well runs again at once, as does one that came back
// because it was told to and is taken back since: a game made to come back
// every so often goes on without a stop, what people send in between waiting
// for it (approoms LoopQueue).
const roomLoopRest = 5 * time.Second

// roomLoopLook is how often a loop that came back while no one was connected
// looks whether one of them is again.
const roomLoopLook = 250 * time.Millisecond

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
			// Everyone's connection dropped, and it came back meanwhile: it runs on once one of them has.
			if told, _ := stop.now(); service.rooms.Peers(name) == 0 {
				select {
				case <-told:
				case <-time.After(roomLoopLook):
				}
				continue
			}
			told, _ := stop.now()
			// Another version is put in: the loop goes on as that one.
			if shut, is := app.places.people.shuts(); is {
				select {
				case <-shut:
				case <-told:
				case <-ctx.Done():
				}
				continue
			}
			// As the app stands now: its loop may be another of its actions, reach
			// elsewhere, or be none.
			if now := service.appByID(grant.App); now != nil {
				app = now
			}
			if app.manifest.Realtime == nil || !app.manifest.Realtime.Loop {
				service.loopGone(name, stop)
				return
			}
			began, well := time.Now(), false
			names := &roomNames{service: service, app: app, room: name}
			guarded("a room's loop", func() {
				_, err := service.perform(ctx, performance{app: app, action: app.manifest.Realtime.Action, by: byRoom, long: stop, loop: true,
					guests: app.manifest.Guests != nil, reaches: app.manifest.Realtime.Reaches,
					told: map[string]any{"room": grant.Room, "loop": true, "opener": openerOf(service.rooms, name)},
					hosts: map[string]appengine.HostFunc{"leafen_room_next": roomNext(service.rooms, names, queue, stop), "leafen_room_send": roomSend(service.rooms, names),
						"leafen_room_listing": roomListing(service.rooms, name)}})
				well = err == nil
			})
			if well && time.Since(began) >= roomLoopRest {
				continue
			}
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
	stop.renewed()
	if _, stopped := stop.now(); !stopped && !over {
		return false
	}
	if service.loops[name] == stop {
		delete(service.loops, name)
		service.rooms.LoopEnded(name)
	}
	return true
}

// loopGone lets go of the loop of a room whose app has none any more: what is
// said there is heard as in the app's other rooms.
func (service *Service) loopGone(name string, stop *runStop) {
	service.loopsMu.Lock()
	defer service.loopsMu.Unlock()
	stop.renewed()
	if service.loops[name] == stop {
		delete(service.loops, name)
		service.rooms.CloseLoop(name)
	}
}

// emptied tells a room's loop to stop once it closed: its last person left,
// and no one's place is kept (approoms' standing.go) — unless someone came in
// meanwhile, whose coming the room heard first.
func (service *Service) emptied(name string, _ approoms.Grant) {
	service.loopsMu.Lock()
	defer service.loopsMu.Unlock()
	_, stands := service.rooms.Standing(name)
	if stop, running := service.loops[name]; running && !stands {
		stop.tell()
	}
}

// outsideRoom is leafen_room_next and leafen_room_send in a run that isn't a room's loop.
func outsideRoom(context.Context, []byte) ([]byte, error) {
	return nil, saysNo(reasonRequest, "leafen_room_next and leafen_room_send are for the action of a room's loop (realtime.loop)")
}

// noRoom is leafen_room_listing in a run that no room's loop or message is.
func noRoom(context.Context, []byte) ([]byte, error) {
	return nil, saysNo(reasonRequest, "leafen_room_listing is for a room's loop, or the action a room's messages run (realtime.action)")
}

// closeRooms cuts an app's sockets, as it is stopped or removed, and returns
// once what was changed in its kept rooms is written.
func (service *Service) closeRooms(appID string) {
	service.passes.Drop(func(pass roomPassed) bool { return pass.app == appID })
	service.rooms.Close(func(grant approoms.Grant) bool { return grant.App == appID })
	service.rooms.ClosePassed(appID)
	service.kept.settle(appID)
}

var _ = account.Identity{}

// deviceKinds are what a screen may ask the browser for, as a page plugin's
// manifest names them (device): the frame lets it ask for those alone.
var deviceKinds = []string{"camera", "clipboard-write", deviceCompute, deviceFullscreen, deviceLocation, "microphone", deviceWakeLock}

const (
	// deviceKind starts the names of these among the manifest's parts (doors.go).
	deviceKind = "device."
	// deviceWakeLock keeps the person's screen from going dark, and
	// deviceCompute lets the app's screen work beside itself, in web workers
	// and WebAssembly — which its page's policy opens, never its frame's allow.
	deviceWakeLock = "screen-wake-lock"
	deviceCompute  = "compute"
	// deviceFullscreen lets the app's screen take the whole of the person's.
	deviceFullscreen = "fullscreen"
)

func (manifest Manifest) checkDevice() error {
	for _, device := range manifest.Device {
		if !slices.Contains(deviceKinds, device) {
			return fmt.Errorf("device %q isn't one of %s", device, strings.Join(deviceKinds, ", "))
		}
	}
	return nil
}

// frameDevice are the browser's features the app's frame lets its screen ask
// for. Where the person is isn't one: the app asks Leafen (location.go).
func (manifest Manifest) frameDevice() []string {
	return slices.DeleteFunc(manifest.deviceAllowed(), func(each string) bool { return each == deviceLocation })
}

// deviceAllowed are the features of the person's device the app may ask for, as an administrator reads them.
func (manifest Manifest) deviceAllowed() []string {
	return slices.DeleteFunc(append([]string{}, manifest.Device...), func(each string) bool {
		part, _ := doorNamed(deviceKind + each)
		return each == deviceCompute || !part.built
	})
}

// keepsWebRTC says the app's screen keeps peer connections, which signal through its rooms.
func (manifest Manifest) keepsWebRTC() bool {
	return manifest.Realtime != nil && manifest.Realtime.WebRTC
}
