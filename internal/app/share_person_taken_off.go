package app

import (
	"encoding/json"
	"maps"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Whoever takes someone off a page, a database shared on its own or a
// workspace means the person, not one of the names it has them by. A page
// can hold a share with their account beside an invitation still waiting at
// an address of theirs the server hasn't proven (share_one_per_person.go):
// taken off by their account alone, they had the page again by opening the
// link they were sent, with whatever that invitation gave. So what is taken
// from a person takes the invitations waiting at the addresses their account
// holds along, proven or only said, and a role lowered is lowered in them
// too. An address an account only says is its own may be someone else's: that
// one's invitation goes with it, as the line taken away named the address,
// and they are invited again, while nobody taken off keeps a way in.
//
// It goes as far as what is taken: the same page, the same database, the
// same workspace. An invitation to another page, or to another address, stays;
// so does one the person leaves behind by leaving by themselves, whose
// invitation is the page's managers' to withdraw. Taking the waiting
// invitation itself away takes nothing else: it names no one yet.

// addressHeldSQL is the condition that an address expression is one an
// account in the people expression (a list or a parameter) holds, proven or
// not. The account's addresses are kept lowered and trimmed.
func addressHeldSQL(addressExpression, peopleExpression string) string {
	return addressExpression + ` IN (SELECT +[[said_address]].[[email]] FROM {{leafen_account_emails}} [[said_address]]
		WHERE [[said_address]].[[user_id]] IN (` + peopleExpression + `))`
}

// sharesOfAccountSQL lists the shares of a table with the account bound as
// userParameter, or with an address of theirs: every one the account holds,
// or, for a person taking their own away, those that open the share to them
// now. Each is found by its own index, not by reading a workspace's shares.
func sharesOfAccountSQL(holder shareHolder, userParameter string, byThemselves bool) string {
	address := addressHeldSQL(`lower(trim([[theirs]].[[principal_id]]))`, `{:`+userParameter+`}`)
	if byThemselves {
		address = accountShareEmailSQL("[[theirs]]", userParameter)
	}
	return `SELECT [[id]] FROM {{` + holder.table + `}} WHERE [[principal_type]]='user' AND [[principal_id]]={:` + userParameter + `}
		UNION ALL SELECT [[theirs]].[[id]] FROM {{` + holder.table + `}} [[theirs]] WHERE [[theirs]].[[principal_type]]='email' AND ` + address
}

// shareRankSQL ranks a share's role as shareRoleRank does.
func shareRankSQL(share string) string {
	return pageShareRoleRankSQL(share + `.[[role]]`)
}

// settlePersonShares has every other share held with the person the share
// just changed names give no more than role: taken away with it (role ""),
// or lowered to it. One no one is known by yet names no person, and leaves
// the rest as they are. Whoever took their own share away (actorID) keeps
// the invitations waiting at an address of theirs.
func settlePersonShares(
	app core.App, holder shareHolder, workspaceID, heldID, actorID, principalType, principalID, role string, now time.Time,
) error {
	person, err := sharedPerson(app, workspaceID, principalType, principalID)
	if err != nil || person == "" {
		return err
	}
	change, wider := `DELETE FROM {{`+holder.table+`}}`, ""
	if role != "" {
		change = `UPDATE {{` + holder.table + `}} SET [[role]]={:role}, [[updated_at]]=MAX([[created_at]],{:now})`
		wider = ` AND ` + shareRankSQL("[[share]]") + `>{:rank}`
	}
	theirs := `SELECT [[share]].[[id]] FROM {{` + holder.table + `}} [[share]]
		WHERE [[share]].[[` + holder.column + `]]={:held}` + holder.own("[[share]]") + `
			AND NOT ([[share]].[[principal_type]]={:type} AND [[share]].[[principal_id]]={:principal})
			AND [[share]].[[id]] IN (` + sharesOfAccountSQL(holder, "person", person == actorID) + `)`
	params := dbx.Params{
		"held": heldID, "type": principalType, "principal": principalID, "person": person,
		"role": role, "rank": shareRoleRank(role), "now": now.UnixMilli(),
	}
	if _, err = app.DB().NewQuery(change + ` WHERE [[id]] IN (` + theirs + wider + `)`).Bind(params).Execute(); err != nil || role == "" {
		return err
	}
	return settlePersonPageMaking(app, holder, theirs, params)
}

// takeSharesFromAccount takes an account's shares away in the workspaces the
// scope names — a condition on workspace_id, its parameters among params
// with the account's, "account" —, its pages' and their databases'.
func takeSharesFromAccount(app core.App, scope string, params dbx.Params, byThemselves bool) error {
	for _, holder := range []shareHolder{pageShareHolder, databaseShareHolder} {
		if _, err := app.DB().NewQuery(`DELETE FROM {{` + holder.table + `}} WHERE ` + scope + `
			AND [[id]] IN (` + sharesOfAccountSQL(holder, "account", byThemselves) + `)`).Bind(params).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// withdrawInvitationsOfTaken ends the invitations waiting, at an address
// people hold, to the workspaces the scope names (takeSharesFromAccount)
// that another took them out of: the link of one made them a member again.
func withdrawInvitationsOfTaken(app core.App, scope string, params dbx.Params, userIDs []string, now int64) error {
	taken, err := json.Marshal(userIDs)
	if err != nil {
		return err
	}
	bound := dbx.Params{"taken": string(taken), "takenAt": now}
	maps.Copy(bound, params)
	workspaces := []string{}
	if err := app.DB().NewQuery(`UPDATE {{leafen_workspace_invitations}} SET [[status]] = 'cancelled', [[updated_at]] = {:takenAt}
		WHERE ` + scope + ` AND [[status]] = 'pending' AND ` + addressHeldSQL("[[email]]", "SELECT [[value]] FROM json_each({:taken})") + `
		RETURNING [[workspace_id]]`).Bind(bound).Column(&workspaces); err != nil || len(workspaces) == 0 {
		return err
	}
	// Those behind its mail in line move up, and it leaves the open People lists.
	notifyNotificationEmailRunnerAfterCommit(app)
	for _, workspaceID := range workspaces {
		noteWorkspaceInvitationsChangedAfterCommit(app, workspaceID)
	}
	return nil
}

// joinPersonShares makes one share of those a page, or a database, has with
// one person by their account and by an address that has come to name them
// there, proven or taken with its invitation's link: listed twice, one taken
// away left the other open.
func joinPersonShares(app core.App, userID string, now time.Time) error {
	for _, holder := range []shareHolder{pageShareHolder, databaseShareHolder} {
		twice := []struct {
			Held string `db:"held"`
			ID   string `db:"id"`
		}{}
		if err := app.DB().NewQuery(`
			SELECT [[share]].[[` + holder.column + `]] AS [[held]], [[share]].[[id]] AS [[id]] FROM {{` + holder.table + `}} [[share]]
			WHERE [[share]].[[principal_type]]='email' AND ` + accountShareEmailSQL("[[share]]", "userId") + holder.own("[[share]]") + `
				AND EXISTS (SELECT 1 FROM {{` + holder.table + `}} [[named]] WHERE [[named]].[[` + holder.column + `]]=[[share]].[[` + holder.column + `]]
					AND [[named]].[[principal_type]]='user' AND [[named]].[[principal_id]]={:userId}` + holder.own("[[named]]") + `)
			ORDER BY [[share]].[[created_at]], [[share]].[[id]]
		`).Bind(dbx.Params{"userId": userID}).All(&twice); err != nil {
			return err
		}
		for _, share := range twice {
			if err := giveShareToAccount(app, holder, share.Held, share.ID, userID, now); err != nil {
				return err
			}
		}
	}
	return nil
}

// giveShareToAccount makes a share with an address the account's own, the
// same share under their account, so its invitation's link opens the page
// again (pageShareTakenBy). One the account has already goes into it, the
// wider of the two roles staying.
func giveShareToAccount(app core.App, holder shareHolder, heldID, shareID, userID string, now time.Time) error {
	params := dbx.Params{"held": heldID, "id": shareID, "user": userID, "now": now.UnixMilli()}
	held := []struct {
		Role       string `db:"role"`
		MakesPages bool   `db:"makes_pages"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[share]].[[role]], [[share]].[[makes_pages]] FROM {{` + holder.table + `}} [[share]]
		WHERE [[share]].[[id]]={:id} OR ([[share]].[[` + holder.column + `]]={:held}
			AND [[share]].[[principal_type]]='user' AND [[share]].[[principal_id]]={:user})
		ORDER BY ` + shareRankSQL("[[share]]") + ` DESC`).Bind(params).All(&held); err != nil || len(held) == 0 {
		return err
	}
	makes := false
	for _, share := range held {
		makes = makes || share.MakesPages
	}
	params["role"], params["makesPages"] = held[0].Role, makes && sharePageMakingRole(held[0].Role)
	for _, statement := range []string{
		`DELETE FROM {{` + holder.table + `}} WHERE [[` + holder.column + `]]={:held} AND [[id]]!={:id}
			AND [[principal_type]]='user' AND [[principal_id]]={:user}`,
		`UPDATE {{` + holder.table + `}} SET [[principal_type]]='user', [[principal_id]]={:user}, [[role]]={:role},
			[[makes_pages]]={:makesPages}, [[updated_at]]=MAX([[created_at]],{:now}) WHERE [[id]]={:id}`,
	} {
		if _, err := app.DB().NewQuery(statement).Bind(params).Execute(); err != nil {
			return err
		}
	}
	return nil
}
