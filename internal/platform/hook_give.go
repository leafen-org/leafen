package platform

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/outbound"
)

// The window over an app's screen that takes a webhook's address (askHook in
// the SDK; platform-web hooks.ts), and the window of what the app does, which
// shows those it has. Only a person signed in at a screen gives one or reads
// of them: no key, no agent, no app acting as them, and no one without an
// account.

// hookNo is the refusal of an address a person gave.
func hookNo(code, message string) *account.AppRefusal {
	return &account.AppRefusal{Status: http.StatusBadRequest, Body: refusalBody(code, message)}
}

// hookPerson is a person at their own screen of an app that asks for webhooks; it answers the refusal itself.
func (service *Service) hookPerson(response http.ResponseWriter, request *http.Request) (*installed, account.Identity, bool) {
	app, identity, ok := service.openApp(response, request)
	switch {
	case !ok:
		return nil, identity, false
	case !pressed(identity):
		refuse(response, http.StatusForbidden, "hook_address_person_only", "Only a person, at a Leafen screen, gives an app a webhook or reads of those it has: a key or an app doesn't.")
		return nil, identity, false
	case len(partOf(app.whole.Network).Hooks) == 0:
		refuse(response, http.StatusNotFound, "hook_address_no_list", "The app asks for no webhooks.")
		return nil, identity, false
	}
	return app, identity, true
}

// mayGiveHooks is why a person gives an app no webhook now, nil where they may.
func (service *Service) mayGiveHooks(ctx context.Context, app *installed, userID string) *account.AppRefusal {
	refused := func(status int, code, message string) *account.AppRefusal {
		return &account.AppRefusal{Status: status, Body: refusalBody(code, message)}
	}
	if err := service.doorOpen(ctx, app, hooksDoor); err != nil {
		return refused(http.StatusForbidden, "hook_address_off", "The server's administrator doesn't let the app send to webhooks now.")
	}
	alone, err := service.administratorsAlone(ctx, app.manifest.ID)
	switch {
	case err != nil:
		return refused(http.StatusInternalServerError, "hook_address_unread", "The app's webhooks couldn't be read.")
	case alone && !service.administers(ctx, userID):
		return refused(http.StatusForbidden, "hook_address_administrators", "Only the server's administrators add webhooks to this app.")
	}
	return nil
}

// listHooks answers the webhooks an app has, for the window of what it does,
// and with ?key= what the window that takes one asks for: that list, whether
// the person gives any, and with &hook= the one of theirs to change.
func (service *Service) listHooks(response http.ResponseWriter, request *http.Request) {
	app, identity, ok := service.hookPerson(response, request)
	if !ok {
		return
	}
	ctx, query := request.Context(), request.URL.Query()
	language := service.language(ctx, identity.UserID)
	views, err := service.hooksViewed(ctx, app, identity.UserID, language)
	if err != nil {
		refuse(response, http.StatusInternalServerError, "hook_address_unread", "The app's webhooks couldn't be read.")
		return
	}
	key := query.Get("key")
	if key == "" {
		answer(response, map[string]any{"hooks": views})
		return
	}
	list, asked := app.manifest.hookList(key)
	if !asked {
		if _, whole := app.whole.hookList(key); !whole {
			refuse(response, http.StatusNotFound, "hook_address_no_list", "The app asks for no such list of webhooks.")
			return
		}
	}
	told := map[string]any{"name": nameIn(list.Name, language), "help": nameIn(list.Help, language), "gives": true}
	if no := service.mayGiveHooks(ctx, app, identity.UserID); no != nil {
		told["gives"], told["why"] = false, no.Body.(map[string]any)["error"]
	}
	if id := query.Get("hook"); id != "" {
		hook, err := service.hookNamed(ctx, app.manifest.ID, id)
		switch {
		case err != nil && !errors.Is(err, errHookNotFound):
			refuse(response, http.StatusInternalServerError, "hook_address_unread", "The app's webhooks couldn't be read.")
			return
		case err == nil && hook.Key == key:
			told["hook"] = map[string]any{"id": hook.ID, "name": hook.Name, "host": hook.Host, "mine": hook.By == identity.UserID}
		}
	} else if told["gives"] == true {
		full, err := service.hooksFull(ctx, app, list)
		if err != nil {
			refuse(response, http.StatusInternalServerError, "hook_address_unread", "The app's webhooks couldn't be read.")
			return
		}
		told["full"], told["most"] = full, list.holds()
	}
	answer(response, told)
}

// giveHook takes a webhook for one of the app's lists: {"key", "name",
// "address"}, or with "hook" changes one of the person's own, whose address
// stays where none is given. The answer is what the app is told of it.
func (service *Service) giveHook(response http.ResponseWriter, request *http.Request) {
	app, identity, ok := service.hookPerson(response, request)
	if !ok {
		return
	}
	given := struct {
		Key     string `json:"key"`
		Hook    string `json:"hook"`
		Name    string `json:"name"`
		Address string `json:"address"`
	}{}
	if err := readJSON(request, &given); err != nil {
		refuse(response, http.StatusBadRequest, "hook_address_invalid", `This takes {"key": "<the list's key>", "name": "…", "address": "https://…"}, with "hook" to change one of yours.`)
		return
	}
	ctx := request.Context()
	list, asked := app.whole.hookList(given.Key)
	if !asked {
		refuse(response, http.StatusNotFound, "hook_address_no_list", "The app asks for no such list of webhooks.")
		return
	}
	if no := service.mayGiveHooks(ctx, app, identity.UserID); no != nil {
		refuseAs(response, no)
		return
	}
	before, had := hookAddress{}, given.Hook != ""
	if had {
		var err error
		if before, err = service.hookNamed(ctx, app.manifest.ID, given.Hook); err != nil || before.By != identity.UserID || before.Key != list.Key {
			refuse(response, http.StatusNotFound, "hook_address_not_found", "You have no such webhook in this app any more: only whoever added one changes it.")
			return
		}
	}
	hook := before
	hook.Name = oneLine(strings.TrimSpace(given.Name))
	if hook.Name == "" || len([]rune(hook.Name)) > hookNameRunes {
		refuseAs(response, hookNo("hook_address_name", "A webhook has a name of at most "+strconv.Itoa(hookNameRunes)+" letters."))
		return
	}
	if !had || strings.TrimSpace(given.Address) != "" {
		switch full, err := service.hooksFull(ctx, app, list); {
		case !had && err != nil:
			refuse(response, http.StatusInternalServerError, "hook_address_unsaved", "The webhook wasn't saved.")
			return
		case !had && full:
			refuseAs(response, hooksFullNo(list))
			return
		}
		no := (*account.AppRefusal)(nil)
		if hook, no = service.entered(ctx, app, identity, hook, given.Address); no != nil {
			refuseAs(response, no)
			return
		}
	}
	if !had {
		hook.ID, hook.By = rand.Text(), identity.UserID
	}
	full, err := service.keepHook(ctx, app, list, hook, !had)
	switch {
	case err != nil:
		refuse(response, http.StatusInternalServerError, "hook_address_unsaved", "The webhook wasn't saved.")
		return
	case full:
		refuseAs(response, hooksFullNo(list))
		return
	}
	if had && hook == before {
		nothingChanged(ctx)
	} else {
		service.notedHook(ctx, identity.UserID, app, hook, had, true)
	}
	answer(response, map[string]any{"ok": true, "hook": hook.asked(), "greeted": hook.Greeted != "" && hook.Greeted != before.Greeted})
}

func hooksFullNo(list hookList) *account.AppRefusal {
	return &account.AppRefusal{Status: http.StatusConflict, Body: refusalBody("hook_address_full", "The app takes at most "+strconv.Itoa(list.holds())+" webhooks here.")}
}

// hooksFull says a list holds no more; asked again as one is kept (keepHook),
// and first here so that no line is said where it isn't.
func (service *Service) hooksFull(ctx context.Context, app *installed, list hookList) (bool, error) {
	held := 0
	err := service.records().QueryRowContext(ctx, `SELECT count(*) FROM hook_addresses WHERE app_id = ? AND key = ?`, app.manifest.ID, list.Key).Scan(&held)
	return held >= list.holds(), err
}

// hookLeadsWithin is how long an address is looked up as it is entered.
const hookLeadsWithin = 10 * time.Second

// entered is a webhook with the address a person typed for it, sealed, and
// said to where it leads if it is a chat's; or why it isn't one.
func (service *Service) entered(ctx context.Context, app *installed, identity account.Identity, hook hookAddress, written string) (hookAddress, *account.AppRefusal) {
	address, host, no := outbound.ReadHook(written)
	if no == nil {
		within, done := context.WithTimeout(ctx, hookLeadsWithin)
		no = outbound.HookLeads(within, host)
		done()
	}
	if no != nil {
		return hook, hookNo("hook_address_"+no.Why, no.Error()+".")
	}
	if service.checks.Seal == nil {
		return hook, &account.AppRefusal{Status: http.StatusServiceUnavailable, Body: refusalBody("hook_address_unsaved", "This server can't keep webhooks for apps.")}
	}
	sealed, err := service.checks.Seal(address)
	if err != nil {
		return hook, &account.AppRefusal{Status: http.StatusInternalServerError, Body: refusalBody("hook_address_unsaved", "The webhook wasn't saved.")}
	}
	said, refused := service.greet(ctx, app, identity, address, host)
	if refused != nil {
		return hook, refused
	}
	now := stamp(appNow())
	hook = hookAddress{ID: hook.ID, Key: hook.Key, By: hook.By, Name: hook.Name, Host: host, Sealed: sealed, Added: now}
	if said {
		hook.Greeted = now
	}
	return hook, nil
}

// dropHook takes back a webhook the person gave an app.
func (service *Service) dropHook(response http.ResponseWriter, request *http.Request) {
	app, identity, ok := service.hookPerson(response, request)
	if !ok {
		return
	}
	ctx := request.Context()
	hook, err := service.hookNamed(ctx, app.manifest.ID, request.PathValue("id"))
	if errors.Is(err, errHookNotFound) || err == nil && hook.By != identity.UserID {
		refuse(response, http.StatusNotFound, "hook_address_not_found", "You have no such webhook in this app any more: whoever added one removes it, or the server's administrator.")
		return
	}
	if err == nil {
		_, err = service.records().ExecContext(ctx, `DELETE FROM hook_addresses WHERE id = ? AND app_id = ?`, hook.ID, app.manifest.ID)
	}
	if err != nil {
		refuse(response, http.StatusInternalServerError, "hook_address_unsaved", "The webhook wasn't removed.")
		return
	}
	service.notedHook(ctx, identity.UserID, app, hook, true, false)
	answer(response, map[string]any{"ok": true})
}
