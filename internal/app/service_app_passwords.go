package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
)

// App passwords for a service: a program that signs in only by a name and a
// password — a WebDAV client: Finder, Windows Explorer, rclone — reaches the
// paths a service names for it (Service.AppPasswordPaths) with an app
// password its person made for that service, beside the ones made for apps,
// on their account's app passwords: named, seen once, taken back whenever
// they like, as many per service as per app. Basic authentication with the
// person's email (or the password's ID, for an account with none) signs
// them in there as their sign-in would, the service deciding what they may
// do; a request there with no credential at all is asked for one, so the
// program asks its person. A password made for one service reaches nothing
// else: not another service, not an app, not the service's other routes,
// nor Leafen's own sign-in, API or MCP; and one made for an app signs no one
// in on a service's paths. Wrong passwords are counted with the apps', an
// account that may no longer act is refused as a wrong password is, and
// both, like a sign-in, go into the person's sign-in log
// (app_password_sign_in_log.go).

const serviceAppPasswordsTable = "leafen_service_app_passwords"

// AppPasswordPath is where a program reaches a service with an app password.
type AppPasswordPath struct {
	// Path is where it starts, under the service's prefix, ending with a
	// slash: "/drive/dav/".
	Path string
	// Name says what a program reaches there, as the person's screen shows
	// it beside the address: a protocol's name, such as "WebDAV".
	Name string
	// Wanted, when set, says whether there is anything of theirs for the
	// person to reach there now: the installed apps may have none that takes
	// an app password, and their screen doesn't offer one then. One they
	// made before stays listed, to revoke.
	Wanted func(ctx context.Context, userID string) bool
}

// checkServiceAppPasswordPaths refuses, as a service is mounted, a path
// outside its prefix or the prefix itself, one not ending with a slash, and
// a path named twice, by it or by another registration of the same service.
func checkServiceAppPasswordPaths(service Service) {
	for index, path := range service.AppPasswordPaths {
		_, taken := serviceTakingAppPasswords(path.Path)
		if !strings.HasPrefix(path.Path, service.Prefix) || path.Path == service.Prefix || !strings.HasSuffix(path.Path, "/") ||
			strings.Contains(path.Path, "/../") || strings.TrimSpace(path.Name) == "" || taken ||
			slices.ContainsFunc(service.AppPasswordPaths[:index], func(each AppPasswordPath) bool { return each.Path == path.Path }) {
			panic(fmt.Sprintf("leafen: service %q can't take app passwords on %q: a named path under %q ending with a slash, once",
				service.Name, path.Path, service.Prefix))
		}
	}
}

// serviceTakingAppPasswords is the mounted service whose app password paths
// a path is under.
func serviceTakingAppPasswords(path string) (Service, bool) {
	for _, service := range servicesOn() {
		for _, taking := range service.AppPasswordPaths {
			if strings.HasPrefix(path, taking.Path) || path == strings.TrimSuffix(taking.Path, "/") {
				return service, true
			}
		}
	}
	return Service{}, false
}

// servicesTakingAppPasswords are the services that answer now and take app
// passwords somewhere, by name — a service mounted under several prefixes
// is one, its paths together.
func servicesTakingAppPasswords(ctx context.Context) []Service {
	taking := []Service{}
	for _, service := range servicesOn() {
		if len(service.AppPasswordPaths) == 0 || !serviceAnswers(ctx, service) {
			continue
		}
		if index := slices.IndexFunc(taking, func(each Service) bool { return each.Name == service.Name }); index >= 0 {
			taking[index].AppPasswordPaths = append(slices.Clone(taking[index].AppPasswordPaths), service.AppPasswordPaths...)
			continue
		}
		taking = append(taking, service)
	}
	return taking
}

// listServiceAppPasswords are, for each service taking app passwords now,
// its addresses and the person's passwords for it, in the shape an app's
// are listed in: Service names it, AppName is what it is called.
func listServiceAppPasswords(ctx context.Context, app core.App, userID, origin string) ([]appPasswordAppWire, error) {
	listed := []appPasswordAppWire{}
	for _, service := range servicesTakingAppPasswords(ctx) {
		entry := appPasswordAppWire{Service: service.Name, AppName: map[string]string{"en": serviceCalled(service)},
			Endpoints: []appPasswordEndpointWire{}, Passwords: []appPasswordWire{}}
		wanted := false
		for _, path := range service.AppPasswordPaths {
			wanted = wanted || path.Wanted == nil || path.Wanted(ctx, userID)
			entry.Endpoints = append(entry.Endpoints, appPasswordEndpointWire{Key: path.Path, Name: map[string]string{"en": path.Name},
				Address: strings.TrimRight(origin, "/") + path.Path})
		}
		rows := []struct {
			ID         string `db:"id"`
			Name       string `db:"name"`
			Hint       string `db:"hint"`
			CreatedAt  int64  `db:"created_at"`
			LastUsedAt int64  `db:"last_used_at"`
		}{}
		if err := app.DB().NewQuery(`SELECT [[id]], [[name]], [[hint]], [[created_at]], [[last_used_at]] FROM {{leafen_service_app_passwords}}
			WHERE [[user_id]] = {:userId} AND [[service]] = {:service} ORDER BY [[created_at]] DESC, [[id]]`).
			Bind(dbx.Params{"userId": userID, "service": service.Name}).All(&rows); err != nil {
			return nil, err
		}
		for _, row := range rows {
			entry.Passwords = append(entry.Passwords, appPasswordWire{
				ID: row.ID, Name: row.Name, Hint: row.Hint, CreatedAt: row.CreatedAt, LastUsedAt: row.LastUsedAt,
			})
		}
		if wanted || len(entry.Passwords) > 0 {
			listed = append(listed, entry)
		}
	}
	return listed, nil
}

// createServiceAppPassword makes a password for a service that takes them
// now, answering it this once.
func createServiceAppPassword(ctx context.Context, app core.App, userID, serviceName, name string, by letInBy) (appPasswordWire, string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > appPasswordNameMaxRunes || strings.ContainsAny(name, "\r\n") {
		return appPasswordWire{}, "", errAppPasswordInvalid
	}
	if !slices.ContainsFunc(servicesTakingAppPasswords(ctx), func(service Service) bool { return service.Name == serviceName }) {
		return appPasswordWire{}, "", errAppNotUsable
	}
	secret := newAppPassword()
	created := appPasswordWire{
		ID: core.GenerateDefaultRandomId(), Name: name, Hint: secret[len(secret)-4:], CreatedAt: time.Now().UnixMilli(),
	}
	err := app.RunInTransaction(func(tx core.App) error {
		count := 0
		if err := tx.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_service_app_passwords}} WHERE [[user_id]] = {:userId} AND [[service]] = {:service}`).
			Bind(dbx.Params{"userId": userID, "service": serviceName}).Row(&count); err != nil {
			return err
		}
		if count >= appPasswordsPerApp {
			return errAppPasswordLimit
		}
		_, err := tx.DB().Insert(serviceAppPasswordsTable, dbx.Params{
			"id": created.ID, "service": serviceName, "user_id": userID, "name": name,
			"secret_hash": appPasswordHash(secret), "hint": created.Hint, "created_at": created.CreatedAt,
		}).Execute()
		if err != nil {
			return err
		}
		if err := by.note(tx, serviceAppPasswordsTable, created.ID, userID); err != nil {
			return err
		}
		return goesOutside(tx, goesToKey(keySaysPassword, serviceName, name))
	})
	if err != nil {
		return appPasswordWire{}, "", err
	}
	return created, secret, nil
}

// deleteServiceAppPassword takes one of the person's service passwords
// back; sql.ErrNoRows where they have none of that ID.
func deleteServiceAppPassword(app core.App, userID, passwordID string) error {
	result, err := app.DB().Delete(serviceAppPasswordsTable, dbx.HashExp{"id": passwordID, "user_id": userID}).Execute()
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// serviceAppPasswordSignIn signs in, on a path of the service's that takes
// app passwords, the person a request's app password for that service is,
// when no other credential of theirs came with it; answered is true where it
// answered the request itself: asked for a password, refused a wrong one or
// one tried too often. Elsewhere it signs in no one and answers nothing.
func serviceAppPasswordSignIn(event *core.RequestEvent, service Service) (account.Identity, bool, error) {
	taking, found := serviceTakingAppPasswords(event.Request.URL.Path)
	if !found || taking.Name != service.Name || service.OpenToAnyone != nil && service.OpenToAnyone(event.Request) {
		return account.Identity{}, false, nil
	}
	username, secret, basic := event.Request.BasicAuth()
	if !basic && event.Request.Header.Get("Authorization") != "" {
		return account.Identity{}, false, nil
	}
	now := time.Now()
	misses := appPasswordMisses.key(event.Request, username)
	if basic && appPasswordMisses.blocked(misses, now) {
		event.Response.Header().Set("Retry-After", strconv.Itoa(int(appPasswordFailureWindow.Seconds())))
		return account.Identity{}, true, serviceAppPasswordAnswer(event, http.StatusTooManyRequests, "Too many wrong passwords; try again later.")
	}
	if basic && strings.TrimSpace(secret) != "" {
		identity, signedIn, err := serviceAppPasswordPerson(event.App, event.Request, service.Name, username, secret, now)
		if err != nil {
			status, _, message := answeredFailure(event, http.StatusInternalServerError, errorCodeUserKeyFailed,
				"Leafen couldn't read the app password.", err, diagnosticSourcePosition(0))
			return account.Identity{}, true, serviceAppPasswordAnswer(event, status, message)
		}
		if signedIn {
			way, err := madeWayOfPassword(event.App, serviceAppPasswordsTable, identity.PasswordID, identity.UserID)
			if err == nil {
				err = comeByMadeWay(event, way)
			}
			if err != nil {
				status, _, message := answeredFailure(event, http.StatusInternalServerError, errorCodeUserKeyFailed,
					"Leafen couldn't read the app password.", err, diagnosticSourcePosition(0))
				return account.Identity{}, true, serviceAppPasswordAnswer(event, status, message)
			}
			return identity, false, nil
		}
		appPasswordRefused(event.App, event.Request, misses, username, appPasswordDoor{Service: service.Name}, now)
	}
	realm := strings.NewReplacer(`"`, "", `\`, "").Replace("Leafen " + serviceCalled(service))
	event.Response.Header().Set("WWW-Authenticate", `Basic realm="`+realm+`", charset="UTF-8"`)
	return account.Identity{}, true, serviceAppPasswordAnswer(event, http.StatusUnauthorized,
		"Log in with your email and an app password made for "+serviceCalled(service)+" in your Leafen account.")
}

// serviceAppPasswordPerson is the person a service's app password is, given
// with their email (or the password's ID, for an account with none); found
// is false for a password, a name or an account that doesn't sign in. One
// that signs in is noted used, by the request (appPasswordSignedIn).
func serviceAppPasswordPerson(app core.App, request *http.Request, serviceName, username, secret string, now time.Time) (account.Identity, bool, error) {
	stored := struct {
		ID         string `db:"id"`
		UserID     string `db:"user_id"`
		LastUsedAt int64  `db:"last_used_at"`
		Email      string `db:"email"`
		Name       string `db:"name"`
	}{}
	found, err := queryOne(app.DB().NewQuery(`SELECT [[password]].[[id]], [[password]].[[user_id]], [[password]].[[last_used_at]],
			[[user]].[[email]], [[user]].[[name]]
		FROM {{leafen_service_app_passwords}} [[password]] JOIN {{users}} [[user]] ON [[user]].[[id]] = [[password]].[[user_id]]
		WHERE [[password]].[[secret_hash]] = {:hash} AND [[password]].[[service]] = {:service}`).
		Bind(dbx.Params{"hash": appPasswordHash(secret), "service": serviceName}), &stored)
	if err != nil || !found {
		return account.Identity{}, false, err
	}
	// An account with no email signs in with the password's ID; an empty name never matches.
	if (stored.Email == "" || !strings.EqualFold(strings.TrimSpace(username), stored.Email)) && username != stored.ID {
		return account.Identity{}, false, nil
	}
	if active, err := accountMayAct(app, stored.UserID); err != nil || !active {
		return account.Identity{}, false, err
	}
	if err := appPasswordSignedIn(app, request, appPasswordUse{Door: appPasswordDoor{Service: serviceName}, PasswordID: stored.ID,
		UserID: stored.UserID, LastUsedAt: stored.LastUsedAt}, now); err != nil {
		return account.Identity{}, false, err
	}
	return account.Identity{UserID: stored.UserID, Name: stored.Name, Email: visibleAccountEmail(stored.Email), PasswordID: stored.ID}, true, nil
}

// serviceAppPasswordAnswer answers a program as it reads an answer: a
// status and a line of text, kept by no cache.
func serviceAppPasswordAnswer(event *core.RequestEvent, status int, message string) error {
	header := event.Response.Header()
	header.Set("Content-Type", "text/plain; charset=utf-8")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Cache-Control", "private, no-store")
	return event.String(status, message+"\n")
}

// errServiceAppPasswordsSchema is a data root whose service app passwords'
// table isn't what this version keeps.
var errServiceAppPasswordsSchema = errors.New(errorCodeSchemaMigrationHistoryInvalid)
