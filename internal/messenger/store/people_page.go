package store

import (
	"context"
	"encoding/json"
)

// PeopleAsk is which people a page is of, and where it starts.
type PeopleAsk struct {
	// Places are the workspaces whose members it lists, by ID: one in more
	// than one of them is there once, as the first named has them.
	Places []string
	// Members keeps to them: without it the bots of the workspace it is
	// asked in, and those brought over from elsewhere, come too.
	Members bool
	// Outside lets in those of another server's organization, met in a
	// shared channel.
	Outside bool
	// Guest is a guest whom it is for, who sees some of them only (sees), 0
	// for anyone who sees them all.
	Guest int64
	// After is the number of the person the page before ended with.
	After int64
}

// PeoplePage is a page of a workspace's people, in the order they were first
// known here — an order nothing changes, so that reading on from where a
// page ended passes no one by, whoever is renamed meanwhile —, and the
// number the next page starts after, 0 after the last.
func (store *Store) PeoplePage(ctx context.Context, workspace Workspace, ask PeopleAsk, limit int) ([]Person, int64, error) {
	places, err := json.Marshal(append([]string{}, ask.Places...))
	if err != nil {
		return nil, 0, err
	}
	// The page is picked by number first and the rest of only those read.
	rows, err := store.db.QueryContext(ctx, `SELECT `+personColumns+`
		FROM (SELECT found.pk FROM (
				SELECT user AS pk FROM workspace_members WHERE workspace IN (SELECT value FROM json_each(?3))
				UNION SELECT pk FROM (`+botsOf+`) WHERE NOT ?4
				UNION SELECT pk FROM (`+broughtOver+`) WHERE NOT ?4) AS found
			JOIN users AS one ON one.pk = found.pk
			WHERE found.pk > ?5 AND (?6 OR one.kind != 'remote') AND (?7 = 0 OR `+sees("?7", "found.pk")+`)
			ORDER BY found.pk LIMIT ?8) AS page
		JOIN users AS u ON u.pk = page.pk
		LEFT JOIN profiles AS p ON p.user = u.pk AND p.org = ?1
		LEFT JOIN workspace_members AS wm ON wm.user = u.pk AND wm.workspace = ifnull(
			(SELECT place.value FROM json_each(?3) AS place JOIN workspace_members AS has ON has.workspace = place.value AND has.user = u.pk
				ORDER BY place.key LIMIT 1), ?2)
		ORDER BY u.pk`, workspace.Org, workspace.ID, string(places), ask.Members, ask.After, ask.Outside, ask.Guest, limit+1,
		ServiceBotID(workspace.Org, ServiceBots[0]), ServiceBotID(workspace.Org, ServiceBots[1]))
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	people := []Person{}
	for rows.Next() {
		person, err := scanPerson(rows.Scan)
		if err != nil {
			return nil, 0, err
		}
		people = append(people, person)
	}
	if err := rows.Err(); err != nil || len(people) <= limit {
		return people, 0, err
	}
	return people[:limit], people[limit-1].PK, nil
}

// botsOf are, by number, the bots Bots answers of a workspace (?2, in the
// organization ?1; ?9 and ?10 the other services').
const botsOf = `SELECT bot AS pk FROM workflows WHERE workspace = ?2 AND bot IS NOT NULL
	UNION SELECT bot_user FROM app_installations WHERE org = ?1 AND (workspace IS NULL OR workspace = ?2) AND bot_user IS NOT NULL
	UNION SELECT pk FROM users WHERE id IN (?9, ?10)`

// broughtOver are, by number, those BroughtOver answers of a workspace (?2,
// in the organization ?1).
const broughtOver = `SELECT u.pk FROM users AS u JOIN profiles AS p ON p.user = u.pk AND p.org = ?1
	WHERE ` + broughtOverWhere
