package app

import (
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The second way a connection's company groups fill, where its directory
// sends none over SCIM: what each person's sign-in says their groups are, the
// groups claim of an OpenID Connect provider. A sign-in speaks of its own
// person alone, so it puts them on the groups it names and takes them off the
// connection's other claimed groups, and leaves everyone else on them. What
// it says is true of that moment: each place it gives lasts as long as the
// connection's administrators chose, and a person who doesn't sign in again
// by then is off the list (companyGroupMemberNowSQL).
//
// A claim names a group by its name or by an ID — the group is found again by
// that value, so its administrators may call it something people read. It
// makes and changes only groups of its own source. A group made by hand is
// never touched, whatever its name: the claim's group of that name isn't
// made, and the connection says so (noteDirectoryProblem).
//
// Where the connection's directory is on over SCIM, it alone says who is in
// what and a sign-in's claim is passed over. The groups each way filled stay
// where they are as the other takes over, and one of the same name or ID goes
// on as the same group, so what was shared with it stays shared: SCIM takes a
// claimed group it sends (enterprise_scim_operations.go in the organization
// module), and a claim, once SCIM is off, a group the directory had sent. The
// claimed groups the directory doesn't send empty as their places run out.

// ssoGroupsClaimGroupsMost is how many groups one sign-in may name, after the
// prefix: more than that is taken for a claim of something else.
const ssoGroupsClaimGroupsMost = 1000

// ssoGroupsClaimSettings is how a connection takes its sign-ins' groups.
type ssoGroupsClaimSettings struct {
	ConnectionID string `db:"connection_id"`
	Enabled      int    `db:"enabled"`
	Claim        string `db:"claim"`
	Prefix       string `db:"prefix"`
	ValidDays    int    `db:"valid_days"`
	Revision     int    `db:"revision"`
	// SCIM is whether the connection's directory is on, which passes the
	// claim over.
	SCIM int `db:"scim"`
}

func (settings ssoGroupsClaimSettings) inUse() bool {
	return settings.Enabled == 1 && settings.SCIM == 0
}

// until is when a place a sign-in gives now runs out.
func (settings ssoGroupsClaimSettings) until(now time.Time) int64 {
	return now.UTC().Add(time.Duration(settings.ValidDays) * 24 * time.Hour).UnixMilli()
}

// readSSOGroupsClaimSettings is a connection's settings for the claim: off,
// with the usual name and the usual time, where none were saved.
func readSSOGroupsClaimSettings(app core.App, connectionID string) (ssoGroupsClaimSettings, error) {
	settings := ssoGroupsClaimSettings{}
	err := app.DB().NewQuery(`SELECT [[connection]].[[id]] AS [[connection_id]], COALESCE([[saved]].[[enabled]], 0) AS [[enabled]],
			COALESCE([[saved]].[[claim]], 'groups') AS [[claim]], COALESCE([[saved]].[[prefix]], '') AS [[prefix]],
			COALESCE([[saved]].[[valid_days]], {:days}) AS [[valid_days]], COALESCE([[saved]].[[revision]], 0) AS [[revision]],
			EXISTS (SELECT 1 FROM {{leafen_scim_settings}} [[scim]]
				WHERE [[scim]].[[connection_id]] = [[connection]].[[id]] AND [[scim]].[[enabled]] = 1) AS [[scim]]
		FROM {{leafen_sso_connections}} [[connection]]
		LEFT JOIN {{leafen_sso_groups_claims}} [[saved]] ON [[saved]].[[connection_id]] = [[connection]].[[id]]
		WHERE [[connection]].[[id]] = {:connection}`).
		Bind(dbx.Params{"connection": connectionID, "days": ssoGroupsClaimValidDaysDefault}).One(&settings)
	return settings, err
}

// applyConnectionGroupsClaim puts the person who just signed in through a
// connection on the company groups their provider's claims say, and takes
// them off the connection's other claimed groups. It is part of the sign-in's
// own write: it reads and writes the database alone, a row or so for each
// group named. A connection that takes no claim, or whose directory is on,
// is left as it is. A claim that can't be read changes nothing, and why is
// kept for the connection's administrators; it never fails the sign-in.
func applyConnectionGroupsClaim(app core.App, connectionID, userID string, claims authProviderClaims, now time.Time) error {
	// No claims at all is a login whose claims weren't kept (a person who
	// first chose an account): it says nothing, and nothing is amiss.
	if connectionID == "" || userID == "" || len(claims.Raw) == 0 {
		return nil
	}
	settings, err := readSSOGroupsClaimSettings(app, connectionID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil || !settings.inUse() {
		return err
	}
	said := settings.readLogin(claims)
	at := now.UTC().UnixMilli()
	return app.RunInTransaction(func(txApp core.App) error {
		if err := noteDirectoryReceived(txApp, connectionID, ssoDirectorySourceClaim, at); err != nil {
			return err
		}
		for _, problem := range said.Problems {
			if err := noteDirectoryProblem(txApp, connectionID, ssoDirectorySourceClaim, problem, at); err != nil {
				return err
			}
		}
		if !said.Said {
			return nil
		}
		return placeClaimedGroups(txApp, settings, userID, said.Groups, now)
	})
}

// takeLoginGroups applies a login's groups claim beside the login's own
// writes, undone alone should it fail: a company's people aren't kept out for
// the sake of their groups, which the next login brings up to date. What
// fails is logged. Only a write that can't be undone, the storage itself
// failing, fails the login with it.
func takeLoginGroups(app core.App, connectionID, userID string, claims authProviderClaims, now time.Time) error {
	failed := func(err error) {
		app.Logger().Warn("leafen: a login's groups weren't taken; the next login takes them", "connection", connectionID, "error", err)
	}
	if app.TxInfo() == nil {
		if err := applyConnectionGroupsClaim(app, connectionID, userID, claims, now); err != nil {
			failed(err)
		}
		return nil
	}
	run := func(statement string) error {
		_, err := app.DB().NewQuery(statement).Execute()
		return err
	}
	if err := run(`SAVEPOINT leafen_login_groups`); err != nil {
		return err
	}
	if err := applyConnectionGroupsClaim(app, connectionID, userID, claims, now); err != nil {
		if undone := run(`ROLLBACK TO leafen_login_groups`); undone != nil {
			return errors.Join(err, undone)
		}
		failed(err)
	}
	return run(`RELEASE leafen_login_groups`)
}

// loginGroupsTold is what a trial of the connection's login says of the
// groups it would give, nothing changed: the claim read, the groups it named
// and why it couldn't be taken. The claim is "" where the connection takes none.
func loginGroupsTold(app core.App, connectionID string, claims authProviderClaims) (claim string, groups []string, problem string, err error) {
	settings, err := readSSOGroupsClaimSettings(app, connectionID)
	if err != nil || !settings.inUse() {
		return "", nil, "", err
	}
	said := settings.readLogin(claims)
	if len(said.Problems) > 0 {
		problem = said.Problems[0].Code
	}
	return settings.Claim, said.Groups, problem, nil
}

// groupsClaimSaid is what a sign-in's claims say of the person's groups. Said
// is false where they say nothing that can be taken as an answer: the person
// stays where they are until their places run out, never taken for someone in
// no group.
type groupsClaimSaid struct {
	Groups   []string
	Said     bool
	Problems []ssoDirectoryProblem
}

// readLogin is read of a login's claims, which says why the provider's
// userinfo couldn't be had where that is why the groups aren't there.
func (settings ssoGroupsClaimSettings) readLogin(claims authProviderClaims) groupsClaimSaid {
	said := settings.read(claims.Raw)
	if claims.Userinfo != nil && len(said.Problems) > 0 && said.Problems[0].Code == ssoProblemClaimMissing {
		said.Problems = []ssoDirectoryProblem{{Code: claims.Userinfo.code, Operation: settings.Claim, Detail: claims.Userinfo.detail}}
	}
	return said
}

// read takes the groups out of a sign-in's claims: a list of names or IDs, or
// one alone as text, those that start with the prefix. A provider that leaves
// the claim out of a person in too many groups says so beside it — Microsoft
// Entra ID by _claim_names, a link to where to ask, or hasgroups — and that is
// no answer either.
func (settings ssoGroupsClaimSettings) read(claims map[string]any) groupsClaimSaid {
	problem := func(code, detail string) groupsClaimSaid {
		return groupsClaimSaid{Problems: []ssoDirectoryProblem{{Code: code, Operation: settings.Claim, Detail: detail}}}
	}
	value, present := claims[settings.Claim]
	if !present {
		if elsewhere, _ := claims["_claim_names"].(map[string]any); elsewhere[settings.Claim] != nil || elsewhere["groups"] != nil {
			return problem(ssoProblemClaimOverage, "")
		}
		if many := claims["hasgroups"]; many == true || many == "true" {
			return problem(ssoProblemClaimOverage, "")
		}
		return problem(ssoProblemClaimMissing, "")
	}
	values := []any{}
	switch given := value.(type) {
	case nil:
	case string:
		values = append(values, given)
	case []any:
		values = given
	case []string:
		for _, each := range given {
			values = append(values, each)
		}
	default:
		return problem(ssoProblemClaimUnreadable, "")
	}
	said := groupsClaimSaid{Groups: []string{}, Said: true}
	unreadable := 0
	for _, each := range values {
		name, ok := each.(string)
		name = strings.TrimSpace(name)
		switch {
		case !ok, utf8.RuneCountInString(name) > ssoGroupsClaimNameRunes:
			unreadable++
		case name == "", !strings.HasPrefix(name, settings.Prefix), slices.Contains(said.Groups, name):
		default:
			said.Groups = append(said.Groups, name)
		}
	}
	if len(said.Groups) > ssoGroupsClaimGroupsMost {
		return problem(ssoProblemClaimOverage, "")
	}
	if unreadable > 0 {
		said.Problems = append(said.Problems, problem(ssoProblemClaimUnreadable, "").Problems...)
		// Nothing in it could be read: not an answer of no groups.
		said.Said = len(said.Groups) > 0
	}
	return said
}

// claimedGroup is a company group a sign-in names.
type claimedGroup struct {
	ID         string `db:"id"`
	Source     string `db:"source"`
	Name       string `db:"display_name"`
	ExternalID string `db:"external_id"`
	Generation int    `db:"active_generation"`
	// Busy is whether the directory's last change of it is still going on.
	Busy int `db:"busy"`
}
