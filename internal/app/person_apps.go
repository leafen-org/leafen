package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
	"leafen.org/leafen/internal/account"
)

// What a person lets an installed app of the platform do as them
// (account.Apps) is a connection of theirs, as an agent's is: it reaches all
// their workspaces, now and later, is held by their organizations' key
// policy and their sign-in rule, ends with their account, and is named on
// what the app changes. The connection itself is the permission — the app's
// id in app_install_id, what it was let do in oauth_scope
// (account.AppAccess) — so nothing else says an app may act as someone, and one
// thing alone holds it back: the app may send what it sees further since than
// they were told (Service.AppOutgrown). It has no key: only a call the server
// makes for the app goes under it (person_app_calls.go).

// personAppPrefix starts the id of an app of the platform ("app:" and the id its maker gave it);
// a page plugin's install has an id of letters and digits.
const personAppPrefix = "app:"

// personApp says whether a key is an app of the platform acting as its
// person, rather than a page plugin's (both name their app in AppInstallID).
func (key userKeyAuthority) personApp() bool {
	return strings.HasPrefix(key.AppInstallID, personAppPrefix)
}

// pagePlugin says whether a key is a page plugin's, which each organization
// grants itself.
func (key userKeyAuthority) pagePlugin() bool { return key.AppInstallID != "" && !key.personApp() }

// personApps are the platform's apps' ways to act as people.
func personApps(app core.App) account.Apps {
	return account.Apps{
		Services: personAppServices,
		Off:      personAppServiceOff,
		Allowed: func(ctx context.Context, appID, userID string) (account.AppAccess, bool, error) {
			_, access, found, err := personAppConnection(ctx, app, appID, userID)
			return access, found, err
		},
		Everyone: func(ctx context.Context, appID string) (map[string]account.AppAccess, error) {
			return everyPersonApp(ctx, app, appID)
		},
		Workspaces: func(ctx context.Context, appID, userID string) ([]account.AppWorkspace, error) {
			return personAppWorkspaces(ctx, app, appID, userID)
		},
		Allow: func(ctx context.Context, by account.App, userID string, access account.AppAccess) error {
			return allowPersonApp(ctx, app, by, userID, access)
		},
		Keep: func(ctx context.Context, appID string, asked account.AppAccess) error {
			return keepPersonApp(ctx, app, appID, asked)
		},
		End:     func(ctx context.Context, appID, userID string) error { return endPersonApp(ctx, app, appID, userID) },
		Changed: appsChanged,
		Call: func(ctx context.Context, call account.AppCall) (account.AppAnswer, error) {
			return callForPersonApp(ctx, app, call)
		},
		ServiceAt: appServiceAt,
		File: func(ctx context.Context, call account.AppCall) (account.AppFile, error) {
			return fileForPersonApp(ctx, app, call)
		},
	}
}

// personAppServices are the pages and each service that takes apps'
// requests and answers now, once each.
func personAppServices(ctx context.Context) []account.AppService {
	offered := []account.AppService{{Name: account.AppPages, Title: "Pages"}}
	for _, service := range servicesOn() {
		named := slices.ContainsFunc(offered, func(each account.AppService) bool { return each.Name == service.Name })
		if service.Apps != nil && !named && serviceAnswers(ctx, service) {
			offered = append(offered, account.AppService{Name: service.Name, Title: service.Title, Says: service.AppsSay})
		}
	}
	return offered
}

// personAppServiceOff is a mounted service that takes apps' requests and is
// off, as people call it.
func personAppServiceOff(name string) (account.AppService, bool) {
	if ServiceOn(name) {
		return account.AppService{}, false
	}
	for _, service := range mountedServices {
		if service.Name == name && service.Apps != nil {
			return account.AppService{Name: name, Title: serviceTitle(name), Says: service.AppsSay}, true
		}
	}
	return account.AppService{}, false
}

// personAppConnection is the connection a person let an app act as them by,
// and what it may do now: nothing, the connection still there, once the app
// outgrew what they let it, till they are asked again. All that an app may do
// as someone is read here.
func personAppConnection(ctx context.Context, app core.App, appID, userID string) (id string, access account.AppAccess, found bool, err error) {
	id, access, found, err = keptPersonAppConnection(ctx, app, appID, userID)
	if err != nil || !found {
		return id, access, found, err
	}
	for _, service := range servicesOn() {
		if service.AppOutgrown == nil {
			continue
		}
		if outgrown, err := service.AppOutgrown(ctx, appID, userID); err != nil || outgrown {
			return id, account.AppAccess{}, err == nil, err
		}
	}
	return id, access, true, nil
}

// appPicturesOutside is what the service that installs apps says of the
// pictures one shows from outside (Service.AppPictures).
func appPicturesOutside(ctx context.Context, person account.Identity, addresses []string) (string, error) {
	for _, service := range servicesOn() {
		if service.AppPictures != nil {
			return service.AppPictures(ctx, person, addresses)
		}
	}
	return "The app isn't installed.", nil
}

// keptPersonAppConnection is that connection as they let it, whatever holds it back.
func keptPersonAppConnection(ctx context.Context, app core.App, appID, userID string) (id string, access account.AppAccess, found bool, err error) {
	granted := ""
	err = app.DB().NewQuery(`SELECT [[id]], [[oauth_scope]] FROM {{leafen_mcp_connections}}
		WHERE [[owner_id]] = {:owner} AND [[app_install_id]] = {:app} AND [[revoked_at]] = 0 ORDER BY [[created]] DESC LIMIT 1`).
		Bind(dbx.Params{"owner": userID, "app": appID}).WithContext(ctx).Row(&id, &granted)
	if errors.Is(err, sql.ErrNoRows) || !strings.HasPrefix(appID, personAppPrefix) {
		return "", account.AppAccess{}, false, nil
	}
	return id, account.ReadAppAccess(granted), err == nil, err
}

// everyPersonApp is what each person who may act now let an app do, as
// keptPersonAppConnection reads one's.
func everyPersonApp(ctx context.Context, app core.App, appID string) (map[string]account.AppAccess, error) {
	kept := []struct {
		OwnerID string `db:"owner_id"`
		Granted string `db:"oauth_scope"`
	}{}
	if !strings.HasPrefix(appID, personAppPrefix) {
		return nil, nil
	}
	err := app.DB().NewQuery(`SELECT [[connection]].[[owner_id]], [[connection]].[[oauth_scope]] FROM {{leafen_mcp_connections}} [[connection]]
		WHERE [[connection]].[[app_install_id]] = {:app} AND [[connection]].[[revoked_at]] = 0 AND ` + accountMayActSQL("[[connection]].[[owner_id]]") + `
		ORDER BY [[connection]].[[created]]`).Bind(dbx.Params{"app": appID}).WithContext(ctx).All(&kept)
	everyone := make(map[string]account.AppAccess, len(kept))
	for _, each := range kept {
		everyone[each.OwnerID] = account.ReadAppAccess(each.Granted)
	}
	return everyone, err
}

// personAppKey is the key an app's requests go under: the connection as a
// key of its person's is read (findUserKeyByID). Someone who is in no
// workspace has the services beside the pages all the same — they were
// invited to the messenger, say —, so an app goes there as them.
func personAppKey(app core.App, id, userID string) (userKeyAuthority, bool, error) {
	key, held, err := findUserKeyByID(app, id)
	if err != nil || held {
		return key, held, err
	}
	if workspaces, err := userKeyPersonWorkspaces(app, userID); err != nil || len(workspaces) > 0 {
		return key, false, err
	}
	if active, err := accountMayAct(app, userID); err != nil || !active {
		return key, false, err
	}
	if ruled, err := credentialHeldBySignInRule(app, userID); err != nil || ruled {
		return key, false, err
	}
	return userKeyAuthority{ConnectionID: id, OwnerID: userID, WorkspaceIDs: []string{}, AllWorkspaces: true}, true, nil
}

// personAppWorkspaces are the workspaces an app reaches the pages of as a
// person: those their agent reaches whose organizations take keys now.
func personAppWorkspaces(ctx context.Context, app core.App, appID, userID string) ([]account.AppWorkspace, error) {
	reached := []account.AppWorkspace{}
	id, access, found, err := personAppConnection(ctx, app, appID, userID)
	if err != nil || !found || access[account.AppPages] == "" {
		return reached, err
	}
	key, held, err := personAppKey(app, id, userID)
	if err != nil || !held {
		return reached, err
	}
	key.AppInstallID = appID
	madeAt, endsAt, err := userKeyLife(app, key)
	if err != nil {
		return reached, err
	}
	taking, _, err := organizationKeyTaking(app, key.WorkspaceIDs, madeAt, endsAt)
	if err != nil {
		return reached, err
	}
	rows, err := loadPersonAppWorkspaceRows(ctx, app, id, userID)
	for _, row := range rows {
		if slices.Contains(taking, row.ID) {
			reached = append(reached, account.AppWorkspace{ID: row.ID, Name: row.Name, Member: row.Member})
		}
	}
	return reached, err
}

// personAppWorkspaceRow is a workspace a person's app connection reaches,
// and whether they are one of its own people there (account.AppWorkspace).
type personAppWorkspaceRow struct {
	ID     string `db:"id"`
	Name   string `db:"name"`
	Member bool   `db:"member"`
}

// loadPersonAppWorkspaceRows reads the workspaces a connection reaches, by
// name and then ID, as loadConnectionWorkspaceRows does, each with the
// person's standing in it in the same read, however many there are. The
// standing is the members list's: a workspace not being deleted, in an
// organization they are active in, that they own or are a member of — an
// owner beside its named one, or one not limited to some pages.
func loadPersonAppWorkspaceRows(ctx context.Context, app core.App, connectionID, userID string) ([]personAppWorkspaceRow, error) {
	rows := []personAppWorkspaceRow{}
	err := app.DB().NewQuery(`SELECT [[workspace]].[[id]], [[workspace]].[[name]],
		([[workspace]].[[deletion_job_id]] = ''
		AND EXISTS (SELECT 1 FROM {{leafen_organization_memberships}} [[organization_membership]]
			WHERE [[organization_membership]].[[organization]] = [[workspace]].[[organization]]
			AND [[organization_membership]].[[user]] = {:person} AND [[organization_membership]].[[status]] = {:active})
		AND (` + workspacePermissionOwnerSQL(app, "[[workspace]]") + ` = {:person}
			OR EXISTS (SELECT 1 FROM {{leafen_workspace_memberships}} [[membership]]
				WHERE [[membership]].[[workspace_id]] = [[workspace]].[[id]] AND [[membership]].[[user_id]] = {:person}
				AND [[membership]].[[role]] = 'member'
				AND (` + workspaceOwnerMemberSQL("[[workspace]].[[id]]", "{:person}") + `
					OR NOT ` + workspaceRestrictedMemberSQL("[[workspace]].[[id]]", "{:person}") + `)))) AS [[member]]
		FROM {{` + mcpConnectionWorkspacesTable + `}} [[scope]]
		JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]] = [[scope]].[[workspace_id]]
		WHERE [[scope]].[[connection_id]] = {:connection} ORDER BY [[workspace]].[[name]], [[workspace]].[[id]]`).
		Bind(dbx.Params{"connection": connectionID, "person": userID, "active": organizationMemberStatusActive}).
		WithContext(ctx).All(&rows)
	return rows, err
}

// personAppScope is the grade an app's requests to a service have: one let
// to change it arranges things there too, as its person does, but not a
// workspace's settings and members (userKeyScopeAdmin).
func personAppScope(may account.AppMay) userKeyScope {
	switch may {
	case account.AppReads:
		return userKeyScopeRead
	case account.AppChanges:
		return userKeyScopeStructure
	}
	return userKeyScopeClosed
}

// personAppHighest is the highest grade of what an app may do, its connection's.
func personAppHighest(access account.AppAccess) userKeyScope {
	highest := userKeyScopeClosed
	for _, may := range access {
		highest = max(highest, personAppScope(may))
	}
	return highest
}

// keepPersonApp holds what everyone let an app do to what asked names, and
// ends it for those who let it nothing of that.
func keepPersonApp(ctx context.Context, app core.App, appID string, asked account.AppAccess) error {
	if !strings.HasPrefix(appID, personAppPrefix) {
		return errors.New("name the app")
	}
	return app.RunInTransaction(func(tx core.App) error {
		kept := []struct {
			ID      string `db:"id"`
			OwnerID string `db:"owner_id"`
			Granted string `db:"oauth_scope"`
		}{}
		if err := tx.DB().NewQuery(`SELECT [[id]], [[owner_id]], [[oauth_scope]] FROM {{leafen_mcp_connections}}
			WHERE [[app_install_id]] = {:app} AND [[revoked_at]] = 0`).Bind(dbx.Params{"app": appID}).WithContext(ctx).All(&kept); err != nil {
			return err
		}
		for _, each := range kept {
			within := account.ReadAppAccess(each.Granted).Within(asked)
			if within.String() == each.Granted {
				continue
			}
			if len(within) == 0 {
				if err := endPersonApp(ctx, tx, appID, each.OwnerID); err != nil {
					return err
				}
				continue
			}
			if _, err := tx.DB().Update(mcpConnectionsTable, dbx.Params{"oauth_scope": within.String(),
				"access_scope": userKeyScopeNames[personAppHighest(within)]}, dbx.HashExp{"id": each.ID}).Execute(); err != nil {
				return err
			}
		}
		return nil
	})
}

// allowPersonApp keeps what a person lets an app do as them, in place of
// what they let it before.
func allowPersonApp(ctx context.Context, app core.App, by account.App, userID string, access account.AppAccess) error {
	for service, may := range access {
		if service == "" || strings.ContainsAny(service, " :") || personAppScope(may) == userKeyScopeClosed {
			return fmt.Errorf("an app can't be let do %q in %q", may, service)
		}
	}
	highest := personAppHighest(access)
	if !strings.HasPrefix(by.ID, personAppPrefix) || by.Name == "" || highest == userKeyScopeClosed {
		return errors.New("name the app and what it may do")
	}
	return app.RunInTransaction(func(tx core.App) error {
		workspaces, err := userKeyPersonWorkspaces(tx, userID)
		if err != nil {
			return err
		}
		id, _, found, err := keptPersonAppConnection(ctx, tx, by.ID, userID)
		if err != nil {
			return err
		}
		kept := dbx.Params{"client_name": by.Name, "access_scope": userKeyScopeNames[highest], "oauth_scope": access.String()}
		if found {
			_, err := tx.DB().Update(mcpConnectionsTable, kept, dbx.HashExp{"id": id}).Execute()
			return err
		}
		now := time.Now().UnixMilli()
		kept["id"], kept["owner_id"], kept["created"], kept["app_install_id"] = security.RandomString(15), userID, now, by.ID
		// Reached only through the server's own calls: no key of it is ever handed out.
		kept["oauth_client_id"], kept["token_hash"] = by.ID, mcpTokenHash(security.RandomString(48))
		kept["all_workspaces"] = 1
		if _, err := tx.DB().Insert(mcpConnectionsTable, kept).Execute(); err != nil {
			return err
		}
		id = kept["id"].(string)
		for _, workspaceID := range workspaces {
			if _, err := tx.DB().Insert(mcpConnectionWorkspacesTable, dbx.Params{
				"connection_id": id, "workspace_id": workspaceID, "created": now}).Execute(); err != nil {
				return err
			}
		}
		// Kept in their organizations' audit logs, as an agent they connect is.
		return recordConnectionAddedAudit(tx, workspaces, userID, id, connectionAddedKindApp, by.Name, now)
	})
}

// endPersonApp takes back what a person let an app do, or what everyone did
// with userID "".
func endPersonApp(ctx context.Context, app core.App, appID, userID string) error {
	if !strings.HasPrefix(appID, personAppPrefix) {
		return errors.New("name the app")
	}
	_, err := endConnections(app, `[[app_install_id]] = {:app} AND ({:owner} = '' OR [[owner_id]] = {:owner})`, dbx.Params{"app": appID, "owner": userID},
		connectionsEnding{At: time.Now().UnixMilli()})
	return err
}
