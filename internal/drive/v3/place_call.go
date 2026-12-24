package v3

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/drive/store"
)

// How an installed app asks the drive for itself: the server hands its request
// to ServeApp with the run it comes from, and the drive answers it by the same
// API as anyone's, on the routes written as an app's own (place_routes.go).
// The app's account has no My Drive: root is its place, an item made with no
// folder goes there, and a list with nothing said lists what is in it.

type appRunKey struct{}

// runOf is the app's run a request is, nil for any other.
func runOf(ctx context.Context) *AppRun {
	run, _ := ctx.Value(appRunKey{}).(*AppRun)
	return run
}

// AppRoute says whether a request is one an app may make for itself, and with
// guest, one a run of someone with no account may.
func (api *API) AppRoute(request *http.Request, guest bool) bool {
	// A path two readers could take for two places is none of an app's.
	if !account.PlainPath(request.URL) {
		return false
	}
	// An administrator's way to what isn't theirs.
	for _, name := range []string{"useDomainAdminAccess", "useAdminAccess"} {
		if request.URL.Query().Has(name) {
			return false
		}
	}
	_, pattern := api.mux.Handler(request)
	route, written := placeRouteOf(pattern)
	return written && route.runs && (route.guests || !guest)
}

// ServeApp answers a request an app makes for itself. It is the one way in for
// an app's account: a request from outside the server never comes this way, and
// one that comes another way is never an app's own.
func (api *API) ServeApp(response http.ResponseWriter, request *http.Request, run AppRun) {
	if run.App.ID == "" || !api.AppRoute(request, run.Guest != nil) {
		writeForbidden(response, "notDeclared", "An app doesn't ask the drive for this.")
		return
	}
	ctx := request.Context()
	if _, err := api.PlaceOf(ctx, run.App); err != nil {
		writeBackendError(response, err)
		return
	}
	// It is asked of no person, and tells none.
	ctx = account.NewContext(ctx, account.Identity{UserID: AppAccount(run.App.ID), Name: run.App.Name, App: run.App, AppYes: true})
	answer := &appAnswer{ResponseWriter: response, bytes: request.URL.Query().Get("alt") == "media"}
	api.mux.ServeHTTP(answer, request.WithContext(context.WithValue(ctx, appRunKey{}, &run)))
	answer.end()
}

// appMember is an app's account as a member of the drive for one of its runs:
// one with no row of its own, whose top folder is its place.
func (api *API) appMember(ctx context.Context, run *AppRun) (member, error) {
	place, organization, err := api.placeAt(ctx, api.store.DB(), run.App.ID)
	if err != nil {
		return member{}, err
	}
	identity, _ := account.FromContext(ctx)
	return member{Identity: identity, run: run, organizationID: organization, rootFolderID: place,
		groups: &inGroups{}, domains: &inDomains{}, blocks: &blocks{}}, nil
}

// whole is the member with a guest's run taken for the app's own, for what the
// app decides and the guest's run only carries out: which folder what they
// sent goes in.
func (person member) whole() member {
	if person.run == nil || person.run.Guest == nil {
		return person
	}
	run := *person.run
	run.Guest = nil
	person.run = &run
	return person
}

// guestMay refuses what a run of someone with no account doesn't do with the
// file they sent: it gives it its name, its app's properties and its folder,
// and puts it in the trash.
func guestMay(wanted metadata, removeParents string) error {
	rest := wanted.fileChangeWire
	rest.Name, rest.AppProperties, rest.Trashed = nil, nil, nil
	if removeParents != "" || wanted.Trashed != nil && !*wanted.Trashed || !reflect.DeepEqual(rest, fileChangeWire{}) {
		return forbidden("guests", "Someone with no account names what they sent, and the app puts it in a folder or in the trash: nothing else of it is theirs.")
	}
	return nil
}

// placeAt is an app's place and the organization it is in, sql.ErrNoRows
// while it has none.
func (api *API) placeAt(ctx context.Context, q querier, appID string) (place, organization string, err error) {
	err = q.QueryRowContext(ctx, `SELECT id, organization_id FROM drives WHERE app_id = ?`, appID).Scan(&place, &organization)
	return place, organization, err
}

// PlaceOf is an app's place, by its ID, which is its top folder's too, made
// the first time and named as the app is.
func (api *API) PlaceOf(ctx context.Context, app account.App) (string, error) {
	db := api.store.DB()
	place, name := "", ""
	err := db.QueryRowContext(ctx, `SELECT id, name FROM drives WHERE app_id = ?`, app.ID).Scan(&place, &name)
	if err == nil && (app.Name == "" || name == app.Name) {
		return place, nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if place != "" {
		for _, statement := range []string{`UPDATE drives SET name = ? WHERE id = ?`, `UPDATE files SET name = ? WHERE id = ?`} {
			if _, err := tx.ExecContext(ctx, statement, app.Name, place); err != nil {
				return "", err
			}
		}
		return place, tx.Commit()
	}
	// Two runs may come to make it at once: the other's is the one then.
	if place, _, err = api.placeAt(ctx, tx, app.ID); err == nil || !errors.Is(err, sql.ErrNoRows) {
		return place, err
	}
	organization, err := api.directory.Organization(ctx)
	if err != nil {
		return "", err
	}
	place, now := newDriveID(), Now()
	name = app.Name
	if name == "" {
		name = strings.TrimPrefix(app.ID, "app:")
	}
	for _, step := range []struct {
		query string
		args  []any
	}{
		{`INSERT OR IGNORE INTO organizations (id) VALUES (?)`, []any{organization.ID}},
		{`INSERT INTO drives (id, organization_id, name, theme_id, created_time, app_id) VALUES (?, ?, ?, 'slate', ?, ?)`,
			[]any{place, organization.ID, name, now, app.ID}},
		{`INSERT INTO files (id, organization_id, drive_id, name, name_key, mime_type, created_time, modified_time) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			[]any{place, organization.ID, place, name, store.NameKey(name), FolderType, now, now}},
	} {
		if _, err := tx.ExecContext(ctx, step.query, step.args...); err != nil {
			return "", err
		}
	}
	return place, tx.Commit()
}

// appAnswer is an answer to an app: what the API answers a person, but for
// what names someone by more than their ID and name, and for addresses that
// open by themselves. It goes by one place, on the way out, so that a field
// an answer comes to have is no app's either when it is one of these. A file's
// content goes on as it is.
type appAnswer struct {
	http.ResponseWriter
	bytes          bool
	begun, reading bool
	status         int
	held           bytes.Buffer
}

// keptFromApps are the fields no answer to an app has: people's addresses and
// pictures, and links that open a file for a while, or by a route that isn't
// an app's.
var keptFromApps = []string{"emailAddress", "photoLink", "thumbnailLink", "exportLinks", "webContentLink"}

func (answer *appAnswer) WriteHeader(status int) {
	if answer.begun {
		return
	}
	answer.begun, answer.status = true, status
	answer.reading = !(answer.bytes && status < http.StatusMultipleChoices) && strings.HasPrefix(answer.Header().Get("Content-Type"), "application/json")
	if !answer.reading {
		answer.ResponseWriter.WriteHeader(status)
	}
}

func (answer *appAnswer) Write(bytes []byte) (int, error) {
	if !answer.begun {
		answer.WriteHeader(http.StatusOK)
	}
	if answer.reading {
		return answer.held.Write(bytes)
	}
	return answer.ResponseWriter.Write(bytes)
}

// Unwrap hands on what the writer under it can do (http.ResponseController).
func (answer *appAnswer) Unwrap() http.ResponseWriter { return answer.ResponseWriter }

func (answer *appAnswer) end() {
	if !answer.reading {
		return
	}
	var value any
	reader := json.NewDecoder(&answer.held)
	reader.UseNumber()
	if err := reader.Decode(&value); err != nil {
		writeBackendError(answer.ResponseWriter, err)
		return
	}
	forApp(value)
	writeJSON(answer.ResponseWriter, answer.status, value)
}

// forApp takes out of an answer what no app is told (keptFromApps), but in
// what the app wrote itself: an item's properties.
func forApp(value any) {
	switch held := value.(type) {
	case map[string]any:
		for _, name := range keptFromApps {
			delete(held, name)
		}
		for name, each := range held {
			if name != "properties" && name != "appProperties" {
				forApp(each)
			}
		}
	case []any:
		for _, each := range held {
			forApp(each)
		}
	}
}
