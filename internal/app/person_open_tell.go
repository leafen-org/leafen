package app

import (
	"encoding/json"
	"slices"
	"sync"
	"time"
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
	// told is the services changed that its socket has yet to say, each once,
	// in the order they were told: however long the socket's network holds a
	// word back, none of them is lost. toldNow wakes the socket to say them.
	told    []string
	toldNow chan struct{}
	// asked wakes the socket to read its sign-in again at once, as one of
	// its person's ended (tellSignInsEnded).
	asked chan struct{}
	// asksMissed is whether its screen asked to hear what it missed before
	// it says what it hears of (person_open_missed.go); missed carries the
	// answer to the socket.
	asksMissed bool
	missed     chan missedWord
}

var openScreens = struct {
	sync.Mutex
	byUser map[string]map[*openScreen]struct{}
}{byUser: map[string]map[*openScreen]struct{}{}}

// openScreenOf counts a socket as open for its person until it leaves.
func openScreenOf(userID string) *openScreen {
	screen := &openScreen{userID: userID, hears: map[string]bool{}, toldNow: make(chan struct{}, 1), asked: make(chan struct{}, 1),
		missed: make(chan missedWord, 1)}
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

// heard takes what a screen said: the services it hears of, in place of any
// it said before — and, the first time it hears of any where it asked, what
// it missed of them before (tellMissedOnHearing).
func (screen *openScreen) heard(message []byte) {
	said := time.Now()
	var saying openScreenHearing
	if json.Unmarshal(message, &saying) != nil || saying.Hears == nil {
		return
	}
	hears := map[string]bool{}
	for _, service := range saying.Hears {
		if len(hears) < openScreenHearsMost && service != "" && len(service) <= openScreenHearBytes {
			hears[service] = true
		}
	}
	openScreens.Lock()
	screen.hears = hears
	openScreens.Unlock()
	if screen.asksMissed && len(hears) > 0 {
		screen.asksMissed = false
		screen.tellMissedOnHearing(hears, said, saying.Unheard)
	}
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
// something of theirs in it changed, and keeps it for their screens that
// open in the next minutes (person_open_missed.go). It doesn't wait: a screen
// told already, and not yet sent it, is told once.
func TellScreens(service string, userIDs []string) {
	// Kept before told: a screen saying meanwhile what it hears of finds it
	// kept, or hears it told (tellMissedOnHearing).
	markScreens(service, userIDs)
	tellOpenScreens(service, userIDs)
}

// TellEveryScreen tells every screen that hears of a service that something
// in it changed, whoever's it is, and keeps it for every screen that opens in
// the next minutes.
func TellEveryScreen(service string) {
	MarkEveryScreen(service)
	tellOpenScreens(service, ScreensHearing(service))
}

func tellOpenScreens(service string, userIDs []string) {
	openScreens.Lock()
	defer openScreens.Unlock()
	for _, userID := range userIDs {
		for screen := range openScreens.byUser[userID] {
			if !screen.hears[service] || slices.Contains(screen.told, service) {
				continue
			}
			screen.told = append(screen.told, service)
			select {
			case screen.toldNow <- struct{}{}:
			default:
			}
		}
	}
}

// takeTold is the services changed that the socket has yet to say, now its to say.
func (screen *openScreen) takeTold() []string {
	openScreens.Lock()
	defer openScreens.Unlock()
	told := screen.told
	screen.told = nil
	return told
}

// changedMessage is what a screen is sent of a service's change.
func changedMessage(service string) []byte {
	text, _ := json.Marshal(openScreenChangedWire{Service: service, Type: openScreenChangedEvent})
	return text
}
