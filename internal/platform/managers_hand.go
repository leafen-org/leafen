package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"

	"leafen.org/leafen/internal/account"
)

// Passing an app on, and taking it back (managers.go). Each change of who
// manages an app, and what an administrator does with one that was passed on,
// is a line of its log (managers_log.go) that both sides read, and is told to
// whoever manages it, or did (managers_told.go).

// maxManagers is how many people manage one app: enough for a team, each of whom sees all its files.
const maxManagers = 20

// managedApp is an app whose management changes: installed, or removed with
// its data kept, which its managers stay by.
type managedApp struct {
	id, slug string
	names    map[string]string
	// here is the app where it is installed, nil for one removed.
	here *installed
	// wentBack is one that isn't here since the server went back to a backup without it (managedGone).
	wentBack bool
}

// managedNamed is the app a request names: "app:<slug>", installed or removed
// with its data kept, or by its manifest's id one whose data was deleted, of
// whose files something is still kept (leftManaged).
func (service *Service) managedNamed(ctx context.Context, named string) (managedApp, bool, error) {
	slug, is := appSlug(named)
	if !is {
		return service.managedGone(ctx, named)
	}
	if app, held := service.app(slug); held {
		return managedAs(app), true, nil
	}
	left, found, err := service.removedApp(ctx, slug)
	return managedApp{id: left.AppID, slug: slug, names: left.Name}, found, err
}

func managedAs(app *installed) managedApp {
	return managedApp{id: app.manifest.ID, slug: app.manifest.Slug, names: app.manifest.Name, here: app}
}

// managersRefusal is why who manages an app isn't changed as asked.
type managersRefusal struct {
	status        int
	code, message string
}

func (refusal managersRefusal) Error() string { return refusal.message }

var (
	errManagersInvalid = managersRefusal{http.StatusBadRequest, "managers_invalid",
		`Who manages an app takes {"app": "app:<slug>", "people": ["…"]}, 1–20 accounts' ids, or {"app": "app:<slug>", "takeBack": true}.`}
	errManagerUnknown = managersRefusal{http.StatusBadRequest, "manager_unknown", "No such account that can log in, or it's a guest's: guests manage no app."}
	errTakeBackFirst  = managersRefusal{http.StatusConflict, "take_back_first",
		"Someone else manages this app. To manage it yourself, ask for it again (\"takeBack\": true): that is written down, and they are told."}
	errNotHanded  = managersRefusal{http.StatusConflict, "app_not_handed", "The server's administrators manage this app already."}
	errNoOneLeft  = managersRefusal{http.StatusConflict, "no_one_left", "No one else manages this app: choose who does next, or give it back to the server's administrators."}
	errNotManager = managersRefusal{http.StatusForbidden, "not_administrator", "Only whoever manages the app does this."}
)

// mayManage says of accounts which of them can manage an app: there, able to log in, and no guest's.
func (service *Service) mayManage(ctx context.Context, people []string) (map[string]account.Account, error) {
	able, err := service.accountsNamed(ctx, people)
	for id, each := range able {
		if each.Guest || each.Suspended {
			delete(able, id)
		}
	}
	return able, err
}

// managing is a change of who manages an app as it is written: from who
// manages it now to people, and with handed false to the administrators.
type managing struct {
	people []string
	handed bool
	did    string
	about  managedNote
}

// changeManagers changes who manages an app from how it stands, one change at
// a time, and writes its line. change is given who manages it now, and whether
// it was passed on; an error of its leaves all as it was.
func (service *Service) changeManagers(ctx context.Context, app managedApp, by string, change func(now []string, handed bool) (managing, error)) (line int64, was []string, is managing, err error) {
	service.managers.changing.Lock()
	defer service.managers.changing.Unlock()
	now, handed, err := service.managersOf(ctx, app.id)
	if err != nil {
		return 0, nil, is, err
	}
	was = slices.Clone(now)
	if is, err = change(was, handed); err != nil {
		return 0, was, is, err
	}
	at := stamp(appNow())
	tx, err := service.records().BeginTx(ctx, nil)
	if err != nil {
		return 0, was, is, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `INSERT INTO app_management (app_id, handed, set_by, set_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (app_id) DO UPDATE SET handed = excluded.handed, set_by = excluded.set_by, set_at = excluded.set_at`, app.id, is.handed, by, at); err != nil {
		return 0, was, is, err
	}
	kept, _ := json.Marshal(append([]string{}, is.people...))
	if _, err := tx.ExecContext(ctx, `DELETE FROM app_managers WHERE app_id = ? AND user_id NOT IN (SELECT value FROM json_each(?))`, app.id, string(kept)); err != nil {
		return 0, was, is, err
	}
	for _, person := range is.people {
		if _, err := tx.ExecContext(ctx, `INSERT INTO app_managers (app_id, user_id, set_by, set_at) VALUES (?, ?, ?, ?) ON CONFLICT DO NOTHING`, app.id, person, by, at); err != nil {
			return 0, was, is, err
		}
	}
	if line, err = writeManaged(ctx, tx, app.id, is.did, by, is.about); err != nil {
		return 0, was, is, err
	}
	if err := tx.Commit(); err != nil {
		return 0, was, is, err
	}
	service.managers.forget()
	service.notedManagers(ctx, by, app, was, handed, is)
	service.managersChanged(context.WithoutCancel(ctx), app, was, is.people)
	return line, was, is, nil
}

// managersChanged carries out a change of who manages an app: someone who
// used it only as one of them has it no more, and everyone's open screens hear.
func (service *Service) managersChanged(ctx context.Context, app managedApp, was, is []string) {
	service.leftSeen.Delete(app.id)
	service.dropTakeoutsEnded(ctx, app.id)
	if app.here != nil && slices.ContainsFunc(was, func(person string) bool { return !slices.Contains(is, person) }) {
		service.endTakenBack(ctx, app.here)
	}
	if app.here != nil {
		opening := service.openings.Now()
		opening.Go("an app's places' members", func() { guarded("an app's places' members", func() { service.keepMembers(opening, app.here) }) })
	}
	if changed := service.checks.Apps.Changed; changed != nil {
		changed()
	}
}

// hand passes an app on to people, or changes who of them manage one passed on
// before. An administrator who doesn't manage it doesn't add themselves: they
// take it back, which says so.
func (service *Service) hand(ctx context.Context, app managedApp, people []string, by account.Identity) error {
	people = slices.Compact(slices.Sorted(slices.Values(people)))
	if len(people) == 0 || len(people) > maxManagers {
		return errManagersInvalid
	}
	able, err := service.mayManage(ctx, people)
	if err != nil {
		return err
	}
	line, was, is, err := service.changeManagers(ctx, app, by.UserID, func(now []string, handed bool) (managing, error) {
		if handed && slices.Contains(people, by.UserID) && !slices.Contains(now, by.UserID) {
			return managing{}, errTakeBackFirst
		}
		for _, person := range people {
			// One who manages it already may be off for now, and stays.
			if _, may := able[person]; !may && !slices.Contains(now, person) {
				return managing{}, errManagerUnknown
			}
		}
		did := didHand
		if handed {
			did = didChange
		}
		ended := slices.DeleteFunc(slices.Clone(now), func(person string) bool { return slices.Contains(people, person) })
		return managing{people: people, handed: true, did: did, about: managedNote{By: by.Name, People: service.notedPeople(ctx, people), Ended: service.notedPeople(ctx, ended)}}, nil
	})
	if err != nil {
		return err
	}
	service.tellManagersChanged(context.WithoutCancel(ctx), app, line, by.UserID, was, is.people)
	return nil
}

// takeBack makes an app the administrators' again.
func (service *Service) takeBack(ctx context.Context, app managedApp, by account.Identity) error {
	line, was, _, err := service.changeManagers(ctx, app, by.UserID, func(now []string, handed bool) (managing, error) {
		if !handed {
			return managing{}, errNotHanded
		}
		return managing{did: didTake, about: managedNote{By: by.Name, Ended: service.notedPeople(ctx, now)}}, nil
	})
	if err != nil {
		return err
	}
	service.tellManagers(context.WithoutCancel(ctx), app, account.AppManageTaken, line, by.UserID, was, managedNote{})
	return nil
}

// passOn gives a person's own part in managing an app to someone else. With to
// "" they leave it to those who manage it with them, or where no one else can,
// and they say so (giveBack), to the administrators.
func (service *Service) passOn(ctx context.Context, app managedApp, by account.Identity, to string, giveBack bool) error {
	line, was, is, err := service.changeManagers(ctx, app, by.UserID, func(now []string, handed bool) (managing, error) {
		if !handed || !slices.Contains(now, by.UserID) {
			return managing{}, errNotManager
		}
		rest := slices.DeleteFunc(slices.Clone(now), func(person string) bool { return person == by.UserID })
		able, err := service.mayManage(ctx, append(slices.Clone(rest), to))
		if err != nil {
			return managing{}, err
		}
		_, may := able[to]
		switch {
		case to == by.UserID || to != "" && !may:
			return managing{}, errManagerUnknown
		case to != "":
			if !slices.Contains(rest, to) {
				rest = append(rest, to)
			}
			return managing{people: rest, handed: true, did: didPass, about: managedNote{By: by.Name, People: service.notedPeople(ctx, []string{to})}}, nil
		case len(able) > 0:
			return managing{people: rest, handed: true, did: didLeave, about: managedNote{By: by.Name}}, nil
		case !giveBack:
			return managing{}, errNoOneLeft
		}
		return managing{did: didReturn, about: managedNote{By: by.Name}}, nil
	})
	if err != nil {
		return err
	}
	ctx = context.WithoutCancel(ctx)
	if is.did == didReturn {
		service.tellAdministrators(ctx, app, account.AppManageReturned, line, by.UserID)
	}
	service.tellManagersChanged(ctx, app, line, by.UserID, was, is.people)
	return nil
}

// refuseManagers says why who manages an app wasn't changed.
func refuseManagers(response http.ResponseWriter, err error) {
	if refusal := (managersRefusal{}); errors.As(err, &refusal) {
		refuse(response, refusal.status, refusal.code, refusal.message)
		return
	}
	refuse(response, http.StatusInternalServerError, "managers_unsaved", "Who manages the app wasn't changed.")
}

// managersAsked is what adminManagers takes.
type managersAsked struct {
	App      string   `json:"app"`
	People   []string `json:"people"`
	TakeBack bool     `json:"takeBack"`
}

// adminManagers passes an app on, changes who manages one passed on, or takes
// it back: {"app": "app:<slug>", "people": ["…"]} or {"app", "takeBack": true}.
func (service *Service) adminManagers(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administratorThemself(response, request)
	if !ok {
		return
	}
	asked := managersAsked{}
	if err := readJSON(request, &asked); err != nil || asked.TakeBack == (len(asked.People) > 0) {
		refuseManagers(response, errManagersInvalid)
		return
	}
	ctx := request.Context()
	app, found, err := service.managedNamed(ctx, asked.App)
	if err == nil && !found {
		refuse(response, http.StatusNotFound, "app_not_found", "No such app.")
		return
	}
	if err == nil && asked.TakeBack {
		err = service.takeBack(ctx, app, identity)
	} else if err == nil {
		err = service.hand(ctx, app, asked.People, identity)
	}
	if err != nil {
		refuseManagers(response, err)
		return
	}
	view, err := service.managersViewed(ctx, app.id)
	if err != nil {
		refuseManagers(response, err)
		return
	}
	answer(response, map[string]any{"ok": true, "managers": view})
}

// passManaged is a manager's own part passed on, or left: POST
// api/managed/pass {"app": "app:<slug>", "to": "<an account's id>"}, with no
// one to leave it, and "giveBack": true to leave it to the administrators.
func (service *Service) passManaged(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.person(response, request)
	if !ok {
		return
	}
	if !pressed(identity) {
		refuse(response, http.StatusForbidden, "sign_in_needed", "Whoever manages an app passes it on themselves, on a Leafen screen.")
		return
	}
	asked := struct {
		App      string `json:"app"`
		To       string `json:"to"`
		GiveBack bool   `json:"giveBack"`
	}{}
	if err := readJSON(request, &asked); err != nil || asked.To != "" && asked.GiveBack {
		refuse(response, http.StatusBadRequest, "managers_invalid", `This takes {"app": "app:<slug>", "to": "<an account's id>"}, or no "to" to leave it, with "giveBack": true where no one else manages it.`)
		return
	}
	ctx := request.Context()
	app, found, err := service.managedNamed(ctx, asked.App)
	if err == nil && !found {
		err = errNotManager
	}
	if err == nil && asked.To != "" {
		// Someone they don't find here is as one who isn't: they learn of no account by its id.
		err = service.findsPerson(ctx, identity.UserID, asked.To)
	}
	if err == nil {
		err = service.passOn(ctx, app, identity, asked.To, asked.GiveBack)
	}
	if err != nil {
		refuseManagers(response, err)
		return
	}
	answer(response, map[string]any{"ok": true})
}

// findsPerson says whether someone finds a person here, as the directory lets them.
func (service *Service) findsPerson(ctx context.Context, userID, person string) error {
	sight, err := service.finds(ctx, userID)
	if err != nil {
		return err
	}
	found, err := sight.ByID(ctx, person)
	if _, there := found[person]; err == nil && !there {
		return errManagerUnknown
	}
	return err
}

// managersKept says when who manages an app last changed, and by whom.
func (service *Service) managersKept(ctx context.Context, appID string) (by, at string, err error) {
	err = service.records().QueryRowContext(ctx, `SELECT set_by, set_at FROM app_management WHERE app_id = ?`, appID).Scan(&by, &at)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return by, at, err
}
