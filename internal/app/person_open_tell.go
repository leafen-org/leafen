package app

import (
	"encoding/json"
	"sync"
)

// What the open socket (person_open_socket.go) carries to a screen: once
// open, a service's screen says which services' changes it hears of —
// {"hears":["drive"]} —, and a service tells a person's screens that hear of
// it that something of theirs there changed: {"type":"changed","service":
// "drive"} — as its contract writes them (contracts/open-screen-wire.json),
// which names every service a screen may hear of. Never what changed, nor its name: the screen reads that by the
// service's own API as the person, who may see only what is theirs to. So a
// service's lists follow other people's changes and the person's on another
// screen within a moment, on the one socket every screen holds already.

// openScreen is a socket open with what it hears of.
type openScreen struct {
	userID string
	hears  map[string]bool
	// told wakes the socket to say a service changed; one waiting is enough.
	told chan string
	// asked wakes the socket to read its sign-in again at once, as one of
	// its person's ended (tellSignInsEnded).
	asked chan struct{}
}

var openScreens = struct {
	sync.Mutex
	byUser map[string]map[*openScreen]struct{}
}{byUser: map[string]map[*openScreen]struct{}{}}

// openScreenOf counts a socket as open for its person until it leaves.
func openScreenOf(userID string) *openScreen {
	screen := &openScreen{userID: userID, hears: map[string]bool{}, told: make(chan string, 4), asked: make(chan struct{}, 1)}
	openScreens.Lock()
	defer openScreens.Unlock()
	if openScreens.byUser[userID] == nil {
		openScreens.byUser[userID] = map[*openScreen]struct{}{}
	}
	openScreens.byUser[userID][screen] = struct{}{}
	return screen
}

func (screen *openScreen) leave() {
	openScreens.Lock()
	defer openScreens.Unlock()
	delete(openScreens.byUser[screen.userID], screen)
	if len(openScreens.byUser[screen.userID]) == 0 {
		delete(openScreens.byUser, screen.userID)
	}
}

// heard takes what a screen said: the services it hears of, in place of any it said before.
func (screen *openScreen) heard(message []byte) {
	var said openScreenHearing
	if json.Unmarshal(message, &said) != nil || said.Hears == nil {
		return
	}
	hears := map[string]bool{}
	for _, service := range said.Hears {
		if len(hears) < openScreenHearsMost && service != "" && len(service) <= openScreenHearBytes {
			hears[service] = true
		}
	}
	openScreens.Lock()
	defer openScreens.Unlock()
	screen.hears = hears
}

// ScreensHearing is the people with a screen open that hears of a service's changes.
func ScreensHearing(service string) []string {
	openScreens.Lock()
	defer openScreens.Unlock()
	var people []string
	for userID, screens := range openScreens.byUser {
		for screen := range screens {
			if screen.hears[service] {
				people = append(people, userID)
				break
			}
		}
	}
	return people
}

// TellScreens tells the screens of people that hear of a service that
// something of theirs in it changed. It doesn't wait: a screen told already,
// and not yet sent it, is told once.
func TellScreens(service string, userIDs []string) {
	openScreens.Lock()
	defer openScreens.Unlock()
	for _, userID := range userIDs {
		for screen := range openScreens.byUser[userID] {
			if !screen.hears[service] {
				continue
			}
			select {
			case screen.told <- service:
			default:
			}
		}
	}
}

// changedMessage is what a screen is sent of a service's change.
func changedMessage(service string) []byte {
	text, _ := json.Marshal(openScreenChangedWire{Service: service, Type: openScreenChangedEvent})
	return text
}
