package app

import (
	"database/sql"
	"errors"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/datafiles"
	"leafen.org/leafen/internal/servicelinks"
)

// An administrator turns each service beside the pages off for the whole
// server, as an organization's admin console turns a service off for
// everyone: in "앱 관리" (Server admin → Apps), or, for a server set up by a script,
// with LEAFEN_SERVICES given at its start, which then sets every service's
// switch and shows them locked on that screen. Every service is on unless
// turned off; the pages are always on. A service needing another (Needs) is
// off while that one is.
//
// The program's entry mounts every service it carries (mountedServices), on
// or off, and each start of the server reads which are on, here and nowhere
// else (chooseServices): services, which every part of the server that
// reaches a service reads, then holds those on alone. So a service that is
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

// servicesEnvironment, when set, names the services on at the server's
// start, the pages with or without being named: "pages,messenger".
const servicesEnvironment = "LEAFEN_SERVICES"

// mountedServices are every service the program's entry mounted, on or off.
var mountedServices []Service

// serviceSwitches are the services off at this start, by name.
var serviceSwitches struct {
	sync.RWMutex
	off map[string]bool
}

// ServiceOn says whether the service of this name is on at this start; the
// pages, and a name no service mounted, always are, as is every service
// before the server's first start has read its switches.
func ServiceOn(name string) bool {
	serviceSwitches.RLock()
	defer serviceSwitches.RUnlock()
	return !serviceSwitches.off[name]
}

// servicesTurnedOff names the services off at this start, in the order they
// were mounted; none for a server that has every one on.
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

// servicesFromEnvironment reads LEAFEN_SERVICES: whether it is set, and then
// the services it leaves off, and the names in it no service mounted here
// answers to.
func servicesFromEnvironment() (set bool, off map[string]bool, unknown []string) {
	value := strings.TrimSpace(os.Getenv(servicesEnvironment))
	if value == "" {
		return false, nil, nil
	}
	on := map[string]bool{}
	for _, name := range strings.FieldsFunc(strings.ToLower(value), func(r rune) bool { return r == ',' || r == ' ' || r == ';' }) {
		on[name] = true
	}
	off = map[string]bool{}
	for _, service := range switchedServices() {
		if !on[service.Name] {
			off[service.Name] = true
		}
		delete(on, service.Name)
	}
	delete(on, account.AppPages)
	for name := range on {
		unknown = append(unknown, name)
	}
	slices.Sort(unknown)
	return true, off, unknown
}

// storedServicesOff reads the services its administrators turned off, as
// Server admin → Apps saved them; none on a server that never had the
// setting.
func storedServicesOff(app core.App) (map[string]bool, error) {
	stored := ""
	err := app.DB().NewQuery(`SELECT [[services_off]] FROM {{leafen_server_settings}} WHERE [[id]] = 'default'`).Row(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		return map[string]bool{}, nil
	}
	if err != nil {
		return nil, err
	}
	return splitServiceNames(stored), nil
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
// its administrators, set them, those needing one that's off with them.
func wantedServicesOff(app core.App) (map[string]bool, error) {
	set, off, _ := servicesFromEnvironment()
	if !set {
		stored, err := storedServicesOff(app)
		if err != nil {
			return nil, err
		}
		off = stored
	}
	chosen := map[string]bool{}
	for _, service := range switchedServices() {
		if off[service.Name] || service.Needs != "" && off[service.Needs] {
			chosen[service.Name] = true
		}
	}
	return chosen, nil
}

// chooseServices reads, as the server starts, once data.db is upgraded and
// before any service's file opens, which services are on: services holds
// those alone from then, the files of those off stay closed and their links
// read as none. A server started again in the same program reads them anew.
func chooseServices(app core.App, logger *slog.Logger) error {
	if _, _, unknown := servicesFromEnvironment(); len(unknown) > 0 && logger != nil {
		logger.Warn(servicesEnvironment+" names services this server doesn't have; they are left out", "names", strings.Join(unknown, ","))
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
	serviceSwitches.Lock()
	serviceSwitches.off = off
	serviceSwitches.Unlock()
	services = slices.DeleteFunc(slices.Clone(mountedServices), func(service Service) bool { return off[service.Name] })
	datafiles.Rest(func(service string) bool { return !ServiceOn(service) })
	servicelinks.Server().UseOn(ServiceOn)
}
