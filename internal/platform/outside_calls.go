package platform

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/appengine"
	"leafen.org/leafen/internal/outbound"
)

// leafen_relay: an app's worker reaches one address, or several at once
// ({"all": […]}), each under an entry of the manifest's network.relay or, for
// an app that reads the web (network.web), anywhere public. Every one of them
// is judged, counted and recorded by itself, and one that is refused or
// fails says so in its own place, the others' answers beside it.

const (
	// relayTogether is the most addresses one call asks for, relaySideBySide
	// how many of them are under way at once — half of what the app may have —,
	// and relayAnswers the most their answers come to together: a run holds
	// them all in its memory.
	relayTogether   = 20
	relaySideBySide = relayConcurrent / 2
	relayAnswers    = outbound.MaxResponseBytes
)

const relayTakes = `It takes {"method", "url", "headers", "body", "bodyBase64", "timeoutSeconds", "redirects", "people"}, with "saveTo" and "bodyFile" for files of the app's or "port" for whether a port is open, or several without files as {"all": […]}.`

// reachOut is what the calls of one run go by.
type reachOut struct {
	service *Service
	run     performance
	reads   bool
	call    outbound.Call
	// settings are the addresses the administrator gave, by their key, and
	// declared every entry of the app's, whoever set the run going.
	settings map[string]string
	declared []outbound.Entry
}

// relayer is leafen_relay for a run, its answers masked. An action that only
// reads (reads) sends only what changes nothing there either (outbound.Reads).
func (service *Service) relayer(run performance, filler *outbound.Credentials, reads bool) appengine.HostFunc {
	return func(ctx context.Context, payload []byte) ([]byte, error) {
		asked := struct {
			relayOne
			All *[]relayOne `json:"all"`
		}{}
		if err := json.Unmarshal(payload, &asked); err != nil || asked.All != nil && (asked.URL != "" || asked.Port || asked.any()) {
			return nil, saysNo(reasonRequest, "%v: %s", errRelayDenied, relayTakes)
		}
		if err := service.goesOut(ctx, run); err != nil {
			return nil, err
		}
		if !asked.any() {
			var done context.CancelFunc
			ctx, done = appengine.Waiting(ctx)
			defer done()
		}
		reach, err := service.reachOut(ctx, run, filler, reads)
		if err != nil {
			return nil, err
		}
		if asked.All == nil && asked.Port {
			said, err := reach.lookAtPort(ctx, asked.relayOne)
			if err != nil {
				return nil, relayNo(err, "")
			}
			return json.Marshal(said)
		}
		if asked.All == nil && asked.any() {
			return reach.sendWithFile(ctx, asked.relayOne)
		}
		if asked.All == nil {
			response, err := reach.send(ctx, asked.Request)
			if err != nil {
				return nil, relayNo(err, response.URL)
			}
			return json.Marshal(response)
		}
		if len(*asked.All) > relayTogether {
			return nil, saysNo(reasonSize, "One call asks for at most %d addresses.", relayTogether)
		}
		if slices.ContainsFunc(*asked.All, func(each relayOne) bool { return each.any() }) {
			return nil, saysNo(reasonRequest, "A call that carries a file (saveTo, bodyFile) goes by itself, not among several.")
		}
		return json.Marshal(map[string]any{"all": reach.sendAll(ctx, *asked.All)})
	}
}

// sendAll sends several requests side by side: each one's answer, or its no, in its place.
func (reach *reachOut) sendAll(ctx context.Context, asked []relayOne) []any {
	answers, places := make([]any, len(asked)), make(chan struct{}, relaySideBySide)
	together, under := atomic.Int64{}, sync.WaitGroup{}
	for index, request := range asked {
		under.Go(func() {
			answers[index] = saysNo(reasonFailed, "%v", errRelayFailed)
			defer guardedExit("a call of several through the relay")
			places <- struct{}{}
			defer func() { <-places }()
			if request.Port {
				if said, err := reach.lookAtPort(ctx, request); err != nil {
					answers[index] = relayNo(err, "")
				} else {
					answers[index] = said
				}
				return
			}
			response, err := reach.send(ctx, request.Request)
			switch {
			case err != nil:
				answers[index] = cutShort(ctx, "leafen_relay", relayNo(err, response.URL))
			case together.Add(int64(len(response.Body))) > relayAnswers:
				no := saysNo(reasonSize, "The answers come to more than %d bytes together: ask for this one by itself.", relayAnswers)
				no.URL = response.URL
				answers[index] = no
			default:
				answers[index] = response
			}
		})
	}
	under.Wait()
	return answers
}

// reachOut is what a run's calls go by: the entries it may reach, at the
// addresses the administrator gave where one names them.
func (service *Service) reachOut(ctx context.Context, run performance, filler *outbound.Credentials, reads bool) (*reachOut, error) {
	app, person := run.app, run.person
	secrets, err := service.secretValues(ctx, app.manifest.ID)
	if err != nil {
		return nil, saysNo(reasonFailed, "%v: the app's secrets couldn't be read", errRelayFailed)
	}
	settings, err := service.settingValues(ctx, app.manifest.ID)
	if err != nil {
		return nil, saysNo(reasonFailed, "%v: the app's addresses couldn't be read", errRelayFailed)
	}
	network, signIn, signing := partOf(app.manifest.Network), service.signIn(app, person), &sync.Mutex{}
	reach := &reachOut{service: service, run: run, reads: reads, settings: settings, declared: app.manifest.relayedAt(network.Relay, settings)}
	reach.call = outbound.Call{
		// What a guest's run reaches is named as the manifest writes it, a setting by its name.
		Entries: app.manifest.relayedAt(run.reached(network.Relay), settings), Errors: relayErrors, Secrets: secrets,
		// One at a time: calls side by side with a login that ran out renew it once.
		SignIn: func(ctx context.Context, key string) (string, error) {
			signing.Lock()
			defer signing.Unlock()
			return signIn(ctx, key)
		},
		Admit: func() (func(), bool) { return relayLimits.Admit(app.manifest.ID, person.UserID, appNow()) },
		// The web is for people and the app itself: what someone with no account sets going reads none of it.
		Web: network.Web && run.kind() != runOfGuest, WebHTTP: network.readsHTTP() && run.kind() != runOfGuest,
		Agent: app.agent(), Owner: outsideOwner(app.manifest.ID), Logins: app.whole.loginsKept(),
		Leaving: service.leaving(ctx, run), People: service.emailsFor(run),
		// A person's credentials go only where an entry names them, in a run for them.
		Mentions: outbound.Mentions, Credential: filler.Fill, Credentials: filler.Values,
	}
	reach.call.Closed = reach.outNow(ctx)
	return reach, nil
}

// send makes one request, and keeps the record of it.
func (reach *reachOut) send(ctx context.Context, request outbound.Request) (outbound.Response, error) {
	app := reach.run.app
	if reach.reads && !outbound.Reads(request.Method) {
		return outbound.Response{}, saysNo(reasonChanges, "%v: the manifest says this action only reads (reads): it sends %s alone",
			errRelayDenied, strings.Join(outbound.ReadingMethods, ", "))
	}
	if len(request.People) > 0 {
		if err := reach.service.doorOpen(ctx, app, emailsDoor); err != nil {
			return outbound.Response{}, err
		}
	}
	call, shut := reach.call, error(nil)
	address, entry, listed, err := reach.atLine(request.URL)
	if !listed {
		address, err = reach.settled(request.URL)
	}
	if err != nil {
		return outbound.Response{}, err
	}
	request.URL = address
	if listed {
		// It goes to that very address, and by nothing else the app may do.
		call.Entries, call.Web = []outbound.Entry{entry}, false
	} else if at, err := url.Parse(address); err == nil {
		if _, reached := outbound.EntryFor(reach.call.Entries, at); !reached {
			_, declared := outbound.EntryFor(reach.declared, at)
			if reach.run.kind() == runOfGuest && (declared || partOf(app.manifest.Network).Web) {
				return outbound.Response{}, saysNo(reasonGuests, "What someone with no account sets going reaches only the addresses named beside it (reaches).")
			}
			shut = app.keptShutAt(at, request.Method, reach.settings)
		}
	}
	response, record, err := outbound.Do(ctx, call, request)
	if refused := (*outbound.Refused)(nil); shut == nil && errors.As(err, &refused) && refused.Cause == outbound.CauseHTTP && !call.WebHTTP && call.Web {
		// Asked for, or sent on to, by http, which the administrator keeps closed.
		shut = app.keptShut("network.webHttp")
	}
	if shut != nil && errors.Is(err, errRelayDenied) {
		err = shut
	}
	if errors.Is(err, errLeavingRefused) {
		record.Outcome = "dlp"
	}
	reach.service.recordRelay(context.WithoutCancel(ctx), app.manifest.ID, reach.run.person, record)
	return response, err
}

// keptShutAt is the no of an address the manifest asks for by a part the
// administrator keeps closed, nil for one it doesn't ask for.
func (app *installed) keptShutAt(at *url.URL, method string, settings map[string]string) error {
	if _, asked := outbound.EntryFor(app.whole.relayedAt(partOf(app.whole.Network).Relay, settings), at); asked {
		if no := app.keptShut("network.relay"); no != nil {
			return no
		}
	}
	if method = strings.ToUpper(method); method == "" || method == http.MethodGet || method == http.MethodHead {
		return app.keptShut("network.web")
	}
	return nil
}

// settled is an address with the one the administrator gave in place of the
// {{setting:KEY}} it starts with, as a manifest names it.
func (reach *reachOut) settled(address string) (string, error) {
	named, rest, _ := strings.Cut(address, "}}")
	key, ok := outbound.SettingName(named + "}}")
	if !ok {
		return address, nil
	}
	setting := reach.run.app.manifest.setting(key)
	given := reach.settings[key]
	switch {
	case setting.Type != settingURL:
		return "", saysNo(reasonNotDeclared, "The manifest declares no address %q for the administrator to give (settings).", key)
	case given == "":
		return "", saysNo(reasonNotSet, "The administrator hasn't set the app's %q yet (Server admin › Apps › the app's outside connections).", setting.Name["en"])
	case rest != "" && !strings.HasPrefix(rest, "/") && !strings.HasPrefix(rest, "?"):
		return "", saysNo(reasonRequest, "What follows {{setting:%s}} starts with a slash.", key)
	}
	return strings.TrimSuffix(given, "/") + rest, nil
}

// relayedAt are relay entries as the relay reads them, one at an address the
// administrator gives where it is given, with the certificate to trust there.
func (manifest Manifest) relayedAt(relays []relayEntry, settings map[string]string) []outbound.Entry {
	at, emails := []outbound.Entry{}, partOf(manifest.Network).Emails
	for _, entry := range relays {
		takesEmails := slices.Contains(emails, entry.URL)
		key, named := outbound.SettingName(entry.URL)
		if named {
			entry.URL = settings[key]
		}
		if entry.URL == "" || named && manifest.setting(key).Type == settingAddresses {
			// The addresses of a list are called by their numbers alone (atLine).
			continue
		}
		for _, each := range relayedTo([]relayEntry{entry}) {
			if named {
				each.Setting, each.Trust = key, manifest.trusted(key, settings)
			}
			each.Emails = takesEmails
			at = append(at, each)
		}
	}
	return at
}

// relayNo is a call's no as its worker is told it, by its name, with the last
// address the call was at, "" for one that went to none.
func relayNo(err error, at string) *hostNo {
	no, refused := (*hostNo)(nil), (*outbound.Refused)(nil)
	switch {
	case errors.As(err, &no):
		told := *no
		told.URL = at
		return &told
	case errors.Is(err, errRelayLimited):
		return &hostNo{Message: err.Error(), Reason: reasonTooMany, RetryAfter: 60, URL: at}
	case errors.As(err, &refused):
		return &hostNo{Message: err.Error(), Reason: refused.Why, Cause: refused.Cause, URL: at}
	case errors.Is(err, errRelayDenied):
		return &hostNo{Message: err.Error(), Reason: reasonNotDeclared, URL: at}
	}
	return &hostNo{Message: err.Error(), Reason: reasonFailed, URL: at}
}

// errLeavingRefused is what an organization's data rules keep from leaving.
var errLeavingRefused = errors.New("the organization's data rules keep this from leaving Leafen")

// leaving holds what goes out to the data rules of the organizations it may
// be from: the person's the run is for, or for the app's own run every one.
func (service *Service) leaving(ctx context.Context, run performance) func(*url.URL, map[string]string, string, []byte) error {
	if service.checks.MayLeave == nil {
		return nil
	}
	return func(target *url.URL, headers map[string]string, contentType string, body []byte) error {
		return service.mayLeave(ctx, run.person.UserID, account.Leaving{To: target, Headers: headers, ContentType: contentType, Body: body})
	}
}

// mayLeave is why an organization's data rules keep something from leaving
// Leafen, nil where none does: every way out of an app's asks it — a call, a
// page opened, a mail.
func (service *Service) mayLeave(ctx context.Context, userID string, what account.Leaving) error {
	if service.checks.MayLeave == nil {
		return nil
	}
	if strings.HasPrefix(userID, "guest:") {
		userID = ""
	}
	may, err := service.checks.MayLeave(ctx, userID, what)
	switch {
	case err != nil:
		return saysNo(reasonFailed, "The organization's data rules couldn't be read, so nothing was sent.")
	case !may:
		return errors.Join(saysNo(reasonNotApproved, "%v.", errLeavingRefused).by(causeDataRules), errLeavingRefused)
	}
	return nil
}
