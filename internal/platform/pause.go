package platform

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"leafen.org/leafen/internal/account"
)

// An installed app can be paused: by the server's administrator, in the
// server's list of apps, or by the platform itself when the server refused the
// app's calls more than refusalsAMinute times a minute for stopMinutes
// minutes in a row — the page plugins' rule (docs/apps.md "Budgets") —,
// telling the administrators in their inbox. A paused app runs nothing — no
// action, question, or set time (perform) — and its page says so; agents,
// the drive and the pages don't list it. Its data, who may use it and what
// people allowed it stay, and so does the pause through a new version: the
// administrator turns it on again.

const (
	pausedByAdministrator = "administrator"
	pausedForRefusals     = "refusals"
	refusalsAMinute       = 100
	stopMinutes           = 10
)

// appPaused is a run of a paused app's, refused.
type appPaused struct{ app *installed }

func (paused appPaused) Error() string { return "the app is paused" }

// runs says whether an installed app runs now: not paused.
func (app *installed) runs() bool { return app.paused == "" }

// pausedRefusal is how a paused app's run is answered.
func pausedRefusal(app *installed) (status int, code, message string) {
	if app.paused == pausedRevoked {
		return http.StatusServiceUnavailable, "app_paused",
			"This app is stopped: a catalog this server trusts revoked it, or a version of it before this one. The server's administrator can turn on a version that isn't revoked."
	}
	if app.paused == pausedForRefusals {
		return http.StatusServiceUnavailable, "app_paused",
			"The server stopped this app: it was refused too often. The server's administrator can turn it on again."
	}
	return http.StatusServiceUnavailable, "app_paused", "The server's administrator paused this app."
}

// pause is pauseBy the server itself.
func (service *Service) pause(ctx context.Context, slug, why string, due func(app *installed) bool) (*installed, error) {
	return service.pauseBy(ctx, slug, why, "", due)
}

// pauseBy pauses an installed app, or runs it again with why "", keeping it
// through a restart. due says whether it still is to, by how the app stands
// as it is done: another pause, or another version, may have come first
// (errOtherwise). by is the administrator who did it, "" for the server itself.
func (service *Service) pauseBy(ctx context.Context, slug, why, by string, due func(app *installed) bool) (*installed, error) {
	was := ""
	app, err := service.change(slug, func(now *installed) (*installed, error) {
		if now == nil {
			return nil, errAppGone
		}
		if !due(now) {
			return nil, errOtherwise
		}
		if _, err := service.db.ExecContext(ctx, `UPDATE apps SET paused = ? WHERE slug = ?`, why, slug); err != nil {
			return nil, err
		}
		next := *now
		was, next.paused = now.paused, why
		if why == "" {
			next.turnedOn = time.Now()
		}
		return &next, nil
	})
	if err != nil {
		return nil, err
	}
	service.notedState(ctx, by, was, app)
	// It hears the changes in its places only while it runs (tables.go).
	service.watchTables(slug)
	// A stopped app's rooms close, guests and all, and its guests' sessions end (rooms.go).
	if why != "" {
		// Nothing it has open goes on, though what runs has a moment to leave what it holds in its data.
		cutShut(app.manifest.ID)
		go func() {
			service.closeRooms(app.manifest.ID)
			// dropped write: a session left is refused while the app is stopped (guestLinkStands)
			_ = service.endGuestSessions(context.WithoutCancel(ctx), app.manifest.ID, "")
		}()
	}
	return app, nil
}

// adminPause pauses an installed app, or turns it on again:
// {"app": "app:<slug>", "paused": true}.
func (service *Service) adminPause(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administratorThemself(response, request)
	if !ok {
		return
	}
	asked := struct {
		App    string `json:"app"`
		Paused bool   `json:"paused"`
	}{}
	if err := readJSON(request, &asked); err != nil {
		refuse(response, http.StatusBadRequest, "pause_invalid", `Pausing an app takes {"app": "app:<slug>", "paused": true}, or false to turn it on again.`)
		return
	}
	slug, ok := appSlug(asked.App)
	if !ok {
		refuse(response, http.StatusNotFound, "app_not_found", "No such installed app.")
		return
	}
	why, revoked, unread := "", "", error(nil)
	if asked.Paused {
		why = pausedByAdministrator
	}
	_, err := service.pauseBy(request.Context(), slug, why, identity.UserID, func(app *installed) bool {
		if !asked.Paused {
			revoked, unread = service.stillRevoked(request.Context(), app)
		}
		return revoked == "" && unread == nil
	})
	switch {
	case errors.Is(err, errAppGone):
		refuse(response, http.StatusNotFound, "app_not_found", "No such installed app.")
		return
	case unread != nil:
		refuse(response, http.StatusServiceUnavailable, "revocations_unread", "Whether a catalog this server trusts still revokes this app couldn't be read, so it stays stopped. Try again.")
		return
	case revoked != "":
		refuse(response, http.StatusConflict, "app_revoked", "A catalog this server trusts revoked this app, so it can't run: "+revoked)
		return
	case err != nil:
		refuse(response, http.StatusInternalServerError, "pause_failed", "The app's state wasn't kept.")
		return
	}
	if why == "" {
		service.refusals.forget(slug)
		service.settleAsks(context.WithoutCancel(request.Context()), identity.UserID)
	}
	answer(response, map[string]any{"ok": true, "paused": why})
}

// refusals counts, for each app, the calls the server refused it a minute
// (HTTP 429) and the minutes in a row it was refused too often.
type refusals struct {
	mu   sync.Mutex
	apps map[string]*refusedRun
}

type refusedRun struct {
	minute       int64
	thisMinute   int
	minutesInRow int
}

// forget starts an app's count again.
func (counts *refusals) forget(slug string) {
	counts.mu.Lock()
	delete(counts.apps, slug)
	counts.mu.Unlock()
}

// refused counts one refused call of an app's at now, and says whether that
// makes it refused too often for stopMinutes minutes in a row.
func (counts *refusals) refused(slug string, now time.Time) bool {
	counts.mu.Lock()
	defer counts.mu.Unlock()
	if counts.apps == nil {
		counts.apps = map[string]*refusedRun{}
	}
	run := counts.apps[slug]
	if run == nil {
		run = &refusedRun{}
		counts.apps[slug] = run
	}
	minute := now.Unix() / 60
	if minute != run.minute {
		// The minute before counts in the row only where it was over and came right before.
		if minute != run.minute+1 || run.thisMinute <= refusalsAMinute {
			run.minutesInRow = 0
		}
		run.minute, run.thisMinute = minute, 0
	}
	run.thisMinute++
	if run.thisMinute != refusalsAMinute+1 {
		return false
	}
	run.minutesInRow++
	if run.minutesInRow < stopMinutes {
		return false
	}
	delete(counts.apps, slug)
	return true
}

// counted counts a call's answer for its app; one refused too often stops it
// and tells the administrators.
func (service *Service) counted(ctx context.Context, appID string, status int) {
	if status != http.StatusTooManyRequests {
		return
	}
	app, held := service.appByActor(appID)
	if !held || !app.runs() || !service.refusals.refused(app.manifest.Slug, time.Now()) {
		return
	}
	// One stopped meanwhile, for whatever reason, stays stopped for that.
	stopped, err := service.pause(ctx, app.manifest.Slug, pausedForRefusals, func(now *installed) bool {
		return now.manifest.ID == app.manifest.ID && now.runs()
	})
	if err != nil || service.checks.TellAdministrators == nil {
		return
	}
	// dropped write: the app is stopped all the same, and its line in the list of apps says why to the administrator
	_ = service.checks.TellAdministrators(ctx, account.AppNotice{Kind: account.AppStopped,
		Key: appID + ":" + appNow().UTC().Format(time.RFC3339), Names: stopped.manifest.Name, Target: adminPage(stopped.manifest.Slug)})
}
