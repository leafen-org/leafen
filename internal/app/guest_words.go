package app

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Whom the company made a guest of an organization of its own
// (organization_settings_members.go): its word that their account is no one
// of the company's, whatever the account's making says and though they have a
// workspace of their own (accountBelonging.guest). It is taken back as they
// are made a member there again, and any other word of the company's that
// lets them in goes before it (service_account_letting_in.go).
//
// Anyone may start an organization, and what one of the company says in
// theirs is about that organization alone. So it is the company's word only
// where one of the server's administrators says it, or has the organization,
// or where the organization's own invitation made the account, which is then
// the company's by that organization and nothing else.

// accountAuditMadeGuest is the log's line of one whom an update took for
// someone from outside by such a word, said before it kept them.
const accountAuditMadeGuest = "belongs-made-guest"

// guestWordSQL is true of an account the company made a guest.
func guestWordSQL(user string) string {
	return `EXISTS (SELECT 1 FROM {{` + guestWordsTable + `}} [[guest_word]] WHERE [[guest_word]].[[user_id]] = ` + user + `)`
}

// keepGuestWord keeps that one of the company, by, made someone a guest of an
// organization, and says whether it is the company's word.
func keepGuestWord(app core.App, organizationID, userID, by string, at int64) (bool, error) {
	kept, err := app.DB().NewQuery(`INSERT INTO {{` + guestWordsTable + `}} ([[user_id]], [[organization_id]], [[by_id]], [[kept_at]])
		SELECT {:user}, {:organization}, {:by}, {:at}
		WHERE EXISTS (SELECT 1 FROM {{leafen_administrators}} [[admin]]
				WHERE [[admin]].[[user_id]] = {:by} OR [[admin]].[[user_id]] = (SELECT [[place]].[[owner]] FROM {{leafen_organizations}} [[place]] WHERE [[place]].[[id]] = {:organization}))
			OR EXISTS (SELECT 1 FROM {{leafen_account_joins}} [[came]] JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]] = [[came]].[[workspace_id]]
				WHERE [[came]].[[user_id]] = {:user} AND [[workspace]].[[organization]] = {:organization})
		ON CONFLICT ([[user_id]], [[organization_id]]) DO UPDATE SET [[by_id]] = excluded.[[by_id]], [[kept_at]] = excluded.[[kept_at]]`).
		Bind(dbx.Params{"user": userID, "organization": organizationID, "by": by, "at": at}).Execute()
	if err != nil {
		return false, err
	}
	rows, err := kept.RowsAffected()
	return rows > 0, err
}

// madeGuestHere is the last the organizations' logs say of one who is a guest
// of an organization now: who made them one of its guests, or its member.
type madeGuestHere struct {
	OrganizationID string `db:"organization_id"`
	UserID         string `db:"user_id"`
	By             string `db:"actor_id"`
	At             int64  `db:"created"`
	Guest          bool   `db:"guest"`
}

// keepGuestWordsHere is the update's word on the accounts here, by the
// organizations' logs. The server's log has a line of each it takes for
// someone from outside. One made a guest where that was no word of the
// company's lost by it that they are the company's: how they came says it
// among the accounts to choose for, of which the administrators are told once
// more (account_belongings_choices.go).
func keepGuestWordsHere(app core.App) error {
	ctx, now := context.Background(), time.Now().UTC().UnixMilli()
	// Whom one of the company let into a workspace they passed on stays the
	// company's as they are none any more: until now it was kept only of one
	// that passed from someone else than who started it.
	if err := passOnCompanysHere(ctx, app, now); err != nil {
		return err
	}
	lines, last := []madeGuestHere{}, map[[2]string]madeGuestHere{}
	if err := app.DB().NewQuery(`SELECT [[line]].* FROM (
			SELECT [[organization_id]], json_extract([[metadata_json]], '$.userId') AS [[user_id]], [[actor_id]], [[created]], [[id]],
				json_extract([[metadata_json]], '$.to') = '` + organizationRoleGuest + `' AS [[guest]]
				FROM {{leafen_organization_audit_events}} WHERE [[action]] = 'organization_settings.member_role' AND json_extract([[metadata_json]], '$.to') <> ''
			UNION ALL SELECT [[organization_id]], [[subject_id]], [[actor_id]], [[created]], [[id]], 0
				FROM {{leafen_organization_audit_events}} WHERE [[action]] = 'organization_member.guest_promote') [[line]]
		JOIN {{leafen_organization_memberships}} [[here]] ON [[here]].[[organization]] = [[line]].[[organization_id]] AND [[here]].[[user]] = [[line]].[[user_id]]
			AND [[here]].[[role]] = '` + organizationRoleGuest + `'
		ORDER BY [[line]].[[created]], [[line]].[[id]]`).All(&lines); err != nil {
		return err
	}
	for _, line := range lines {
		last[[2]string{line.OrganizationID, line.UserID}] = line
	}
	lines = slices.DeleteFunc(lines, func(line madeGuestHere) bool {
		return !line.Guest || line.By == "" || line.At <= 0 || last[[2]string{line.OrganizationID, line.UserID}] != line
	})
	if len(lines) == 0 {
		return nil
	}
	people, by := []string{}, []string{}
	for _, line := range lines {
		people, by = append(people, line.UserID), append(by, line.By)
	}
	slices.Sort(people)
	slices.Sort(by)
	people = slices.Compact(people)
	services, err := serviceInvitedStandings(app)
	if err != nil {
		return err
	}
	outside, err := guestsOf(ctx, app, slices.Compact(by), services)
	if err != nil {
		return err
	}
	before, err := guestsOf(ctx, app, people, services)
	if err != nil {
		return err
	}
	elsewhere := []string{}
	for _, line := range lines {
		if outside[line.By] {
			continue
		}
		companys, err := keepGuestWord(app, line.OrganizationID, line.UserID, line.By, line.At)
		if err != nil {
			return err
		}
		if !companys {
			elsewhere = append(elsewhere, line.UserID)
		}
	}
	after, err := guestsOf(ctx, app, people, services)
	if err != nil {
		return err
	}
	for _, person := range people {
		if before[person] || !after[person] {
			continue
		}
		state, err := loadAdministratorAccountState(app, person)
		if err != nil {
			return err
		}
		if state.Status == administratorAccountStatusDeleted {
			continue
		}
		if err := recordAdministratorAccountAudit(app, "", person, accountAuditMadeGuest, state.Status, state.Status, state.Revision,
			accountAuditBelongingPrefix+core.GenerateDefaultRandomId(), now); err != nil {
			return err
		}
	}
	encoded, err := json.Marshal(slices.DeleteFunc(elsewhere, func(person string) bool { return !after[person] }))
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`UPDATE {{leafen_server_settings}} SET [[belongings_told_at]] = 0
		WHERE EXISTS (SELECT 1 FROM json_each({:people}) [[one]] WHERE [[one]].[[value]] NOT IN (SELECT [[user_id]] FROM {{` + accountBelongingsTable + `}}))`).
		Bind(dbx.Params{"people": string(encoded)}).Execute()
	return err
}
