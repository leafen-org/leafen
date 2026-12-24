package platform

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"
)

// A bundle of an app's data outlasts the data: who took it out downloads it
// until it goes, though the app's data was deleted meanwhile, and whoever is
// about to delete the data hears of one that wasn't downloaded yet.

// outlasting is the app a slug named whose data was deleted while a person's
// bundle of it is there still: what they took out is theirs until it goes.
func (all *takeouts) outlasting(slug, userID string) (takenApp, bool) {
	all.mu.Lock()
	defer all.mu.Unlock()
	for _, held := range all.held {
		if held.Slug == slug && held.UserID == userID && held.State == takeoutReady {
			return takenApp{slug: slug, id: held.AppID, names: held.Names, gone: true}, true
		}
	}
	return takenApp{}, false
}

// untakenView says, to someone about to delete an app's data, that a bundle of
// it wasn't downloaded yet: whether it is their own, and until when it is there.
type untakenView struct {
	Yours bool   `json:"yours"`
	Ends  string `json:"ends"`
}

// untaken is the bundle of an app that wasn't downloaded whole and stays the
// longest, a person's own before anyone else's; nil for none.
func (all *takeouts) untaken(appID, userID string) *untakenView {
	all.mu.Lock()
	defer all.mu.Unlock()
	view, ends := (*untakenView)(nil), time.Time{}
	for _, held := range all.held {
		if held.AppID != appID || held.State != takeoutReady || !slices.ContainsFunc(held.Parts, func(each takeoutPart) bool { return !each.Taken }) {
			continue
		}
		yours := held.UserID == userID
		if view == nil || yours && !view.Yours || yours == view.Yours && held.Ends.After(ends) {
			view, ends = &untakenView{Yours: yours, Ends: stamp(held.Ends)}, held.Ends
		}
	}
	return view
}

// takenView is an app whose data was deleted, and the reader's bundle of it is there still.
type takenView struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Ends string `json:"ends"`
}

// outlast are the reader's bundles of apps whose data is on the server no more.
func (service *Service) outlast(ctx context.Context, language, userID string) []takenView {
	service.takeouts.mu.Lock()
	ready := []takeout{}
	for _, held := range service.takeouts.held {
		if held.UserID == userID && held.State == takeoutReady {
			ready = append(ready, held.takeout)
		}
	}
	service.takeouts.mu.Unlock()
	views := []takenView{}
	for _, kept := range ready {
		if _, found, err := service.takenApp(ctx, kept.Slug); err != nil || found || !service.takesOut(ctx, kept.AppID, userID) {
			continue
		}
		views = append(views, takenView{ID: "app:" + kept.Slug, Name: cmp.Or(nameIn(kept.Names, language), kept.Slug), Ends: stamp(kept.Ends)})
	}
	slices.SortFunc(views, func(one, other takenView) int { return strings.Compare(one.ID, other.ID) })
	return views
}
