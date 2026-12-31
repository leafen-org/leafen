package app

import (
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
)

// The platform's apps (internal/platform) have places of their own in the
// pages as page plugins have (account.AppTables): in each organization an
// account named as the app, its workspace, its tables and the changes it
// hears of there. The page plugins' own code makes and keeps them — the
// workspace and its people (app_platform_workspace.go), the tables from
// their setup files and a later version's catching up (app_platform_data*.go),
// what an event waits for (app_platform_event_rows.go), the app's account
// asking the pages' API — under an install of the app's own that no page
// plugin's id takes: "platform:" and the id its maker gave it. Such an app
// has no install row of a page plugin's: what one says of a plugin — who
// its organization granted it, its stopping, its package — the platform
// keeps and says through the window instead.

// platformAppInstallPrefix starts the install a platform app's places are
// kept under.
const platformAppInstallPrefix = "platform:"

// platformAppInstallID is the install an app's places are kept under, by
// the app's id ("app:com.example.leave"), false for an id that names none.
func platformAppInstallID(appID string) (string, bool) {
	id, named := strings.CutPrefix(appID, personAppPrefix)
	if !named || !appIDPattern.MatchString(id) {
		return "", false
	}
	return platformAppInstallPrefix + id, true
}

// platformAppOfInstall is the app's id an install of a platform app's
// places names, false for a page plugin's install.
func platformAppOfInstall(installID string) (string, bool) {
	id, platform := strings.CutPrefix(installID, platformAppInstallPrefix)
	return personAppPrefix + id, platform && id != ""
}

// platformAppTableFolder holds a platform app's tables' templates as its
// data files.
const platformAppTableFolder = "tables/"

// platformAppTemplates are the templates of the tables apps declared, by the
// digest of the tables (the install's package) and the data file's name,
// while the server runs: a later Ensure brings those of each version made.
var platformAppTemplates sync.Map

// appDataSetupFile is a setup file of a package: a page plugin's stored
// file, or a platform app's table's template.
func appDataSetupFile(app core.App, packageHash, file string) ([]byte, error) {
	if templates, found := platformAppTemplates.Load(packageHash); found {
		if raw, declared := templates.(map[string][]byte)[file]; declared {
			return raw, nil
		}
		return nil, fmt.Errorf("the app's tables have no %s", file)
	}
	return loadAppPackageFile(app, packageHash, file)
}

// platformAppPlace is an app's tables as a page plugin's install and
// manifest carry its data, for the page plugins' code to make and keep:
// each table's template is a data file of its own, and the tables' digest
// the package, so a version that declares other tables catches up.
func platformAppPlace(ref account.AppRef, tables []account.AppTable) (storedAppInstall, appManifest, map[string][]byte, bool) {
	installID, named := platformAppInstallID(ref.ID)
	manifest := appManifest{ID: ref.ID, Name: ref.Name}
	files := map[string][]byte{}
	digest := sha256.New()
	for _, table := range tables {
		file := platformAppTableFolder + table.Key + ".json"
		manifest.Data = append(manifest.Data, appManifestData{Key: table.Key, File: file, Locked: table.Locked, Hidden: table.Hidden,
			PerPerson: table.PerPerson})
		files[file] = table.Template
		fmt.Fprintf(digest, "%s\x00%t\x00%t\x00%d\x00%s\x00", table.Key, table.Locked, table.Hidden, len(table.Template), table.Template)
		// Marked only where it is, so the tables of an app that keeps none per person stay the package they were.
		if table.PerPerson {
			digest.Write([]byte("person\x00"))
		}
	}
	install := storedAppInstall{ID: installID, AppID: ref.ID, PackageHash: "tables:" + hex.EncodeToString(digest.Sum(nil)), Status: "active"}
	return install, manifest, files, named
}

// platformAppProblems are what is wrong with the tables and rules an app
// declares, as a page plugin's data and events are checked.
func platformAppProblems(tables []account.AppTable, rules []account.AppEventRule) []string {
	problems := []string{}
	add := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }
	_, manifest, files, _ := platformAppPlace(account.AppRef{}, tables)
	declared := map[string]bool{}
	for _, table := range tables {
		if !appKeyPattern.MatchString(table.Key) {
			add("table %q isn't a valid key", table.Key)
		} else if declared[table.Key] {
			add("table %q appears twice", table.Key)
		}
		declared[table.Key] = true
	}
	if len(problems) == 0 {
		problems = append(problems, appDataProblems(manifest, files)...)
	}
	named := map[string]bool{}
	for _, rule := range rules {
		if !appKeyPattern.MatchString(rule.Key) {
			add("event %q isn't a valid key", rule.Key)
		} else if named[rule.Key] {
			add("event %q appears twice", rule.Key)
		}
		named[rule.Key] = true
		// One for the databases its people name is of no table of the app's (platform_app_follows.go).
		if rule.PerPerson {
			continue
		}
		if rule.Table != "" && !declared[rule.Table] {
			add("event %q table %q names none of the app's tables", rule.Key, rule.Table)
		}
		appEventProblems(platformAppEventRule(rule), "table", add)
	}
	return problems
}

// platformAppEventRule is a rule as a page plugin's event declares it.
func platformAppEventRule(rule account.AppEventRule) appManifestEvent {
	event := appManifestEvent{Key: rule.Key, Types: rule.Types, DataSource: rule.Table, Properties: rule.Properties}
	for _, condition := range rule.Where {
		event.Where = append(event.Where, appEventCondition{Property: condition.Property, Equals: condition.Equals,
			NotEquals: condition.NotEquals, Empty: condition.Empty})
	}
	return event
}

// platformAppDataOwner is a platform app's place in an organization as a
// page plugin's install and manifest carry it for its data's map
// (readAppDataMapRoute): what each step made and where — with the people
// who edit, where they only view or the app's own — read from the root
// page it was made under: a page's parent, or for a database's block the
// page it is on or, for one made as a page of its own, that page's parent;
// and what was made as each person's own.
func platformAppDataOwner(app core.App, installID, tenancy string) (storedAppInstall, appManifest, error) {
	appID, _ := platformAppOfInstall(installID)
	install, manifest := storedAppInstall{ID: installID, AppID: appID, Status: "active"}, appManifest{ID: appID}
	rows, err := loadAppDataRows(app, installID, tenancy)
	if err != nil {
		return install, manifest, err
	}
	roots := map[string]string{}
	for _, row := range rows {
		if place, isRoot := strings.CutPrefix(row.Key, "root-"); isRoot {
			roots[row.Page] = place
		}
	}
	for _, row := range rows {
		if strings.HasPrefix(row.Key, "root-") || strings.HasPrefix(row.Key, "teamspace-") || row.Page == "" {
			continue
		}
		var parent, host, hostParent string
		if _, err := queryRow(app.DB().NewQuery(`SELECT COALESCE((SELECT [[parent_id]] FROM {{leafen_pages}} WHERE [[id]] = {:id}), ''),
			COALESCE((SELECT [[page_id]] FROM {{leafen_blocks}} WHERE [[id]] = {:id}), ''),
			COALESCE((SELECT [[host]].[[parent_id]] FROM {{leafen_blocks}} [[block]] JOIN {{leafen_pages}} [[host]] ON [[host]].[[id]] = [[block]].[[page_id]]
				WHERE [[block]].[[id]] = {:id}), '')`).Bind(dbx.Params{"id": row.Page}), &parent, &host, &hostParent); err != nil {
			return install, manifest, err
		}
		place := cmp.Or(roots[parent], roots[host], roots[hostParent])
		manifest.Data = append(manifest.Data, appManifestData{Key: row.Key, Locked: place == appDataPlaceView, Hidden: place == appDataPlaceHidden})
	}
	// What was made as someone's own is each person's (platform_app_person_tables.go).
	own, err := platformAppPersonKeys(app, installID, tenancy)
	for _, key := range own {
		manifest.Data = append(manifest.Data, appManifestData{Key: key, PerPerson: true})
	}
	return install, manifest, err
}

// platformAppEnding marks a place whose workspace is being deleted for good
// with its app (endPlatformApp): nothing is made there again.
const platformAppEnding = "ending"

var (
	errPlatformAppEnding         = errors.New("the app's place in this organization is being deleted")
	errPlatformAppNoOrganization = errors.New("no such organization")
)

// ensurePlatformAppSpace makes an app's place in an organization, or brings
// it up to the tables declared, and lets in those of members who are the
// organization's own people, as a page plugin's first opening there does
// (prepareAppForPerson): the workspace and its account, its members, its
// tables, the account's connection, the members' teamspaces and their own
// tables.
func ensurePlatformAppSpace(ctx context.Context, app core.App, ref account.AppRef, organizationID string, tables []account.AppTable,
	members []string) (account.AppSpace, error) {
	space := account.AppSpace{Tables: map[string]string{}}
	install, manifest, files, named := platformAppPlace(ref, tables)
	if !named || len(ref.Name) == 0 {
		return space, errors.New("name the app by its id and its names")
	}
	if problems := platformAppProblems(tables, nil); len(problems) > 0 {
		return space, fmt.Errorf("the app's tables don't check: %s", strings.Join(problems, "; "))
	}
	organizationID = strings.TrimSpace(organizationID)
	if organizationID == "" {
		return space, errPlatformAppNoOrganization
	}
	if _, err := app.FindRecordById(organizationsCollection, organizationID); errors.Is(err, sql.ErrNoRows) {
		return space, errPlatformAppNoOrganization
	} else if err != nil {
		return space, err
	}
	if err := ctx.Err(); err != nil {
		return space, err
	}
	platformAppTemplates.LoadOrStore(install.PackageHash, files)
	tenancy := "org:" + organizationID
	var state string
	if _, err := queryRow(app.DB().NewQuery(`SELECT [[setup_state]] FROM {{leafen_app_workspaces}} WHERE [[install_id]] = {:install} AND [[tenancy_key]] = {:tenancy}`).
		Bind(dbx.Params{"install": install.ID, "tenancy": tenancy}), &state); err != nil {
		return space, err
	} else if state == platformAppEnding {
		return space, errPlatformAppEnding
	}
	admitted := []string{}
	for _, userID := range members {
		if slices.Contains(admitted, userID) {
			continue
		}
		// Only the organization's own people: an app's workspace follows them.
		if ordinary, err := appPersonOrdinaryWorkspaces(app, userID, tenancy); err != nil {
			return space, err
		} else if len(ordinary) > 0 {
			admitted = append(admitted, userID)
		}
	}
	actorID := ""
	if len(admitted) > 0 {
		actorID = admitted[0]
	}
	workspace, err := ensureAppWorkspace(app, install, manifest, tenancy, actorID)
	if err != nil {
		return space, err
	}
	for _, userID := range admitted {
		if err := ensureAppWorkspaceMember(app, workspace, userID); err != nil {
			return space, err
		}
	}
	if err := runAppDataSetup(app, install, manifest, workspace); err != nil {
		return space, err
	}
	if _, err := appAccountConnection(app, install, manifest, workspace); err != nil {
		return space, err
	}
	if err := joinAppTeamspaces(app, workspace, admitted...); err != nil {
		app.Logger().Warn("leafen platform app teamspace join failed", "app", ref.ID, "error", err)
	}
	// Each one's own tables, for those who let the app use the pages: one
	// that couldn't be made is kept for the app's administrators and tried
	// again the next time, as a page plugin's are, and keeps neither the
	// place nor anyone else's from being made.
	makePlatformAppPersonTables(ctx, app, install, manifest, workspace, admitted)
	rows, err := loadAppDataRows(app, install.ID, tenancy)
	for _, row := range rows {
		if row.Source != "" && slices.ContainsFunc(tables, func(table account.AppTable) bool { return table.Key == row.Key }) {
			space.Tables[row.Key] = row.Source
		}
	}
	space.WorkspaceID = workspace.WorkspaceID
	return space, err
}

// keepPlatformAppMembers takes out of each of an app's places the people
// who may no longer use it, as syncAppWorkspaceMembers does for a page
// plugin's grants: those mayUse says no of, and those no longer among the
// organization's own people.
func keepPlatformAppMembers(ctx context.Context, app core.App, appID string, mayUse func(userID string) (bool, error)) error {
	installID, named := platformAppInstallID(appID)
	if !named || mayUse == nil {
		return errors.New("name the app and who may use it")
	}
	workspaces, err := loadAppWorkspaces(app, installID)
	if err != nil {
		return err
	}
	for _, workspace := range workspaces {
		members := []string{}
		if err := app.DB().NewQuery(`SELECT [[user_id]] FROM {{leafen_workspace_memberships}}
			WHERE [[workspace_id]] = {:workspace} AND [[user_id]] != {:account} ORDER BY [[user_id]]`).
			Bind(dbx.Params{"workspace": workspace.WorkspaceID, "account": workspace.AccountID}).WithContext(ctx).Column(&members); err != nil {
			return err
		}
		leaving := []string{}
		for _, userID := range members {
			may, err := mayUse(userID)
			if err != nil {
				return err
			}
			ordinary, err := appPersonOrdinaryWorkspaces(app, userID, workspace.TenancyKey)
			if err != nil {
				return err
			}
			if !may || len(ordinary) == 0 {
				leaving = append(leaving, userID)
			}
		}
		if err := leaveAppWorkspace(app, workspace, leaving); err != nil {
			return err
		}
	}
	return nil
}

// callAsPlatformApp asks the pages' API as an app's account in an
// organization, as a page plugin's worker asks it as its app
// (appHost.api): with the account's own connection, reaching the app's
// workspace there and nothing else — or as the person the request names
// (callAsPlatformAppPerson).
func callAsPlatformApp(ctx context.Context, app core.App, appID, organizationID string, request account.AppRequest) (account.AppAnswer, error) {
	installID, named := platformAppInstallID(appID)
	address, err := url.ParseRequestURI(request.Target)
	if !named || err != nil || address.Host != "" || !account.PlainPath(address) || !strings.HasPrefix(address.Path, apiRoot+"/") ||
		personAppPluginPaths.MatchString(strings.TrimPrefix(address.Path, apiRoot)) {
		return account.AppAnswer{}, account.ErrAppNoService
	}
	tenancy := "org:" + strings.TrimSpace(organizationID)
	place := struct {
		Workspace  string `db:"workspace_id"`
		Account    string `db:"account_id"`
		Connection string `db:"account_connection_id"`
		State      string `db:"setup_state"`
	}{}
	found, err := queryRow(app.DB().NewQuery(`SELECT [[workspace_id]], [[account_id]], [[account_connection_id]], [[setup_state]]
		FROM {{leafen_app_workspaces}} WHERE [[install_id]] = {:install} AND [[tenancy_key]] = {:tenancy}`).
		Bind(dbx.Params{"install": installID, "tenancy": tenancy}).WithContext(ctx), &place.Workspace, &place.Account, &place.Connection, &place.State)
	if err != nil {
		return account.AppAnswer{}, err
	}
	if !found || place.Connection == "" || place.State == platformAppEnding {
		return account.AppAnswer{}, account.ErrAppNoSpace
	}
	method := strings.ToUpper(request.Method)
	if method == "" {
		method = http.MethodGet
	}
	if request.Person != "" {
		return callAsPlatformAppPerson(ctx, app, appID, tenancy, place.Workspace, method, request)
	}
	key := userKeyAuthority{
		ConnectionID: place.Connection, OwnerID: place.Account, Scope: userKeyScopeStructure, WorkspaceIDs: []string{place.Workspace},
		Created: time.Now().UnixMilli(), AppInstallID: installID, TenancyKey: tenancy, AppAccount: true,
	}
	return servePersonAppRequest(ctx, app, key, Service{}, false, account.AppCall{
		App: account.App{ID: appID}, For: request.For, Method: method, Target: request.Target, Header: request.Header, Body: request.Body,
	})
}

// platformAppTables are the pages' side of the platform's apps' places.
func platformAppTables(app core.App) account.AppTables {
	return account.AppTables{
		Problems: platformAppProblems,
		Ensure: func(ctx context.Context, ref account.AppRef, organizationID string, tables []account.AppTable, members []string) (account.AppSpace, error) {
			return ensurePlatformAppSpace(ctx, app, ref, organizationID, tables, members)
		},
		Members: func(ctx context.Context, appID string, mayUse func(userID string) (bool, error)) error {
			return keepPlatformAppMembers(ctx, app, appID, mayUse)
		},
		Call: func(ctx context.Context, appID, organizationID string, request account.AppRequest) (account.AppAnswer, error) {
			return callAsPlatformApp(ctx, app, appID, organizationID, request)
		},
		Watch: watchPlatformApp,
		Follow: func(ctx context.Context, appID string, follows []account.AppFollow) error {
			return followPlatformApp(ctx, app, appID, follows)
		},
		Reads: func(ctx context.Context, appID, userID, source string) (bool, error) {
			return platformAppReads(ctx, app, appID, userID, source)
		},
		Organizations: func(ctx context.Context, appID, userID string) ([]account.AppOrganization, error) {
			return platformAppOrganizations(ctx, app, appID, userID)
		},
		Off: func(ctx context.Context, appID, organizationID string) (bool, error) {
			return platformAppOff(ctx, app, appID, organizationID)
		},
		End: func(ctx context.Context, appID string, keep bool) error {
			return endPlatformApp(ctx, app, appID, keep)
		},
	}
}
