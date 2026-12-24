package platform

import (
	"context"
	"slices"
	"strings"
)

// What the server's administrators do with an app that was passed on, where
// it is more than its people would see: letting it use another app, or another
// app it: either way what one keeps reaches the other. Installing, removing,
// emptying and who may use it are said where they are done (didWithHanded), its
// data going back to a backup in managers_restored.go.

// watchLinks looks at the apps an app works with as they stand, and answers
// what says, once they changed, which began or ended: written down for each of
// the two that was passed on.
func (service *Service) watchLinks(ctx context.Context, appID string) (changed func(by string)) {
	handed, err := service.passedOn(ctx)
	if err != nil || len(handed) == 0 {
		return func(string) {}
	}
	type pair struct{ caller, callee string }
	let := func() map[pair]bool {
		// dropped read: unread, no change of them is said
		links, _ := readLinks(ctx, service.records(), `(caller_id = ? OR callee_id = ?) AND let = 1 AND bound = 1`, appID, appID)
		pairs := map[pair]bool{}
		for _, each := range links {
			pairs[pair{each.Caller, each.Callee}] = true
		}
		return pairs
	}
	before := let()
	return func(by string) {
		after := let()
		say := func(each pair, did string) {
			for app, other := range map[string]string{each.caller: each.callee, each.callee: each.caller} {
				if _, passed := handed[app]; !passed {
					continue
				}
				if here := service.appByID(app); here != nil {
					service.didWithHanded(ctx, managedAs(here), did, by, managedNote{App: service.otherNames(other)})
				}
			}
		}
		for each := range after {
			if !before[each] {
				say(each, didLink)
			}
		}
		for each := range before {
			if !after[each] {
				say(each, didUnlink)
			}
		}
	}
}

// watchVersion says, once a version of an app is installed, that it is, and
// what the app works with now, to whoever manages one passed on.
func (service *Service) watchVersion(ctx context.Context, appID string) func(app *installed, by string) {
	relinked := service.watchLinks(ctx, appID)
	return func(app *installed, by string) {
		service.didWithHanded(ctx, managedAs(app), didVersion, by, managedNote{Version: app.manifest.Version})
		relinked(by)
	}
}

// callsShown are calls as an administrator reads them: of an app passed on,
// without what was asked of its files after a "?", where their names would stand.
func (service *Service) callsShown(ctx context.Context, userID string, calls []call) []call {
	handed, err := service.passedOn(ctx)
	for index := range calls {
		id, _ := strings.CutPrefix(calls[index].App, "app:")
		people, passed := handed[id]
		if path, _, asks := strings.Cut(calls[index].Path, "?"); asks && asksDrive(path) && (err != nil || passed && !slices.Contains(people, userID)) {
			calls[index].Path = path
		}
	}
	return calls
}
