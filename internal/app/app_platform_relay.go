package app

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/outbound"
)

// The relay (docs/app-platform.md 7, T3·T5): an app reaches an outside
// address through Leafen when the address needs a secret, is on the
// private network, or the server allows nothing else. It keeps the one
// boundary the app platform's apps keep too (internal/outbound): the
// address must fall under one of the app's approved relay entries — same
// scheme, host and port, a path under the entry's — and so must every
// redirect; each connection is checked by the address it actually reaches,
// public only unless the entry was approved for the private network, which
// still never reaches loopback, link-local or metadata addresses or
// Leafen's own port. Secrets go only into headers by name, never into the
// address or body, and are masked if they come back. A page plugin's own
// part stays here: its entries from its manifest, its secrets, outside
// sign-ins and the person's credentials it fills, the organization's data
// rules on what leaves, its limits and its record.

var (
	errAppRelayDenied  = errors.New(errorCodeAppRelayDenied)
	errAppRelayFailed  = errors.New(errorCodeAppRelayFailed)
	errAppRelayLimited = errors.New(errorCodeAppRelayLimited)

	appRelayErrors  = outbound.Errors{Denied: errAppRelayDenied, Failed: errAppRelayFailed, Limited: errAppRelayLimited}
	appRelayLimiter = outbound.NewLimits(appRelayPerMinute, appRelayConcurrent)
	// appRelayMethods are the methods the relay sends — the boundary sends
	// no other — named as the route's own input, which its description gives.
	appRelayMethods = map[string]bool{"GET": true, "HEAD": true, "POST": true, "PUT": true, "PATCH": true, "DELETE": true,
		"OPTIONS": true, "PROPFIND": true, "PROPPATCH": true, "MKCOL": true, "REPORT": true, "MKCALENDAR": true}
)

type appRelayCall struct {
	App      core.App
	Install  storedAppInstall
	Manifest appManifest
	PersonID string
	Strict   bool
	// Tenancy is the organization the call is for, whose data rules its
	// outgoing body meets.
	Tenancy string
	// Fills the credentials of the person the call is for, if any.
	Credentials *outbound.Credentials
}

// runAppRelay sends one request for an app and returns the answer, masked;
// each call is recorded, whatever came of it.
func runAppRelay(ctx context.Context, call appRelayCall, input appRelayInput) (appRelayResponse, error) {
	method := strings.ToUpper(input.Method)
	if !appRelayMethods[method] {
		logAppRelay(call, outbound.Record{Method: method, Outcome: "denied"})
		return appRelayResponse{}, fmt.Errorf("%w: %v", errAppRelayDenied, outbound.Sent(method))
	}
	secrets, err := appSecretValues(call.App, call.Install.ID)
	if err != nil {
		logAppRelay(call, outbound.Record{Method: method, Outcome: "denied"})
		return appRelayResponse{}, err
	}
	relay := outbound.Call{
		Entries: appRelayEntries(call.Manifest), Errors: appRelayErrors, Secrets: secrets,
		SignIn: func(ctx context.Context, key string) (string, error) {
			return appOAuthAccessToken(ctx, call.App, call.Install, call.Manifest, key, call.PersonID)
		},
		// A person's credentials go only to an address that names them.
		Credential: func(value string, allowed []string) (string, error) {
			filled, err := call.Credentials.Fill(value, allowed)
			if err != nil {
				return "", errors.New(strings.TrimPrefix(err.Error(), errAppCredentialRefused.Error()+": "))
			}
			return filled, nil
		},
		Credentials: call.Credentials.Values,
		Mentions:    outbound.Mentions,
		Admit: func() (func(), bool) {
			return appRelayLimiter.Admit(call.Install.ID, call.PersonID, time.Now())
		},
		RequestType: call.Strict,
	}
	// What leaves meets the organization's data rules (DLP).
	if organizationID := appTenancyOrganization(call.Tenancy); organizationID != "" {
		relay.Leaving = func(target *url.URL, headers map[string]string, contentType string, body []byte) error {
			return enforceOrganizationDLPContent(call.App, organizationID, appRelayDLPTexts(target, headers, contentType, body)...)
		}
	}
	answer, record, err := outbound.Do(ctx, relay, outbound.Request{Method: input.Method, URL: input.URL, Headers: input.Headers,
		Body: input.Body, BodyBase64: input.BodyBase64})
	if errors.Is(err, errDLPPolicyBlocked) {
		record.Outcome = "dlp"
	}
	logAppRelay(call, record)
	return appRelayResponse{Status: answer.Status, Headers: answer.Headers, Body: answer.Body, BodyBase64: answer.BodyBase64, URL: answer.URL}, err
}

// appRelayEntries are an app's approved relay entries as the boundary reads them.
func appRelayEntries(manifest appManifest) []outbound.Entry {
	entries := make([]outbound.Entry, 0, len(manifest.Network.Relay))
	for _, relay := range manifest.Network.Relay {
		entries = append(entries, appRelayEntry(relay))
	}
	return entries
}

func appRelayEntry(relay appManifestRelay) outbound.Entry {
	return outbound.Entry{URL: relay.URL, Secrets: relay.Secrets, OAuth: relay.OAuth, Credentials: relay.Credentials,
		PrivateNetwork: relay.PrivateNetwork}
}

// logAppRelay keeps a call's record — where it went, how it ended and the
// bytes each way, never a body.
func logAppRelay(call appRelayCall, record outbound.Record) {
	_, _ = call.App.DB().Insert(appRelayLogTable, dbx.Params{
		"install_id": call.Install.ID, "person_id": call.PersonID, "method": record.Method, "host": record.Host,
		"path": record.Path, "status": record.Status, "outcome": record.Outcome, "request_bytes": record.RequestBytes,
		"request_type": record.RequestType, "response_bytes": record.ResponseBytes,
		"duration_ms": record.Took.Milliseconds(), "created": time.Now().UnixMilli(),
	}).Execute()
}

// appRelayWindow is a minute's count of one kind (an app's passwords tried,
// its endpoints' calls).
type appRelayWindow struct {
	started time.Time
	count   int
}

// pruneAppRelayLog keeps thirty days of relay records.
func pruneAppRelayLog(app core.App, now time.Time) error {
	return retireLogRows(context.Background(), app, retiredLog{Table: appRelayLogTable, Time: "created",
		Before: now.Add(-30 * 24 * time.Hour).UnixMilli()})
}
