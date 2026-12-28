package platform

import (
	"context"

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
func (service *Service) openedHosts(_ context.Context, run performance, person account.Identity, reads bool) map[string]appengine.HostFunc {
	began := &roomRun{began: appNow()}
	hosts := service.heldTo(run, reads, map[string]appengine.HostFunc{
		"leafen_pass":        service.passer(run, began),           // room_passes.go
		"leafen_room_tell":   service.roomTeller(run.app),          // room_tells.go
		"leafen_room_remove": service.remover(run, began),          // room_passes.go
		"leafen_room_doc":    service.roomDocument(run, reads),     // room_doc.go
		"leafen_link":        service.linker(run.app),              // endpoint_short.go
		"leafen_guest_link":  service.guestLinker(run),             // guest_links.go
		"leafen_units":       service.units(run),                   // units.go
		"leafen_people":      service.named(run),                   // finds.go
		"leafen_later":       service.later(run, person),           // later_asks.go
		"leafen_mail":        service.mailer(run),                  // mail_send.go
		"leafen_mail_text":   service.mailTextKeeper(run),          // mail_texts.go
		"leafen_run":         service.codeRunner(run),              // run_code.go
		"leafen_follow":      service.follower(run, person, reads), // follows.go
		"leafen_addresses":   service.lister(run),                  // addresses.go
		"leafen_hook":        service.hookSender(run),              // hook_send.go
	})
	if run.heldAsGuests() && !reads {
		hosts["leafen_notify"] = service.guestNotifier(run) // guest_notices.go
	}
	return hosts
}
