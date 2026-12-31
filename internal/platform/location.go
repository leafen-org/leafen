package platform

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
)

// Whether a person lets an app know where they are. The browser keeps one
// answer for the whole of the server's address: someone who let a page of
// theirs know it once had let every app that names the location (device), in
// Chrome, with nothing asked. So an app's frame is never let ask the browser
// (platform-web/src/frameAllows.ts); its page asks the page around it
// (internal/appframe/location.go), which asks the person for this app, once,
// and reads it for the app from then on. What they said is kept here, to be
// changed in the window of what the app does. A guest's answer is kept by
// their own page, while their visit lasts, and never here.

// deviceLocation lets the app's screen ask where the person is.
const deviceLocation = "geolocation"

// What a person said of an app's asking where they are.
const (
	locationYes = "yes"
	locationNo  = "no"
	// locationUnsaid is someone not asked yet.
	locationUnsaid = ""
)

// asksLocation says the app's manifest names the location, and the administrator opened it.
func (manifest Manifest) asksLocation() bool {
	part, _ := doorNamed(deviceKind + deviceLocation)
	return part.built && slices.Contains(manifest.Device, deviceLocation)
}

// locationTold is how the app's page is told what its person said; nil for an app that asks for no location.
type locationTold struct {
	Let string `json:"let"`
}

func (service *Service) locationOf(ctx context.Context, app *installed, userID string) (*locationTold, error) {
	if !app.manifest.asksLocation() {
		return nil, nil
	}
	let := false
	err := service.records().QueryRowContext(ctx, `SELECT let FROM app_locations WHERE app_id = ? AND user_id = ?`, actorID(app.manifest.ID), userID).Scan(&let)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return &locationTold{Let: locationUnsaid}, nil
	case err != nil:
		return nil, err
	case let:
		return &locationTold{Let: locationYes}, nil
	}
	return &locationTold{Let: locationNo}, nil
}

// locationDeclined says the person said no to the app's knowing where they are.
func (service *Service) locationDeclined(ctx context.Context, app *installed, userID string) bool {
	if userID == "" {
		return false
	}
	told, err := service.locationOf(ctx, app, userID)
	// dropped read: unread, they hear no as the app asks
	return err == nil && told != nil && told.Let == locationNo
}

// location answers the app's page how it stands now: read before the app is
// told where the person is, and every few seconds while it follows them, so
// what they took back elsewhere, an app stopped, or a part the administrator
// closed ends it.
func (service *Service) location(response http.ResponseWriter, request *http.Request) {
	app, identity, ok := service.openApp(response, request)
	if !ok {
		return
	}
	if !app.runs() {
		status, code, message := pausedRefusal(app)
		refuse(response, status, code, message)
		return
	}
	told, err := service.locationOf(request.Context(), app, identity.UserID)
	if err != nil {
		refuse(response, http.StatusInternalServerError, "location_unread", "What you let the app do couldn't be read.")
		return
	}
	if told == nil {
		refuse(response, http.StatusConflict, "location_not_asked", "The app isn't let ask where people are.")
		return
	}
	answer(response, map[string]any{"ok": true, "let": told.Let})
}

// letLocation keeps what the person said: {"on": true} or {"on": false}. It
// is theirs to say at their own screen, never an agent's key's.
func (service *Service) letLocation(response http.ResponseWriter, request *http.Request) {
	app, identity, ok := service.openApp(response, request)
	if !ok {
		return
	}
	if identity.SessionID == "" {
		refuse(response, http.StatusForbidden, "sign_in_needed",
			"Only the person says whether an app may know where they are, on the app's own page: "+Prefix+app.manifest.Slug+"/. A key doesn't.")
		return
	}
	asked := struct {
		On *bool `json:"on"`
	}{}
	if err := readJSON(request, &asked); err != nil || asked.On == nil {
		refuse(response, http.StatusBadRequest, "location_invalid", `Letting an app know where you are takes {"on": true} or {"on": false}.`)
		return
	}
	if !app.manifest.asksLocation() {
		refuse(response, http.StatusConflict, "location_not_asked", "The app isn't let ask where people are.")
		return
	}
	if _, err := service.records().ExecContext(request.Context(), `INSERT INTO app_locations (app_id, user_id, let, at) VALUES (?, ?, ?, ?)
		ON CONFLICT (app_id, user_id) DO UPDATE SET let = excluded.let, at = excluded.at`,
		actorID(app.manifest.ID), identity.UserID, *asked.On, stamp(appNow())); err != nil {
		refuse(response, http.StatusInternalServerError, "location_unkept", "It wasn't kept.")
		return
	}
	let := locationNo
	if *asked.On {
		let = locationYes
	}
	answer(response, map[string]any{"ok": true, "let": let})
}

// guestLocation answers a guest's page whether the app still asks where they
// are and their visit stands: GET /a/<slug>/_/guest/location.
func (service *Service) guestLocation(response http.ResponseWriter, request *http.Request) {
	app, visit, ok := service.guestHere(response, request)
	if !ok {
		return
	}
	if !app.manifest.asksLocation() || visit.site != "" {
		refuse(response, http.StatusConflict, "location_not_asked", "The app isn't let ask where people are.")
		return
	}
	answer(response, map[string]any{"ok": true})
}

// dropLocations forgets what was said of an app ("" for every app) by a
// person ("" for everyone).
func (service *Service) dropLocations(ctx context.Context, appID, userID string) error {
	return deleteInPieces(ctx, service.records(), "app_locations", `(? = '' OR app_id = ?) AND (? = '' OR user_id = ?)`, appID, appID, userID, userID)
}

// locationsRestored forgets every yes as platform.db came back from a backup:
// one taken back since would stand again. Each is asked anew; a no stays.
func (service *Service) locationsRestored(ctx context.Context, fresh map[string]bool) error {
	if !fresh[""] && !fresh[Name] {
		return nil
	}
	return deleteInPieces(ctx, service.records(), "app_locations", `let = 1`)
}
