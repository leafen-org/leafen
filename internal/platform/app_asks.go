package platform

import (
	"context"
	"net/http"
	"slices"

	"leafen.org/leafen/internal/account"
)

// A run that needed another app the administrator hasn't given it says so
// beside its answer (appNeed), and the platform's page over the app's screen
// tells the person why and has them ask: the server's administrator lets it
// there, and anyone else sends the administrators a request, the way one for
// invite links goes (guest_asks.go) — one waiting for each app and the app
// it calls, whoever else asks joining it.

// needs notes an app a run needed, once.
func (run *asksOfRun) needs(need appNeed) {
	run.mu.Lock()
	defer run.mu.Unlock()
	if !slices.ContainsFunc(run.need, func(each appNeed) bool { return each.App == need.App && each.Why == need.Why }) {
		run.need = append(run.need, need)
	}
}

// needed are what a run needed, with what the person may do of each.
func (service *Service) needed(ctx context.Context, app *installed, identity account.Identity, run *asksOfRun) []appNeed {
	run.mu.Lock()
	needs := slices.Clone(run.need)
	run.mu.Unlock()
	if len(needs) == 0 || !pressed(identity) {
		return nil
	}
	administrator := false
	if service.checks.Administrator != nil {
		// dropped read: unread, they are offered to ask the administrators
		administrator, _ = service.checks.Administrator(ctx, identity.UserID)
	}
	for index, need := range needs {
		switch {
		case administrator && need.Why == "not_approved" && service.letsAny(ctx, app, need.App):
			// dropped read: unread, the window says nothing of who is asked again; each hears it on their own page of the app
			needs[index].May, needs[index].AsksAgain = "let", service.countsAgain(ctx).byLink(app, need.App)
		case administrator:
			needs[index].May = "manage"
		default:
			needs[index].May = service.mayAsk(ctx, app, need.App, identity.UserID)
		}
	}
	return needs
}

// letsAny says whether letting an app run another's actions anywhere but in
// an install's review lets it any: not where each left shut can't be undone.
func (service *Service) letsAny(ctx context.Context, caller *installed, calleeID string) bool {
	links, err := readLinks(ctx, service.records(), `caller_id = ? AND callee_id = ?`, caller.manifest.ID, calleeID)
	if err != nil {
		return false
	}
	return slices.ContainsFunc(caller.manifest.Uses.Apps[calleeID], func(action string) bool {
		at := slices.IndexFunc(links, func(each link) bool { return each.Action == action })
		held := link{}
		if at >= 0 {
			held = links[at]
		}
		_, opened, state := service.linkState(calleeID, action, held, at >= 0)
		return state == linkOff && (opened.Does != doesFinal || held.Does == doesFinal)
	})
}

// otherApp reads which other app a person's request on an app's page is
// about: {"app": "com.example.stock"}, one of those the app asks for. It
// answers the refusal itself.
func (service *Service) otherApp(response http.ResponseWriter, request *http.Request, app *installed) (string, bool) {
	asked := struct {
		App string `json:"app"`
	}{}
	if err := readJSON(request, &asked); err != nil || len(app.manifest.Uses.Apps[asked.App]) == 0 {
		refuse(response, http.StatusBadRequest, "link_invalid", `This takes {"app": "com.example.stock"}, an app this one asks for.`)
		return "", false
	}
	return asked.App, true
}

// askForApp asks the administrators to let an app run another's actions:
// POST /a/<slug>/_/apps/ask {"app": "<the other's id>"}, a person's own press.
func (service *Service) askForApp(response http.ResponseWriter, request *http.Request) {
	app, identity, ok := service.openApp(response, request)
	if !ok {
		return
	}
	if !pressed(identity) {
		refuse(response, http.StatusForbidden, "sign_in_needed", "Only the person asks for this, on the app's own page.")
		return
	}
	other, ok := service.otherApp(response, request, app)
	if !ok {
		return
	}
	service.sendAsk(response, request, app, other, identity.UserID)
}

// letAppHere lets an app run another's actions from its own page, where the
// administrator met what it needs: POST /a/<slug>/_/apps/let {"app"}.
func (service *Service) letAppHere(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administratorThemself(response, request)
	if !ok {
		return
	}
	app, _, ok := service.openApp(response, request)
	if !ok {
		return
	}
	other, ok := service.otherApp(response, request, app)
	if !ok {
		return
	}
	if err := service.letLink(request.Context(), app, other, "", true, identity.UserID); err != nil {
		refuseLink(response, err)
		return
	}
	service.answerAsks(context.WithoutCancel(request.Context()), app, other, guestsAskAllowed, identity.UserID)
	answer(response, map[string]any{"ok": true})
}

// otherNames are what people call the other app an app's request is about,
// by its id where it isn't installed.
func (service *Service) otherNames(id string) map[string]string {
	if app := service.appByID(id); app != nil {
		return app.manifest.Name
	}
	return map[string]string{"en": id}
}

// linksChanged carries out what a version installed does to the links others
// have with it: people let nothing of an app signed by another key than they
// let (endCallers), requests about apps that work now are answered, and the
// administrators are told of each app that ran an action this version doesn't
// open any more, or that can't be undone in it now, let or not. called are
// the links others called the version before by, nil before the first.
func (service *Service) linksChanged(ctx context.Context, before *installed, called []link, now *installed, by string) {
	if before != nil && before.signedBy != now.signedBy {
		service.endCallers(ctx, now.manifest.ID)
	}
	service.settleAsks(ctx, by)
	if before == nil || service.checks.TellAdministrators == nil {
		return
	}
	told := map[string]bool{}
	for _, each := range called {
		caller := service.appByID(each.Caller)
		_, opened := before.manifest.opened(each.Action)
		if caller == nil || told[each.Caller] || !opened || !caller.manifest.Uses.runs(each.Callee, each.Action) {
			continue
		}
		links, err := readLinks(ctx, service.records(), `caller_id = ? AND callee_id = ? AND action = ?`, each.Caller, each.Callee, each.Action)
		if err != nil || len(links) == 0 {
			continue
		}
		if _, _, state := service.linkState(each.Callee, each.Action, links[0], true); state != linkUnopened && state != linkOff {
			continue
		}
		told[each.Caller] = true
		// dropped write: a notice only; the app's line in Server admin says which of its connections don't work
		_ = service.checks.TellAdministrators(ctx, account.AppNotice{Kind: account.AppLinkLost, Key: actorID(each.Caller) + ":" + now.digest,
			Names: caller.manifest.Name, Other: now.manifest.Name, Target: adminPage(caller.manifest.Slug)})
	}
}

// endCallers takes back what people let other apps run in an app: it was
// removed, or another key signs it now, and they are asked anew.
func (service *Service) endCallers(ctx context.Context, appID string) {
	keep := service.checks.Apps.Keep
	if keep == nil {
		return
	}
	for _, caller := range service.installedApps() {
		if len(caller.manifest.Uses.Apps[appID]) == 0 {
			continue
		}
		rest := caller.manifest.Uses.most()
		for _, action := range caller.manifest.Uses.Apps[appID] {
			delete(rest, appID+"/"+action)
		}
		// dropped write: the link holds to the app and its key all the same (linkState)
		_ = keep(ctx, actorID(caller.manifest.ID), rest)
	}
}

// settleAsks answers the requests about other apps, and to use an app, that
// everyone who made them has now, whatever gave it to them: the app
// installed, opened to them or turned on again.
func (service *Service) settleAsks(ctx context.Context, by string) {
	rows, err := service.records().QueryContext(ctx, `SELECT app_id, about, user_id FROM guest_asks JOIN guest_ask_people ON ask_id = id
		WHERE answer = '' AND about <> '' ORDER BY app_id, about`)
	if err != nil {
		return
	}
	type about struct{ app, other string }
	asked := map[about][]string{}
	for rows.Next() {
		each, person := about{}, ""
		if rows.Scan(&each.app, &each.other, &person) == nil {
			asked[each] = append(asked[each], person)
		}
	}
	_ = rows.Close()
	for each, people := range asked {
		caller := service.appByID(each.app)
		if caller == nil {
			continue
		}
		works := func(person string) bool {
			if each.other == askToUse {
				return service.mayUse(ctx, caller, person)
			}
			callee := service.appByID(each.other)
			if callee == nil || !service.mayUse(ctx, callee, person) {
				return false
			}
			links, err := readLinks(ctx, service.records(), `caller_id = ? AND callee_id = ?`, each.app, each.other)
			return err == nil && !slices.ContainsFunc(caller.manifest.Uses.Apps[each.other], func(action string) bool {
				at := slices.IndexFunc(links, func(link link) bool { return link.Action == action })
				if at < 0 {
					return true
				}
				_, opened, state := service.linkState(each.other, action, links[at], true)
				return state != "" && opened.Does != doesFinal
			})
		}
		if !slices.ContainsFunc(people, func(person string) bool { return !works(person) }) {
			service.answerAsks(ctx, caller, each.other, guestsAskAllowed, by)
		}
	}
}
