package platform

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"

	"leafen.org/leafen/internal/account"
)

// Who manages an app. At first the server's administrators do, each of them.
// They may pass an app on to people they name — themselves among them, or not:
// a payroll app, a place to report wrongs — and from then on it is those
// people who see its files, and who give it its secrets. The administrators go
// on doing what is the server's: installing, updating, pausing and removing
// it, restoring it, and what lets it out of Leafen or strangers in. They take
// it back whenever they like, and that is written down and told to whoever
// managed it (managers_hand.go).
//
// This file is the one place that says who may do what with an app: the
// administration's routes, an agent's questions, the drive (ManagesApp,
// HandedApps) and what an app's worker is told (person.manages) all ask here.
// None of it holds against whoever opens the server's own disk, or a backup.

// duty is something done with an app in its management.
type duty string

const (
	dutyFiles    duty = "files"    // seeing all its files, with its trash, and emptying the trash
	dutyTakeOut  duty = "takeOut"  // taking its data out in one bundle
	dutySecrets  duty = "secrets"  // giving it its secrets and its own accounts, and taking them back
	dutyAudience duty = "audience" // choosing who may use it
	dutyPass     duty = "pass"     // passing one's own part in managing it to someone else, or leaving it

	dutyManagers  duty = "managers"  // naming who manages it, and taking it back
	dutyInstall   duty = "install"   // installing, updating, pausing and removing it, restoring its data and deleting it
	dutyAddresses duty = "addresses" // setting the addresses it reaches (settings)
	dutyDoors     duty = "doors"     // what opens to it: parts of its manifest, guests, public endpoints, webhooks' secrets, whether people give it credentials
	dutyLinks     duty = "links"     // letting it use other apps, and them it
)

// duties say of each who does it once the app is passed on. Until then all of
// it is the administrators'. An address is a way out of Leafen, and so theirs:
// one of a private network reaches the machines beside the server.
var duties = map[duty]struct{ managers, administrators bool }{
	dutyFiles:     {managers: true},
	dutyTakeOut:   {managers: true},
	dutySecrets:   {managers: true},
	dutyAudience:  {managers: true, administrators: true},
	dutyPass:      {managers: true},
	dutyManagers:  {administrators: true},
	dutyInstall:   {administrators: true},
	dutyAddresses: {administrators: true},
	dutyDoors:     {administrators: true},
	dutyLinks:     {administrators: true},
}

// handedApps are the apps passed on, by their manifest's id, each with who
// manages it, as platform.db has it: read once, and anew after each change
// (forget) or with another file open.
type handedApps struct {
	mu   sync.Mutex
	file *sql.DB
	apps map[string][]string
	// changing is held while who manages an app changes, and looking while apps no one manages are looked for.
	changing, looking sync.Mutex
}

func (held *handedApps) forget() {
	held.mu.Lock()
	defer held.mu.Unlock()
	held.file = nil
}

// passedOn are the apps passed on, each with who manages it. The map is not to
// be written to.
func (service *Service) passedOn(ctx context.Context) (map[string][]string, error) {
	db, held := service.records(), &service.managers
	if db == nil {
		return nil, errors.New("platform.db isn't open")
	}
	held.mu.Lock()
	defer held.mu.Unlock()
	if held.file == db {
		return held.apps, nil
	}
	rows, err := db.QueryContext(ctx, `SELECT m.app_id, COALESCE(p.user_id, '') FROM app_management m LEFT JOIN app_managers p ON p.app_id = m.app_id
		WHERE m.handed = 1 ORDER BY p.set_at, p.user_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	apps := map[string][]string{}
	for rows.Next() {
		app, person := "", ""
		if err := rows.Scan(&app, &person); err != nil {
			return nil, err
		}
		if apps[app] = append([]string{}, apps[app]...); person != "" {
			apps[app] = append(apps[app], person)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	held.file, held.apps = db, apps
	return apps, nil
}

// managersOf are the people an app was passed on to, by its manifest's id;
// handed is false for one that is the administrators'.
func (service *Service) managersOf(ctx context.Context, appID string) (people []string, handed bool, err error) {
	apps, err := service.passedOn(ctx)
	if err != nil {
		return nil, false, err
	}
	people, handed = apps[appID]
	return people, handed, nil
}

// mayDo says whether a person does something with an app in its management: a
// question that can't be read is no.
func (service *Service) mayDo(ctx context.Context, appID, userID string, what duty) (bool, error) {
	people, handed, err := service.managersOf(ctx, appID)
	if err != nil || userID == "" {
		return false, err
	}
	who := duties[what]
	if handed && who.managers && slices.Contains(people, userID) {
		return true, nil
	}
	if handed && !who.administrators || service.checks.Administrator == nil {
		return false, nil
	}
	return service.checks.Administrator(ctx, userID)
}

// managesApp says whether a person is one of those who manage an app: whoever
// it was passed on to, or else the server's administrators.
func (service *Service) managesApp(ctx context.Context, appID, userID string) (bool, error) {
	return service.mayDo(ctx, appID, userID, dutyFiles)
}

// ManagesApp is that for the drive, which goes by the ID an app calls with
// (actorID). Who manages an app does so while it is removed too.
func (service *Service) ManagesApp(ctx context.Context, appID, userID string) (bool, error) {
	id, named := strings.CutPrefix(appID, "app:")
	if !named {
		return false, nil
	}
	return service.managesApp(ctx, id, userID)
}

// HandedApps are the apps passed on, by the IDs they call with, each named for
// a reader: those whose files the drive's own administration tells nothing of
// (its log's names, a matter's search) until they are the administrators'
// again. An error is one that shows none of any.
func (service *Service) HandedApps(ctx context.Context, reader string) (map[string]string, error) {
	apps, err := service.passedOn(ctx)
	if err != nil {
		return nil, err
	}
	language, named := service.language(ctx, reader), make(map[string]string, len(apps))
	for id := range apps {
		// dropped read: the name only; unread, it goes by its place's
		app, kept, _ := service.managedByID(ctx, id)
		if !kept {
			app, _, _ = service.managedGone(ctx, id)
		}
		named[actorID(id)] = nameIn(app.names, language)
	}
	return named, nil
}

// managesHanded says whether an app was passed on to a person: they may always
// use it, whoever else it is given to (has).
func (service *Service) managesHanded(ctx context.Context, appID, userID string) bool {
	people, handed, err := service.managersOf(ctx, appID)
	return err == nil && handed && slices.Contains(people, userID)
}

// toldManages is what a run is told of whether its person manages the app
// (person.manages): only where they themselves run it at a screen of the app's.
// An agent's, a program's, another app's and a later run are told nothing.
func (service *Service) toldManages(ctx context.Context, run performance) (manages, told bool) {
	if run.by != byPerson || run.called != nil || run.made == nil || !pressed(run.person) {
		return false, false
	}
	manages, err := service.managesApp(ctx, run.app.manifest.ID, run.person.UserID)
	return manages && err == nil, true
}

// manager is who asks to do something in an app's management at a screen, or
// their agent with their yes to that very request: one of the server's
// administrators, or someone an app was passed on to. Which app, and whether
// this of it is theirs to do, managed asks.
func (service *Service) manager(response http.ResponseWriter, request *http.Request) (account.Identity, bool) {
	identity, ok := service.person(response, request)
	if !ok {
		return identity, false
	}
	if !service.managesAny(request.Context(), identity.UserID) {
		// The same as is said to anyone of the administration's other routes.
		return service.administratorThemself(response, request)
	}
	if identity.SessionID == "" && !(identity.Key() && identity.AppYes) {
		refuse(response, http.StatusForbidden, "sign_in_needed",
			"This changes from a Leafen screen of whoever manages the app, or by their agent with their yes to each change.")
		return identity, false
	}
	return identity, true
}

// managesAny says whether any app was passed on to a person.
func (service *Service) managesAny(ctx context.Context, userID string) bool {
	apps, err := service.passedOn(ctx)
	if err != nil {
		return false
	}
	for _, people := range apps {
		if slices.Contains(people, userID) {
			return true
		}
	}
	return false
}

// managed is the installed app a request of a manager's names ("app:<slug>"),
// where what they ask of it is theirs to do; it answers the refusal itself.
// Someone who doesn't administer the server hears the same of an app that
// isn't theirs and of one that isn't here.
func (service *Service) managed(response http.ResponseWriter, ctx context.Context, named string, identity account.Identity, what duty) (*installed, bool) {
	slug, _ := appSlug(named)
	app, held := service.app(slug)
	may, err := false, error(nil)
	if held {
		may, err = service.mayDo(ctx, app.manifest.ID, identity.UserID, what)
	}
	switch {
	case err != nil:
		refuse(response, http.StatusInternalServerError, "managers_unread", "Who manages the app couldn't be read.")
	case held && !may:
		refuseAs(response, service.notTheirs(ctx, identity.UserID))
	case !held && !service.administers(ctx, identity.UserID):
		refuseAs(response, service.notTheirs(ctx, identity.UserID))
	case !held:
		refuse(response, http.StatusNotFound, "app_not_found", "No such installed app.")
	}
	return app, held && may && err == nil
}

// administers says whether a person administers the server; unread, they don't.
func (service *Service) administers(ctx context.Context, userID string) bool {
	if service.checks.Administrator == nil {
		return false
	}
	admin, err := service.checks.Administrator(ctx, userID)
	return err == nil && admin
}

// notTheirs is the refusal of something in an app's management that isn't the
// person's to do: an administrator hears that the app was passed on.
func (service *Service) notTheirs(ctx context.Context, userID string) *account.AppRefusal {
	if service.administers(ctx, userID) {
		return &account.AppRefusal{Status: http.StatusConflict, Body: refusalBody("app_handed",
			"Someone else manages this app now, and this is theirs to do. Manage the app again first, in Server admin › Apps: that is written down, and they are told.")}
	}
	return &account.AppRefusal{Status: http.StatusForbidden, Body: refusalBody("not_administrator", "Only whoever manages the app does this.")}
}
