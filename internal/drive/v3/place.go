package v3

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"

	"leafen.org/leafen/internal/account"
)

// An installed app that keeps files has a place of its own in the drive: a
// shared drive marked with the app's ID (drives.app_id), whose one manager is
// the app itself. The app reaches it through the server, by the drive's API
// (place_call.go), and says who sees what in it (place_viewers.go).
//
// Two rules hold, and this file is the one place that says them, where the
// drive decides what anyone may do with an item (roleHeld, inDrive, roles.of):
//
//   - The app's account reaches its own place and nothing else. Whatever is
//     outside it isn't there, whoever it is open to: not by its ID, nor as
//     what a shortcut points to or a copy is made of.
//   - A place isn't there for anyone else, unless the request came through a
//     door that shows apps' files: one of the drive's screens that says it
//     does, or the app's own. A member the drive makes for itself — for a
//     notice, a WebDAV disk, a link's card — has no door, and so has a request
//     by a key, an app password or another app: they see no app's file by
//     having forgotten to ask.
//
// Through a door a person only reads: what the app gave them, while they may
// use the app, but for what is in the trash; and whoever manages the app, all
// that is in its place. The server's administrator is no more there than that.

// AppRun is a run of an installed app that asks the drive for the app itself
// (ServeApp), rather than as a person who let it.
type AppRun struct {
	// App is the app, by the ID its requests carry elsewhere.
	App account.App
	// Person is whose run it is, "" for one that is no person's: what they
	// put in the place and the app hasn't put in a folder yet is theirs alone.
	Person string
	// Guest is set for a run started by someone with no account.
	Guest *AppGuest
}

// AppGuest is someone with no account at an app: the visit they are on, and
// what the link they came by opens (its open), "" for one that names nothing.
type AppGuest struct{ Visit, Open string }

// appAccountPrefix begins the ID an app's own account goes by in the drive's
// records, as AnonymousID does: no person's ID has it.
const appAccountPrefix = "~app:"

// AppAccount is the ID an app is known by in the drive's records where a
// person's stands: who changed a file last, who did what in its history.
func AppAccount(appID string) string { return appAccountPrefix + appID }

// isAppAccount says whether an ID is an app's own account's.
func isAppAccount(userID string) bool { return strings.HasPrefix(userID, appAccountPrefix) }

// appDoor is what a request shows of apps' places, nil for none of them.
type appDoor struct {
	// app is the one app whose place shows, on that app's own screen; "" on the
	// drive's, every app's.
	app string
	// told is a route that does nothing in a place, and says so of what the
	// person sees there (errAppManages) instead of not finding it.
	told bool

	// asked is what was asked of the apps once for a request, by app.
	mutex sync.Mutex
	asked map[string]appStands
	named map[string]AppAbout
}

// appStands is how a person stands to an app: whether they may use it, and
// whether they are among those who manage it.
type appStands struct{ uses, manages bool }

// AppPeople says who may use and who manages an installed app, as the server
// has it now (UseAppPeople).
type AppPeople struct {
	// Uses says whether a person may use the app: installed, on, and open to
	// them.
	Uses func(ctx context.Context, appID, userID string) (bool, error)
	// Manages says whether a person is one of those who manage it, whose
	// standing stays when the app is removed; nil, the server's administrators.
	Manages func(ctx context.Context, appID, userID string) (bool, error)
	// Takes says whether an app may take what people sent it now, nil for
	// always: an installed one that is stopped doesn't, and what waits for it
	// waits on.
	Takes func(appID string) bool
	// Handed are the apps whose management the server's administrators passed
	// on to someone else, by ID, each named for a reader (place_handed.go);
	// nil, or an error, holds every app as one.
	Handed func(ctx context.Context, reader string) (map[string]string, error)
	// About is an installed app as a person is told of it; the zero value for
	// one that is removed, whose place goes by the name it had.
	About func(ctx context.Context, appID, userID string) AppAbout
}

// AppAbout is an app's name in a person's language, where it opens and the
// address of its picture for them.
type AppAbout struct{ Name, Path, Icon string }

// UseAppPeople hands the drive who may use the installed apps and who
// manages them. Until it does, no one may use any.
func (api *API) UseAppPeople(people AppPeople) { api.appPeople = people }

// appAboutOf is an app as a person has it now, asked once for a request; the
// zero value for one that is removed.
func (api *API) appAboutOf(ctx context.Context, person member, app string) AppAbout {
	door := person.apps
	if door == nil || api.appPeople.About == nil {
		return AppAbout{}
	}
	door.mutex.Lock()
	defer door.mutex.Unlock()
	about, known := door.named[app]
	if !known {
		about = api.appPeople.About(ctx, app, person.UserID)
		if door.named == nil {
			door.named = map[string]AppAbout{}
		}
		door.named[app] = about
	}
	return about
}

// appStandsOf is how a person stands to an app, asked once for a request.
func (api *API) appStandsOf(ctx context.Context, door *appDoor, appID, userID string) (appStands, error) {
	if door != nil {
		door.mutex.Lock()
		defer door.mutex.Unlock()
		if stands, known := door.asked[appID]; known {
			return stands, nil
		}
	}
	var stands appStands
	var err error
	if stands.manages, err = api.managesApp(ctx, appID, userID); err != nil {
		return appStands{}, err
	}
	if api.appPeople.Uses != nil {
		if stands.uses, err = api.appPeople.Uses(ctx, appID, userID); err != nil {
			return appStands{}, err
		}
	}
	if door != nil {
		if door.asked == nil {
			door.asked = map[string]appStands{}
		}
		door.asked[appID] = stands
	}
	return stands, nil
}

func (api *API) managesApp(ctx context.Context, appID, userID string) (bool, error) {
	if api.appPeople.Manages != nil {
		return api.appPeople.Manages(ctx, appID, userID)
	}
	return api.administers(ctx, userID)
}

// appPlaces remembers which shared drives are apps' places. A drive is made as
// one or as none, and stays so.
type appPlaces struct{ apps sync.Map }

// appOf is the app whose place a shared drive is, "" for a shared drive of
// people's.
func (api *API) appOf(ctx context.Context, q querier, driveID string) (string, error) {
	if app, known := api.placed.apps.Load(driveID); known {
		return app.(string), nil
	}
	var app string
	if err := q.QueryRowContext(ctx, `SELECT COALESCE(app_id, '') FROM drives WHERE id = ?`, driveID).Scan(&app); err != nil {
		return "", err
	}
	api.placed.apps.Store(driveID, app)
	return app, nil
}

// appPlaceOf is the app whose place an item is in, "" for any other item.
func (api *API) appPlaceOf(ctx context.Context, q querier, item *file) (string, error) {
	if !item.Drive.Valid {
		return "", nil
	}
	return api.appOf(ctx, q, item.Drive.String)
}

// placeRole answers for an item of an app's place, and for whatever an app's
// account asks of: whether it is one of these, and the role then.
func (api *API) placeRole(ctx context.Context, q querier, person member, item *file) (bool, string, error) {
	if !item.Drive.Valid {
		// The app's account has no drive of its own, and nothing in anyone's.
		return person.run != nil, "", nil
	}
	app, err := api.appOf(ctx, q, item.Drive.String)
	if err != nil {
		return true, "", err
	}
	if app == "" {
		return person.run != nil, "", nil
	}
	if person.run != nil && person.run.App.ID != app || person.run == nil && !person.sees(app) {
		return true, "", nil
	}
	role, err := api.roleInPlace(ctx, q, person, app, item.ID)
	return true, role, err
}

// sees says whether a person's request came through a door an app's place
// shows by.
func (person member) sees(app string) bool {
	return person.apps != nil && !person.apps.told && (person.apps.app == "" || person.apps.app == app)
}

// placed is an item of an app's place as the rules there read it, straight
// from the drive's records whatever the caller read of it.
type placedFile struct {
	folder, top, trashed, waiting bool
	// person and visit are who put it there, "" where the app itself did.
	person, visit string
	// open is what the app wrote on it for the links of guests (appProperties).
	open string
	// rules are what the data protection rules found in it, and the drive's own.
	rules driveRules
}

func readPlaced(ctx context.Context, q querier, id string) (placedFile, error) {
	var one placedFile
	var properties sql.NullString
	err := q.QueryRowContext(ctx, `SELECT f.mime_type = '`+FolderType+`', f.id = f.drive_id, f.trashed, COALESCE(w.waiting, 0),
		COALESCE(w.person_id, ''), COALESCE(w.visit, ''), f.app_properties, `+rulesOfDrive+` FROM files f LEFT JOIN place_files w ON w.file_id = f.id WHERE f.id = ?`, id).
		Scan(&one.folder, &one.top, &one.trashed, &one.waiting, &one.person, &one.visit, &properties, &one.rules)
	if err == nil && properties.Valid {
		var kept map[string]string
		if json.Unmarshal([]byte(properties.String), &kept) == nil {
			one.open = kept[openProperty]
		}
	}
	return one, err
}

// openProperty is the app's property of a file that says which guests' links
// it is for: those that open the same.
const openProperty = "open"

// roleInPlace is the role on an item of an app's place of one it shows to: the
// app's own run, or a person at a door.
func (api *API) roleInPlace(ctx context.Context, q querier, person member, app, id string) (string, error) {
	one, err := readPlaced(ctx, q, id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if person.run != nil {
		return one.roleOfRun(person.run), nil
	}
	if one.waiting {
		return "", nil
	}
	stands, err := api.appStandsOf(ctx, person.apps, app, person.UserID)
	if err != nil {
		return "", err
	}
	if !stands.manages {
		if !stands.uses || one.trashed {
			return "", nil
		}
		given, err := api.givenInPlace(ctx, q, person.UserID, id, one.top)
		if err != nil || !given {
			return "", err
		}
	}
	// What a data protection rule keeps them from is kept here too.
	if kept, err := api.protectedFrom(ctx, q, person, &file{ID: id, Rules: one.rules}); err != nil || kept {
		return "", err
	}
	return "reader", nil
}

// roleOfRun is what a run of the app may do with an item of its place: all,
// but for what someone put there and the app hasn't put in a folder yet, which
// is there for their runs alone; and a guest's run, which has of files what
// this visit sent, and what a pass could be given them for. What the app wrote
// on a file as its open is a lock, whoever's the file is: it is there for the
// guests whose link opens the same, and for no other — to read, or where a
// guest sent it, to put elsewhere and in the trash too, as they are the one who
// sent it, come back. One with no open that no guest sent is read by whoever's
// run names it: only the app's own data has its ID.
func (one placedFile) roleOfRun(run *AppRun) string {
	if run.Guest == nil {
		if one.waiting && (run.Person == "" || one.person != run.Person) {
			return ""
		}
		return "organizer"
	}
	sent := one.visit != ""
	switch {
	case sent && one.visit == run.Guest.Visit:
		return "organizer"
	case one.waiting || one.folder || one.trashed:
		return ""
	case one.open != "" && one.open != run.Guest.Open:
		return ""
	case one.open != "" && sent:
		return "organizer"
	case one.open == "" && sent:
		// Another guest's.
		return ""
	}
	return "reader"
}

// upToTheTop is an item and the folders above it whose access reaches it: up
// to the place's top, or a folder that keeps its access to itself. It takes
// the item.
const upToTheTop = `WITH RECURSIVE up(id, parent, shut) AS (
	SELECT f.id, f.parent_id, f.inherited_permissions_disabled FROM files f WHERE f.id = ?
	UNION ALL SELECT f.id, f.parent_id, f.inherited_permissions_disabled FROM up JOIN files f ON f.id = up.parent WHERE up.shut = 0)`

// givenInPlace says whether the app gave a person an item of its place, by
// itself or by a folder above it: them, or everyone who uses the app. The
// place's top is there for whoever was given something in it.
func (api *API) givenInPlace(ctx context.Context, q querier, userID, id string, top bool) (bool, error) {
	var given bool
	err := q.QueryRowContext(ctx, upToTheTop+` SELECT EXISTS (SELECT 1 FROM up CROSS JOIN place_viewers v ON v.file_id = up.id AND v.user_id IN (?, ''))`,
		id, userID).Scan(&given)
	if err != nil || given || !top {
		return given, err
	}
	err = q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM place_viewers v JOIN files f ON f.id = v.file_id LEFT JOIN place_files w ON w.file_id = f.id
		WHERE v.user_id IN (?, '') AND f.drive_id = ? AND f.trashed = 0 AND COALESCE(w.waiting, 0) = 0)`, userID, id).Scan(&given)
	return given, err
}

// inPlace is inDrive for an app's place: its manager is the app, and a person
// at a door who sees anything in it reads it.
func (api *API) inPlace(ctx context.Context, q querier, person member, driveID string) (role string, shut bool, err error) {
	_, role, err = api.placeRole(ctx, q, person, &file{ID: driveID, Drive: sql.NullString{String: driveID, Valid: true}})
	return role, err != nil || role == "", err
}

// errAppManages refuses a change of an app's file to someone who sees it: what
// is done with it is what the app does.
var errAppManages error = appManages{}

type appManages struct{}

func (appManages) Error() string { return "the file is its app's to change" }

// Is has it taken for a role that isn't enough, where that is all that is asked.
func (appManages) Is(target error) bool { return target == errInsufficient }

func writeAppManages(response http.ResponseWriter) {
	writeForbidden(response, "appManagesFile", "An app keeps this file: it is changed, moved and deleted in the app.")
}

// appDecides refuses a file of an app's to someone who may use the app and
// wasn't given it: it isn't there for them, and who sees it is the app's to
// say, not its owner's or theirs to ask for. Someone who may not use the app
// hears of nothing.
type appDecides struct{ app AppAbout }

func (appDecides) Error() string { return "who sees the file is its app's to say" }

// Is has it taken for a file that isn't there, wherever that is all that is asked.
func (appDecides) Is(target error) bool { return target == errNotFound }

func (one appDecides) write(response http.ResponseWriter, id string) {
	writeFailure(response, &apiError{status: http.StatusNotFound, reason: "appDecides", message: "File not found: " + id + ". Who sees an app's files is for the app to say.",
		about: []string{one.app.Path, one.app.Name}})
}

// decidedByApp is the refusal of an item a person at a door doesn't find,
// where it is appDecides; nil where it isn't.
func (api *API) decidedByApp(ctx context.Context, q querier, person member, item *file) error {
	if person.apps == nil || person.apps.told || api.appPeople.About == nil {
		return nil
	}
	app, err := api.appPlaceOf(ctx, q, item)
	if err != nil || app == "" || !person.sees(app) {
		return err
	}
	if one, err := readPlaced(ctx, q, item.ID); err != nil || one.waiting {
		return err
	}
	stands, err := api.appStandsOf(ctx, person.apps, app, person.UserID)
	if err != nil || !stands.uses {
		return err
	}
	return appDecides{app: api.appAboutOf(ctx, person, app)}
}

// told says whether an item a request didn't find is an app's file its person
// sees, on a route that does nothing with one but say so (errAppManages).
func (api *API) told(ctx context.Context, q querier, person member, item *file) (bool, error) {
	if person.apps == nil || !person.apps.told {
		return false, nil
	}
	seeing := person
	seeing.apps = &appDoor{app: person.apps.app}
	in, role, err := api.placeRole(ctx, q, seeing, item)
	return in && role != "", err
}

// appsMark ends what an address says it was asked through (contentSignature)
// where it was given to a request that shows apps' files: whoever it opens for
// is asked again each time, by the same door.
const appsMark = "~apps"

// askedThrough is what an address given to a person says it was asked through.
func (person member) askedThrough() string {
	caller, _ := through(person.Identity)
	if person.apps != nil && !person.apps.told {
		caller += appsMark
	}
	return caller
}

// doorBy is the caller an address says, and the door it was given by.
func doorBy(asked string) (caller string, door *appDoor) {
	caller, shows := strings.CutSuffix(asked, appsMark)
	if shows {
		door = &appDoor{}
	}
	return caller, door
}
