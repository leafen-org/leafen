package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
	"leafen.org/leafen/internal/account"
)

// A service reads a person's sign-ins and ends their sessions
// (account.Checks.SignIns, Sessions, EndSessions, SessionLimits) from what
// the server's own pages read: the sign-in log (auth_audit.go), kept grouped
// by where each person signed in from (sign_in_places_schema.go), and the
// sessions (auth_sessions.go). Who may read and end them is decided here
// alone — signInsAsker for whoever asks, mayEndSessions for ending another
// person's —, by the rules the server's own pages go by: a key reaches a
// person's sign-ins at the admin grade only and reads them without their
// addresses (user_key_response_secrets.go), an app reaches none, and only the
// person, the server's administrator — the owner's by the owner alone
// (administrator_account_role.go) — or an administrator of the SSO
// connection that manages the person, as its managed-users page signs them
// out (sso_connection_reach.go), ends them.

// signInsAsker says whether the one asking asks by a key, or refuses one
// who reads and ends no one's sign-ins: an installed app, a program signed in
// by an app password, a key below the admin grade, an account that may no
// longer act.
func signInsAsker(app core.App, by account.Identity) (key bool, err error) {
	if by.UserID == "" || by.App.ID != "" || by.PasswordID != "" || by.Key() && by.Grade != account.GradeAdmin {
		return false, account.ErrSignInsNotAllowed
	}
	may, err := accountMayAct(app, by.UserID)
	if err != nil {
		return false, err
	}
	if !may {
		return false, account.ErrSignInsNotAllowed
	}
	return by.Key(), nil
}

// sessionsEnder is who ends a person's sessions other than the person: the
// server's administrator, or an administrator of the SSO connection
// (Connection) that manages them.
type sessionsEnder struct {
	Administrator bool
	Connection    string
}

// mayEndSessions says as whom by ends userID's sessions, or refuses them:
// the one rule of who ends a person's sign-ins — the person themself; the
// server's administrator, and the server owner's only the owner; or an
// administrator of the SSO connection that manages the person, by the rule
// its managed-users page signs them out by: none it keeps out of its reach
// (ssoConnectionReaching).
func mayEndSessions(app core.App, byID, userID string) (sessionsEnder, error) {
	if byID == userID {
		return sessionsEnder{}, nil
	}
	administrator, err := isAdministrator(app, byID)
	if err != nil {
		return sessionsEnder{}, err
	}
	if !administrator {
		connectionID, err := ssoConnectionReaching(app, byID, userID)
		if errors.Is(err, errSSOManagedPersonNotFound) || errors.Is(err, errSSOManagedPersonProtected) {
			return sessionsEnder{}, account.ErrSignInsNotAllowed
		}
		if err != nil {
			return sessionsEnder{}, err
		}
		return sessionsEnder{Connection: connectionID}, nil
	}
	if err := refuseServerOwnerAccount(app, byID, userID); errors.Is(err, errAdministratorAccountServerOwner) {
		return sessionsEnder{}, account.ErrSignInsNotAllowed
	} else if err != nil {
		return sessionsEnder{}, err
	}
	return sessionsEnder{Administrator: true}, nil
}

// signInClient is what a sign-in was made with, by how it signed in, its
// user agent and whether it came from Leafen's app's window
// (sign_in_app_window.go).
func signInClient(method, userAgent string, appWindow bool) account.Client {
	if method == authAuditMethodAppPassword {
		return account.ClientApp
	}
	switch userAgentSystem(userAgent) {
	case "iPhone", "iPad":
		return account.ClientIOS
	case "Android":
		return account.ClientAndroid
	}
	if appWindow {
		return account.ClientDesktop
	}
	return account.ClientBrowser
}

// signInPlace is a sign-in's device, user agent, address and country as
// the one asking reads them: a key reads the device alone.
func signInPlace(key bool, userAgent, ip string, appWindow bool) (device, agent, address, country string) {
	device = signInDevice(userAgent, appWindow)
	if key {
		return device, "", "", ""
	}
	// A container's gateway: the person's address was hidden (container_gateway_address.go).
	if clientAddressHidden(ip) {
		ip = ""
	}
	return device, userAgent, ip, deviceCountry(ip)
}

// serviceSignIns are the sign-ins that went through of the people named,
// one a person, program and address, newest last first
// (account.Checks.SignIns): the Mac app's window and Safari, with the same
// user agent at one address, are two programs.
func serviceSignIns(app core.App, by account.Identity, userIDs []string, before time.Time, limit int) ([]account.SignIn, error) {
	key, err := signInsAsker(app, by)
	if err != nil {
		return nil, err
	}
	if len(userIDs) == 0 {
		return []account.SignIn{}, nil
	}
	people, err := json.Marshal(userIDs)
	if err != nil {
		return nil, err
	}
	bound := int64(math.MaxInt64)
	if !before.IsZero() {
		bound = before.UnixNano()
	}
	if limit < 1 || limit > account.MostSignIns {
		limit = account.MostSignIns
	}
	rows := []struct {
		OwnerID   string `db:"owner_id"`
		UserAgent string `db:"user_agent"`
		IP        string `db:"ip"`
		Through   string `db:"through"`
		AppWindow bool   `db:"app_window"`
		First     int64  `db:"first_at"`
		Last      int64  `db:"last_at"`
		Count     int    `db:"sign_ins"`
	}{}
	// The log's lines, kept grouped so as they are written
	// (sign_in_places_schema.go). An app password's sign-ins are told from a
	// browser's at the same address with the same program by through alone.
	if err := app.DB().NewQuery(`
		SELECT [[owner_id]], [[user_agent]], [[ip]], [[through]], [[app_window]], [[first_at]], [[last_at]], [[sign_ins]]
		FROM {{leafen_sign_in_places}}
		WHERE [[owner_id]] IN (SELECT [[value]] FROM json_each({:people})) AND [[last_at]] < {:before}
		ORDER BY [[last_at]] DESC, [[owner_id]], [[user_agent]], [[ip]], [[through]], [[app_window]]
		LIMIT {:limit}
	`).Bind(dbx.Params{"people": string(people), "before": bound, "limit": limit}).All(&rows); err != nil {
		return nil, err
	}
	signIns := make([]account.SignIn, 0, len(rows))
	for _, row := range rows {
		signIn := account.SignIn{
			UserID: row.OwnerID, Count: row.Count, Client: signInClient(row.Through, row.UserAgent, row.AppWindow),
			First: time.Unix(0, row.First).UTC(), Last: time.Unix(0, row.Last).UTC(),
		}
		signIn.Device, signIn.UserAgent, signIn.IP, signIn.Country = signInPlace(key, row.UserAgent, row.IP, row.AppWindow)
		signIns = append(signIns, signIn)
	}
	return signIns, nil
}

// openAuthSessionsOf are a person's open sessions, most lately used first,
// as the server's devices lists read them, and those of them that came from
// Leafen's app's window, by ID.
func openAuthSessionsOf(app core.App, ownerID string) ([]storedAuthSession, map[string]bool, error) {
	rows := []struct {
		storedAuthSession
		AppWindow bool `db:"app_window"`
	}{}
	err := app.DB().NewQuery(`
		SELECT [[id]], [[owner_id]], [[user_agent]], [[ip]], [[expires_at]],
			[[revoked_at]], [[created_at]], ` + authSessionLastUsedSQL + ` AS [[last_used_at]], [[sign_in_method]], [[proved_at]], [[app_window]]
		FROM {{leafen_auth_sessions}}
		WHERE [[owner_id]] = {:ownerId} AND [[revoked_at]] = 0 AND [[expires_at]] > {:now}
		ORDER BY ` + authSessionLastUsedSQL + ` DESC, [[id]] DESC
	`).Bind(dbx.Params{"ownerId": ownerID, "now": time.Now().UTC().UnixMilli()}).All(&rows)
	sessions := make([]storedAuthSession, 0, len(rows))
	appWindows := map[string]bool{}
	for _, row := range rows {
		sessions = append(sessions, row.storedAuthSession)
		appWindows[row.ID] = row.AppWindow
	}
	sortAuthSessionsByUse(sessions)
	return sessions, appWindows, err
}

// sessionName is what the one asking names a session by: its ID, or to a
// key the handle made for that key.
func sessionName(app core.App, by account.Identity, key bool, sessionID string) string {
	if key {
		return userKeySessionHandle(app, userKeyAuthority{ConnectionID: by.ConnectionID}, sessionID)
	}
	return sessionID
}

// serviceSessions are the sessions that keep a person signed in now
// (account.Checks.Sessions).
func serviceSessions(app core.App, by account.Identity, userID string) ([]account.Session, error) {
	key, err := signInsAsker(app, by)
	if err != nil {
		return nil, err
	}
	rows, appWindows, err := openAuthSessionsOf(app, userID)
	if err != nil {
		return nil, err
	}
	nothingHere, err := accountProvesNothingHere(app, userID)
	if err != nil {
		return nil, err
	}
	sessions := make([]account.Session, 0, len(rows))
	for _, row := range rows {
		session := account.Session{
			ID: sessionName(app, by, key, row.ID), Client: signInClient("", row.UserAgent, appWindows[row.ID]),
			Created: time.UnixMilli(row.CreatedAt).UTC(), LastUsed: time.UnixMilli(row.LastUsedAt).UTC(),
		}
		if proof := signInProofFrom(row.ProvedAt, row.SignInMethod, row.CreatedAt); nothingHere {
			session.Proved = session.Created
		} else if proof.At > 0 {
			session.Proved = time.UnixMilli(proof.At).UTC()
		}
		session.Device, session.UserAgent, session.IP, session.Country = signInPlace(key, row.UserAgent, row.IP, appWindows[row.ID])
		sessions = append(sessions, session)
	}
	return sessions, nil
}

// endServiceSessions ends a person's sessions as by asks, if by may
// (account.Checks.EndSessions): those named, or every one of a kind. An end
// of another's is kept in the server's audit log as one made on the server's
// page: the server's administrator's as their accounts page keeps it,
// "sessions-revoke" for all of them and "session-revoke" for each one ended
// otherwise; an SSO connection administrator's as the managed-users page
// keeps a sign-out, one line under the connection.
func endServiceSessions(app core.App, by account.Identity, userID string, named []string, kind account.SessionKind) error {
	key, err := signInsAsker(app, by)
	if err != nil {
		return err
	}
	if (len(named) > 0) == (kind != "") ||
		kind != "" && kind != account.SessionsAll && kind != account.SessionsMobile && kind != account.SessionsWeb {
		return account.ErrSessionKind
	}
	return app.RunInTransaction(func(txApp core.App) error {
		ender, err := mayEndSessions(txApp, by.UserID, userID)
		if err != nil {
			return err
		}
		state, err := loadAdministratorAccountState(txApp, userID)
		if errors.Is(err, sql.ErrNoRows) {
			return account.ErrNoSession
		} else if err != nil {
			return err
		}
		rows, appWindows, err := openAuthSessionsOf(txApp, userID)
		if err != nil {
			return err
		}
		ending := []string{}
		if len(named) > 0 {
			open := map[string]string{}
			for _, row := range rows {
				if name := sessionName(txApp, by, key, row.ID); name != "" {
					open[name] = row.ID
				}
			}
			for _, name := range named {
				id, found := open[name]
				if !found {
					return account.ErrNoSession
				}
				if !slices.Contains(ending, id) {
					ending = append(ending, id)
				}
			}
		} else {
			for _, row := range rows {
				client := signInClient("", row.UserAgent, appWindows[row.ID])
				mobile := client == account.ClientAndroid || client == account.ClientIOS
				if kind == account.SessionsAll || mobile == (kind == account.SessionsMobile) {
					ending = append(ending, row.ID)
				}
			}
		}
		now := time.Now().UTC().UnixMilli()
		if len(ending) > 0 {
			ids, err := json.Marshal(ending)
			if err != nil {
				return err
			}
			if _, err := endSignIns(txApp, `[[owner_id]] = {:owner} AND [[id]] IN (SELECT [[value]] FROM json_each({:ids}))`,
				dbx.Params{"owner": userID, "ids": string(ids)}); err != nil {
				return err
			}
		}
		through := serverAuditAgentOf(txApp, by)
		if ender.Connection != "" {
			return insertServerAuditDetails(txApp, by.UserID, "sso.managed_user.logout", ender.Connection, "user:"+userID,
				serverAuditDetails{Through: through}.kept())
		}
		if !ender.Administrator {
			return nil
		}
		actions := make([]string, len(ending))
		for at := range actions {
			actions[at] = "session-revoke"
		}
		if kind == account.SessionsAll {
			actions = []string{"sessions-revoke"}
		}
		for _, action := range actions {
			if err := keepAdministratorAccountAudit(txApp, administratorAccountAudit{ActorID: by.UserID, TargetID: userID, Action: action,
				From: state.Status, To: state.Status, Revision: state.Revision, RequestID: "service-" + security.RandomString(24), At: now,
				Through: through}); err != nil {
				return err
			}
		}
		return nil
	})
}

// serviceSessionLimits are how long a person's sign-ins last
// (account.Checks.SessionLimits): a browser's while used
// (auth_session_renewal.go), a device's until it is ended, none past what the
// sign-in connection managing them asks.
func serviceSessionLimits(app core.App, userID string) (account.SessionLimits, error) {
	user, err := app.FindRecordById("users", userID)
	if err != nil {
		return account.SessionLimits{}, err
	}
	rules, err := loadManagedUserRules(app, user)
	if err != nil {
		return account.SessionLimits{}, err
	}
	limits := account.SessionLimits{Browser: authSessionIdleLifetime}
	if rules.Managed && rules.SessionHours > 0 {
		limits.Most = time.Duration(rules.SessionHours) * time.Hour
	}
	return limits, nil
}
