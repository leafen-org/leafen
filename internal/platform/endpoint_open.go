package platform

import (
	"context"
	"database/sql"
	"errors"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/outbound"
)

// A public endpoint (the manifest's endpoints[].public), as a page plugin's:
// shut — a person's like any other, logged in with an app password — until
// an administrator opens it in Server admin › Apps, and then it answers
// anyone with no login. The request's Authorization goes to the action,
// which signs its callers in itself (a password manager's clients, a
// calendar shared by link), and the run is the app's own, with no person:
// it reaches no one's data as theirs. Its callers are counted as the
// server counts anyone's at an endpoint open to anyone
// (account.Checks.PublicCaller): each up to so many requests a minute, and
// all of one place's together up to the times as many that rule names.

const (
	// A public endpoint answers whoever comes, each caller up to so many
	// requests a minute (a page plugin's public endpoint's number).
	endpointPublicPerMinute = 600
	// A person's programs ask far more than a person does — Finder sends
	// some twenty requests for each small file it copies — so a person's
	// endpoint has no minute's number a copy reaches; what keeps one
	// person's programs from crowding out the others' is half the app's
	// requests at once (outbound.Gate).
	endpointPersonPerMinute = 60000
	endpointConcurrent      = 4
	// A browser opens several requests at once; one waits this long for
	// another to finish before the endpoint says it is busy.
	endpointGateWait = 10 * time.Second
)

// endpointBusy is what whoever finds no turn at an endpoint is told.
const endpointBusy = "The app is busy; try again in a moment."

// endpointGate counts every app's endpoint requests.
var endpointGate = outbound.NewGate()

// endpointStanding says whether an administrator opened an app's public
// endpoint, and the short address they gave it, "" for none (endpoint_short.go).
func (service *Service) endpointStanding(ctx context.Context, appID, key string) (opened bool, short string, err error) {
	err = service.db.QueryRowContext(ctx, `SELECT short FROM endpoint_open WHERE app_id = ? AND endpoint = ?`, appID, key).Scan(&short)
	if errors.Is(err, sql.ErrNoRows) {
		return false, "", nil
	}
	return err == nil, short, err
}

// endpointsOpened are the keys of an app's endpoints an administrator opened.
func (service *Service) endpointsOpened(ctx context.Context, appID string) (map[string]bool, error) {
	rows, err := service.db.QueryContext(ctx, `SELECT endpoint FROM endpoint_open WHERE app_id = ?`, appID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	opened := map[string]bool{}
	for rows.Next() {
		key := ""
		if err := rows.Scan(&key); err != nil {
			return nil, err
		}
		opened[key] = true
	}
	return opened, rows.Err()
}

// gateCaller is who a request counts as at the gate: the person, or for a
// public endpoint's request with no person, its caller (publicCaller).
func (service *Service) gateCaller(request *http.Request, person string) account.Caller {
	if person != "" {
		return account.Caller{Own: person}
	}
	return service.publicCaller(request)
}

// publicCaller is whom a request no person makes counts as, by the server's
// one rule for anyone (account.Checks.PublicCaller) — or, with none handed
// in, by its connection's address alone.
func (service *Service) publicCaller(request *http.Request) account.Caller {
	if service.checks.PublicCaller != nil {
		return service.checks.PublicCaller(request)
	}
	host, _, err := net.SplitHostPort(request.RemoteAddr)
	if err != nil {
		host = request.RemoteAddr
	}
	return account.Caller{Own: "address:" + host}
}

// enterEndpoint waits a moment for the request's turn at the gate: release
// once it is done, or the status and words refusing it.
func enterEndpoint(request *http.Request, appID string, caller account.Caller, public bool) (release func(), ticket *uint64, status int, said string) {
	limits := outbound.GateLimits{PerMinute: endpointPersonPerMinute, Concurrent: endpointConcurrent, Wait: endpointGateWait}
	if public {
		limits.PerMinute, limits.PlacePerMinute = endpointPublicPerMinute, endpointPublicPerMinute*caller.PlaceTimes
	}
	ticket = new(uint64)
	release, status = endpointGate.AdmitPlaced(appID, caller.Own, caller.Place, limits, appNow(), ticket)
	for deadline := time.Now().Add(endpointGateWait); status == http.StatusServiceUnavailable && *ticket != 0 && time.Now().Before(deadline); {
		select {
		case <-request.Context().Done():
			return nil, ticket, http.StatusServiceUnavailable, "The request ended."
		case <-time.After(20 * time.Millisecond):
		}
		release, status = endpointGate.AdmitPlaced(appID, caller.Own, caller.Place, limits, appNow(), ticket)
	}
	switch status {
	case http.StatusTooManyRequests:
		return nil, ticket, status, "Too many requests to the app this minute; try again shortly."
	case http.StatusServiceUnavailable:
		return nil, ticket, status, endpointBusy
	}
	return release, ticket, 0, ""
}

// OpenToAnyone says a request is to an app's public endpoint an
// administrator opened, which answers anyone itself: the server asks no app
// password there, and lets a page's preflight reach it.
func (service *Service) OpenToAnyone(request *http.Request) bool {
	rest, under := strings.CutPrefix(request.URL.Path, EndpointsPrefix)
	parts := strings.SplitN(rest, "/", 3)
	if !under || len(parts) < 2 {
		return false
	}
	app, held := service.app(parts[0])
	if !held || !app.manifest.publicEndpoint(parts[1]) {
		return false
	}
	opened, _, err := service.endpointStanding(request.Context(), app.manifest.ID, parts[1])
	return err == nil && opened
}

// adminEndpoints opens or shuts one of an app's public endpoints: {"app",
// "endpoint", "open"}, and "short" its short address, "" for none and left out
// for the one it has, or had as it was shut (shortBefore).
func (service *Service) adminEndpoints(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administratorThemself(response, request)
	if !ok {
		return
	}
	asked := struct {
		App      string  `json:"app"`
		Endpoint string  `json:"endpoint"`
		Open     bool    `json:"open"`
		Short    *string `json:"short"`
	}{}
	if err := readJSON(request, &asked); err != nil {
		refuse(response, http.StatusBadRequest, "endpoint_invalid", `This takes {"app": "app:<slug>", "endpoint": "<key>", "open": true}, and "short": "<name>" for a short address.`)
		return
	}
	slug, ok := appSlug(asked.App)
	app, held := service.app(slug)
	endpoint, declared := endpointPart{}, false
	if ok && held {
		endpoint, declared = app.manifest.endpointCalled(endpointKind + asked.Endpoint)
	}
	if !declared || !endpoint.Public {
		refuse(response, http.StatusNotFound, "endpoint_not_found", "No such public endpoint of an installed app.")
		return
	}
	// Two administrators giving one name at once: the second is told it is taken.
	service.endpointDoor.Lock()
	defer service.endpointDoor.Unlock()
	opened, had, err := service.endpointStanding(request.Context(), app.manifest.ID, endpoint.Key)
	short := ""
	if err == nil && asked.Open {
		if short = had; !opened && asked.Short == nil {
			short, err = service.shortBefore(request.Context(), app, endpoint.Key)
		} else if asked.Short != nil {
			short = readShort(*asked.Short)
		}
		refused := ""
		if short != "" && short != had {
			refused, err = service.shortRefused(request.Context(), app, endpoint.Key, short)
		}
		if refused != "" {
			refuse(response, http.StatusConflict, refused, shortSaid[refused])
			return
		}
	}
	if err == nil {
		err = service.setEndpoint(request.Context(), app, endpoint, asked.Open, short, identity.UserID)
	}
	if err != nil {
		refuse(response, http.StatusInternalServerError, "endpoint_unsaved", "It wasn't saved.")
		return
	}
	answer(response, map[string]any{"ok": true, "open": asked.Open, "short": short})
}

// setEndpoint opens one of an app's public endpoints to anyone, with its short
// address, "" for none, or shuts it, as the administrator says, and answers
// whoever asked for it once it is open. endpointDoor is held by who calls it.
func (service *Service) setEndpoint(ctx context.Context, app *installed, endpoint endpointPart, open bool, short, by string) error {
	was, had, err := service.endpointStanding(ctx, app.manifest.ID, endpoint.Key)
	switch {
	case err != nil:
	case open:
		err = service.openEndpoint(ctx, app, endpoint.Key, short, by)
	default:
		err = service.closeEndpoint(ctx, app.manifest.ID, endpoint.Key, by)
	}
	if err != nil {
		return err
	}
	service.notedEndpoint(ctx, by, app, endpoint.Key, was, open)
	service.notedEndpointShort(ctx, by, app, endpoint.Key, had, short)
	if open {
		service.doorsAnswered(context.WithoutCancel(ctx), app, by)
	}
	return nil
}

// endpointKind starts the name of one of an app's endpoints among the parts it
// is told of (can, explain): "endpoints.tv". A public one works once an
// administrator opens it to anyone. "endpoints" is the part of the manifest,
// which works however many of them are shut.
const endpointKind = "endpoints."

// partCalled is a part of a manifest an app is told of by its name: a door, or one of its endpoints.
func partCalled(name string) (door, bool) {
	if !strings.HasPrefix(name, endpointKind) {
		return doorNamed(name)
	}
	return endpointDoor(name, nil), true
}

// readsOpened reads which of an app's public endpoints an administrator opened, by their keys.
type readsOpened func() (map[string]bool, error)

// openedOnce reads them for an app, and only once however many ask.
func (service *Service) openedOnce(ctx context.Context, app *installed) readsOpened {
	return sync.OnceValues(func() (map[string]bool, error) { return service.endpointsOpened(ctx, app.manifest.ID) })
}

// endpointDoor is one of an app's endpoints as a part it is told of; read is
// what it goes by, nil to read it itself.
func endpointDoor(name string, read readsOpened) door {
	return door{name: name, built: true,
		has: func(manifest Manifest) bool {
			_, declared := manifest.endpointCalled(name)
			return declared
		},
		given: func(ctx context.Context, service *Service, app *installed) (awaiting, error) {
			endpoint, _ := app.manifest.endpointCalled(name)
			if read == nil {
				return endpointsShut(service.openedOnce(ctx, app), endpoint)
			}
			return endpointsShut(read, endpoint)
		}}
}

// endpointDoors are all of an app's endpoints as parts it is told of, which of
// them are open read once for them all: every run is told of them as it starts.
func (service *Service) endpointDoors(ctx context.Context, app *installed) []door {
	named, read := []door{}, service.openedOnce(ctx, app)
	for _, each := range app.whole.Endpoints {
		named = append(named, endpointDoor(endpointKind+each.Key, read))
	}
	return named
}

// endpointCalled is an endpoint of a manifest by its name among the parts.
func (manifest Manifest) endpointCalled(name string) (endpointPart, bool) {
	key, one := strings.CutPrefix(name, endpointKind)
	at := slices.IndexFunc(manifest.Endpoints, func(each endpointPart) bool { return one && each.Key == key })
	if at < 0 {
		return endpointPart{}, false
	}
	return manifest.Endpoints[at], true
}

// endpointsGiven is what an app's endpoints wait for: each public one, to be
// opened. A program with an app password reaches them before that, so none
// shuts the part (goesOn).
func endpointsGiven(ctx context.Context, service *Service, app *installed) (awaiting, error) {
	return endpointsShut(service.openedOnce(ctx, app), app.manifest.Endpoints...)
}

// endpointsShut are the public ones of some of an app's endpoints that no administrator opened.
func endpointsShut(read readsOpened, endpoints ...endpointPart) (awaiting, error) {
	waits := awaiting{shut: true}
	if !slices.ContainsFunc(endpoints, func(each endpointPart) bool { return each.Public }) {
		return waits, nil
	}
	opened, err := read()
	for _, each := range endpoints {
		if err == nil && each.Public && !opened[each.Key] {
			waits.add(givesEndpoint, each.Key, each.Name)
		}
	}
	return waits, err
}

// dropEndpoints forgets which of an app's endpoints were open, and which were shut, as it is removed.
func dropEndpoints(ctx context.Context, tx *sql.Tx, appID string) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM endpoint_open WHERE app_id = ?`, appID)
	if err == nil {
		_, err = tx.ExecContext(ctx, `DELETE FROM platform_settings WHERE substr(key, 1, length(?1)) = ?1`, shutSetting(appID, ""))
	}
	return err
}
