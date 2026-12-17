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
	limits := approoms.Limits{People: manifest.Realtime.MaxParticipants, Rooms: manifest.Realtime.MaxRooms}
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
			return approoms.Limits{}, fmt.Errorf("%w: the guest link was revoked", approoms.ErrRefused)
		}
		return app.manifest.roomLimits(), nil
	})
	if err != nil {
		refuse(response, http.StatusForbidden, "room_refused", strings.TrimPrefix(err.Error(), approoms.ErrRefused.Error()+": "))
	}
}

// ownOrigin says a page's origin is the server's own address.
func (service *Service) ownOrigin(request *http.Request, origin string) bool {
	own, err := service.origin(request)
	return err == nil && strings.EqualFold(own, origin)
}

// heard runs the app's realtime action for a message a room sent the
// server, and sends what it answers to the whole room.
func (service *Service) heard(name string, grant approoms.Grant, message approoms.Message) {
	guarded("a room's message", func() {
		app := service.appByID(grant.App)
		if app == nil || !app.runs() || app.manifest.Realtime == nil || app.manifest.Realtime.Action == "" || app.manifest.Realtime.Loop {
			return
		}
		ctx := service.openings.Now()
		output, err := service.perform(ctx, performance{app: app, action: app.manifest.Realtime.Action,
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

// began starts a room's loop when its app has one, and runs it again while
// people are in the room.
func (service *Service) began(name string, grant approoms.Grant) {
	app := service.appByID(grant.App)
	if app == nil || app.manifest.Realtime == nil || !app.manifest.Realtime.Loop {
		return
	}
	queue, opened := service.rooms.OpenLoop(name)
	if !opened {
		return
	}
	stop := make(chan struct{})
	service.loops.Store(name, stop)
	ctx := service.openings.Now()
	ctx.Go("a room's loop", func() {
		defer service.rooms.CloseLoop(name)
		for service.rooms.Peers(name) > 0 && !ctx.Over() {
			select {
			case <-stop:
				return
			default:
			}
			_, err := service.perform(ctx, performance{app: app, action: app.manifest.Realtime.Action, long: stop,
				told:  map[string]any{"room": grant.Room, "loop": true},
				hosts: map[string]appengine.HostFunc{"leafen_room_next": roomNext(service.rooms, name, queue, stop), "leafen_room_send": roomSend(service.rooms, name)}})
			if err != nil {
				pause := time.NewTimer(5 * time.Second)
				select {
				case <-pause.C:
				case <-stop:
					pause.Stop()
					return
				}
			}
		}
	})
}

// emptied stops a room's loop once its last person left.
func (service *Service) emptied(name string, _ approoms.Grant) {
	if stop, held := service.loops.LoadAndDelete(name); held {
		close(stop.(chan struct{}))
	}
}

// roomNext is leafen_room_next {waitMs}: the messages waiting, up to 64,
// after waiting up to 30 seconds for the first, with who sent each; whether
// to stop; and how many are in the room.
func roomNext(hub *approoms.Hub, name string, queue chan approoms.Message, stop chan struct{}) appengine.HostFunc {
	return func(ctx context.Context, payload []byte) ([]byte, error) {
		request := struct {
			WaitMs int64 `json:"waitMs"`
		}{}
		_ = json.Unmarshal(payload, &request)
		messages, senders := []string{}, []approoms.Sender{}
		timer := time.NewTimer(min(max(time.Duration(request.WaitMs)*time.Millisecond, 0), 30*time.Second))
		defer timer.Stop()
		stopped := false
		select {
		case message := <-queue:
			messages, senders = append(messages, message.Text), append(senders, message.From)
		case <-timer.C:
		case <-stop:
			stopped = true
		case <-ctx.Done():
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
