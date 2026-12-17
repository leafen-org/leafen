package app

import (
	"context"
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The guests a share window offers beside the workspace's people are the
// workspace's guests as its People and settings list them
// (workspaceGuestSharesSQL, asked of each one by workspaceGuestAccountSQL) —
// someone outside it whom a page here is shared with, by their account or an
// address they proved. A share on a page in the trash, or under one, makes
// no guest until it is restored, by the one trash rule: offered from such a
// share, test accounts whose pages had been put in the trash stood among the
// suggestions of a workspace they were in no more, and one pressed would
// have been shared a live page (2026-12-02). An app's account isn't a
// person; a page connects to it from its own menu.
//
// A read of the directory finds as many of them as its window holds before
// its own statement (workspaceGuestWindow): the accounts the workspace's
// shares name, by their own share or an address of theirs
// (workspaceGuestCandidatesSQL), in their order past the window's last, told
// guests a step at a time until the window is full. Told
// apart inside the directory's statement, merged with its people, each of
// them was told a guest and sorted for each window and each letter typed:
// a page shared one by one with thousands of addresses waited longer for
// each share, its window's read and the share's own answer alike
// (2026-12-14).

// guestWindowStep is how many of the accounts the workspace's shares name
// are told guests or not at a time.
const guestWindowStep = 128

// workspaceGuestCandidatesSQL is, in order, the accounts past userAfter that
// the shares of the workspace bound as workspaceId name: a person's own
// share — each person walked once along the shares' index, however many
// pages name them — or an address an account has, each share's address
// looked up by itself (CROSS JOIN keeps that order: the other way round
// compared every account's address with every address shared).
var workspaceGuestCandidatesSQL = `
	WITH RECURSIVE [[own]]([[principal_id]]) AS (
		SELECT (SELECT MIN([[next]].[[principal_id]])
			FROM {{leafen_page_permissions}} [[next]] INDEXED BY [[idx_leafen_page_permissions_actor_page]]
			WHERE [[next]].[[workspace_id]]={:workspaceId} AND [[next]].[[principal_type]]='user' AND [[next]].[[principal_id]]>{:userAfter})
		UNION ALL
		SELECT (SELECT MIN([[next]].[[principal_id]])
			FROM {{leafen_page_permissions}} [[next]] INDEXED BY [[idx_leafen_page_permissions_actor_page]]
			WHERE [[next]].[[workspace_id]]={:workspaceId} AND [[next]].[[principal_type]]='user' AND [[next]].[[principal_id]]>[[own]].[[principal_id]])
		FROM [[own]] WHERE [[own]].[[principal_id]] IS NOT NULL
	)
	SELECT [[own]].[[principal_id]] AS [[id]] FROM [[own]] WHERE [[own]].[[principal_id]] IS NOT NULL
	UNION
	SELECT [[address]].[[user_id]] FROM {{leafen_page_permissions}} [[shared]] INDEXED BY [[idx_leafen_page_permissions_actor_page]]
	CROSS JOIN {{leafen_account_emails}} [[address]] ON [[address]].[[email]]=lower(trim([[shared]].[[principal_id]]))
	WHERE [[shared]].[[workspace_id]]={:workspaceId} AND [[shared]].[[principal_type]]='email' AND [[address]].[[user_id]]>{:userAfter}
	ORDER BY 1`

// workspaceGuestWindow is the workspace's guests a read of its directory
// offers past userAfter, in order, as a JSON list of their accounts: at most
// limit of them (all for a negative limit), each a guest of the workspace
// (workspaceGuestAccountSQL), not an app's account, and kept by the read's
// own filter on its people (peopleFilter, on the account aliased [[user]],
// its values in params).
func workspaceGuestWindow(ctx context.Context, app core.App, params dbx.Params, peopleFilter string, limit int) (string, error) {
	candidates := []string{}
	if err := app.DB().NewQuery(workspaceGuestCandidatesSQL).WithContext(ctx).Bind(params).Column(&candidates); err != nil {
		return "", err
	}
	told := `SELECT [[user]].[[id]] FROM json_each({:guestCandidates}) [[candidate]]
		JOIN {{users}} [[user]] ON [[user]].[[id]]=[[candidate]].[[value]]
		WHERE ` + workspaceGuestAccountSQL("[[user]].[[id]]") + `
			AND NOT EXISTS (SELECT 1 FROM {{leafen_integration_accounts}} [[app_account]] WHERE [[app_account]].[[user_id]]=[[user]].[[id]])` +
		peopleFilter + `
		ORDER BY [[user]].[[id]]`
	guests := []string{}
	for start := 0; start < len(candidates) && (limit < 0 || len(guests) < limit); start += guestWindowStep {
		step, err := json.Marshal(candidates[start:min(start+guestWindowStep, len(candidates))])
		if err != nil {
			return "", err
		}
		params["guestCandidates"] = string(step)
		found := []string{}
		if err := app.DB().NewQuery(told).WithContext(ctx).Bind(params).Column(&found); err != nil {
			return "", err
		}
		guests = append(guests, found...)
	}
	if limit >= 0 && len(guests) > limit {
		guests = guests[:limit]
	}
	encoded, err := json.Marshal(guests)
	return string(encoded), err
}

// workspaceGuestsSQL is the directory's guests, those of its window
// (workspaceGuestWindow) bound as guests.
var workspaceGuestsSQL = `SELECT 'user', [[user]].[[id]],
			` + principalLabelSQL + `,
			` + principalEmailSQL + `, 0, 1, 0
		FROM {{users}} [[user]]
		WHERE [[user]].[[id]] IN (SELECT [[value]] FROM json_each({:guests}))`
