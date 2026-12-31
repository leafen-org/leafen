package platform

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/approoms"
	"leafen.org/leafen/internal/appupdate"
)

// An app from Leafen's own list is brought to the version the list has with
// no one asked, as the list is read again, unless there is something for the
// administrator to see (internal/appupdate, the one rule of it, the page
// plugins' too): here is found what a version of an app on the platform asks
// beyond what is opened to the app (update_asks.go, doors_opened.go), and the version is installed as
// any is (install) — its steps after a copy of its data, one that fails
// leaving the version before as it was, a stopped app stopped. It waits for a
// moment the app does nothing, and no one is in its rooms.

const (
	// idleWait is how long a version waits for the app to do nothing, before
	// the next look: as long as a run may take, and a little more.
	idleWait = 70 * time.Second
	idleLook = 50 * time.Millisecond
)

// UpdateApp brings an installed app to the version Leafen's list has, where
// it may come by itself, and says what came of it. Nothing changes for an app
// whose version waits.
func (service *Service) UpdateApp(ctx context.Context, listed appupdate.Listed) appupdate.Outcome {
	app := service.appByID(listed.App)
	// One the list revokes as it brings the next is stopped first, and told
	// of: what it was stopped for was a danger, and it stays stopped (revoked.go).
	if app != nil && app.paused != pausedRevoked && service.revokedWhy(ctx, app) != "" {
		service.applyRevocations(ctx)
		app = service.appByID(listed.App)
	}
	if app == nil {
		return appupdate.Outcome{Wait: appupdate.Elsewhere}
	}
	now := time.Now()
	before, err := service.keptUpdates(ctx, app)
	if err != nil {
		return appupdate.Outcome{Wait: appupdate.Unread, Err: err}
	}
	kept, later := before, appupdate.Later(service.checks.VersionChange)
	came := func(wait appupdate.Wait, tell bool, err error) appupdate.Outcome {
		if kept != before {
			err = errors.Join(err, service.keepUpdates(ctx, app, kept))
		}
		return appupdate.Outcome{Wait: wait, Names: app.manifest.Name, Version: listed.Version, Target: adminPage(app.manifest.Slug), Tell: tell, Err: err}
	}
	if wait := kept.Worth(listed, app.fromList(listed.Catalog), later, now); wait != "" {
		return came(wait, false, nil)
	}
	// An app whose file can't be used would begin without its data; one whose data is only ahead of it is opened by a later version.
	if app.data == nil && app.ahead == 0 {
		return came(appupdate.Unusable, false, nil)
	}
	asked := catalogAsked{Catalog: listed.Catalog, App: listed.App}
	pack, got, err := service.fetchCatalogPackage(ctx, asked)
	older := (*account.NeedsLeafen)(nil)
	switch {
	case errors.As(err, &older):
		kept.WaitsFor(appupdate.NeedsLeafen, now)
		return came(appupdate.NeedsLeafen, false, nil)
	case ctx.Err() != nil:
		return came(appupdate.Unread, false, ctx.Err())
	case err != nil:
		return came(appupdate.Unread, kept.DidNotCome(now), err)
	case got.SHA256 != listed.Package:
		// The list was read again meanwhile: the next look has it.
		return came(appupdate.Held, false, nil)
	}
	if app.data == nil && len(pack.Manifest.Storage.Migrations) < app.ahead {
		return came(appupdate.Unusable, false, nil)
	}
	found := appupdate.Found{Revoked: service.revocations(ctx).Revoked(pack.SignedBy, pack.Digest) != "", OtherKey: pack.SignedBy != app.signedBy,
		AsksMore: app.opened.waits(pack.Manifest)}
	// People with no account go on coming in by a link only where its review would leave them (guest_lets.go).
	if line := service.guestsLineOf(ctx, pack, asked.source(got), "en"); line != nil && line.On && !line.Ticked {
		found.AsksMore = true
	}
	pages, unread := service.changesTables(ctx, app, pack)
	others, unlinked := service.othersLose(ctx, app, pack.Manifest)
	if err := errors.Join(unread, unlinked); err != nil {
		return came(appupdate.Unread, false, err)
	}
	found.PageData, found.OthersUse = pages, others
	if wait := found.Waits(); wait != "" {
		kept.WaitsFor(wait, now)
		return came(wait, false, nil)
	}
	goOn, idle := service.idle(ctx, app, kept.WaitedLong(now))
	defer goOn()
	if !idle {
		return came(appupdate.Busy, false, nil)
	}
	// Begun, it goes to its end though the server stops: its steps and the version they are of stand together.
	switch err := service.install(context.WithoutCancel(ctx), pack, "", asked.source(got), installAnswers{over: app.digest}); {
	case err == nil:
		// What is remembered went with the version before.
		return appupdate.Outcome{Names: pack.Manifest.Name, Version: pack.Manifest.Version, Target: adminPage(pack.Manifest.Slug), Tell: true}
	case errors.Is(err, errInstalledSince):
		return appupdate.Outcome{Wait: appupdate.Held}
	case errors.Is(err, errInUse):
		return came(appupdate.Busy, false, nil)
	default:
		kept.WaitsFor(appupdate.Failed, now)
		return came(appupdate.Failed, true, err)
	}
}

// UpdateWaits says why an installed app's version on the list waits for the
// administrator, as far as is known now, "" where it comes by itself: what
// their list of updates says beside it.
func (service *Service) UpdateWaits(ctx context.Context, listed appupdate.Listed) appupdate.Wait {
	app := service.appByID(listed.App)
	if app == nil {
		return appupdate.Elsewhere
	}
	kept, err := service.keptUpdates(ctx, app)
	if err != nil {
		return appupdate.Unread
	}
	wait := kept.Says(listed, app.fromList(listed.Catalog), appupdate.Later(service.checks.VersionChange), time.Now())
	if wait == "" && app.data == nil && app.ahead == 0 {
		return appupdate.Unusable
	}
	return wait
}

// fromList is the version installed, for the rule: whether it came from Leafen's own list.
func (app *installed) fromList(catalog string) appupdate.Installed {
	from := app.source
	return appupdate.Installed{Version: app.manifest.Version, Official: from.Kind == sourceCatalog && from.Reviewed && from.Catalog == catalog}
}

// idle waits for a moment none of the app's runs is under way and, unless its
// version waited long for that, no one is in its rooms: false where none came.
//
// What the app runs behind makes way for it, so an app that always has some is
// updated too: from the first moment no one uses the app none of it begins, and
// what runs of it ends, until goOn. It goes on meanwhile where someone is in the
// app's rooms, who may stay for hours; one press doesn't have it go on, as an app
// people press all the time would never be found at rest between them.
func (service *Service) idle(ctx context.Context, app *installed, roomsPass bool) (goOn func(), idle bool) {
	id := app.manifest.ID
	inRooms := func() bool {
		return !roomsPass && slices.ContainsFunc(service.rooms.Grants(), func(grant approoms.Grant) bool { return grant.App == id })
	}
	goOn, held := func() {}, false
	for over := time.Now().Add(idleWait); time.Now().Before(over); {
		switch pressed := !app.places.people.none(); {
		case inRooms():
			goOn()
			held = false
		case pressed:
		case !held:
			goOn, held = service.line.hold(id), true
			continue
		case service.line.quiet(id):
			return goOn, true
		}
		select {
		case <-ctx.Done():
			return goOn, false
		case <-time.After(idleLook):
		}
	}
	return goOn, false
}

// keptUpdates is what is remembered of an app's updates.
func (service *Service) keptUpdates(ctx context.Context, app *installed) (appupdate.Kept, error) {
	text := ""
	err := service.records().QueryRowContext(ctx, `SELECT updates FROM apps WHERE slug = ?`, app.manifest.Slug).Scan(&text)
	return appupdate.ReadKept(text), err
}

// keepUpdates remembers it, for the version it is about.
func (service *Service) keepUpdates(ctx context.Context, app *installed, kept appupdate.Kept) error {
	_, err := service.records().ExecContext(context.WithoutCancel(ctx), `UPDATE apps SET updates = ? WHERE slug = ? AND digest = ?`, kept.Text(), app.manifest.Slug, app.digest)
	return err
}

// updatesAfter is what is remembered once a package is installed over what its slug holds now.
func (service *Service) updatesAfter(ctx context.Context, tx *sql.Tx, pack Package) (string, error) {
	version, text := "", ""
	err := tx.QueryRowContext(ctx, `SELECT version, updates FROM apps WHERE slug = ?`, pack.Manifest.Slug).Scan(&version, &text)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	return appupdate.ReadKept(text).AfterInstall(version, pack.Manifest.Version, appupdate.Later(service.checks.VersionChange)).Text(), nil
}
