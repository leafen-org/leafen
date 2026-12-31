package platform

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strings"
)

// What an app runs of another app's (app_uses.go) the administrator lets as
// they install either of the two, an action at a time: its review names each
// with what it does, and one press lets them all — but those that can't be
// undone, each of which stays shut until they tick it there. A link holds to
// the app it was let for: the app's id, never its address, and the key that
// signs it. It ends as that app is removed, and stands again only by the
// administrator installing the app anew, whose review names who calls it.
// They cut a link whenever they like, in Server admin › Apps, and the next
// call is refused.

// link is one action of another app's (callee) an app (caller) runs, as the
// administrator let it.
type link struct {
	Caller, Callee, Action string
	// Does is what the action did as they let it, "" while its app wasn't there.
	Does string
	On   bool
	// Bound says the app called was installed as they let it, and Key the key it was signed by.
	Bound bool
	Key   string
}

// Why a link doesn't work now, "" for one that does.
const (
	linkMissing  = "missing"  // the app isn't installed
	linkUnopened = "unopened" // the app doesn't open the action to others, now or ever
	linkOff      = "off"      // the administrator didn't let it, or cut it, or the app's key changed
	linkPaused   = "paused"   // the app is stopped
)

type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func readLinks(ctx context.Context, db querier, where string, args ...any) ([]link, error) {
	rows, err := db.QueryContext(ctx, `SELECT caller_id, callee_id, action, does, let, bound, callee_key FROM app_links
		WHERE `+where+` ORDER BY caller_id, callee_id, action`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	links := []link{}
	for rows.Next() {
		each := link{}
		if err := rows.Scan(&each.Caller, &each.Callee, &each.Action, &each.Does, &each.On, &each.Bound, &each.Key); err != nil {
			return nil, err
		}
		links = append(links, each)
	}
	return links, rows.Err()
}

// linkState is why an app's call of another's action doesn't work now, ""
// where it does, with the action as the app called opens it. It is the one
// judgment of a link: the call, what people are asked and every screen go by it.
func (service *Service) linkState(calleeID, action string, held link, found bool) (*installed, openedAction, string) {
	callee := service.appByID(calleeID)
	if callee == nil {
		return nil, openedAction{}, linkMissing
	}
	opened, opens := callee.manifest.opened(action)
	switch {
	case !opens:
		return callee, openedAction{Action: action}, linkUnopened
	case !found || !held.On || !held.Bound || held.Key != callee.signedBy || opened.Does == doesFinal && held.Does != doesFinal:
		return callee, opened, linkOff
	case !callee.runs():
		return callee, opened, linkPaused
	}
	return callee, opened, ""
}

// linkView is a link as people's screens show it.
type linkView struct {
	Caller linkedApp `json:"caller"`
	Callee linkedApp `json:"callee"`
	Action string    `json:"action"`
	Name   string    `json:"name"`
	Does   string    `json:"does,omitempty"`
	// State is why it doesn't work now, "" where it does; On whether the administrator lets it.
	State string `json:"state,omitempty"`
	On    bool   `json:"on"`
	// AsksAgain is how many people letting the pair's actions asks again (asks_again.go), of a pair with none let.
	AsksAgain int `json:"asksAgain,omitempty"`
}

type linkedApp struct {
	ID   string `json:"id"`
	Slug string `json:"slug,omitempty"`
	Name string `json:"name"`
}

func linkedAs(id string, app *installed, language string) linkedApp {
	if app == nil {
		return linkedApp{ID: id, Name: id}
	}
	return linkedApp{ID: id, Slug: app.manifest.Slug, Name: app.manifest.NameIn(language)}
}

// linksOf are the links an installed app has, those it calls by and those it
// is called by, for the administrator.
func (service *Service) linksOf(ctx context.Context, app *installed, language string) ([]linkView, error) {
	links, err := readLinks(ctx, service.records(), `caller_id = ? OR callee_id = ?`, app.manifest.ID, app.manifest.ID)
	if err != nil {
		return nil, err
	}
	views := []linkView{}
	for _, each := range links {
		caller := service.appByID(each.Caller)
		if caller == nil || !caller.manifest.Uses.runs(each.Callee, each.Action) {
			continue
		}
		callee, opened, state := service.linkState(each.Callee, each.Action, each, true)
		views = append(views, viewOf(linkedAs(each.Caller, caller, language), linkedAs(each.Callee, callee, language), opened, each, state, language))
	}
	// Each pair's actions in the order the app that runs them names them.
	slices.SortStableFunc(views, func(one, other linkView) int {
		if one.Caller.ID != other.Caller.ID || one.Callee.ID != other.Callee.ID {
			return 0
		}
		asked := service.appByID(one.Caller.ID).manifest.Uses.Apps[one.Callee.ID]
		return cmp.Compare(slices.Index(asked, one.Action), slices.Index(asked, other.Action))
	})
	return views, nil
}

func viewOf(caller, callee linkedApp, opened openedAction, held link, state, language string) linkView {
	name := nameIn(opened.Name, language)
	if name == "" {
		name = held.Action
	}
	does := opened.Does
	if does == "" {
		does = held.Does
	}
	return linkView{Caller: caller, Callee: callee, Action: held.Action, Name: name, Does: does, State: state, On: held.On}
}

// linksLeft is what installing a package does to the links held: those the
// app asks for are let, those it asks for no longer go, and those it is
// called by hold to it as it is installed now — each action that can't be
// undone only where the administrator ticked it (open), none with the apps
// whose box they left empty (said.cut), and those with the ones they ticked
// (said.joined) whatever stood before. What else they cut before stays cut.
func (service *Service) linksLeft(pack Package, held []link, said installAnswers) (kept, gone []link) {
	id := pack.Manifest.ID
	keep := func(asked link, callee *Manifest, key string) {
		at := slices.IndexFunc(held, func(each link) bool { return each.ticked() == asked.ticked() })
		if at >= 0 {
			asked = held[at]
		} else {
			asked.On = true
		}
		ticked := slices.Contains(said.open, asked.ticked())
		// One that can't be undone has a box of its own.
		if asked.Does != doesFinal && (slices.Contains(said.joined, asked.Caller) || slices.Contains(said.joined, asked.Callee)) {
			asked.On = true
		}
		if callee != nil {
			opened, _ := callee.opened(asked.Action)
			switch {
			case opened.Does == doesFinal && ticked:
				asked.On, asked.Does = true, doesFinal
			case opened.Does == doesFinal && asked.Does != doesFinal:
				asked.On = false
			case opened.Does != "":
				asked.Does = opened.Does
			}
			asked.Bound, asked.Key = true, key
		}
		if slices.Contains(said.cut, asked.Caller) || slices.Contains(said.cut, asked.Callee) {
			asked.On = false
		}
		kept = append(kept, asked)
	}
	for _, calleeID := range sortedKeys(pack.Manifest.Uses.Apps) {
		callee, key := (*Manifest)(nil), ""
		if app := service.appByID(calleeID); app != nil {
			callee, key = &app.manifest, app.signedBy
		}
		for _, action := range pack.Manifest.Uses.Apps[calleeID] {
			keep(link{Caller: id, Callee: calleeID, Action: action}, callee, key)
		}
	}
	for _, each := range held {
		switch {
		case each.Caller == id && !pack.Manifest.Uses.runs(each.Callee, each.Action):
			gone = append(gone, each)
		case each.Callee == id:
			keep(each, &pack.Manifest, pack.SignedBy)
		}
	}
	return kept, gone
}

// keepLinks writes what installing a package does to the links (linksLeft).
func (service *Service) keepLinks(ctx context.Context, tx *sql.Tx, pack Package, by string, said installAnswers) error {
	id, now := pack.Manifest.ID, stamp(appNow())
	held, err := readLinks(ctx, tx, `caller_id = ? OR callee_id = ?`, id, id)
	if err != nil {
		return err
	}
	kept, gone := service.linksLeft(pack, held, said)
	for _, each := range kept {
		if _, err := tx.ExecContext(ctx, `INSERT INTO app_links (caller_id, callee_id, action, does, let, bound, callee_key, set_by, set_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (caller_id, callee_id, action) DO UPDATE SET does = excluded.does, let = excluded.let,
			bound = excluded.bound, callee_key = excluded.callee_key, set_by = excluded.set_by, set_at = excluded.set_at`,
			each.Caller, each.Callee, each.Action, each.Does, each.On, each.Bound, each.Key, by, now); err != nil {
			return err
		}
	}
	for _, each := range gone {
		if _, err := tx.ExecContext(ctx, `DELETE FROM app_links WHERE caller_id = ? AND callee_id = ? AND action = ?`, each.Caller, each.Callee, each.Action); err != nil {
			return err
		}
	}
	return nil
}

// dropLinks lets go of the links of an app removed: those it called by, and
// what those it was called by held to.
func dropLinks(ctx context.Context, db executor, appID string) error {
	_, own := db.ExecContext(ctx, `DELETE FROM app_links WHERE caller_id = ?`, appID)
	_, others := db.ExecContext(ctx, `UPDATE app_links SET bound = 0, callee_key = '' WHERE callee_id = ?`, appID)
	return errors.Join(own, others)
}

// errFinalAtInstall refuses to let an action that can't be undone but as its app is installed.
var errFinalAtInstall = errors.New("an action that can't be undone is let only as the app is installed or updated")

// linksTurned are the links by which an app runs these of another's actions,
// as they stand once let or cut, of those held now: without the ones that
// can't be undone, which are let only as an app is installed.
func (service *Service) linksTurned(caller *installed, calleeID string, actions []string, links []link, on bool) []link {
	callee, left := service.appByID(calleeID), []link{}
	for _, action := range actions {
		held := link{Caller: caller.manifest.ID, Callee: calleeID, Action: action}
		if at := slices.IndexFunc(links, func(other link) bool { return other.ticked() == held.ticked() }); at >= 0 {
			held = links[at]
		}
		held.On = on
		if callee != nil {
			opened, _ := callee.manifest.opened(action)
			if on && opened.Does == doesFinal && held.Does != doesFinal {
				continue
			}
			if on {
				held.Bound, held.Key = true, callee.signedBy
				if opened.Does != "" {
					held.Does = opened.Does
				}
			}
		}
		left = append(left, held)
	}
	return left
}

// letLink lets an app run another's action, or cuts it; every action of the
// other app's it asks for without one named, those that can't be undone apart.
func (service *Service) letLink(ctx context.Context, caller *installed, calleeID, action string, on bool, by string) error {
	asked := caller.manifest.Uses.Apps[calleeID]
	if action != "" {
		if !slices.Contains(asked, action) {
			return errAppGone
		}
		asked = []string{action}
	}
	if len(asked) == 0 {
		return errAppGone
	}
	service.installing.Lock()
	defer service.installing.Unlock()
	links, err := readLinks(ctx, service.records(), `caller_id = ? AND callee_id = ?`, caller.manifest.ID, calleeID)
	if err != nil {
		return err
	}
	relinked := service.watchLinks(ctx, caller.manifest.ID)
	defer func() { relinked(by) }()
	left, turned := service.linksTurned(caller, calleeID, asked, links, on), []string{}
	for _, held := range left {
		if _, err := service.records().ExecContext(ctx, `INSERT INTO app_links (caller_id, callee_id, action, does, let, bound, callee_key, set_by, set_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (caller_id, callee_id, action) DO UPDATE SET does = excluded.does, let = excluded.let,
			bound = excluded.bound, callee_key = excluded.callee_key, set_by = excluded.set_by, set_at = excluded.set_at`,
			held.Caller, held.Callee, held.Action, held.Does, held.On, held.Bound, held.Key, by, stamp(appNow())); err != nil {
			return err
		}
		if was := slices.ContainsFunc(links, func(each link) bool { return each.ticked() == held.ticked() && each.On }); was != on {
			turned = append(turned, held.Action)
		}
	}
	if len(left) == 0 {
		return errFinalAtInstall
	}
	service.notedLinks(ctx, by, caller, calleeID, turned, on)
	service.appsChanged()
	return nil
}

// adminLink lets an app run another's action, or cuts it: {"app":
// "app:<slug>", "to": "<the other app's id>", "action": "take", "on": false},
// every action it runs there without one.
func (service *Service) adminLink(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administratorThemself(response, request)
	if !ok {
		return
	}
	asked := linkAsked{}
	if err := readJSON(request, &asked); err != nil || asked.On == nil {
		refuse(response, http.StatusBadRequest, "link_invalid", `This takes {"app": "app:<slug>", "to": "com.example.stock", "action": "take", "on": false}, action left out for all.`)
		return
	}
	slug, _ := appSlug(asked.App)
	app, held := service.app(slug)
	if !held {
		refuse(response, http.StatusNotFound, "app_not_found", "No such installed app.")
		return
	}
	if err := service.letLink(request.Context(), app, asked.To, asked.Action, *asked.On, identity.UserID); err != nil {
		refuseLink(response, err)
		return
	}
	if *asked.On {
		service.answerAsks(context.WithoutCancel(request.Context()), app, asked.To, guestsAskAllowed, identity.UserID)
	}
	links, err := service.linksOf(request.Context(), app, service.language(request.Context(), identity.UserID))
	if err != nil {
		refuse(response, http.StatusInternalServerError, "links_unread", "The app's connections couldn't be read.")
		return
	}
	answer(response, map[string]any{"ok": true, "links": links})
}

// refuseLink says why a link isn't let, or cut.
func refuseLink(response http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errAppGone):
		refuse(response, http.StatusNotFound, "link_not_found", "The app runs no such action of that app's.")
	case errors.Is(err, errFinalAtInstall):
		refuse(response, http.StatusConflict, "final_at_install", "An action that can't be undone is let only as the app is installed or updated, ticked in its review.")
	default:
		refuse(response, http.StatusInternalServerError, "link_unsaved", "It wasn't saved.")
	}
}

// linkAsked is what adminLink takes.
type linkAsked struct {
	App    string `json:"app"`
	To     string `json:"to"`
	Action string `json:"action"`
	On     *bool  `json:"on"`
}

// appUses are the actions of other apps an app asks a person to let it run,
// each a line among what it uses (uses.go), named by the other app's id and
// the action: "com.example.stock/levels". Here says it works now, the person
// apart: what doesn't is asked of no one.
func (service *Service) appUses(ctx context.Context, manifest Manifest, language string) []use {
	if len(manifest.Uses.Apps) == 0 {
		return nil
	}
	held := map[string]link{}
	// dropped read: unread, no link works, and nothing of them is asked
	links, _ := readLinks(ctx, service.records(), `caller_id = ?`, manifest.ID)
	for _, each := range links {
		held[each.Callee+"/"+each.Action] = each
	}
	uses := []use{}
	for _, calleeID := range sortedKeys(manifest.Uses.Apps) {
		for _, action := range manifest.Uses.Apps[calleeID] {
			key := calleeID + "/" + action
			let, found := held[key]
			callee, opened, state := service.linkState(calleeID, action, let, found)
			app := linkedAs(calleeID, callee, language)
			line := use{Service: key, Title: nameIn(opened.Name, language), May: opened.may(), Here: state == "" || state == linkPaused,
				App: &app, State: state, Final: opened.Does == doesFinal}
			if line.Title == "" {
				line.Title = action
			}
			uses = append(uses, line)
		}
	}
	return uses
}

// usedApp is the other app a use names, "" for a service's.
func usedApp(service string) string {
	app, _, found := strings.Cut(service, "/")
	if !found {
		return ""
	}
	return app
}
