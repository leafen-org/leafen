package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/account"
)

// The accounts only an administrator can say it of: nothing is kept of
// whether they came as the company's (account_belongings.go), and a page
// shared with them, no more, has them taken for someone from outside. A
// colleague made before the server kept it is one, and so may a guest be,
// so none is moved by itself: the administrators see them, those the
// server's records show the company let in apart from those they say nothing
// of, and choose for the ones they name. What they choose is kept as the
// rest is, with a line in the server's audit log for each.
//
// So are those an update left as the company's people though only the word of
// someone from outside made them that, with nothing to show whose they are
// (company_word_accounts.go): they are taken for the company's meanwhile. And
// so is someone who came to the server from outside and into a service by
// themselves, while it let in anyone with an account (cameAlone): its members
// are the company's people, and no one of the company said it of them.
//
// Someone a service's administrators made a guest there, or one of the
// company made one of an organization, isn't among them: that is a word on
// them.

// administratorAccountBelongingsMost is how many of each kind one answer
// names, and how many accounts one choice takes.
const administratorAccountBelongingsMost = 200

const accountAuditBelongingPrefix = "belongs-"

// accountUndecided puts an account an administrator chose for back among
// those to choose for.
const accountUndecided = "undecided"

// What the server's records show of how an account came
// (administratorAccountUnplaced.Came), the company's letting it in first.
const (
	accountCameByAdministrator = "administrator"
	accountCameByCompanyLogin  = "companyLogin"
	accountCameByWorkspace     = "workspaceInvitation"
	accountCameByAllowedDomain = "allowedDomain"
	accountCameByTeamspaceLink = "teamspaceLink"
	accountCameBySignUp        = "signUp"
	accountCameByProvider      = "provider"
	// accountCameAlone is someone from outside who came into the messenger by themselves.
	accountCameAlone = "messengerAlone"
)

// accountUnplaced is an account with nothing kept of whether it is the
// company's, in an organization as its guest, or one held as the company's
// until an administrator says.
type accountUnplaced struct {
	Email           string `db:"email"`
	Name            string `db:"name"`
	Avatar          string `db:"avatar"`
	Status          string `db:"status"`
	CreatedAt       string `db:"created_at"`
	ByAdministrator bool   `db:"by_administrator"`
	MadeBy          string `db:"made_by"`
	ByCompanyLogin  bool   `db:"by_company_login"`
	FirstLogin      string `db:"first_login"`
	Held            bool   `db:"held"`
	// Outside is one shown to have come from outside, whom no one chose for:
	// to be chosen for only where they came into a service by themselves (Alone).
	Outside bool `db:"outside"`
	Alone   bool `db:"-"`
	accountBelonging
}

// meanwhile says the account is taken for the company's until an administrator says.
func (unplaced accountUnplaced) meanwhile() bool { return unplaced.Held || unplaced.Alone }

// came is what the records show of how the account came, and whether the
// company let it in by them. One that came as a workspace's member and is a
// member of none now was taken out of it, or left: that says no more of whose
// it is than nothing does.
func (unplaced accountUnplaced) came() (how string, recorded bool) {
	switch {
	case unplaced.Alone:
		return accountCameAlone, false
	case unplaced.ByAdministrator:
		return accountCameByAdministrator, true
	case unplaced.ByCompanyLogin:
		return accountCameByCompanyLogin, true
	case unplaced.JoinKind == accountJoinWorkspaceEmail || unplaced.JoinKind == accountJoinWorkspaceName || unplaced.JoinKind == accountJoinWorkspaceLink:
		return accountCameByWorkspace, false
	case unplaced.JoinKind == accountJoinAllowedDomain:
		return accountCameByAllowedDomain, false
	case unplaced.JoinKind == accountJoinTeamspaceLink:
		return accountCameByTeamspaceLink, false
	case unplaced.FirstLogin == authAuditMethodPasswordSignup:
		return accountCameBySignUp, false
	case unplaced.FirstLogin == authAuditMethodOAuthSignin || unplaced.FirstLogin == authAuditMethodSAMLSignin:
		return accountCameByProvider, false
	}
	return "", false
}

// accountsUnplaced are the accounts to choose for, by address: those who are
// guests now, and would be none were they kept as the company's, and those
// held, who would be guests were they kept as from outside. known is
// false while a service can't say how the accounts stand in it.
func accountsUnplaced(ctx context.Context, app core.App) (unplaced []accountUnplaced, known bool, err error) {
	return accountsUnplacedBy(ctx, app, askServiceStandings)
}

// accountsUnplacedBy is accountsUnplaced by what standings says the services
// say, for the command line, which has none of them open.
func accountsUnplacedBy(ctx context.Context, app core.App, standings askStandings) (unplaced []accountUnplaced, known bool, err error) {
	const id = "[[person]].[[id]]"
	const held = `EXISTS (SELECT 1 FROM {{` + accountBelongingsTable + `}} [[held_word]] WHERE [[held_word]].[[user_id]] = ` + id + ` AND [[held_word]].[[why]] = '` + accountBelongsHeld + `')`
	// One kept as from outside, or that a service's own invitation made, whom no administrator chose for.
	const outside = `(EXISTS (SELECT 1 FROM {{` + accountBelongingsTable + `}} [[outside_word]] WHERE [[outside_word]].[[user_id]] = ` + id + `
				AND [[outside_word]].[[belongs]] = '` + accountFromOutside + `' AND [[outside_word]].[[why]] <> '` + accountBelongsChosen + `')
			OR ` + invitedToServiceSQL + ` AND NOT EXISTS (SELECT 1 FROM {{` + accountBelongingsTable + `}} [[any_word]] WHERE [[any_word]].[[user_id]] = ` + id + `))`
	rows := []accountUnplaced{}
	if err := app.DB().NewQuery(`SELECT [[person]].[[email]], [[person]].[[name]], [[person]].[[profile_avatar]] AS [[avatar]],
			[[state]].[[status]], [[person]].[[created]] AS [[created_at]],
			` + madeByAdministratorSQL(id) + ` AS [[by_administrator]], ` + madeByCompanyLoginSQL(id) + ` AS [[by_company_login]],
			COALESCE((SELECT ` + accountNameSQL("maker") + ` FROM {{` + administratorAccountAuditTable + `}} [[made_line]] JOIN {{users}} [[maker]] ON [[maker]].[[id]] = [[made_line]].[[actor_id]]
				WHERE [[made_line]].[[target_user_id]] = ` + id + ` AND [[made_line]].[[action]] = 'create' LIMIT 1), '') AS [[made_by]],
			COALESCE((SELECT [[first]].[[method]] FROM {{leafen_auth_audit_events}} [[first]] WHERE [[first]].[[owner_id]] = ` + id + `
				AND [[first]].[[outcome]] = 'success' ORDER BY [[first]].[[occurred_at]], [[first]].[[id]] LIMIT 1), '') AS [[first_login]],
			` + held + ` AS [[held]], ` + outside + ` AS [[outside]], ` + accountBelongingColumns(id) + `
		FROM {{users}} [[person]]
		JOIN {{leafen_administrator_account_states}} [[state]] ON [[state]].[[user_id]] = ` + id + `
		WHERE [[state]].[[status]] IN ('` + administratorAccountStatusActive + `', '` + administratorAccountStatusDisabled + `')
			AND lower([[person]].[[email]]) NOT LIKE '%@` + integrationEmailHost + `'
			AND (` + held + ` OR ` + outside + ` OR ` + organizationGuestSQL(id) + `
			AND NOT EXISTS (SELECT 1 FROM {{` + accountBelongingsTable + `}} [[placed]] WHERE [[placed]].[[user_id]] = ` + id + `)
			AND NOT EXISTS (SELECT 1 FROM {{leafen_account_joins}} [[invited]] WHERE [[invited]].[[user_id]] = ` + id + `
				AND [[invited]].[[kind]] IN ('` + accountJoinPageEmail + `', '` + accountJoinPageLink + `', '` + accountJoinServiceEmail + `', '` + accountJoinServiceLink + `')))
		ORDER BY lower([[person]].[[email]]), ` + id).WithContext(ctx).All(&rows); err != nil {
		return nil, false, err
	}
	made, err := madeGuestsByCompany(ctx, app, standings)
	if err != nil {
		return nil, false, err
	}
	known = true
	for page := range slices.Chunk(rows, account.MostAccounts) {
		ids := make([]string, 0, len(page))
		for _, row := range page {
			ids = append(ids, row.ID)
		}
		said := standings(ctx, app, ids)
		for name := range said.silent {
			known = known && !ServiceOn(name)
		}
		// Of those from outside, only one who is a member of a service by themselves is to be chosen for.
		members := []string{}
		for _, row := range page {
			if row.Outside && said.members[row.ID] {
				members = append(members, row.ID)
			}
		}
		alone, aloneKnown := cameAlone(ctx, app, members)
		known = known && aloneKnown
		page = slices.DeleteFunc(page, func(row accountUnplaced) bool { return row.Outside && !alone[row.ID] })
		stand, placed := make([]accountBelonging, 0, len(page)), make([]accountBelonging, 0, len(page))
		for index, row := range page {
			// As each stands without the hold, and as it would were it the company's.
			one := row.accountBelonging
			if row.Held {
				one.Belongs = accountFromOutside
			}
			stand, page[index].Alone = append(stand, one), alone[row.ID]
			one.Belongs = accountOfCompany
			placed = append(placed, one)
		}
		guests, err := guestsAmong(ctx, app, stand, standings.but(alone))
		if err != nil {
			return nil, false, err
		}
		for index, row := range page {
			if guests[row.ID] && !placed[index].guest(false, said) && (row.meanwhile() || !made[row.ID]) {
				unplaced = append(unplaced, row)
			}
		}
	}
	return unplaced, known, nil
}

// outsidersMatter says whether anything on the server treats someone from
// outside another way: a service with people of its own, or an app.
func outsidersMatter(ctx context.Context) bool {
	return slices.ContainsFunc(servicesOn(), func(service Service) bool {
		return service.Standings.Of != nil || service.AppsInstalled != nil && len(service.AppsInstalled(ctx)) > 0
	})
}

// readAccountBelongings is what an administrator chooses by.
func readAccountBelongings(ctx context.Context, app core.App) (administratorAccountBelongings, error) {
	list := administratorAccountBelongings{Matters: outsidersMatter(ctx), Held: []administratorAccountUnplaced{}, Recorded: []administratorAccountUnplaced{}, Unrecorded: []administratorAccountUnplaced{}}
	unplaced, _, err := accountsUnplaced(ctx, app)
	if err != nil {
		return list, err
	}
	for _, one := range unplaced {
		how, recorded := one.came()
		shown := administratorAccountUnplaced{ID: one.ID, Email: visibleAccountEmail(one.Email), Name: one.Name, Avatar: one.Avatar, Status: one.Status,
			Came: how, MadeBy: one.MadeBy, CreatedAt: one.CreatedAt, GuestWorkspaces: []string{}}
		count, to := &list.UnrecordedCount, &list.Unrecorded
		if one.meanwhile() {
			count, to = &list.HeldCount, &list.Held
		} else if recorded {
			count, to = &list.RecordedCount, &list.Recorded
		}
		if *count++; len(*to) < administratorAccountBelongingsMost {
			*to = append(*to, shown)
		}
	}
	for _, shown := range [][]administratorAccountUnplaced{list.Held, list.Recorded, list.Unrecorded} {
		if err := addUnplacedWorkspaces(app, shown); err != nil {
			return list, err
		}
	}
	if len(unplaced) > 0 {
		list.Opens = openToCompany(ctx, app)
	}
	return list, nil
}

// addUnplacedWorkspaces names the workspaces whose pages each was let into.
func addUnplacedWorkspaces(app core.App, shown []administratorAccountUnplaced) error {
	accounts := make([]administratorManagedAccount, 0, len(shown))
	for _, one := range shown {
		accounts = append(accounts, administratorManagedAccount{ID: one.ID})
	}
	if err := addAdministratorAccountPlaces(app, accounts); err != nil {
		return err
	}
	for index, account := range accounts {
		for _, workspace := range account.GuestWorkspaces {
			shown[index].GuestWorkspaces = append(shown[index].GuestWorkspaces, workspace.Name)
		}
	}
	return nil
}

// openToCompany is how many of each service's things open to everyone of the
// company, and to no one from outside; a service that can't say is left out.
func openToCompany(ctx context.Context, app core.App) []administratorAccountOpens {
	opens := []administratorAccountOpens{}
	for _, service := range servicesOn() {
		if service.Standings.Opens == nil {
			continue
		}
		count, err := answerInTime(ctx, service.Standings.Opens)
		// dropped read: a count beside a choice; unread, it is left out
		if err != nil {
			app.Logger().Warn("leafen: how much of a service opens to everyone of the company couldn't be counted", "service", service.Name, "error", err)
			continue
		}
		opens = append(opens, administratorAccountOpens{Service: service.Name, Count: count})
	}
	return opens
}

var errAccountBelongingInput = errors.New("belongs is company, outside or undecided")

// chooseAccountBelongings keeps an administrator's word on accounts to choose
// for, or takes one of theirs back (accountUndecided), and answers those it
// changed. One it can't be said of — chosen for by its making, or not taken
// for someone from outside now — is left as it is. by is "" for the server's
// command line.
func chooseAccountBelongings(app core.App, ids []string, belongs, by string, unplaced []accountUnplaced) ([]string, error) {
	if belongs != accountOfCompany && belongs != accountFromOutside && belongs != accountUndecided {
		return nil, errAccountBelongingInput
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	chosen := []struct {
		ID      string `db:"user_id"`
		Belongs string `db:"belongs"`
		Held    bool   `db:"held"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[user_id]], [[belongs]], [[held]] FROM {{` + accountBelongingsTable + `}}
		WHERE [[why]] = '` + accountBelongsChosen + `' AND [[user_id]] IN (SELECT [[value]] FROM json_each({:ids}))`).
		Bind(dbx.Params{"ids": string(encoded)}).All(&chosen); err != nil {
		return nil, err
	}
	stands, held := map[string]string{}, map[string]bool{}
	for _, one := range unplaced {
		stands[one.ID] = accountUndecided
	}
	for _, one := range chosen {
		stands[one.ID], held[one.ID] = one.Belongs, one.Held
	}
	changed, now := []string{}, time.Now().UTC().UnixMilli()
	for _, id := range ids {
		if stood, known := stands[id]; !known || stood == belongs || slices.Contains(changed, id) {
			continue
		}
		statement := `INSERT INTO {{` + accountBelongingsTable + `}} ([[user_id]], [[belongs]], [[why]], [[by_id]], [[kept_at]])
			VALUES ({:id}, {:belongs}, '` + accountBelongsChosen + `', {:by}, {:now})
			ON CONFLICT ([[user_id]]) DO UPDATE SET [[belongs]] = excluded.[[belongs]], [[why]] = excluded.[[why]], [[by_id]] = excluded.[[by_id]], [[kept_at]] = excluded.[[kept_at]]`
		switch {
		case belongs == accountUndecided && held[id]:
			// Held again, as it was before the choice.
			statement = `UPDATE {{` + accountBelongingsTable + `}} SET [[belongs]] = '` + accountOfCompany + `', [[why]] = '` + accountBelongsHeld + `', [[by_id]] = '', [[kept_at]] = {:now}
				WHERE [[user_id]] = {:id} AND [[held]] = 1`
		case belongs == accountUndecided:
			// How it came is known still where it came from outside, and is kept again below.
			statement = `DELETE FROM {{` + accountBelongingsTable + `}} WHERE [[user_id]] = {:id} AND [[why]] = '` + accountBelongsChosen + `'`
		}
		if _, err := app.DB().NewQuery(statement).Bind(dbx.Params{"id": id, "belongs": belongs, "by": by, "now": now}).Execute(); err != nil {
			return nil, err
		}
		if belongs == accountUndecided && !held[id] {
			if err := keepAccountFromOutsideAgain(app, id); err != nil {
				return nil, err
			}
		}
		state, err := loadAdministratorAccountState(app, id)
		if err != nil {
			return nil, err
		}
		if err := recordAdministratorAccountAudit(app, by, id, accountAuditBelongingPrefix+belongs, state.Status, state.Status,
			state.Revision, accountAuditBelongingPrefix+core.GenerateDefaultRandomId(), now); err != nil {
			return nil, err
		}
		changed = append(changed, id)
	}
	return changed, nil
}

// keepAccountFromOutsideAgain keeps how an account came from outside as it was
// kept before an administrator chose for it, by the records of it: a page's
// invitation that made it, or one of someone from outside to a workspace. Of
// any other nothing was kept (keepBelongingsOfAccountsHere).
func keepAccountFromOutsideAgain(app core.App, userID string) error {
	came := struct {
		Kind        string `db:"kind"`
		WorkspaceID string `db:"workspace_id"`
		InviterID   string `db:"inviter_id"`
	}{}
	err := app.DB().NewQuery(`SELECT [[kind]], [[workspace_id]], [[inviter_id]] FROM {{leafen_account_joins}} WHERE [[user_id]] = {:user}`).
		Bind(dbx.Params{"user": userID}).One(&came)
	if errors.Is(err, sql.ErrNoRows) {
		shown := false
		if err := app.DB().NewQuery(`SELECT ` + madeAsPageGuestSQL + ` FROM {{users}} [[person]] WHERE [[person]].[[id]] = {:user}`).
			Bind(dbx.Params{"user": userID}).Row(&shown); err != nil || !shown {
			return err
		}
		return keepAccountBelonging(app, userID, accountFromOutside, accountBelongsByPageInvitation, "")
	}
	if err != nil {
		return err
	}
	join := accountJoin{Kind: came.Kind, WorkspaceID: came.WorkspaceID, InviterID: came.InviterID}
	if join.FromOutside, err = letInFromOutside(context.Background(), app, join, noServiceStandings); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	return keepInvitedAccountBelonging(app, userID, join)
}
