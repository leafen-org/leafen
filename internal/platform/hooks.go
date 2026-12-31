package platform

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/appengine"
	"leafen.org/leafen/internal/outbound"
)

// Incoming webhooks (docs/platform-apps.md "Webhooks"), as a page plugin's:
// an outside service calls the app at /a/<slug>/_/hooks/<key>, proving
// itself with the hook's secret — a token, or an HMAC signature of the body
// — which the administrator makes in Server admin › Apps and gives it. The
// same delivery is taken once; what arrives waits, kept a week, for the
// app's action the hook names, which runs as the app's own (no person),
// tried again after a failure; the caller is answered 202 at once
// (hook_runs.go runs them).

const (
	maxHooks = 20
	// hookTries is how often a delivery is run before it is let go.
	hookTries = 5
	// hookRestMost is longer than the longest wait between two of them: a call
	// that waits for longer waits by a clock since put back.
	hookRestMost = 30 * time.Minute
	// hooksPerMinute bounds what each hook takes a minute.
	hooksPerMinute = 600
)

var hookLimits = outbound.NewLimits(hooksPerMinute, 1<<30)

// hookPart is a webhook an app takes: its key, the action that runs for
// what arrives, how the caller proves itself, and its name for people.
type hookPart struct {
	Key    string            `json:"key"`
	Action string            `json:"action"`
	Verify string            `json:"verify"`
	Name   map[string]string `json:"name,omitempty"`
}

// checkHooks holds webhooks to the rules.
func (manifest Manifest) checkHooks() error {
	if len(manifest.Webhooks) > maxHooks {
		return fmt.Errorf("webhooks may list at most %d", maxHooks)
	}
	keys := map[string]bool{}
	for _, hook := range manifest.Webhooks {
		if !seatKeyPattern.MatchString(hook.Key) || keys[hook.Key] {
			return fmt.Errorf("webhooks key %q is invalid or repeated", hook.Key)
		}
		keys[hook.Key] = true
		if !slices.Contains(manifest.Actions, hook.Action) {
			return fmt.Errorf("webhooks %s must name one of the app's actions", hook.Key)
		}
		if hook.Verify != outbound.HookVerifyToken && hook.Verify != outbound.HookVerifyHMAC {
			return fmt.Errorf("webhooks %s verify is %q or %q", hook.Key, outbound.HookVerifyToken, outbound.HookVerifyHMAC)
		}
		if len(hook.Name) > 0 {
			if err := checkNames("webhooks "+hook.Key, hook.Name); err != nil {
				return err
			}
		}
	}
	return nil
}

func (manifest Manifest) hook(key string) (hookPart, bool) {
	for _, hook := range manifest.Webhooks {
		if hook.Key == key {
			return hook, true
		}
	}
	return hookPart{}, false
}

// receiveHook takes an outside service's call: POST /a/<slug>/_/hooks/<key>.
func (service *Service) receiveHook(response http.ResponseWriter, request *http.Request) {
	ctx, now := request.Context(), appNow()
	const tooLarge = "A webhook's body is at most 1 MB."
	if request.ContentLength > outbound.HookBodyBytes {
		refuse(response, http.StatusRequestEntityTooLarge, "hook_too_large", tooLarge)
		return
	}
	app, held := service.app(request.PathValue("slug"))
	hook, declared := hookPart{}, false
	if held {
		hook, declared = app.manifest.hook(request.PathValue("key"))
	}
	if !declared {
		refuseHook(response)
		return
	}
	// Whoever called hears why of nothing: only the administrator does (hook_refused.go).
	refused := func(why string) {
		service.hookRefusals.Refused(app.manifest.ID, hook.Key, "", why, now)
		refuseHook(response)
	}
	secret, why, err := service.hookSecret(ctx, app, hook)
	if err != nil {
		refuse(response, http.StatusInternalServerError, "hook_unkept", "The call wasn't kept; send it again.")
		return
	}
	if why == "" {
		why = outbound.HookUnproven(request, hook.Verify, secret, time.Now())
	}
	if why != "" {
		refused(why)
		return
	}
	body, err := io.ReadAll(io.LimitReader(request.Body, outbound.HookBodyBytes+1))
	if err != nil || len(body) > outbound.HookBodyBytes {
		refuse(response, http.StatusRequestEntityTooLarge, "hook_too_large", tooLarge)
		return
	}
	delivery, why := outbound.VerifyHook(request, body, hook.Verify, secret, time.Now())
	if why != "" {
		refused(why)
		return
	}
	// How the app and the server stand is told to a caller with the secret alone.
	if !app.runs() {
		refuse(response, http.StatusServiceUnavailable, "hook_stopped", "The app is stopped; send it again later.")
		return
	}
	// Kept in platform.db until its action runs: not under the apps' disk line (disk_room.go).
	if service.diskLow() {
		response.Header().Set("Retry-After", "300")
		refuse(response, http.StatusServiceUnavailable, reasonDiskLow, errDiskLow.Message)
		return
	}
	if delivery = outbound.HookDelivery(delivery); delivery != "" {
		existing := ""
		// Read by the index of the calls that carry a delivery, which this names.
		if service.db.QueryRowContext(ctx, `SELECT id FROM hook_events WHERE app_id = ? AND hook = ? AND delivery = ? AND delivery <> ''`,
			app.manifest.ID, hook.Key, delivery).Scan(&existing) == nil {
			response.WriteHeader(http.StatusAccepted)
			answer(response, map[string]any{"id": existing, "duplicate": true})
			return
		}
	}
	release, admitted := hookLimits.Admit(app.manifest.ID, hook.Key, now)
	if !admitted {
		service.hookRefusals.Refused(app.manifest.ID, hook.Key, "", outbound.HookLimited, now)
		refuse(response, http.StatusTooManyRequests, "hook_limited", "The webhook took too many calls this minute.")
		return
	}
	release()
	id := hookID()
	contentType := request.Header.Get("Content-Type")
	if len(contentType) > 200 {
		contentType = contentType[:200]
	}
	if _, err := service.db.ExecContext(ctx, `INSERT INTO hook_events (id, app_id, hook, delivery, content_type, body, state, received_at)
		VALUES (?, ?, ?, ?, ?, ?, 'waiting', ?)`, id, app.manifest.ID, hook.Key, delivery, contentType, body, stamp(now)); err != nil {
		refuse(response, http.StatusInternalServerError, "hook_unkept", "The call wasn't kept; send it again.")
		return
	}
	service.hooksCame.Add(1)
	service.wakeHooks()
	response.Header().Set("Content-Type", "application/json")
	response.WriteHeader(http.StatusAccepted)
	_, _ = response.Write([]byte(`{"id":"` + id + `"}`))
}

func hookID() string {
	data := make([]byte, 15)
	_, _ = rand.Read(data)
	return base64.RawURLEncoding.EncodeToString(data)
}

// wakeHooks has the runner look at what waits now rather than at its next tick.
func (service *Service) wakeHooks() {
	select {
	case service.hookWake <- struct{}{}:
	default:
	}
}

// runFailureCode is why a run failed as its record keeps it: the engine's
// code for it (appengine.FailureCode), which the administrator's screen puts
// in words, and where there is none what was said, a line cut short.
func runFailureCode(err error) string {
	code := appengine.FailureCode(err)
	switch {
	case errors.Is(err, errAppBusy):
		code = "busy"
	case code == "failed":
		line, _, _ := strings.Cut(err.Error(), "\n")
		code += ":" + line
	}
	runes := []rune(code)
	return string(runes[:min(len(runes), 500)])
}

// hookView is one of an app's webhooks as the administrator sees it.
type hookView struct {
	Key     string `json:"key"`
	Name    string `json:"name,omitempty"`
	Verify  string `json:"verify"`
	Address string `json:"address"`
	// Made says a secret is made for it: until then it takes no call.
	Made    bool `json:"made"`
	Waiting int  `json:"waiting,omitempty"`
	// Failed is how many calls of the week they are kept its action failed
	// for good, and LastError why the last of them did (runFailureCode).
	Failed    int    `json:"failed,omitempty"`
	LastError string `json:"lastError,omitempty"`
	Last      string `json:"last,omitempty"`
	hookRefusedView
}

// hooksOf is an app's webhooks for the administrator.
func (service *Service) hooksOf(request *http.Request, app *installed, language string) []hookView {
	origin, _ := service.outward(request)
	views, refused := []hookView{}, service.hooksRefused(request.Context(), app.manifest.ID)
	for _, hook := range app.manifest.Webhooks {
		view := hookView{Key: hook.Key, Name: nameIn(hook.Name, language), Verify: hook.Verify,
			Address: origin + Prefix + app.manifest.Slug + "/_/hooks/" + hook.Key, hookRefusedView: refused[hook.Key]}
		made := 0
		_ = service.db.QueryRowContext(request.Context(), `SELECT count(*) FROM hook_secrets WHERE app_id = ? AND key = ?`, app.manifest.ID, hook.Key).Scan(&made)
		view.Made = made > 0
		_ = service.db.QueryRowContext(request.Context(), `SELECT coalesce(sum(state = 'waiting'), 0), coalesce(sum(state = 'failed'), 0),
			coalesce(max(received_at), '') FROM hook_events WHERE app_id = ? AND hook = ?`, app.manifest.ID, hook.Key).Scan(&view.Waiting, &view.Failed, &view.Last)
		if view.Failed > 0 {
			_ = service.db.QueryRowContext(request.Context(), `SELECT error FROM hook_events WHERE app_id = ? AND hook = ? AND state = 'failed'
				ORDER BY ended_at DESC, rowid DESC LIMIT 1`, app.manifest.ID, hook.Key).Scan(&view.LastError)
		}
		views = append(views, view)
	}
	return views
}

// adminHook makes a webhook's secret anew, shown this once: {"app", "key"}.
// The old one stops working at once.
func (service *Service) adminHook(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administratorThemself(response, request)
	if !ok {
		return
	}
	asked := struct {
		App string `json:"app"`
		Key string `json:"key"`
	}{}
	if err := readJSON(request, &asked); err != nil {
		refuse(response, http.StatusBadRequest, "hook_invalid", `This takes {"app": "app:<slug>", "key": "…"}.`)
		return
	}
	slug, ok := appSlug(asked.App)
	app, held := service.app(slug)
	if !ok || !held {
		refuse(response, http.StatusNotFound, "app_not_found", "No such installed app.")
		return
	}
	hook, declared := app.manifest.hook(asked.Key)
	if !declared || service.checks.Seal == nil {
		refuse(response, http.StatusBadRequest, "hook_invalid", "The app has no such webhook.")
		return
	}
	was := service.stood(request.Context(), `SELECT 1 FROM hook_secrets WHERE app_id = ? AND key = ?`, app.manifest.ID, hook.Key)
	secret := hookID() + hookID()
	sealed, err := service.checks.Seal(secret)
	if err == nil {
		_, err = service.db.ExecContext(request.Context(), `INSERT INTO hook_secrets (app_id, key, sealed, made_by, made_at) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (app_id, key) DO UPDATE SET sealed = excluded.sealed, made_by = excluded.made_by, made_at = excluded.made_at`,
			app.manifest.ID, hook.Key, sealed, identity.UserID, stamp(appNow()))
	}
	if err != nil {
		refuse(response, http.StatusInternalServerError, "hook_unsaved", "The secret wasn't made.")
		return
	}
	service.notedGiven(request.Context(), identity.UserID, account.AppHookSecret, app, calledIn(hook.Name, hook.Key), was, true)
	address := ""
	if views := service.hooksOf(request, app, service.language(request.Context(), identity.UserID)); len(views) > 0 {
		for _, view := range views {
			if view.Key == hook.Key {
				address = view.Address
			}
		}
	}
	answer(response, map[string]any{"ok": true, "secret": secret, "address": address, "verify": hook.Verify})
}

// dropHooks forgets an app's webhooks' secrets and the calls they refused as
// it is removed.
func dropHooks(ctx context.Context, tx *sql.Tx, appID string) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM hook_secrets WHERE app_id = ?`, appID)
	_, refused := tx.ExecContext(ctx, `DELETE FROM hook_refusals WHERE app_id = ?`, appID)
	return errors.Join(err, refused)
}

// dropRemovedAppsCalls lets go of a removed app's notices, the calls its
// hooks heard and the events it failed, from before it went.
func (service *Service) dropRemovedAppsCalls(ctx context.Context, appID, removedAt string) {
	defer guardedExit("a removed app's notices and calls let go of")
	db := service.records()
	err := errors.Join(
		deleteInPieces(ctx, db, pushOutbox, `notification_id IN (SELECT id FROM notices WHERE app_id = ? AND at <= ?)`, actorID(appID), removedAt),
		deleteInPieces(ctx, db, "notices", `app_id = ? AND at <= ?`, actorID(appID), removedAt),
		deleteInPieces(ctx, db, "hook_events", `app_id = ? AND received_at <= ?`, appID, removedAt),
		deleteInPieces(ctx, db, "event_failures", `app_id = ? AND failed_at <= ?`, appID, removedAt))
	if err != nil {
		panicLog.Warn("leafen app removed: some of its notices and calls stay until their days are over", "service", Name, "app", appID, "error", err)
	}
}
