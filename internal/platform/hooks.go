package platform

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"time"
	"unicode/utf8"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/outbound"
)

// Incoming webhooks (docs/platform-apps.md "Webhooks"), as a page plugin's:
// an outside service calls the app at /a/<slug>/_/hooks/<key>, proving
// itself with the hook's secret — a token, or an HMAC signature of the body
// — which the administrator makes in Server admin › Apps and gives it. The
// same delivery is taken once; what arrives waits, kept a week, for the
// app's action the hook names, which runs as the app's own (no person),
// tried again after a failure; the caller is answered 202 at once.

const (
	maxHooks = 20
	// hookTries is how often a delivery is run before it is let go.
	hookTries = 5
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
	ctx, now := request.Context(), time.Now()
	app, held := service.app(request.PathValue("slug"))
	hook, declared := hookPart{}, false
	if held {
		hook, declared = app.manifest.hook(request.PathValue("key"))
	}
	if !declared {
		refuse(response, http.StatusNotFound, "hook_not_found", "No such webhook.")
		return
	}
	if !app.runs() {
		refuse(response, http.StatusServiceUnavailable, "hook_stopped", "The app is stopped; send it again later.")
		return
	}
	body, err := io.ReadAll(io.LimitReader(request.Body, outbound.HookBodyBytes+1))
	if err != nil || len(body) > outbound.HookBodyBytes {
		refuse(response, http.StatusRequestEntityTooLarge, "hook_too_large", "A webhook's body is at most 1 MB.")
		return
	}
	secret := ""
	sealed := ""
	if service.db.QueryRowContext(ctx, `SELECT sealed FROM hook_secrets WHERE app_id = ? AND key = ?`, app.manifest.ID, hook.Key).Scan(&sealed) == nil &&
		service.checks.Unseal != nil {
		secret, _ = service.checks.Unseal(sealed)
	}
	delivery, ok := outbound.VerifyHook(request, body, hook.Verify, secret, now)
	if !ok {
		refuse(response, http.StatusUnauthorized, "hook_refused", "The call doesn't carry the webhook's secret.")
		return
	}
	if len(delivery) > 200 {
		digest := sha256.Sum256([]byte(delivery))
		delivery = "long:" + hex.EncodeToString(digest[:])
	}
	if delivery != "" {
		existing := ""
		if service.db.QueryRowContext(ctx, `SELECT id FROM hook_events WHERE app_id = ? AND hook = ? AND delivery = ?`,
			app.manifest.ID, hook.Key, delivery).Scan(&existing) == nil {
			response.WriteHeader(http.StatusAccepted)
			answer(response, map[string]any{"id": existing, "duplicate": true})
			return
		}
	}
	release, admitted := hookLimits.Admit(app.manifest.ID, hook.Key, now)
	if !admitted {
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

// runHooks runs the deliveries that wait, each once its time came, oldest first.
func (service *Service) runHooks(ctx context.Context) {
	now := time.Now()
	rows, err := service.records().QueryContext(ctx, `SELECT id, app_id, hook, content_type, body, received_at, tries FROM hook_events
		WHERE state = 'waiting' AND (next_at = '' OR next_at <= ?) ORDER BY received_at LIMIT 20`, stamp(now))
	if err != nil {
		return
	}
	type waiting struct {
		id, appID, hook, contentType, receivedAt string
		body                                     []byte
		tries                                    int
	}
	batch := []waiting{}
	for rows.Next() {
		each := waiting{}
		if rows.Scan(&each.id, &each.appID, &each.hook, &each.contentType, &each.body, &each.receivedAt, &each.tries) == nil {
			batch = append(batch, each)
		}
	}
	rows.Close()
	for _, each := range batch {
		app := service.appByID(each.appID)
		hook, declared := hookPart{}, false
		if app != nil {
			hook, declared = app.manifest.hook(each.hook)
		}
		if !declared {
			_, _ = service.records().ExecContext(ctx, `UPDATE hook_events SET state = 'gone', error = 'the app or its webhook is gone', ended_at = ? WHERE id = ?`,
				stamp(time.Now()), each.id)
			continue
		}
		if !app.runs() {
			continue
		}
		told := map[string]any{"id": each.id, "key": each.hook, "contentType": each.contentType, "receivedAt": each.receivedAt}
		if utf8.Valid(each.body) {
			told["body"] = string(each.body)
		} else {
			told["body"], told["bodyBase64"] = base64.StdEncoding.EncodeToString(each.body), true
		}
		_, err := service.perform(ctx, performance{app: app, person: account.Identity{}, action: hook.Action, told: map[string]any{"hook": told}})
		tries := each.tries + 1
		switch {
		case err == nil:
			_, _ = service.records().ExecContext(ctx, `UPDATE hook_events SET state = 'done', tries = ?, ended_at = ? WHERE id = ?`, tries, stamp(time.Now()), each.id)
		case errors.Is(err, errAppBusy) || tries < hookTries:
			// Again a little later each time: a minute, then 4, 9, 16.
			_, _ = service.records().ExecContext(ctx, `UPDATE hook_events SET tries = ?, error = ?, next_at = ? WHERE id = ?`,
				tries, hookError(err), stamp(time.Now().Add(time.Duration(tries*tries)*time.Minute)), each.id)
		default:
			_, _ = service.records().ExecContext(ctx, `UPDATE hook_events SET state = 'failed', tries = ?, error = ?, ended_at = ? WHERE id = ?`,
				tries, hookError(err), stamp(time.Now()), each.id)
		}
	}
	_, _ = service.records().ExecContext(ctx, `DELETE FROM hook_events WHERE rowid IN (SELECT rowid FROM hook_events WHERE received_at < ? LIMIT 200)`,
		stamp(time.Now().Add(-outbound.HookKeep)))
}

// hookError is a run's failure as the record keeps it: a line, cut short.
func hookError(err error) string {
	runes := []rune(err.Error())
	if len(runes) > 300 {
		runes = runes[:300]
	}
	return string(runes)
}

// hookView is one of an app's webhooks as the administrator sees it.
type hookView struct {
	Key     string `json:"key"`
	Name    string `json:"name,omitempty"`
	Verify  string `json:"verify"`
	Address string `json:"address"`
	// Made says a secret is made for it: until then it takes no call.
	Made    bool   `json:"made"`
	Waiting int    `json:"waiting,omitempty"`
	Failed  int    `json:"failed,omitempty"`
	Last    string `json:"last,omitempty"`
}

// hooksOf is an app's webhooks for the administrator.
func (service *Service) hooksOf(request *http.Request, app *installed, language string) []hookView {
	origin, _ := service.origin(request)
	views := []hookView{}
	for _, hook := range app.manifest.Webhooks {
		view := hookView{Key: hook.Key, Name: nameIn(hook.Name, language), Verify: hook.Verify,
			Address: origin + Prefix + app.manifest.Slug + "/_/hooks/" + hook.Key}
		made := 0
		_ = service.db.QueryRowContext(request.Context(), `SELECT count(*) FROM hook_secrets WHERE app_id = ? AND key = ?`, app.manifest.ID, hook.Key).Scan(&made)
		view.Made = made > 0
		_ = service.db.QueryRowContext(request.Context(), `SELECT coalesce(sum(state = 'waiting'), 0), coalesce(sum(state = 'failed'), 0),
			coalesce(max(received_at), '') FROM hook_events WHERE app_id = ? AND hook = ?`, app.manifest.ID, hook.Key).Scan(&view.Waiting, &view.Failed, &view.Last)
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
	secret := hookID() + hookID()
	sealed, err := service.checks.Seal(secret)
	if err == nil {
		_, err = service.db.ExecContext(request.Context(), `INSERT INTO hook_secrets (app_id, key, sealed, made_by, made_at) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (app_id, key) DO UPDATE SET sealed = excluded.sealed, made_by = excluded.made_by, made_at = excluded.made_at`,
			app.manifest.ID, hook.Key, sealed, identity.UserID, stamp(time.Now()))
	}
	if err != nil {
		refuse(response, http.StatusInternalServerError, "hook_unsaved", "The secret wasn't made.")
		return
	}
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

// dropHooks forgets an app's webhooks' secrets and what waits for it as it is removed.
func dropHooks(ctx context.Context, tx *sql.Tx, appID string) error {
	for _, table := range []string{"hook_secrets", "hook_events"} {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE app_id = ?`, appID); err != nil {
			return err
		}
	}
	return nil
}
