//go:build !leafen_noapps

package app

import (
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// appEndpointSignIn reads the request's app password for the install:
// Basic with the person's email (or the password's ID) as the name, or a
// bearer. An unknown password, a name that isn't its person's, or a person
// no longer granted the app are all the same refusal; err is a read the
// database failed, which is no refusal (nor a wrong password counted), or a
// sign-in its log couldn't keep (appPasswordSignedIn).
func appEndpointSignIn(app core.App, request *http.Request, install storedAppInstall, now time.Time) (appEndpointPerson, string, bool, error) {
	username, secret, basic := request.BasicAuth()
	if !basic {
		bearer, found := strings.CutPrefix(request.Header.Get("Authorization"), "Bearer ")
		if !found {
			return appEndpointPerson{}, "", false, nil
		}
		secret = strings.TrimSpace(bearer)
	}
	if secret == "" {
		return appEndpointPerson{}, username, false, nil
	}
	stored := struct {
		ID         string `db:"id"`
		UserID     string `db:"user_id"`
		TenancyKey string `db:"tenancy_key"`
		LastUsedAt int64  `db:"last_used_at"`
		Email      string `db:"email"`
	}{}
	if found, err := queryOne(app.DB().NewQuery(`SELECT [[password]].[[id]], [[password]].[[user_id]], [[password]].[[tenancy_key]],
			[[password]].[[last_used_at]], [[user]].[[email]]
		FROM {{leafen_app_passwords}} [[password]] JOIN {{users}} [[user]] ON [[user]].[[id]] = [[password]].[[user_id]]
		WHERE [[password]].[[secret_hash]] = {:hash} AND [[password]].[[install_id]] = {:install}`).
		Bind(dbx.Params{"hash": appPasswordHash(secret), "install": install.ID}), &stored); err != nil || !found {
		return appEndpointPerson{}, username, false, err
	}
	// An account with no email signs in with the password's ID; an empty name never matches.
	if basic && (stored.Email == "" || !strings.EqualFold(strings.TrimSpace(username), stored.Email)) && username != stored.ID {
		return appEndpointPerson{}, username, false, nil
	}
	if active, err := accountMayAct(app, stored.UserID); err != nil || !active {
		return appEndpointPerson{}, username, false, err
	}
	if granted, err := appGranted(app, install.ID, stored.TenancyKey, stored.UserID); err != nil || !granted {
		return appEndpointPerson{}, username, false, err
	}
	if workspaces, err := appPersonOrdinaryWorkspaces(app, stored.UserID, stored.TenancyKey); err != nil || len(workspaces) == 0 {
		return appEndpointPerson{}, username, false, err
	}
	if err := appPasswordSignedIn(app, request, appPasswordUse{Door: appPasswordDoor{InstallID: install.ID}, PasswordID: stored.ID,
		UserID: stored.UserID, LastUsedAt: stored.LastUsedAt}, now); err != nil {
		return appEndpointPerson{}, username, false, err
	}
	return appEndpointPerson{PasswordID: stored.ID, UserID: stored.UserID, TenancyKey: stored.TenancyKey}, username, true, nil
}
