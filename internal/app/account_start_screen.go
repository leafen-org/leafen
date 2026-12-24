package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
)

// A person's start screen holds a place for each service the server runs —
// the pages, the messenger, the drive, the office — and for each installed
// app they may open. They put the places in an order of their own and hide
// those they don't use, which then wait together at the screen's end; both
// are the person's alone, on every device of theirs, kept beside their
// display preferences (account_display_preferences.go).
//
// What is kept is an order, not places with gaps between them: a place the
// person hasn't ordered comes after those they have, as one new here does.
// The order keeps the place of what isn't here now — a service turned off
// (service_switches.go), an app removed or no longer given to the person —,
// so it comes back where it stood, hidden if it was. Turning a service off
// or removing an app is the server's administrator's, for everyone
// (administrator_service_switches.go, the platform's remove); nothing here
// does either.

const (
	accountStartScreenPath      = "/account/start-screen"
	accountStartScreenBodyBytes = 32 << 10
	// accountStartScreenMost bounds the places an account keeps the order of,
	// those not here now among them.
	accountStartScreenMost    = 500
	accountStartScreenIDBytes = 64

	errorCodeAccountStartScreenInvalid = "LEAFEN_ACCOUNT_START_SCREEN_INVALID"
	errorCodeAccountStartScreenFailed  = "LEAFEN_ACCOUNT_START_SCREEN_FAILED"
)

// accountStartScreen is a person's start screen: its places now, in their
// order, the hidden ones where they would stand — and for an administrator
// the app it offers to install (account_start_screen_featured.go).
type accountStartScreen struct {
	Places   []accountStartScreenPlace   `json:"places"`
	Featured *accountStartScreenFeatured `json:"featured,omitempty"`
}

type accountStartScreenPlace struct {
	// ID is a service's name, or "app:" and an installed app's slug.
	ID string `json:"id"`
	// Name is what the person calls it, in their language.
	Name   string `json:"name"`
	Hidden bool   `json:"hidden"`
	// Unread is how many notices wait unread there for the person, as its
	// own screens count them: the pages' inboxes, the messenger's Activity,
	// an installed app's notices. 0 for a hidden place, put out of sight, and
	// for one without notices that wait to be read.
	Unread int `json:"unread"`
}

// A change names what it changes: the places in the order they are to show,
// those left out coming after in the order they have; places to hide; places
// to show again; the app offered, set aside.
type accountStartScreenInput struct {
	Order    []string `json:"order"`
	Hide     []string `json:"hide"`
	Show     []string `json:"show"`
	SetAside string   `json:"setAside"`
}

// keptStartScreen is what the account keeps: the order once the person set
// one, with what isn't here now in its place, and what they hid — and
// whether the app list its "앱 추가" opens shows the apps in English too
// (account_english_apps.go), the app offered they set aside
// (account_start_screen_featured.go), and that they pressed the praise card
// (account_praise_card.go).
type keptStartScreen struct {
	Order             []string `json:"order,omitempty"`
	Hidden            []string `json:"hidden,omitempty"`
	EnglishApps       bool     `json:"englishApps,omitempty"`
	FeaturedSetAside  string   `json:"featuredSetAside,omitempty"`
	PraiseCardPressed bool     `json:"praiseCardPressed,omitempty"`
}

func registerAccountStartScreenRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+accountStartScreenPath, readAccountStartScreen)
	event.Router.PATCH(apiRoot+accountStartScreenPath, saveAccountStartScreen).
		Bind(requestBodyLimit(accountStartScreenBodyBytes))
}

// startScreenHere are the places a person's start screen has now, as the
// server puts them before the person orders any: the pages, the services in
// the order they are mounted, and the installed apps they may open, the first
// installed first. whole is the same with the services turned off too.
func startScreenHere(ctx context.Context, app core.App, userID string) (here []accountStartScreenPlace, whole []string) {
	here = []accountStartScreenPlace{{ID: account.AppPages, Name: pagesNameFor(ctx, app, userID)}}
	whole = []string{account.AppPages}
	for _, service := range switchedServices() {
		whole = append(whole, service.Name)
		if ServiceOn(service.Name) && serviceAnswers(ctx, service) {
			here = append(here, accountStartScreenPlace{ID: service.Name, Name: serviceNameFor(ctx, app, service.Name, userID)})
		}
	}
	for _, service := range services {
		if service.StartApps == nil || !serviceAnswers(ctx, service) {
			continue
		}
		for _, installed := range service.StartApps(ctx, userID) {
			whole = append(whole, installed.ID)
			here = append(here, accountStartScreenPlace{ID: installed.ID, Name: installed.Name, Unread: installed.Unread})
		}
	}
	return here, whole
}

// pagesNameFor is what a person calls the pages, as their start screen does.
func pagesNameFor(ctx context.Context, app core.App, userID string) string {
	code, err := accountLanguageCodeIn(ctx, app, userID)
	// dropped read: a name only; unread, the pages go by their English one
	if err != nil {
		code = "en"
	}
	return serviceNameIn(Service{Name: account.AppPages, Title: "Pages", Names: serviceScreenNames[account.AppPages]}, code)
}

// wholeStartScreenOrder is every place in the person's order: those they
// ordered, then the rest as the server puts them.
func wholeStartScreenOrder(kept, whole []string) []string {
	order := slices.Clone(kept)
	for _, id := range whole {
		if !slices.Contains(order, id) {
			order = append(order, id)
		}
	}
	return order
}

// reorderedStartScreen is the order with the places here put as asked, those
// asked nothing of coming after in the order they have, and each place that
// isn't here now left where it stands among them.
func reorderedStartScreen(order, here, asked []string) []string {
	next := slices.DeleteFunc(eachOnce(append(slices.Clone(asked), order...)), func(id string) bool { return !slices.Contains(here, id) })
	reordered := make([]string, 0, len(order))
	for _, id := range order {
		if slices.Contains(here, id) {
			id, next = next[0], next[1:]
		}
		reordered = append(reordered, id)
	}
	return reordered
}

// boundedStartScreen keeps at most accountStartScreenMost of the ids, letting
// go first of the last that aren't here now.
func boundedStartScreen(ids, here []string) []string {
	for index := len(ids) - 1; index >= 0 && len(ids) > accountStartScreenMost; index-- {
		if !slices.Contains(here, ids[index]) {
			ids = slices.Delete(ids, index, index+1)
		}
	}
	return ids[:min(len(ids), accountStartScreenMost)]
}

func loadKeptStartScreen(app core.App, userID string) (keptStartScreen, error) {
	kept, stored := keptStartScreen{}, ""
	err := app.DB().NewQuery(`
		SELECT [[start_screen]] FROM {{leafen_account_display_preferences}} WHERE [[owner_id]] = {:ownerId}
	`).Bind(dbx.Params{"ownerId": userID}).Row(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		return kept, nil
	}
	if err != nil {
		return kept, err
	}
	return startScreenKeptIn(stored), nil
}

// startScreenKeptIn reads what an account keeps from the JSON it is kept as;
// nothing where there is none or it can't be read.
func startScreenKeptIn(stored string) keptStartScreen {
	kept := keptStartScreen{}
	if stored == "" || json.Unmarshal([]byte(stored), &kept) != nil {
		return keptStartScreen{}
	}
	kept.Order, kept.Hidden = eachOnce(kept.Order), eachOnce(kept.Hidden)
	return kept
}

// keepInStartScreen changes what the account keeps with its start screen
// beside the order and the hidden places, which stay as they are. The
// person's row of display preferences is there already: the change is saved
// with them (account_display_preferences.go).
func keepInStartScreen(app core.App, userID string, change func(kept *keptStartScreen)) error {
	kept, err := loadKeptStartScreen(app, userID)
	if err != nil {
		return err
	}
	change(&kept)
	stored, err := json.Marshal(kept)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`
		UPDATE {{leafen_account_display_preferences}} SET [[start_screen]] = {:startScreen}, [[updated_at]] = {:updatedAt}
		WHERE [[owner_id]] = {:ownerId}
	`).Bind(dbx.Params{"ownerId": userID, "startScreen": string(stored), "updatedAt": time.Now().UnixMilli()}).Execute()
	return err
}

// eachOnce is a list of ids with each kept where it comes first.
func eachOnce(ids []string) []string {
	once := make([]string, 0, len(ids))
	for _, id := range ids {
		if !slices.Contains(once, id) {
			once = append(once, id)
		}
	}
	return once
}

// startScreenOf is a person's start screen from what they keep and what is here.
func startScreenOf(kept keptStartScreen, here []accountStartScreenPlace, whole []string) accountStartScreen {
	screen := accountStartScreen{Places: []accountStartScreenPlace{}}
	for _, id := range wholeStartScreenOrder(kept.Order, whole) {
		at := slices.IndexFunc(here, func(place accountStartScreenPlace) bool { return place.ID == id })
		if at < 0 {
			continue
		}
		place := here[at]
		if place.Hidden = slices.Contains(kept.Hidden, id); place.Hidden {
			place.Unread = 0
		}
		screen.Places = append(screen.Places, place)
	}
	return screen
}

func startScreenIDs(places []accountStartScreenPlace) []string {
	ids := make([]string, 0, len(places))
	for _, place := range places {
		ids = append(ids, place.ID)
	}
	return ids
}

func readAccountStartScreen(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	kept, err := loadKeptStartScreen(event.App, user.Id)
	if err != nil {
		return apiErrorWithCause(
			event, http.StatusInternalServerError, errorCodeAccountStartScreenFailed,
			"Couldn't load the start screen.", "account_start_screen.read", "storage-read",
			errorCodeAccountStartScreenFailed, err,
		)
	}
	counted, problem := startScreenUnreadAsked(event.Request.URL.Query().Get("unread"))
	if problem != "" {
		return apiError(event, http.StatusBadRequest, errorCodeAccountStartScreenInvalid, refusalMessage("Check ?unread.", problem))
	}
	here, whole := startScreenHere(event.Request.Context(), event.App, user.Id)
	if counted {
		addStartScreenUnread(event, user.Id, here)
	} else {
		withoutStartScreenUnread(here)
	}
	screen := startScreenOf(kept, here, whole)
	screen.Featured = startScreenFeaturedFor(event.Request.Context(), event.App, user.Id, kept)
	return event.JSON(http.StatusOK, screen)
}

// addStartScreenUnread counts what waits unread in the pages and the
// services beside them; an app's came with the app (ServiceStartApp). Unread
// counts say nothing of where a place stands: one that couldn't be read is
// left out, and the start screen comes without it.
func addStartScreenUnread(event *core.RequestEvent, userID string, here []accountStartScreenPlace) {
	waiting, err := documentsDeliveryOf(event.App).server.UnreadByService(event.Request.Context(), userID)
	if err != nil {
		event.App.Logger().Warn("leafen: the start screen's unread counts of the services weren't read", "error", err)
		waiting = map[string]int{}
	}
	if waiting[account.AppPages], err = pagesUnread(event.App, userID); err != nil {
		event.App.Logger().Warn("leafen: the start screen's unread count of the pages wasn't read", "error", err)
	}
	for index := range here {
		if count := waiting[here[index].ID]; count > 0 {
			here[index].Unread = count
		}
	}
}

// accountStartScreenProblem is what is wrong with a change, "" for none: an
// order names places once each, and one at least that is here — one named that
// isn't, as a screen still showing an app removed since sends it, is left
// out —, while what is hidden or shown again is each a place here.
func accountStartScreenProblem(input accountStartScreenInput, here []string) string {
	for _, list := range []struct {
		name string
		ids  []string
	}{{"order", input.Order}, {"hide", input.Hide}, {"show", input.Show}} {
		if len(list.ids) > accountStartScreenMost {
			return fmt.Sprintf("%s names at most %d places", list.name, accountStartScreenMost)
		}
		for index, id := range list.ids {
			switch {
			case id == "" || len(id) > accountStartScreenIDBytes:
				return list.name + " names each place by its id"
			case slices.Contains(list.ids[:index], id):
				return list.name + " names " + id + " twice"
			case list.name != "order" && !slices.Contains(here, id):
				return list.name + " names " + id + ", which isn't on this start screen: it has " + strings.Join(here, ", ")
			}
		}
	}
	if len(input.Order) > 0 && !slices.ContainsFunc(input.Order, func(id string) bool { return slices.Contains(here, id) }) {
		return "order names none of the places on this start screen: it has " + strings.Join(here, ", ")
	}
	if at := slices.IndexFunc(input.Hide, func(id string) bool { return slices.Contains(input.Show, id) }); at >= 0 {
		return "hide and show both name " + input.Hide[at]
	}
	return ""
}

func saveAccountStartScreen(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	input := accountStartScreenInput{}
	bound := event.BindBody(&input)
	if bound == nil && len(input.Order) == 0 && len(input.Hide) == 0 && len(input.Show) == 0 && input.SetAside == "" {
		return apiError(event, http.StatusBadRequest, errorCodeAccountStartScreenInvalid,
			"Send at least one of order, hide and show to change, each a list of places' ids, or setAside, the featured app's id.")
	}
	here, whole := startScreenHere(event.Request.Context(), event.App, user.Id)
	ids := startScreenIDs(here)
	if problem := firstNonempty(requestBodyProblem("change of the start screen", bound), accountStartScreenProblem(input, ids),
		startScreenSetAsideProblem(input.SetAside)); problem != "" {
		return apiError(event, http.StatusBadRequest, errorCodeAccountStartScreenInvalid, refusalMessage("Check the start screen.", problem))
	}
	kept := keptStartScreen{}
	err := event.App.RunInTransaction(func(txApp core.App) error {
		held, err := loadKeptStartScreen(txApp, user.Id)
		if err != nil {
			return err
		}
		kept = held
		if len(input.Order) > 0 {
			kept.Order = boundedStartScreen(reorderedStartScreen(wholeStartScreenOrder(kept.Order, whole), ids, input.Order), ids)
		}
		kept.Hidden = slices.DeleteFunc(slices.Clone(kept.Hidden), func(id string) bool {
			return slices.Contains(input.Show, id) || slices.Contains(input.Hide, id)
		})
		kept.Hidden = boundedStartScreen(append(kept.Hidden, input.Hide...), ids)
		if input.SetAside != "" {
			kept.FeaturedSetAside = input.SetAside
		}
		stored, err := json.Marshal(kept)
		if err != nil {
			return err
		}
		_, err = txApp.DB().NewQuery(`
			INSERT INTO {{leafen_account_display_preferences}} ([[owner_id]], [[start_screen]], [[updated_at]])
			VALUES ({:ownerId}, {:startScreen}, {:updatedAt})
			ON CONFLICT ([[owner_id]]) DO UPDATE SET
				[[start_screen]] = excluded.[[start_screen]], [[updated_at]] = excluded.[[updated_at]]
		`).Bind(dbx.Params{"ownerId": user.Id, "startScreen": string(stored), "updatedAt": time.Now().UnixMilli()}).Execute()
		return err
	})
	if err != nil {
		return apiErrorWithCause(
			event, http.StatusInternalServerError, errorCodeAccountStartScreenFailed,
			"Couldn't save the start screen.", "account_start_screen.save", "storage-write",
			errorCodeAccountStartScreenFailed, err,
		)
	}
	// The person's start screen open elsewhere, by their agent's change too, takes it.
	TellScreens(startScreenHears, []string{user.Id})
	addStartScreenUnread(event, user.Id, here)
	screen := startScreenOf(kept, here, whole)
	screen.Featured = startScreenFeaturedFor(event.Request.Context(), event.App, user.Id, kept)
	return event.JSON(http.StatusOK, screen)
}
