package app

import (
	"encoding/json"
	"slices"
	"time"
)

// A screen holding the open socket (person_open_socket.go) reads what it
// shows as it comes, and the page's socket opens a moment later — or is open
// before the screen hears of anything, as a service's pages hold it from
// their start: a change told to people's screens in between reached none.
// So the changes told are kept with the change socket's marks, for the same
// few minutes (workspace_change_missed.go), and a page's first socket offers
// the "leafen.missed" subprotocol: as its screens first say what they hear
// of, they say too how long ago the first of them came (unheard, in ms), and
// the server says then, as it says any change, each service they hear of
// told since — whose change is theirs, or anyone's — or {"type":"missed"}
// where part of that time is before the marks kept, and they read again all
// they follow. A screen for which nothing changed meanwhile reads nothing
// again (2026-12-22: the start screen read its places a second time as its
// socket opened, as every opening had its screens read all again). A screen
// that doesn't offer it, a release older, or a socket opened again, has its
// screens read all again as it opens, as before.

// screenMark is a change told to people's open screens: its service, and
// whose it is, or anyone's.
type screenMark struct {
	service string
	people  []string
	anyone  bool
}

// missedWord is what a socket says of what its screen missed: the services
// that changed, or all.
type missedWord struct {
	services []string
	all      bool
}

// markScreens keeps a change told to people's screens for the screens that
// open in the next minutes.
func markScreens(service string, people []string) {
	if len(people) > 0 {
		keepMissedMark(missedMark{at: time.Now(), screen: &screenMark{service: service, people: slices.Clone(people)}})
	}
}

// MarkEveryScreen keeps for every screen that opens in the next minutes that
// something in a service may have changed, whoever's it is: a service that
// tells only the screens open as it looks over who a change is for (the
// drive) says so as its changes go on, so one that opens then looks too.
func MarkEveryScreen(service string) {
	keepMissedMark(missedMark{at: time.Now(), screen: &screenMark{service: service, anyone: true}})
}

// tellMissedOnHearing has the socket say, as its screen first hears of
// something (hears), what of it changed for the person since the first of its
// screens came — unheard ms before the screen said so, at said — or that it
// can't tell. It is called once the screen hears of them: a change told
// meanwhile is either kept already or reaches it as it's told.
func (screen *openScreen) tellMissedOnHearing(hears map[string]bool, said time.Time, unheard *int64) {
	var word missedWord
	var since time.Time
	if unheard != nil {
		since = missedSince(said, *unheard, true)
	}
	marks, complete := marksSince(since)
	word.all = !complete
	for _, kept := range marks {
		if mark := kept.screen; mark != nil && hears[mark.service] && !slices.Contains(word.services, mark.service) &&
			(mark.anyone || slices.Contains(mark.people, screen.userID)) {
			word.services = append(word.services, mark.service)
		}
	}
	if !word.all && len(word.services) == 0 {
		return
	}
	select {
	case screen.missed <- word:
	default:
	}
}

// missedMessages are what a socket says of what its screen missed.
func missedMessages(word missedWord) [][]byte {
	if word.all {
		text, _ := json.Marshal(openScreenMissedWire{Type: openScreenMissedEvent})
		return [][]byte{text}
	}
	messages := make([][]byte, 0, len(word.services))
	for _, service := range word.services {
		messages = append(messages, changedMessage(service))
	}
	return messages
}
