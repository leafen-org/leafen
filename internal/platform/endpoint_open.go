package platform

import (
	"context"
	"database/sql"
	"net"
	"net/http"
	"slices"
	"strings"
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

// endpointGate counts every app's endpoint requests.
var endpointGate = outbound.NewGate()

// endpointOpened says whether an administrator opened an app's public endpoint.
func (service *Service) endpointOpened(ctx context.Context, appID, key string) (bool, error) {
	opened := 0
	err := service.db.QueryRowContext(ctx, `SELECT count(*) FROM endpoint_open WHERE app_id = ? AND endpoint = ?`, appID, key).Scan(&opened)
	return opened > 0, err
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
	limits := outbound.GateLimits{PerMinute: endpointPersonPerMinute, Concurrent: endpointConcurrent}
	if public {
		limits.PerMinute, limits.PlacePerMinute = endpointPublicPerMinute, endpointPublicPerMinute*caller.PlaceTimes
	}
	ticket = new(uint64)
	release, status = endpointGate.AdmitPlaced(appID, caller.Own, caller.Place, limits, appNow(), ticket)
	for deadline := time.Now().Add(endpointGateWait); status == http.StatusServiceUnavailable && time.Now().Before(deadline); {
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
		return nil, ticket, status, "The app is busy; try again in a moment."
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
	if !held || !slices.ContainsFunc(app.manifest.Endpoints, func(each endpointPart) bool { return each.Key == parts[1] && each.Public }) {
		return false
	}
	opened, err := service.endpointOpened(request.Context(), app.manifest.ID, parts[1])
	return err == nil && opened
}

// adminEndpoints opens or shuts one of an app's public endpoints: {"app", "endpoint", "open"}.
func (service *Service) adminEndpoints(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administratorThemself(response, request)
	if !ok {
		return
	}
	asked := struct {
		App      string `json:"app"`
		Endpoint string `json:"endpoint"`
		Open     bool   `json:"open"`
	}{}
	if err := readJSON(request, &asked); err != nil {
		refuse(response, http.StatusBadRequest, "endpoint_invalid", `This takes {"app": "app:<slug>", "endpoint": "<key>", "open": true}.`)
		return
	}
	slug, ok := appSlug(asked.App)
	app, held := service.app(slug)
	if !ok || !held || !slices.ContainsFunc(app.manifest.Endpoints, func(each endpointPart) bool { return each.Key == asked.Endpoint && each.Public }) {
		refuse(response, http.StatusNotFound, "endpoint_not_found", "No such public endpoint of an installed app.")
		return
	}
	was, err := service.endpointOpened(request.Context(), app.manifest.ID, asked.Endpoint)
	if asked.Open {
		_, err = service.db.ExecContext(request.Context(), `INSERT INTO endpoint_open (app_id, endpoint, opened_by, opened_at) VALUES (?, ?, ?, ?)
			ON CONFLICT (app_id, endpoint) DO NOTHING`, app.manifest.ID, asked.Endpoint, identity.UserID, stamp(appNow()))
	} else {
		_, err = service.db.ExecContext(request.Context(), `DELETE FROM endpoint_open WHERE app_id = ? AND endpoint = ?`, app.manifest.ID, asked.Endpoint)
	}
	if err != nil {
		refuse(response, http.StatusInternalServerError, "endpoint_unsaved", "It wasn't saved.")
		return
	}
	service.notedEndpoint(request.Context(), identity.UserID, app, asked.Endpoint, was, asked.Open)
	answer(response, map[string]any{"ok": true, "open": asked.Open})
}

// dropEndpoints forgets which of an app's endpoints were open, as it is removed.
func dropEndpoints(ctx context.Context, tx *sql.Tx, appID string) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM endpoint_open WHERE app_id = ?`, appID)
	return err
}
