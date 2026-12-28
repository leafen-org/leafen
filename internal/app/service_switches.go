package app

import (
	"maps"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/datafiles"
	"leafen.org/leafen/internal/servicelinks"
)

// An administrator turns each service beside the pages off for the whole
// server, as an organization's admin console turns a service off for
// everyone: in "앱 관리" (Server admin → Apps), or, for a server set up by a script,
// with LEAFEN_SERVICES given at its start (service_switches_setting.go), which
// then sets every service's switch and shows them locked on that screen. Every service is on unless
// turned off; the pages are always on. A service needing another (Needs) is
// off while that one is.
//
// The program's entry mounts every service it carries (mountedServices), on
// or off, and which are on is held here and nowhere else (servicesNow): each
// start of the server reads it (chooseServices), and one turned on while the
// server serves joins them once it is ready to answer (service_turn_on.go);
// one turned off goes as the server starts again. servicesOn, which every
// part of the server that reaches a service reads, each time it does, holds
// those on alone. So a service that is
// off is as on a server without it, and a service mounted later is switched
// the same way with nothing more: its routes, API and WebDAV answer as none
// do, its agents' and MCP tools, search, notices, links, file openers,
// invitations and its line among the server's services leave, and the
// screens, told the services that answer, leave it out of the start screen
// and the desktop app. Its file stays closed (datafiles.Rest) — nothing of
// it runs or takes the server's memory — and its stored files aren't swept,
// while both stay in every backup, restore, replica and copy, so turning it
// on again brings back all it kept. What happens to the server's accounts
// meanwhile waits for it to be on again (service_switch_waits.go).

// mountedServices are every service the program's entry mounted, on or off.
var mountedServices []Service

// servicesStanding is which services are on, held whole and never changed:
// another takes its place, so whoever reads it has the list and the names off
// of one moment, and a service comes on everywhere at once.
type servicesStanding struct {
	on  []Service
	off map[string]bool
}

var (
	servicesNow atomic.Pointer[servicesStanding]
	// servicesChanging has those who put another standing in its place take turns.
	servicesChanging sync.Mutex
)

// servicesOn are the mounted services on now, in the order they were mounted.
// The list is no one's to change.
func servicesOn() []Service {
	if standing := servicesNow.Load(); standing != nil {
		return standing.on
	}
	return nil
}

// ServiceOn says whether the service of this name is on now; the pages, and a
// name no service mounted, always are, as is every service before the
// server's first start has read its switches.
func ServiceOn(name string) bool {
	standing := servicesNow.Load()
	return standing == nil || !standing.off[name]
}

// mountService adds a service to those mounted: on, until a start of the
// server reads that it is off.
func mountService(service Service) {
	mountedServices = append(mountedServices, service)
	servicesChanging.Lock()
	defer servicesChanging.Unlock()
	off := map[string]bool{}
	if standing := servicesNow.Load(); standing != nil {
		off = standing.off
	}
	servicesNow.Store(standingWithout(off))
}

// standingWithout is the mounted services on while those named are off.
func standingWithout(off map[string]bool) *servicesStanding {
	return &servicesStanding{off: off, on: slices.DeleteFunc(slices.Clone(mountedServices), func(service Service) bool { return off[service.Name] })}
}

// servicesTurnedOff names the services off now, in the order they were
// mounted; none for a server that has every one on.
func servicesTurnedOff() []string {
	off := []string{}
	for _, service := range switchedServices() {
		if !ServiceOn(service.Name) {
			off = append(off, service.Name)
		}
	}
	return off
}

// switchedServices are the mounted services an administrator turns off, by
// name, each once, in the order they were mounted: all but those always on
// (Service.Always).
func switchedServices() []Service {
	switched := []Service{}
	for _, service := range mountedServices {
		if !service.Always && !slices.ContainsFunc(switched, func(each Service) bool { return each.Name == service.Name }) {
			switched = append(switched, service)
		}
	}
	return switched
}

// splitServiceNames reads a list of services as the setting keeps it,
// comma-separated.
func splitServiceNames(list string) map[string]bool {
	names := map[string]bool{}
	for _, name := range strings.Split(list, ",") {
		if name = strings.TrimSpace(name); name != "" {
			names[name] = true
		}
	}
	return names
}

// joinServiceNames is a list of services as the setting keeps it, in the
// order they were mounted.
func joinServiceNames(names map[string]bool) string {
	kept := []string{}
	for _, service := range switchedServices() {
		if names[service.Name] {
			kept = append(kept, service.Name)
		}
	}
	return strings.Join(kept, ",")
}

// wantedServicesOff are the services off as the server's environment, else
// its administrators, set them — or a new server began with them
// (service_never_on.go) —, those needing one that's off with them.
func wantedServicesOff(app core.App) (map[string]bool, error) {
	setting := servicesFromEnvironment()
	off := setting.off
	if !setting.set {
		stored, err := loadServiceSwitches(app)
		if err != nil {
			return nil, err
		}
		off = stored.off
	}
	return offWithNeeds(off), nil
}

// offWithNeeds are the services off while those named are: they, and those
// needing one of them.
func offWithNeeds(off map[string]bool) map[string]bool {
	chosen := map[string]bool{}
	for _, service := range switchedServices() {
		if off[service.Name] || service.Needs != "" && off[service.Needs] {
			chosen[service.Name] = true
		}
	}
	return chosen
}

// chooseServices reads, as the server starts, once data.db is upgraded and
// before any service's file opens, which services are on: servicesOn holds
// those alone from then, the files of those off stay closed and their links
// read as none. A server started again in the same program reads them anew.
func chooseServices(app core.App) error {
	if processServes(app) {
		if err := notedOnByEnvironment(app, servicesFromEnvironment()); err != nil {
			return err
		}
	}
	off, err := wantedServicesOff(app)
	if err != nil {
		return err
	}
	setServicesOff(off)
	return nil
}

// setServicesOff switches the services off by name and every other on.
func setServicesOff(off map[string]bool) {
	servicesChanging.Lock()
	servicesNow.Store(standingWithout(off))
	servicesChanging.Unlock()
	datafiles.Rest(func(service string) bool { return !ServiceOn(service) })
	servicelinks.Server().UseOn(ServiceOn)
}

// setServicesOn switches these on beside those on already, all at once.
func setServicesOn(names []string) {
	servicesChanging.Lock()
	defer servicesChanging.Unlock()
	off := map[string]bool{}
	if standing := servicesNow.Load(); standing != nil {
		off = maps.Clone(standing.off)
	}
	for _, name := range names {
		delete(off, name)
	}
	servicesNow.Store(standingWithout(off))
}
