package app

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
)

// A platform app's tables kept for each person (account.AppTable.PerPerson)
// are a page plugin's per-person data (app_platform_person_data.go), made by
// that code: for each of the place's people who let the app use the pages,
// as them, under the connection they let it act by (person_apps.go), on a
// private page of theirs in the app's workspace that nobody else reads — not
// the organization's other people, not the app's account. The app reaches
// them only as that person (callAsPlatformAppPerson): under their
// connection, held to what they let it do there and to their organization's
// key policy, reaching the app's workspace alone.

// platformAppPersonPages is what a person let an app do with the pages, by
// the connection they let it by; "" where they let it nothing there.
func platformAppPersonPages(ctx context.Context, app core.App, appID, userID string) (string, account.AppMay, error) {
	id, access, found, err := personAppConnection(ctx, app, appID, userID)
	if err != nil || !found {
		return "", "", err
	}
	return id, access[account.AppPages], nil
}

// makePlatformAppPersonTables makes what is missing of the own tables of
// those of people who let the app use the pages and whom no app may be kept
// from acting as now; each failure is kept as a page plugin's is
// (runAppPersonData) and logged, and the others go on.
func makePlatformAppPersonTables(ctx context.Context, app core.App, install storedAppInstall, manifest appManifest, workspace storedAppWorkspace,
	people []string) {
	if !appManifestHasPersonData(manifest) {
		return
	}
	for _, userID := range people {
		if ctx.Err() != nil {
			return
		}
		err := func() error {
			connectionID, may, err := platformAppPersonPages(ctx, app, install.AppID, userID)
			if err != nil || may == "" {
				return err
			}
			if _, held, err := personAppKey(app, connectionID, userID); err != nil || !held {
				return err
			}
			return runAppPersonData(app, install, manifest, workspace, userID, connectionID)
		}()
		if err != nil {
			app.Logger().Warn("leafen platform app person tables failed", "app", install.AppID, "error", err)
		}
	}
}

// platformAppPersonKeys are the keys of what was made as people's own in a
// place, each once.
func platformAppPersonKeys(app core.App, installID, tenancy string) ([]string, error) {
	keys := []string{}
	err := app.DB().NewQuery(`SELECT DISTINCT [[data_key]] FROM {{leafen_app_person_data}}
		WHERE [[install_id]] = {:install} AND [[tenancy_key]] = {:tenancy} AND [[data_key]] NOT LIKE 'root-%' ORDER BY [[data_key]]`).
		Bind(dbx.Params{"install": installID, "tenancy": tenancy}).Column(&keys)
	return keys, err
}

// callAsPlatformAppPerson asks the pages' API as the person a platform
// app's request names, in the app's place in an organization: as the app's
// other requests as a person go (callForPersonApp) — what they let it do
// with the pages, what asks them first, their organization's key policy —
// but reaching the app's workspace there alone, where they are one of its
// people and their own tables are.
func callAsPlatformAppPerson(ctx context.Context, app core.App, appID, tenancy, workspaceID, method string,
	request account.AppRequest) (account.AppAnswer, error) {
	userID := strings.TrimSpace(request.Person)
	connectionID, may, err := platformAppPersonPages(ctx, app, appID, userID)
	if err != nil {
		return account.AppAnswer{}, err
	}
	scope := personAppScope(may)
	if scope == userKeyScopeClosed {
		return account.AppAnswer{}, account.ErrAppNotAllowed
	}
	var member string
	if err := app.DB().NewQuery(`SELECT [[user_id]] FROM {{leafen_workspace_memberships}} WHERE [[workspace_id]] = {:workspace} AND [[user_id]] = {:user}`).
		Bind(dbx.Params{"workspace": workspaceID, "user": userID}).WithContext(ctx).Row(&member); errors.Is(err, sql.ErrNoRows) {
		return account.AppAnswer{}, account.ErrAppNotAllowed
	} else if err != nil {
		return account.AppAnswer{}, err
	}
	key, held, err := personAppKey(app, connectionID, userID)
	if err != nil {
		return account.AppAnswer{}, err
	}
	if !held {
		return account.AppAnswer{}, account.ErrAppNoWay
	}
	key.AppInstallID, key.TenancyKey, key.Scope = appID, tenancy, scope
	key.WorkspaceIDs, key.AllWorkspaces = []string{workspaceID}, false
	return servePersonAppRequest(ctx, app, key, Service{}, false, account.AppCall{
		App: account.App{ID: appID, Name: key.Name}, Person: account.Identity{UserID: userID}, For: request.For,
		Method: method, Target: request.Target, Header: request.Header, Body: request.Body, Yes: request.Yes,
	})
}

// appDataInstall is the install whose data a key's call reads and writes by
// the names its steps wrote: a page plugin's, or a platform app's place's
// for its account and for its person asking in it (callAsPlatformAppPerson).
func (key userKeyAuthority) appDataInstall() string {
	if key.personApp() && key.TenancyKey != "" {
		if installID, named := platformAppInstallID(key.AppInstallID); named {
			return installID
		}
	}
	return key.AppInstallID
}
