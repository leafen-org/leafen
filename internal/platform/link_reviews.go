package platform

import (
	"context"
	"slices"
	"strings"
)

// What an install does to the links between apps (links.go), as the
// administrator reads it before they press: in the review's window, and in
// the question their agent puts to them.

// reviewedLink is a link as an install's review shows it, with what
// installing does to it.
type reviewedLink struct {
	linkView
	// Lets says the install lets it: a press of the review's button is the
	// administrator's word for it. Asks says it can't be undone and stays
	// shut unless they tick it, Ticks being what the install then names it by.
	Lets  bool   `json:"lets,omitempty"`
	Asks  bool   `json:"asks,omitempty"`
	Ticks string `json:"ticks,omitempty"`
	// Ends says an action the installed version opened, and the app named as
	// its caller runs, is gone in this one, or does more.
	Ends bool `json:"ends,omitempty"`
}

// ticked names a link whose action can't be undone, as an install that opens it says it.
func (each link) ticked() string { return each.Caller + "~" + each.Callee + "~" + each.Action }

// linksReviewed are the links installing a package makes, keeps or ends:
// those the app calls by, and those the installed apps call it by.
func (service *Service) linksReviewed(ctx context.Context, pack Package, language string) ([]reviewedLink, error) {
	id := pack.Manifest.ID
	held, err := readLinks(ctx, service.records(), `caller_id = ? OR callee_id = ?`, id, id)
	if err != nil {
		return nil, err
	}
	next := &installed{manifest: pack.Manifest, signedBy: pack.SignedBy}
	reviewed := []reviewedLink{}
	add := func(caller, callee *installed, asked link) {
		at := slices.IndexFunc(held, func(each link) bool { return each.ticked() == asked.ticked() })
		found := at >= 0
		if found {
			asked = held[at]
		}
		view, opened, opens := reviewedLink{}, openedAction{Action: asked.Action}, false
		state := linkMissing
		if callee != nil {
			if opened, opens = callee.manifest.opened(asked.Action); !opens {
				state = linkUnopened
			} else {
				state = ""
			}
		}
		view.linkView = viewOf(linkedAs(asked.Caller, caller, language), linkedAs(asked.Callee, callee, language), opened, asked, state, language)
		final := opens && opened.Does == doesFinal
		switch {
		case final && !(asked.On && asked.Does == doesFinal):
			view.Asks, view.Ticks, view.On = true, asked.ticked(), false
		case !found || asked.On:
			view.Lets, view.On = true, true
		}
		if was := service.appByID(asked.Callee); asked.Callee == id && was != nil {
			before, opened := was.manifest.opened(asked.Action)
			view.Ends = opened && found && asked.On && (!opens || final && asked.Does != doesFinal)
			// What this version doesn't open any more goes by the name the one installed gives it.
			if opened && !opens {
				view.Name = nameIn(before.Name, language)
			}
		}
		reviewed = append(reviewed, view)
	}
	for _, calleeID := range sortedKeys(pack.Manifest.Uses.Apps) {
		for _, action := range pack.Manifest.Uses.Apps[calleeID] {
			add(next, service.appByID(calleeID), link{Caller: id, Callee: calleeID, Action: action})
		}
	}
	for _, caller := range service.installedApps() {
		for _, action := range caller.manifest.Uses.Apps[id] {
			add(caller, next, link{Caller: caller.manifest.ID, Callee: id, Action: action})
		}
	}
	return reviewed, nil
}

// linkSaid is one of those actions in a question an administrator's agent
// puts to them: what it is called, and whether it reads or changes.
func linkSaid(opened openedAction, action, language string) string {
	name := nameIn(opened.Name, language)
	if name == "" {
		name = action
	}
	return actionSaid(askedItem{Name: name, Does: opened.Does}, language)
}

// linksSaid are the lines an install's question has of other apps, as its
// review's window has them: what the app runs of each (calls) or each of it,
// what of that doesn't work or ends, and what stays off for the administrator
// to turn on themself.
func (from askedFrom) linksSaid(items []askedItem, calls bool) []string {
	change := map[string]askedItem{}
	for _, each := range items {
		change[each.Key] = each
	}
	said := []string{}
	pairs, order := map[string][]reviewedLink{}, []linkedApp{}
	for _, each := range from.links {
		other := each.Caller
		if calls {
			other = each.Callee
		}
		if (each.Caller.ID == from.ID) != calls {
			continue
		}
		if pairs[other.ID] == nil {
			order = append(order, other)
		}
		pairs[other.ID] = append(pairs[other.ID], each)
	}
	for _, other := range order {
		pair, app := pairs[other.ID], quoted(from.language, other.Name)
		names := func(which func(reviewedLink) bool, does bool) []string {
			names := []string{}
			for _, each := range pair {
				if !which(each) {
					continue
				}
				was := change[link{Caller: each.Caller.ID, Callee: each.Callee.ID, Action: each.Action}.ticked()]
				item := askedItem{Name: each.Name, Change: was.Change, Stands: was.Stands}
				if does {
					item.Does = each.Does
				}
				names = append(names, item.marked(from.language, actionSaid(item, from.language)))
			}
			return names
		}
		line := func(words worded, names []string) {
			// Its own %s for the names is left as the app's name goes in.
			said = append(said, listedIn(words.with(from.language, strings.ReplaceAll(app, "%", "%%"), "%s"), names)...)
		}
		uses := worded{"Used by %s: %s", "%s 앱이 이 앱을 씀: %s"}
		if calls {
			uses = worded{"Uses %s: %s", "%s 앱을 씀: %s"}
		}
		line(uses, names(func(each reviewedLink) bool { return !each.Asks && each.On && each.State != linkUnopened }, true))
		if slices.ContainsFunc(pair, func(each reviewedLink) bool { return each.State == linkMissing }) {
			said = append(said, worded{"%s isn’t installed here yet: its own install shows this connection again",
				"%s 앱은 이 서버에 아직 없음 — 그 앱을 설치할 때 이 연결을 다시 보여 줌"}.with(from.language, app))
		}
		line(worded{"Won’t work, as %s here doesn’t offer it to other apps: %s", "%s 앱이 다른 앱에 열어 두지 않아 쓸 수 없는 기능: %s"},
			names(func(each reviewedLink) bool { return each.State == linkUnopened && each.On && !each.Ends }, false))
		line(worded{"Cut off with %s before, and installing leaves it off: %s", "%s 앱과 끊어 두어 설치해도 꺼진 채로 두는 기능: %s"},
			names(func(each reviewedLink) bool { return !each.Asks && !each.On && each.State == "" }, false))
		line(worded{"Won’t work for %s after this update: %s", "이 업데이트 뒤에 %s 앱이 쓸 수 없게 되는 기능: %s"},
			names(func(each reviewedLink) bool { return each.Ends }, false))
		line(worded{"Stays off with %s, as it can’t be undone — you turn it on yourself in the app’s review: %s",
			"%s 앱과의 일 가운데 되돌릴 수 없어 꺼 둔 채 설치함 — 앱의 설치 검토 창에서 직접 켭니다: %s"},
			names(func(each reviewedLink) bool { return each.Asks }, false))
	}
	return said
}
