package platform

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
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

const relayTakes = `It takes {"method", "url", "headers", "body", "bodyBase64"}, with "saveTo" and "bodyFile" for files of the app's, or several without as {"all": […]}.`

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
		if err := json.Unmarshal(payload, &asked); err != nil || asked.All != nil && (asked.URL != "" || asked.any()) {
			return nil, saysNo(reasonRequest, "%v: %s", errRelayDenied, relayTakes)
		}
		reach, err := service.reachOut(ctx, run, filler, reads)
		if err != nil {
			return nil, err
		}
		if asked.All == nil && asked.any() {
			return reach.sendWithFile(ctx, asked.relayOne)
		}
		if asked.All == nil {
			response, err := reach.send(ctx, asked.Request)
			if err != nil {
				return nil, relayNo(err)
			}
			return json.Marshal(response)
		}
		if len(*asked.All) > relayTogether {
			return nil, saysNo(reasonSize, "One call asks for at most %d addresses.", relayTogether)
		}
		together := make([]outbound.Request, 0, len(*asked.All))
		for _, each := range *asked.All {
			if each.any() {
				return nil, saysNo(reasonRequest, "A call that carries a file (saveTo, bodyFile) goes by itself, not among several.")
			}
			together = append(together, each.Request)
		}
		return json.Marshal(map[string]any{"all": reach.sendAll(ctx, together)})
	}
}

// sendAll sends several requests side by side: each one's answer, or its no, in its place.
func (reach *reachOut) sendAll(ctx context.Context, asked []outbound.Request) []any {
	answers, places := make([]any, len(asked)), make(chan struct{}, relaySideBySide)
	together, under := atomic.Int64{}, sync.WaitGroup{}
	for index, request := range asked {
		under.Go(func() {
			answers[index] = saysNo(reasonFailed, "%v", errRelayFailed)
			defer guardedExit("a call of several through the relay")
			places <- struct{}{}
			defer func() { <-places }()
			response, err := reach.send(ctx, request)
			switch {
			case err != nil:
				answers[index] = relayNo(err)
			case together.Add(int64(len(response.Body))) > relayAnswers:
				answers[index] = saysNo(reasonSize, "The answers come to more than %d bytes together: ask for this one by itself.", relayAnswers)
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
	reach := &reachOut{service: service, run: run, reads: reads, settings: settings, declared: relayedAt(network.Relay, settings)}
	reach.call = outbound.Call{
		// What a guest's run reaches is named as the manifest writes it, a setting by its name.
		Entries: relayedAt(run.reached(network.Relay), settings), Errors: relayErrors, Secrets: secrets,
		// One at a time: calls side by side with a login that ran out renew it once.
		SignIn: func(ctx context.Context, key string) (string, error) {
			signing.Lock()
			defer signing.Unlock()
			return signIn(ctx, key)
		},
		Admit: func() (func(), bool) { return relayLimits.Admit(app.manifest.ID, person.UserID, appNow()) },
		// The web is for people and the app itself: what someone with no account sets going reads none of it.
		Web:   network.Web && run.kind() != runOfGuest,
		Owner: outsideOwner(app.manifest.ID), Closed: service.waysOut(ctx),
		Leaving: service.leaving(ctx, run),
		// A person's credentials go only where an entry names them, in a run for them.
		Mentions: outbound.Mentions, Credential: filler.Fill, Credentials: filler.Values,
	}
	return reach, nil
}

// send makes one request, and keeps the record of it.
func (reach *reachOut) send(ctx context.Context, request outbound.Request) (outbound.Response, error) {
	app := reach.run.app
	if reach.reads && !outbound.Reads(request.Method) {
		return outbound.Response{}, saysNo(reasonChanges, "%v: the manifest says this action only reads (reads): it sends %s alone",
			errRelayDenied, strings.Join(outbound.ReadingMethods, ", "))
	}
	address, err := reach.settled(request.URL)
	if err != nil {
		return outbound.Response{}, err
	}
	request.URL = address
	shut := error(nil)
	if at, err := url.Parse(address); err == nil {
		if _, reached := outbound.EntryFor(reach.call.Entries, at); !reached {
			_, declared := outbound.EntryFor(reach.declared, at)
			if reach.run.kind() == runOfGuest && (declared || partOf(app.manifest.Network).Web) {
				return outbound.Response{}, saysNo(reasonGuests, "What someone with no account sets going reaches only the addresses named beside it (reaches).")
			}
			shut = reach.keptShut(at, request.Method)
		}
	}
	response, record, err := outbound.Do(ctx, reach.call, request)
	if shut != nil && errors.Is(err, errRelayDenied) {
		err = shut
	}
	if errors.Is(err, errLeavingRefused) {
		record.Outcome = "dlp"
	}
	reach.service.recordRelay(context.WithoutCancel(ctx), app.manifest.ID, reach.run.person, record)
	return response, err
}

// keptShut is the no of an address the manifest asks for by a part the
// administrator keeps closed, nil for one it doesn't ask for.
func (reach *reachOut) keptShut(at *url.URL, method string) error {
	app := reach.run.app
	if _, asked := outbound.EntryFor(relayedAt(partOf(app.whole.Network).Relay, reach.settings), at); asked {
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
// administrator gives where it is given.
func relayedAt(relays []relayEntry, settings map[string]string) []outbound.Entry {
	at := []relayEntry{}
	for _, entry := range relays {
		if key, named := outbound.SettingName(entry.URL); named {
			if entry.URL = settings[key]; entry.URL == "" {
				continue
			}
		}
		at = append(at, entry)
	}
	return relayedTo(at)
}

// relayNo is a call's no as its worker is told it, by its name.
func relayNo(err error) *hostNo {
	no, refused := (*hostNo)(nil), (*outbound.Refused)(nil)
	switch {
	case errors.As(err, &no):
		return no
	case errors.Is(err, errRelayLimited):
		return &hostNo{Message: err.Error(), Reason: reasonTooMany, RetryAfter: 60}
	case errors.As(err, &refused):
		return &hostNo{Message: err.Error(), Reason: refused.Why}
	case errors.Is(err, errRelayDenied):
		return &hostNo{Message: err.Error(), Reason: reasonNotDeclared}
	}
	return &hostNo{Message: err.Error(), Reason: reasonFailed}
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
		return errors.Join(saysNo(reasonNotApproved, "%v.", errLeavingRefused), errLeavingRefused)
	}
	return nil
}
