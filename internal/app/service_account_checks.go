package app

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bugreport"
)

// accountIdentity is the person the checks before a handler found for a
// request, as a service reads them.
func accountIdentity(event *core.RequestEvent) (account.Identity, bool) {
	user, ok := authenticatedUser(event)
	if !ok {
		return account.Identity{}, false
	}
	identity := account.Identity{UserID: user.Id, Name: user.GetString("name"), Email: visibleAccountEmail(user.Email())}
	if key, keyed := userKeyOf(event); keyed {
		identity.ConnectionID, identity.Grade = key.ConnectionID, serviceKeyGrade(key)
		if key.personApp() {
			identity.App = account.App{ID: key.AppInstallID, Name: key.Name}
		}
	} else {
		identity.SessionID = currentBrowserSessionID(event)
	}
	return identity, true
}

// accountChecks hands a service the server's own checks about a person, and
// the address its answers name the server by (publicServerOrigin), the
// documents' own.
func accountChecks(app core.App) account.Checks {
	return account.Checks{
		MayAct: func(_ context.Context, userID string) (bool, error) { return accountMayAct(app, userID) },
		SecondFactor: func(_ context.Context, userID string) (bool, error) {
			return appEntryAllowed(app, userID, appEntryRule{SecondFactor: true})
		},
		SignInWays: func(ctx context.Context, userIDs []string) (map[string]account.SignInWay, error) {
			return serviceSignInWays(ctx, app, userIDs)
		},
		Administrator: func(_ context.Context, userID string) (bool, error) { return isAdministrator(app, userID) },
		StillUsed: func(ctx context.Context, by account.Identity, userID string) (account.StillUsed, error) {
			return serviceStillUsed(ctx, app, by, userID)
		},
		AccountByEmail: func(ctx context.Context, email string) (string, bool, error) {
			return accountNamedByEmail(ctx, app, email)
		},
		Accounts: func(ctx context.Context, wanted account.AccountsWanted) ([]account.Account, error) {
			return serviceAccounts(ctx, app, wanted)
		},
		AccountsVersion: func(ctx context.Context) (string, error) { return serviceAccountsVersion(ctx, app) },
		InviteAddress: func(ctx context.Context, invitation account.AddressInvitation) (string, error) {
			return inviteServiceAddress(ctx, app, invitation, time.Now())
		},
		OnlyHere: func() bool { return reachedOnlyHere(app) },
		Memory: func() int64 {
			limit, _ := serverMemoryLimit()
			return limit
		},
		WorkHeld:     func() bool { return serverWorkHeld(app) },
		MadeAt:       serverProgramMadeAt(),
		DataHistory:  func(context.Context) (account.DataHistory, error) { return serviceDataHistory(app) },
		PublicOrigin: publicServerOrigin, OutwardOrigin: outwardServerOrigin,
		HandOnOrigin: handOnOrigin,
		KnownOrigin: func(request *http.Request, elsewhere bool) string {
			return knownServerOrigin(app, request, elsewhere)
		},
		RootNameHeld: func(name string) bool { return rootNameHeld(app, name) },
		FrameOrigins: framingOrigins,
		Language: func(ctx context.Context, userID string) (string, error) {
			return accountLanguageCodeIn(ctx, app, userID)
		},
		Languages: func(ctx context.Context, userIDs []string) (map[string]string, error) {
			return serviceLanguages(ctx, app, userIDs)
		},
		LanguageAsked: func(request *http.Request) string {
			return languageCodeFor(app, "", "", requestLanguageCode(request))
		},
		CardLanguage: func(request *http.Request) string { return serviceCardLanguage(app, request) },
		EmailNotices: func(_ context.Context, userID string) (bool, bool, error) {
			settings, err := loadNotificationSettings(app, userID)
			return settings.EmailActivity, settings.EmailAlways, err
		},
		Clock:      func(_ context.Context, userID string) *time.Location { return personLocation(app, userID) },
		DateFormat: func(_ context.Context, userID string) string { return loadAccountDateFormat(app, userID) },
		SessionAlive: func(_ context.Context, identity account.Identity) (bool, error) {
			return serviceSignInAlive(app, identity)
		},
		MaySendOutside: func(_ context.Context, identity account.Identity) (bool, error) {
			return signInMaySendOutside(app, identity)
		},
		GivenNow: func(_ context.Context, kind string, ids []string) ([]account.OutsidePlace, error) {
			return linksGivingNow(app, kind, ids)
		},
		AskedOutside: func(ctx context.Context, identity account.Identity, service, place string) (bool, error) {
			return signInAskedOutside(ctx, app, identity, service, place)
		},
		SignIns: func(_ context.Context, by account.Identity, userIDs []string, before time.Time, limit int) ([]account.SignIn, error) {
			return serviceSignIns(app, by, userIDs, before, limit)
		},
		SignInDays: func(_ context.Context, by account.Identity, userIDs []string, zone *time.Location, before time.Time, limit int) ([]account.SignIn, error) {
			return serviceSignInDays(app, by, userIDs, zone, before, limit)
		},
		Sessions: func(_ context.Context, by account.Identity, userID string) ([]account.Session, error) {
			return serviceSessions(app, by, userID)
		},
		EndSessions: func(_ context.Context, by account.Identity, userID string, sessionIDs []string, kind account.SessionKind) error {
			return endServiceSessions(app, by, userID, sessionIDs, kind)
		},
		SessionLimits: func(_ context.Context, userID string) (account.SessionLimits, error) {
			return serviceSessionLimits(app, userID)
		},
		SignInPosture: func(_ context.Context, by account.Identity, userIDs []string) (account.SignInPosture, error) {
			return serviceSignInPosture(app, by, userIDs, time.Now())
		},
		TakeReauth: func(request *http.Request, action string) error { return takeReauth(app, request, action) },
		TakeReauthToOpen: func(request *http.Request, action string) error {
			return takeReauthToOpen(app, request, action)
		},
		Apps:          personApps(app),
		AppTables:     platformAppTables(app),
		CompanyGroups: func(ctx context.Context) ([]account.CompanyGroup, error) { return serviceCompanyGroups(ctx, app) },
		CompanyGroupsAmong: func(ctx context.Context, people []string) ([]account.CompanyGroup, error) {
			return serviceCompanyGroupsAmong(ctx, app, people)
		},
		InCompanyGroups: func(ctx context.Context, userID string) ([]string, error) {
			return serviceInCompanyGroups(ctx, app, userID)
		},
		TellAdministrators: func(ctx context.Context, notice account.AppNotice) error {
			return tellServiceAdministrators(ctx, app, notice)
		},
		TellPeople: func(ctx context.Context, userIDs []string, notice account.AppNotice) error {
			return tellServicePeople(ctx, app, userIDs, notice)
		},
		TellAdded: func(ctx context.Context, userIDs []string, notice account.AddedNotice) error {
			return tellServiceAdded(ctx, app, userIDs, notice)
		},
		Seal: func(value string) (string, error) {
			return encryptAdministratorSetting(app, cipherServiceSecret, value)
		},
		Unseal:  func(sealed string) (string, error) { return decryptAdministratorSetting(app, sealed) },
		Returns: serviceSignInReturns(app),
		ServerName: func(_ context.Context, language string) (string, bool, error) {
			return serviceServerName(app, language)
		},
		RenameServer: func(ctx context.Context, name string) error { return renameServerForService(ctx, app, name) },
		AppsThroughServer: func(context.Context) (bool, error) {
			settings, err := loadAppPlatformSettings(app)
			return settings.StrictNetwork, err
		},
		DiskRoom: func() (int64, bool) { return dataDiskRoom(app) },
		NoteAdministered: func(ctx context.Context, line account.Administered) error {
			return noteServiceAdministered(ctx, app, line)
		},
		ServiceStanding: serviceStanding,
		TurnOnService:   func(ctx context.Context, name, by string) error { return turnOnServiceFor(ctx, app, name, by) },
		AppsDiskLow:     (&appsDisk{app: app, low: map[*dataDiskWatch]bool{}}).lowNow,
		MayLeave: func(ctx context.Context, userID string, what account.Leaving) (bool, error) {
			return serviceMayLeave(ctx, app, userID, what)
		},
		AppPictures:   appPicturesOutside,
		PublicCaller:  requestPublicCaller,
		AddressHidden: clientAddressHidden,
		Revocations:   func(context.Context) (account.AppRevocations, error) { return serviceAppRevocations(app) },
		CatalogPackage: func(ctx context.Context, catalogID, appID string) (account.CatalogPackage, error) {
			return serviceCatalogPackage(ctx, app, catalogID, appID, true)
		},
		CatalogListed: func(ctx context.Context, catalogID, appID string) (account.CatalogPackage, error) {
			return serviceCatalogPackage(ctx, app, catalogID, appID, false)
		},
		GitHubPackage: func(ctx context.Context, address, kind string) (account.GitHubPackage, error) {
			return serviceGitHubPackage(ctx, app, address, kind)
		},
		ReadsAsLeafen: readsAsLeafen,
		VersionChange: serviceVersionChange,
		NeedsLeafen:   needsLeafen,
		BugReport: func(ctx context.Context, userID, address string, input json.RawMessage) (json.RawMessage, error) {
			var asked bugreport.Input
			if err := json.Unmarshal(input, &asked); err != nil {
				return nil, err
			}
			return json.Marshal(draftBugReport(ctx, app, bugReportBy{userID: userID, address: address}, asked))
		},
	}
}
