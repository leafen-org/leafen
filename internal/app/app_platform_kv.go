//go:build !leafen_noapps

package app

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"leafen.org/leafen/internal/appkv"
	"leafen.org/leafen/internal/outbound"
)

// An app's volatile store (docs/app-platform.md 9): for each app and
// organization, a small in-memory store taking a fixed set of commands on
// strings, hashes, lists and sorted sets, the same the app platform's apps
// have (internal/appkv). This is where an app's own screen, its guests and
// its workers reach it, each within the app's calls a minute.

var (
	errAppKVRefused = errors.New(errorCodeAppKVRefused)
	errAppKVFull    = errors.New(errorCodeAppKVFull)
)

// appKV is the page plugins' store.
var appKV = appkv.New()

// A person's calls to an app's store: an endpoint's request makes several, and
// an endpoint takes 600 requests a minute by default.
var appKVLimiter = outbound.NewLimits(6000, 64)

func init() {
	appRemovalCleanups = append(appRemovalCleanups, appKV.Forget)
}

// runAppKV runs a store command for an app in one of its organizations.
func runAppKV(manifest appManifest, installID, tenancy, personID string, request appKVRequest, now time.Time) (any, error) {
	if manifest.KV == nil {
		return nil, fmt.Errorf("%w: the app declares no store", errAppKVRefused)
	}
	release, admitted := appKVLimiter.Admit(installID, personID, now)
	if !admitted {
		return nil, errAppRelayLimited
	}
	defer release()
	command := appkv.Request{Command: request.Command, Key: request.Key, Field: request.Field, Value: request.Value, Member: request.Member,
		Score: request.Score, Start: request.Start, Stop: request.Stop, TTL: request.TTL}
	result, err := appKV.For(installID, tenancy).Run(command, appkv.Limits(*manifest.KV), now)
	switch {
	case errors.Is(err, appkv.ErrFull):
		return nil, errAppKVFull
	case errors.Is(err, appkv.ErrRefused):
		return nil, fmt.Errorf("%w: %s", errAppKVRefused, strings.TrimPrefix(err.Error(), appkv.ErrRefused.Error()+": "))
	}
	return result, err
}

// appKVRefusalMessage is what a refused store command says to fix, the
// words runAppKV gave after its code.
func appKVRefusalMessage(err error) string {
	message := err.Error()
	if _, reason, found := strings.Cut(message, ": "); found {
		return reason
	}
	return "The store doesn't take that command."
}
