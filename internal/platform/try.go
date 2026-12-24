package platform

import (
	"context"
	_ "embed"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/appengine"
	"leafen.org/leafen/internal/tryapps"
)

// What a server started to try apps gives whoever makes one
// (internal/tryapps, `leafen serve --try-apps`): the apps' clock put ahead
// (try_time.go), the mail and the notices that would have gone (try_mail.go),
// and every run of the apps, with what set it going. `leafen app try` asks
// here and prints the answers; a page of its own shows the same (platform-web/src/tryApps.ts).
//
// None of it is there on any other server: its routes aren't made, and each
// asks again whether this is one. Nor does any of it run an app by a way of its
// own: what comes due is run by the same line as ever, and a guest comes in by
// the guests' own routes.

const tryPrefix = ownPrefix + "try/"

// tries is what is kept of the runs while apps are tried.
type tries struct {
	// moving is held while the clock is put ahead.
	moving sync.Mutex

	mu    sync.Mutex
	runs  []triedRun
	count int
	// printed is how much the kept runs printed, together.
	printed int
	mails   map[string]triedMail
}

// mostTriedRuns is how many runs are kept, the latest.
const mostTriedRuns = 5000

// triedRun is a run of an app's action, as whoever makes the app reads it.
type triedRun struct {
	// N counts the runs from the server's start.
	N int `json:"n"`
	// At is when it began, on the apps' clock.
	At     string `json:"at"`
	App    string `json:"app"`
	Action string `json:"action"`
	// By is what set it going (started_by.go), and For whose it was: a
	// person's name, "guest" or "app".
	By  string `json:"by"`
	For string `json:"for"`
	// Which names the job or the schedule it was, Due when that was due, and Try which try it was.
	Which  string `json:"which,omitempty"`
	Due    string `json:"due,omitempty"`
	Try    int    `json:"try,omitempty"`
	TookMS int64  `json:"tookMs"`
	// Printed is what its worker printed. A run beside the server says it as
	// it goes on, On, and the rest as it Ended (try_printed.go), each At then.
	Printed string `json:"printed,omitempty"`
	On      bool   `json:"on,omitempty"`
	Ended   bool   `json:"ended,omitempty"`
	// Error is why it failed, "" for one that didn't, and Last says it isn't tried again.
	Error string `json:"error,omitempty"`
	Last  bool   `json:"last,omitempty"`
}

// tried runs an action's call, and keeps that it ran on a server apps are tried on.
func (service *Service) tried(run performance, call *appengine.Call, do func() ([]byte, error)) ([]byte, error) {
	if tryapps.Here() == nil {
		return do()
	}
	began := time.Now()
	kept := triedRun{At: stamp(appNow()), App: run.app.manifest.Slug, Action: run.action, By: run.by, For: "app"}
	switch run.kind() {
	case runOfPerson:
		kept.For = run.person.Name
	case runOfGuest:
		kept.For = "guest"
	}
	switch {
	case run.later != nil:
		kept.Which, kept.Due, kept.Try = run.later.ID, time.UnixMilli(run.later.Due).UTC().Format(time.RFC3339), run.later.Tries+1
	case run.by == bySchedule:
		if schedule, is := run.told["schedule"].(map[string]string); is {
			kept.Which, kept.Due = schedule["key"], schedule["due"]
		}
	}
	heard := service.hears(run, call, kept)
	output, err := do()
	if tooBusy(err) {
		// Nothing of it ran.
		return output, err
	}
	kept.TookMS, kept.Printed = time.Since(began).Milliseconds(), heard.taken()
	if run.long != nil {
		kept.At, kept.Ended = stamp(appNow()), true
	}
	if err != nil {
		kept.Error, kept.Last = err.Error(), run.later != nil && kept.Try >= laterTries
	}
	service.tries.keep(kept)
	return output, err
}

func (tries *tries) keep(run triedRun) {
	tries.mu.Lock()
	defer tries.mu.Unlock()
	tries.count++
	run.N = tries.count
	if tries.runs = append(tries.runs, run); len(tries.runs) > mostTriedRuns {
		tries.runs = slices.Clone(tries.runs[len(tries.runs)-mostTriedRuns/2:])
	}
	if tries.printed += len(run.Printed); tries.printed > mostPrintedKept {
		tries.forgetPrinted()
	}
}

// since are the runs kept after one, the earliest first, and the last there is.
func (tries *tries) since(after int) (runs []triedRun, last int) {
	tries.mu.Lock()
	defer tries.mu.Unlock()
	at := slices.IndexFunc(tries.runs, func(each triedRun) bool { return each.N > after })
	if at < 0 {
		return []triedRun{}, tries.count
	}
	return slices.Clone(tries.runs[at:]), tries.count
}

// tryRoutes makes the routes of a server started to try apps, and none on any other.
func (service *Service) tryRoutes(mux *http.ServeMux, screens http.Handler) {
	if tryapps.Here() == nil {
		return
	}
	mux.HandleFunc("GET "+tryPrefix+"{$}", func(response http.ResponseWriter, request *http.Request) {
		page := request.Clone(request.Context())
		page.URL.Path = BuildFiles
		screens.ServeHTTP(response, page)
	})
	mux.HandleFunc("GET "+tryapps.MarkPath, tryMark)
	mux.HandleFunc("GET "+tryPrefix+"clock", tryClock)
	mux.HandleFunc("GET "+tryPrefix+"api", service.tryStands)
	mux.HandleFunc("POST "+tryPrefix+"api/time", service.tryTime)
	mux.HandleFunc("GET "+tryPrefix+"api/sent", service.trySent)
	mux.HandleFunc("GET "+tryPrefix+"api/sent/{id}", service.trySentOne)
	mux.HandleFunc("GET "+tryPrefix+"api/runs", service.tryRuns)
}

// tries says whether a request is of the administrator of a server apps are
// tried on; it answers the refusal itself.
func (service *Service) triesHere(response http.ResponseWriter, request *http.Request) (account.Identity, bool) {
	if tryapps.Here() == nil {
		http.NotFound(response, request)
		return account.Identity{}, false
	}
	return service.administratorThemself(response, request)
}

// tryClock says how the apps' clock stands, to every page the mark is on.
func tryClock(response http.ResponseWriter, request *http.Request) {
	here := tryapps.Here()
	if here == nil {
		http.NotFound(response, request)
		return
	}
	answer(response, clockSaid(here))
}

// markScript draws the mark every page of such a server has (internal/app).
//
//go:embed try_mark.js
var markScript []byte

func tryMark(response http.ResponseWriter, _ *http.Request) {
	response.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	response.Header().Set("Cache-Control", "no-cache")
	_, _ = response.Write(markScript)
}

func clockSaid(here *tryapps.Server) map[string]any {
	return map[string]any{"now": here.Now().Format(time.RFC3339), "aheadMs": here.Ahead().Milliseconds()}
}

// tryStands answers how the tries stand: the clock, the apps, what ran after
// one (?after=<n>), and what waits.
func (service *Service) tryStands(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.triesHere(response, request)
	if !ok {
		return
	}
	language := service.language(request.Context(), identity.UserID)
	apps := []map[string]any{}
	for _, app := range service.installedApps() {
		apps = append(apps, map[string]any{"slug": app.manifest.Slug, "name": app.manifest.NameIn(language), "version": app.manifest.Version,
			"runs": app.runs(), "byAddress": service.opensByAddress(request.Context(), app), "takesGuests": app.manifest.Guests != nil})
	}
	said := clockSaid(tryapps.Here())
	waits, err := service.tryWaits(request.Context(), mostWaitsSaid)
	if err != nil {
		refuse(response, http.StatusInternalServerError, "tries_unread", err.Error())
		return
	}
	runs, last := service.tries.since(wholeNumber(request.URL.Query().Get("after")))
	said["apps"], said["waits"], said["ran"], said["last"] = apps, waits, runs, last
	answer(response, said)
}

// tryRuns answers the runs after one: ?after=<n>, ?app=<slug>.
func (service *Service) tryRuns(response http.ResponseWriter, request *http.Request) {
	if _, ok := service.triesHere(response, request); !ok {
		return
	}
	runs, last := service.tries.since(wholeNumber(request.URL.Query().Get("after")))
	if app := request.URL.Query().Get("app"); app != "" {
		runs = slices.DeleteFunc(runs, func(each triedRun) bool { return each.App != app })
	}
	answer(response, map[string]any{"runs": runs, "last": last})
}

// calledOf is what an account is called, "" for one that isn't there.
func (service *Service) calledOf(ctx context.Context, userID string) string {
	if userID == "" || strings.HasPrefix(userID, "guest:") || service.checks.Accounts == nil {
		return ""
	}
	found, err := service.checks.Accounts(ctx, account.AccountsWanted{IDs: []string{userID}, Most: 1})
	if err != nil || len(found) != 1 {
		return ""
	}
	return found[0].Name
}
