package platform

import (
	"context"
	"net/http"
	"time"

	"leafen.org/leafen/internal/account"
)

// The catalogs the server trusts can revoke an app's signing key, and so
// every package it signed, or one package by its digest — Leafen's own
// catalog among them, signed with its list key at each release
// (account.AppRevocations, read with the catalogs every six hours). A revoked
// package isn't installed, and an installed one stops at once, as paused,
// with a notice to the administrators; it doesn't run again while it stays
// revoked. Its data and who may use it stay, as for a pause, and so does the
// pause once it is revoked no more — another version installed, or the
// revocation taken back —, until the administrator turns it on, as with any
// other pause.

const (
	pausedRevoked = "revoked"
	revokedEvery  = 10 * time.Minute
)

// revocations are what the trusted catalogs revoke now, none where they
// can't be read: the next look tries again.
func (service *Service) revocations(ctx context.Context) account.AppRevocations {
	if service.checks.Revocations == nil {
		return account.AppRevocations{}
	}
	revoked, err := service.checks.Revocations(ctx)
	if err != nil {
		return account.AppRevocations{}
	}
	return revoked
}

// revokedWhy says why an installed app is revoked, "" for one that isn't.
func (service *Service) revokedWhy(ctx context.Context, app *installed) string {
	return service.revocations(ctx).Revoked(app.signedBy, app.digest)
}

// stillRevoked is revokedWhy for an app stopped as revoked, which isn't taken
// for one revoked no more where what the catalogs revoke can't be read.
func (service *Service) stillRevoked(ctx context.Context, app *installed) (string, error) {
	if app.paused != pausedRevoked || service.checks.Revocations == nil {
		return service.revokedWhy(ctx, app), nil
	}
	revoked, err := service.checks.Revocations(ctx)
	if err != nil {
		return "", err
	}
	return revoked.Revoked(app.signedBy, app.digest), nil
}

// applyRevocations stops each installed app the trusted catalogs revoke,
// and says whether it could read what they revoke.
func (service *Service) applyRevocations(ctx context.Context) bool {
	if service.checks.Revocations == nil {
		return false
	}
	revoked, err := service.checks.Revocations(ctx)
	if err != nil {
		return false
	}
	due := func(app *installed) bool {
		return app.paused != pausedRevoked && revoked.Revoked(app.signedBy, app.digest) != ""
	}
	for _, app := range service.installedApps() {
		if !due(app) {
			continue
		}
		stopped, err := service.pause(ctx, app.manifest.Slug, pausedRevoked, due)
		if err != nil || service.checks.TellAdministrators == nil {
			continue
		}
		// dropped write: the app is stopped all the same, and its line in the list of apps says why to the administrator
		_ = service.checks.TellAdministrators(ctx, account.AppNotice{Kind: account.AppRevoked,
			Key: actorID(stopped.manifest.ID) + ":" + stopped.digest, Names: stopped.manifest.Name, Target: adminPage(stopped.manifest.Slug)})
	}
	return true
}

// refusedRevoked refuses a package the trusted catalogs revoke, saying why;
// false for one they don't.
func (service *Service) refusedRevoked(response http.ResponseWriter, ctx context.Context, pack Package) bool {
	refusal := service.revokedRefusal(ctx, pack)
	if refusal != nil {
		refuseAs(response, refusal)
	}
	return refusal != nil
}

func (service *Service) revokedRefusal(ctx context.Context, pack Package) *account.AppRefusal {
	why := service.revocations(ctx).Revoked(pack.SignedBy, pack.Digest)
	if why == "" {
		return nil
	}
	return &account.AppRefusal{Status: http.StatusForbidden, Body: refusalBody("app_revoked", "A catalog this server trusts revoked this app: "+why)}
}
