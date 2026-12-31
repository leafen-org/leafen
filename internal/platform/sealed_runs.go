package platform

import (
	"context"
	"net/http"
	"slices"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/appengine"
)

// A run that gives out what someone shares, or brings in what they were given
// (share_setups.go), is sealed: it has the app's own data and its own files to
// read, and nothing else. It reaches nothing outside the server and none of the
// server's other services, tells no one, and sets nothing to be done later — so
// what came from elsewhere sends nothing by coming in, and what goes out is of
// the app's own. A function made later is shut to it until it is named here.

// sealedHosts are the functions of a sealed run.
var sealedHosts = []string{"leafen_sql", "leafen_kv", "leafen_call"}

// reasonSharing: the run gives out or brings in what someone shares.
const reasonSharing = "sharing"

func saysSealed(name string) error {
	return saysNo(reasonSharing, "This gives out, or imports, what someone shares: it has the app's own data and files, and no %s.", name)
}

// sealedTo has none of a run's functions but those of a sealed one answer, where it is one.
func (run performance) sealedTo(hosts map[string]appengine.HostFunc) map[string]appengine.HostFunc {
	if !run.sealed {
		return hosts
	}
	for name := range hosts {
		if !slices.Contains(sealedHosts, name) {
			hosts[name] = func(context.Context, []byte) ([]byte, error) { return nil, saysSealed(name) }
		}
	}
	return hosts
}

// sealedCall says why a sealed run doesn't ask this of the server, nil where it
// does: it reads the app's own files.
func (run performance) sealedCall(asked callRequest, method, path string) error {
	if !run.sealed || asked.As == "app" && !asked.Person && asksDrive(path) && (method == http.MethodGet || method == http.MethodHead) {
		return nil
	}
	return saysSealed("leafen_call beside reading its own files")
}

// sealedCan is what a sealed run may do, of what its app may.
func sealedCan(can map[string]bool) map[string]bool {
	for name := range can {
		can[name] = can[name] && (name == "kv" || name == "files")
	}
	return can
}

// performSealed runs an action of an app sealed, for the person who shares or
// brings in, and answers what it gave.
func (service *Service) performSealed(ctx context.Context, app *installed, person account.Identity, action string, input any) ([]byte, error) {
	return service.perform(ctx, performance{app: app, person: person, action: action, by: bySharing, told: map[string]any{"input": input}, sealed: true, wait: appCallWait})
}
