package platform

import (
	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/appengine"
)

// The host functions beside the first ones (perform.go), each by the file it
// is in: a line here for each, whether this Leafen does it yet or not. One it
// doesn't answers not_here, as does one it has never heard of, which a worker
// made for a later Leafen calls (appengine.Call.Unknown): the worker runs, and
// its app goes on without.

// openedHosts are those of a run. person is whom it runs as, by the grade it
// may act with, and reads says the action only reads. Whether the run may use
// one is asked before it is (who_runs.go): a function here needn't.
func (service *Service) openedHosts(run performance, person account.Identity, reads bool) map[string]hostMaker {
	began, codes := &roomRun{began: appNow()}, 0
	hosts := service.heldTo(reads, map[string]hostMaker{
		"leafen_pass":        func(run performance) appengine.HostFunc { return service.passer(run, began) },           // room_passes.go
		"leafen_room_tell":   func(run performance) appengine.HostFunc { return service.roomTeller(run.app) },          // room_tells.go
		"leafen_room_remove": func(run performance) appengine.HostFunc { return service.remover(run, began) },          // room_passes.go
		"leafen_room_doc":    func(run performance) appengine.HostFunc { return service.roomDocument(run, reads) },     // room_doc.go
		"leafen_link":        func(run performance) appengine.HostFunc { return service.linker(run.app) },              // endpoint_short.go
		"leafen_guest_link":  service.guestLinker,                                                                      // guest_links.go
		"leafen_place_card":  service.placeCardKeeper,                                                                  // place_cards.go
		"leafen_units":       service.units,                                                                            // units.go
		"leafen_people":      service.named,                                                                            // finds.go
		"leafen_later":       func(run performance) appengine.HostFunc { return service.later(run, person) },           // later_asks.go
		"leafen_mail":        service.mailer,                                                                           // mail_send.go
		"leafen_mail_text":   service.mailTextKeeper,                                                                   // mail_texts.go
		"leafen_run":         func(run performance) appengine.HostFunc { return service.codeRunner(run, &codes) },      // run_code.go
		"leafen_follow":      func(run performance) appengine.HostFunc { return service.follower(run, person, reads) }, // follows.go
		"leafen_addresses":   service.lister,                                                                           // addresses.go
		"leafen_hook":        service.hookSender,                                                                       // hook_send.go
		// A date in a mail, as a file for the screen to give.
		"leafen_calendar_file": service.calendarFiler, // calendar_file.go
		// Whose the email addresses are that the app has already.
		"leafen_people_by_email": service.byEmail, // people_emails.go
	})
	if run.heldAsGuests() && !reads {
		hosts["leafen_notify"] = service.guestNotifier // guest_notices.go
	}
	return hosts
}
