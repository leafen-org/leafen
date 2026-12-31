package platform

import (
	"context"
	"slices"
	"strings"

	"leafen.org/leafen/internal/appengine"
)

// Whose run it is, which says what it may use. A person's, by them or by an
// agent or a program of theirs, may what they let the app do; the app's own,
// at a set time or for what came from outside, what the administrator let it;
// and one that someone with no account set going, or may have, only what the
// app lets anyone at its door have done: none of the server's other services,
// of the people's departments, of other apps or of the internet, and of the
// relay the addresses its manifest names beside what they run (reaches). One
// table says it of every function (hostRules), and it is asked in one place
// before any of them (opens).
//
// The functions from before this list was made — the relay, the sockets, the
// app's place in the pages, other apps — are held to it in a version that gives
// people with no account actions (guests.actions); an app from before goes on
// as it did.

// runKind is whose run it is.
type runKind string

const (
	runOfPerson runKind = "person"
	runOfApp    runKind = "app"
	runOfGuest  runKind = "guest"
)

// kind is whose run it is. One another app called, or set to be done later, is
// as the run that did (as). What a person says in a room runs as the app's own,
// and what a guest says, or a room's loop in an app that takes guests, as a
// guest's, as does an endpoint that answers with no login.
func (run performance) kind() runKind {
	switch {
	case run.as != "":
		return run.as
	case run.guests, run.guest != nil, run.by == byGuest, strings.HasPrefix(run.person.UserID, "guest:"):
		return runOfGuest
	case run.person.UserID != "":
		return runOfPerson
	case run.by == byEndpoint:
		return runOfGuest
	}
	return runOfApp
}

// heldAsGuests says the functions from before are held to a guest's run too.
func (run performance) heldAsGuests() bool {
	return run.kind() == runOfGuest && len(partOf(run.app.whole.Guests).Actions) > 0
}

// hostRule is what a host function takes to be used: a part of the manifest
// (doors.go), and in which runs.
type hostRule struct {
	// door is the part by its name, "" for a function every app has, and
	// built says so of one of those.
	door  string
	built bool
	// guests says a run someone with no account set going may use it, and
	// reads that an action that only reads may.
	guests, reads bool
}

// hostRules are those of the functions beside the first ones (hosts.go).
var hostRules = map[string]hostRule{
	"leafen_pass":        {built: true, guests: true, reads: true},
	"leafen_link":        {built: true, guests: true, reads: true},
	"leafen_people":      {built: true, guests: true, reads: true}, // its names, and whom a mail reaches, say themselves whose run may ask (finds.go, mail_reach.go)
	"leafen_room_tell":   {door: "realtime", guests: true},
	"leafen_room_remove": {door: "realtime", guests: true},
	"leafen_room_doc":    {door: "realtime.keep", reads: true}, // to read; what sets says so itself
	"leafen_units":       {door: "units", reads: true},
	"leafen_later":       {door: "jobs", guests: true},
	"leafen_guest_link":  {built: true, guests: true},          // asks for its part itself: a link is taken back though that is shut (guest_links.go)
	"leafen_place_card":  {built: true},                        // asks for its part itself: it is kept while the address is shut too (place_cards.go)
	"leafen_mail":        {door: "network.mail", guests: true}, // the words guestsSay names (readMail)
	"leafen_mail_text":   {built: true},                        // whose text it takes is its own to say (mail_texts.go)
	"leafen_run":         {door: "plugins", guests: true, reads: true},
	"leafen_follow":      {door: "events", reads: true},   // to list; what sets says so itself
	"leafen_addresses":   {built: true, reads: true},      // asks for its part itself: a list with none in it is read all the same (addresses.go)
	"leafen_hook":        {door: hooksDoor, guests: true}, // a guest's where reaches names it (hook_send.go); never what only reads, which agents run unasked
	// It sends nothing, so it needs neither the mail nor a word in the manifest.
	"leafen_calendar_file": {built: true, guests: true, reads: true},
	// For a person alone, which it says itself.
	"leafen_people_by_email": {door: "people.byEmail", reads: true},
}

// opens says whether a run may use a function, before the function is asked:
// whether this Leafen does it, the manifest asks for it, the administrator
// opened it and it works now, and then whose run it is and whether it only reads.
func (service *Service) opens(ctx context.Context, run performance, name string, reads bool) error {
	rule := hostRules[name]
	if run.sealed && !slices.Contains(sealedHosts, name) {
		return saysSealed(name)
	}
	if rule.door == "" && !rule.built {
		return saysNo(reasonNotHere, "This Leafen has no %s.", name)
	}
	if rule.door != "" {
		if err := service.doorOpen(ctx, run.app, rule.door); err != nil {
			return err
		}
	}
	switch {
	case !rule.guests && run.kind() == runOfGuest:
		return saysNo(reasonGuests, "What someone with no account sets going can't use %s.", name)
	case !rule.reads && reads:
		return saysNo(reasonChanges, "The manifest says this action only reads (reads): it can't use %s.", name)
	}
	return nil
}

// heldTo has each of a run's functions answer only where the run may use it.
func (service *Service) heldTo(reads bool, hosts map[string]hostMaker) map[string]hostMaker {
	for name, of := range hosts {
		hosts[name] = func(run performance) appengine.HostFunc {
			return func(ctx context.Context, payload []byte) ([]byte, error) {
				if err := service.opens(ctx, run, name, reads); err != nil {
					return nil, err
				}
				return of(run)(ctx, payload)
			}
		}
	}
	return hosts
}

// reachesOfOthers are what an app this run calls may reach for a guest: the
// addresses both name, and none of the webhooks its own people gave it, which
// only what it says itself of its guests opens to them.
func (run performance) reachesOfOthers() []string {
	return slices.DeleteFunc(slices.Clone(run.reaches), func(each string) bool { return each == reachesHooks })
}

// reached are the relay's addresses a run may call: all of the manifest's,
// or for a guest's run those named beside what set it going.
func (run performance) reached(entries []relayEntry) []relayEntry {
	if !run.heldAsGuests() {
		return entries
	}
	return slices.DeleteFunc(slices.Clone(entries), func(entry relayEntry) bool { return !slices.Contains(run.reaches, entry.URL) })
}
