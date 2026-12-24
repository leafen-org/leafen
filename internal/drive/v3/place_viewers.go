package v3

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strings"

	"leafen.org/leafen/internal/drive/store"
)

// Who sees what in an app's place is the app's to say, by the drive's
// permissions: each lets one person who may use the app, or everyone who does,
// read an item, and what is in a folder with it, down to one that keeps its
// access to itself. They are kept apart from the permissions people give
// (store's place_viewers), and only the app, and who manages it, reads them.

// everyViewer is the ID of the permission of everyone who uses the app.
const everyViewer = "everyone"

// viewer is one the app lets see an item: by the item itself, or from, the
// folder above it that was given them.
type viewer struct {
	userID, name, from string
}

func (one viewer) resource() permissionWire {
	resource := permissionWire{Kind: "drive#permission", ID: one.userID, Type: "user", Role: "reader",
		PermissionDetails: []permissionDetailWire{{PermissionType: "file", Role: "reader", Inherited: one.from != "", InheritedFrom: one.from}}}
	if one.userID == "" {
		resource.ID, resource.Type = everyViewer, "domain"
	} else if one.name != "" {
		resource.DisplayName = &one.name
	}
	return resource
}

// viewersOf are those the app lets see an item, each once: by itself where it
// was given them, else by the nearest folder.
func viewersOf(ctx context.Context, q querier, id string) ([]viewer, error) {
	rows, err := q.QueryContext(ctx, upToTheTop+` SELECT v.user_id, COALESCE(m.display_name, ''), v.file_id FROM up CROSS JOIN place_viewers v ON v.file_id = up.id
		LEFT JOIN members m ON m.user_id = v.user_id ORDER BY v.file_id <> ?, v.created_time, v.id`, id, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var all []viewer
	met := map[string]bool{}
	for rows.Next() {
		var one viewer
		if err := rows.Scan(&one.userID, &one.name, &one.from); err != nil {
			return nil, err
		}
		if one.from == id {
			one.from = ""
		}
		if !met[one.userID] {
			met[one.userID] = true
			all = append(all, one)
		}
	}
	return all, rows.Err()
}

// inAppPlace says whether an item a request asks about is in an app's place,
// for a request that may see one at all.
func (api *API) inAppPlace(ctx context.Context, q querier, person member, id string) (bool, error) {
	if person.run != nil {
		return true, nil
	}
	if person.apps == nil {
		return false, nil
	}
	var drive sql.NullString
	err := q.QueryRowContext(ctx, `SELECT drive_id FROM files WHERE id = ?`, id).Scan(&drive)
	if errors.Is(err, sql.ErrNoRows) || err == nil && !drive.Valid {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	app, err := api.appOf(ctx, q, drive.String)
	return app != "", err
}

// managedPlace is the app whose place an item is in, for a person who sees
// it: whether they manage the app.
func (api *API) managedPlace(ctx context.Context, q querier, person member, item *file) (app string, manages bool, err error) {
	if !item.Drive.Valid {
		return "", false, nil
	}
	if app, err = api.appOf(ctx, q, item.Drive.String); err != nil || app == "" || person.run != nil {
		return app, false, err
	}
	stands, err := api.appStandsOf(ctx, person.apps, app, person.UserID)
	return app, stands.manages, err
}

// listViewers answers permissions.list of an app's file, to the app and to
// who manages it.
func (api *API) listViewers(response http.ResponseWriter, request *http.Request, person member, id string) {
	ctx, db := request.Context(), api.store.DB()
	item, _, err := api.find(ctx, db, person, id, "reader")
	if err == nil && person.run == nil {
		if _, manages, asked := api.managedPlace(ctx, db, person, item); asked != nil || !manages {
			err = errInsufficient
		}
	}
	if !api.answerFind(response, id, err) {
		return
	}
	viewers, err := viewersOf(ctx, db, item.ID)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	size, offset, ok := pageOf(response, request, len(viewers)+1)
	if !ok {
		return
	}
	viewers, next := pageFrom(viewers, size, offset)
	answer := permissionListWire{Kind: "drive#permissionList", NextPageToken: next, Permissions: []permissionWire{}}
	for _, one := range viewers {
		if person.run != nil {
			// Whom an app is told the name of isn't the drive's to say (platform's finds.go).
			one.name = ""
		}
		answer.Permissions = append(answer.Permissions, one.resource())
	}
	fields := request.URL.Query().Get("fields")
	if fields == "" {
		fields = "kind,nextPageToken,permissions(kind,id,type,role)"
	}
	writeFields(response, fields, answer)
}

// errNoViewer refuses, in the same words, everything that names no one who may
// use the app: an address, someone who may not, no one at all. So an app can't
// ask the drive who has an account.
var errNoViewer = invalid("emailAddress takes the ID of someone who may use the app.")

// giveViewer answers permissions.create of an app's file, by the app.
func (api *API) giveViewer(response http.ResponseWriter, request *http.Request, person member, id string) {
	var wanted permissionInput
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	one, err := api.viewerWanted(request.Context(), person, wanted)
	if err != nil {
		writeFailure(response, err)
		return
	}
	ctx := request.Context()
	err = api.changeViewers(ctx, person, id, func(tx *sql.Tx, item *file) error {
		given, err := tx.ExecContext(ctx, `INSERT INTO place_viewers (id, file_id, user_id, created_time) VALUES (?, ?, ?, ?) ON CONFLICT DO NOTHING`,
			NewID(), item.ID, one.userID, Now())
		if err != nil {
			return err
		}
		if count, _ := given.RowsAffected(); count == 0 {
			return nil
		}
		return api.recordViewer(ctx, tx, person, item, one, true)
	})
	if !api.answerRefused(response, id, err) {
		return
	}
	fields := request.URL.Query().Get("fields")
	if fields == "" {
		fields = "kind,id,type,role"
	}
	writeFields(response, fields, one.resource())
}

// viewerWanted reads whom an app gives an item to.
func (api *API) viewerWanted(ctx context.Context, person member, wanted permissionInput) (viewer, error) {
	switch {
	case wanted.Role != "reader":
		return viewer{}, invalid("People read an app's files: role is reader.")
	case wanted.ExpirationTime != nil && *wanted.ExpirationTime != "":
		return viewer{}, invalid("Who sees an app's file sees it until the app takes that back: give no expirationTime.")
	case wanted.Type == "domain" && wanted.Domain != "":
		// Someone's narrower word isn't read as everyone.
		return viewer{}, invalid("domain is everyone who may use the app: name no domain.")
	case wanted.Type == "domain":
		return viewer{}, nil
	case wanted.Type != "user":
		return viewer{}, invalid("type is user, one who may use the app, or domain, everyone who does.")
	}
	userID := strings.TrimSpace(wanted.EmailAddress)
	if userID == "" || strings.Contains(userID, "@") || isAppAccount(userID) {
		return viewer{}, errNoViewer
	}
	stands, err := api.appStandsOf(ctx, nil, person.run.App.ID, userID)
	if err != nil {
		return viewer{}, err
	}
	if !stands.uses {
		return viewer{}, errNoViewer
	}
	return viewer{userID: userID}, nil
}

// takeViewer answers permissions.delete of an app's file, by the app: with
// nothing, or, to an app that asks (leafenStillHas=true), with what a folder
// above the file lets them see it by yet, as deletePermission does.
func (api *API) takeViewer(response http.ResponseWriter, request *http.Request, person member, id, permissionID string) {
	ctx := request.Context()
	var left []viewer
	err := api.changeViewers(ctx, person, id, func(tx *sql.Tx, item *file) error {
		viewers, err := viewersOf(ctx, tx, item.ID)
		if err != nil {
			return err
		}
		at := slices.IndexFunc(viewers, func(one viewer) bool { return one.resource().ID == permissionID })
		if at < 0 {
			return &apiError{status: http.StatusNotFound, reason: "notFound", message: "Permission not found: " + permissionID + "."}
		}
		if viewers[at].from != "" {
			return forbidden("cannotDeletePermission", "A permission an item takes from a folder above is removed on that folder.")
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM place_viewers WHERE file_id = ? AND user_id = ?`, item.ID, viewers[at].userID); err != nil {
			return err
		}
		if request.URL.Query().Get("leafenStillHas") == "true" {
			if left, err = viewersOf(ctx, tx, item.ID); err != nil {
				return err
			}
			left = slices.DeleteFunc(left, func(one viewer) bool { return one.userID != viewers[at].userID })
		}
		return api.recordViewer(ctx, tx, person, item, viewers[at], false)
	})
	if !api.answerRefused(response, id, err) {
		return
	}
	if len(left) > 0 {
		// Whom an app is told the name of isn't the drive's to say (listViewers).
		left[0].name = ""
		has := left[0].resource()
		writeJSON(response, http.StatusOK, permissionLeftWire{StillHas: &has})
		return
	}
	response.WriteHeader(http.StatusNoContent)
}

// changeViewers runs a change of who sees an item of the app's place, in one
// write.
func (api *API) changeViewers(ctx context.Context, person member, id string, change func(tx *sql.Tx, item *file) error) error {
	if person.run == nil || person.run.Guest != nil {
		return errAppManages
	}
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	item, _, err := api.find(ctx, tx, person, id, "organizer")
	if err != nil {
		return err
	}
	if err := change(tx, item); err != nil {
		return err
	}
	return tx.Commit()
}

// recordViewer keeps in an item's history whom the app let see it, or no more.
func (api *API) recordViewer(ctx context.Context, q querier, person member, item *file, one viewer, given bool) error {
	perm := permission{id: one.userID, kind: "user", role: "reader", userID: one.userID, name: one.name}
	if one.userID == "" {
		perm.id, perm.kind = everyViewer, "domain"
	}
	added, removed := &perm, (*permission)(nil)
	if !given {
		added, removed = nil, &perm
	}
	if err := api.recordPermission(ctx, q, person, item, added, removed); err != nil {
		return err
	}
	return noteChange(ctx, q, item.ID)
}

// listAppPlaces answers appPlaces.list: the places the person sees something
// in, with whether they manage the app.
func (api *API) listAppPlaces(response http.ResponseWriter, request *http.Request, person member) {
	ctx := request.Context()
	answer := appPlaceListWire{Kind: "drive#appPlaceList", Places: []appPlaceWire{}}
	places, err := api.placesOf(ctx, api.store.DB(), person)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	for _, one := range places {
		// Named as the person has the app now; one that is removed as it was, while it left files.
		about := api.appAboutOf(ctx, person, one.app)
		if about.Name == "" {
			var left bool
			if err := api.store.DB().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM files WHERE drive_id = ?1 AND id <> ?1)`, one.id).Scan(&left); err != nil {
				writeBackendError(response, err)
				return
			}
			if !left {
				continue
			}
		}
		answer.Places = append(answer.Places, appPlaceWire{ID: one.id, AppID: one.app, Name: cmp.Or(about.Name, one.name), Path: about.Path, Icon: about.Icon, Manages: one.manages})
	}
	slices.SortStableFunc(answer.Places, func(a, b appPlaceWire) int { return strings.Compare(store.NameKey(a.Name), store.NameKey(b.Name)) })
	writeFields(response, "*", answer)
}

// place is an app's place as one it shows to stands to it.
type place struct {
	id, app, name string
	manages       bool
}

// placesOf are the places a request shows something of, by name: the app's own
// for its run, and for a person at a door each place they manage or were given
// something in.
func (api *API) placesOf(ctx context.Context, q querier, person member) ([]place, error) {
	if person.run != nil {
		return []place{{id: person.rootFolderID, app: person.run.App.ID, name: person.run.App.Name}}, nil
	}
	if person.apps == nil || person.apps.told {
		return nil, nil
	}
	rows, err := q.QueryContext(ctx, `SELECT id, app_id, name FROM drives WHERE app_id IS NOT NULL AND (? = '' OR app_id = ?)`, person.apps.app, person.apps.app)
	if err != nil {
		return nil, err
	}
	var all []place
	for rows.Next() {
		var one place
		if err := rows.Scan(&one.id, &one.app, &one.name); err != nil {
			rows.Close()
			return nil, err
		}
		all = append(all, one)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var seen []place
	for _, one := range all {
		role, shut, err := api.inPlace(ctx, q, person, one.id)
		if err != nil {
			return nil, err
		}
		if shut || role == "" {
			continue
		}
		stands, err := api.appStandsOf(ctx, person.apps, one.app, person.UserID)
		if err != nil {
			return nil, err
		}
		one.manages = stands.manages
		seen = append(seen, one)
	}
	slices.SortStableFunc(seen, func(a, b place) int { return strings.Compare(store.NameKey(a.name), store.NameKey(b.name)) })
	return seen, nil
}
