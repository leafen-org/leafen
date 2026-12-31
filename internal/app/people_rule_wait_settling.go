package app

import (
	"context"
	"maps"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database waits for its workspace's owner over someone (people_rule_waits.go)
// only while naming them there would open something. With the rule taken
// away, or the automation that wrote them, there is nothing left to ask, so
// they are named there like anywhere else and the wait ends. The runner that
// names people (people_value_invitee_turning.go) looks at a change to a rule
// or an automation, once as the server starts, and as the owner reads what
// waits.

// notePeopleRuleWaitsMayEnd has the runner look at what waits in the
// workspace once the change that may end it is committed.
func notePeopleRuleWaitsMayEnd(app core.App, workspaceID string) error {
	waits := false
	if err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_people_rule_waits}} WHERE [[workspace_id]] = {:workspaceId})`).
		Bind(dbx.Params{"workspaceId": workspaceID}).Row(&waits); err != nil || !waits {
		return err
	}
	settlePeopleRuleWaitsSoon(app, workspaceID)
	return nil
}

// settlePeopleRuleWaitsSoon has the runner look at the workspaces' waits,
// after the transaction commits when there is one.
func settlePeopleRuleWaitsSoon(app core.App, workspaceIDs ...string) {
	tellPeopleValueInviteeRunner(app, func(runner *peopleValueInviteeRunner) { runner.settleLater(workspaceIDs...) })
}

func (runner *peopleValueInviteeRunner) settleLater(workspaceIDs ...string) {
	runner.mu.Lock()
	if runner.settling == nil {
		runner.settling = map[string]bool{}
	}
	for _, id := range workspaceIDs {
		runner.settling[id] = true
	}
	runner.mu.Unlock()
	runner.notify()
}

// peopleRuleWaitsAgainAfter is when a workspace whose waits couldn't be
// looked at is looked at again: they wait on meanwhile.
const peopleRuleWaitsAgainAfter = 5 * time.Minute

// settleTurn looks at the next workspace's waits, and says whether there was
// one.
func (runner *peopleValueInviteeRunner) settleTurn(ctx context.Context) (bool, error) {
	if !runner.lookedAtWaits {
		waiting := []string{}
		if err := runner.app.DB().NewQuery(`SELECT DISTINCT [[workspace_id]] FROM {{leafen_people_rule_waits}}`).WithContext(ctx).Column(&waiting); err != nil {
			return false, err
		}
		runner.lookedAtWaits = true
		if len(waiting) > 0 {
			runner.settleLater(waiting...)
		}
	}
	runner.mu.Lock()
	next, any, moved := "", false, runner.nameMoved
	for id := range runner.settling {
		if !any || id < next {
			next, any = id, true
		}
	}
	delete(runner.settling, next)
	runner.nameMoved = false
	runner.mu.Unlock()
	if moved {
		nameMovedWorkspacesPeople(ctx, runner.app, runner.ygo)
	}
	if !any {
		return moved, nil
	}
	yieldToPeople(ctx)
	if err := settlePeopleRuleWaits(runner.app, next); err != nil {
		time.AfterFunc(peopleRuleWaitsAgainAfter, func() { runner.settleLater(next) })
		return true, err
	}
	return true, nil
}

// settlePeopleRuleWaits ends the workspace's waits that would open nothing,
// and has whom they were over named there.
func settlePeopleRuleWaits(app core.App, workspaceID string) error {
	waits, err := loadPeopleRuleWaits(app, workspaceID)
	if err != nil || len(waits) == 0 {
		return err
	}
	turned, err := peopleWhoWait(app, workspaceID, waits)
	if err != nil {
		return err
	}
	turned.asked = true
	openings, err := peopleRuleOpenings(app, workspaceID, turned)
	if err != nil {
		return err
	}
	ended := slices.DeleteFunc(waits, func(wait peopleRuleWait) bool {
		return slices.ContainsFunc(openings, func(opening peopleRuleOpening) bool {
			return opening.DataSourceID == wait.DataSourceID && opening.AccountID == wait.AccountID
		})
	})
	if len(ended) == 0 {
		return nil
	}
	return app.RunInTransaction(func(txApp core.App) error {
		return endPeopleRuleWaits(txApp, workspaceID, ended)
	})
}

// endPeopleRuleWaits ends these waits: whom they were over is named by the
// runner once more, there too, an invitee's by their register and the people
// of a workspace moved here by the import that brought it. The rows a rule
// put back there names them on already open to them (page_rules_put_back.go).
func endPeopleRuleWaits(app core.App, workspaceID string, ended []peopleRuleWait) error {
	accounts := []string{}
	for _, wait := range ended {
		accounts = append(accounts, wait.AccountID)
		if err := openRulesPutBack(app, wait); err != nil {
			return err
		}
		if _, err := app.DB().NewQuery(`DELETE FROM {{leafen_people_rule_waits}}
			WHERE [[workspace_id]] = {:workspaceId} AND [[data_source_id]] = {:sourceId} AND [[account_id]] = {:account}`).
			Bind(dbx.Params{"workspaceId": workspaceID, "sourceId": wait.DataSourceID, "account": wait.AccountID}).Execute(); err != nil {
			return err
		}
	}
	for _, account := range accounts {
		if _, err := app.DB().NewQuery(`UPDATE {{leafen_people_value_invitees}} SET [[converted_at]] = 0
			WHERE [[workspace_id]] = {:workspaceId} AND [[joined_user_id]] = {:account} AND [[converted_at]] > 0`).
			Bind(dbx.Params{"workspaceId": workspaceID, "account": account}).Execute(); err != nil {
			return err
		}
	}
	jobs, err := movedPeopleOfAccounts(app, workspaceID, accounts)
	if err != nil {
		return err
	}
	for id := range jobs {
		if _, err := app.DB().NewQuery(`UPDATE {{leafen_jobs}} SET [[payload_json]] = json_remove([[payload_json]], '$.peopleNamed') WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": id}).Execute(); err != nil {
			return err
		}
	}
	tellPeopleValueInviteeRunner(app, func(runner *peopleValueInviteeRunner) {
		if len(jobs) > 0 {
			runner.mu.Lock()
			runner.nameMoved = true
			runner.mu.Unlock()
		}
		runner.notify()
	})
	return nil
}

// peopleWhoWait are the people the waits are over, and every ID the
// workspace's content may still name them by.
func peopleWhoWait(app core.App, workspaceID string, waits []peopleRuleWait) (peopleTurnedHere, error) {
	accounts := []string{}
	for _, wait := range waits {
		accounts = append(accounts, wait.AccountID)
	}
	accounts = slices.Compact(slices.Sorted(slices.Values(accounts)))
	turned := peopleTurnedHere{people: peopleNamedHere{}, makers: map[string]string{}, waiting: accounts}
	for _, account := range accounts {
		invitees := []string{}
		// One whose account is here may not have been turned at all yet.
		if err := app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_people_value_invitees}} WHERE [[workspace_id]] = {:workspaceId} AND [[joined_user_id]] = {:account}
			UNION SELECT [[waiting]].[[id]] FROM (` + peopleValueInviteesToTurnSQL() + ` AND [[invitee]].[[workspace_id]] = {:workspaceId}) [[waiting]] WHERE [[waiting]].[[account_id]] = {:account}`).
			Bind(dbx.Params{"workspaceId": workspaceID, "account": account}).Column(&invitees); err != nil {
			return turned, err
		}
		for _, id := range invitees {
			turned.people[id] = account
		}
	}
	var err error
	if turned.makers, err = importedMakersOf(app, workspaceID, turned.people); err != nil {
		return turned, err
	}
	jobs, err := movedPeopleOfAccounts(app, workspaceID, accounts)
	for _, people := range jobs {
		maps.Copy(turned.people, people)
	}
	return turned, err
}

// movedPeopleOfAccounts are, by the import that brought the workspace here,
// its people who are one of the accounts here.
func movedPeopleOfAccounts(app core.App, workspaceID string, accounts []string) (map[string]peopleNamedHere, error) {
	ids, jobs := []string{}, map[string]peopleNamedHere{}
	if err := app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_jobs}} WHERE [[workspace_id]] = {:workspaceId} AND [[kind]] = {:kind}
		AND [[status]] = {:completed} AND json_array_length([[payload_json]], '$.people') > 0`).
		Bind(dbx.Params{"workspaceId": workspaceID, "kind": workspaceImportJobKind, "completed": durableJobStatusCompleted}).Column(&ids); err != nil {
		return nil, err
	}
	for _, id := range ids {
		people, err := movedPeopleNamedHere(app, id, workspaceID)
		if err != nil {
			return nil, err
		}
		maps.DeleteFunc(people, func(_, here string) bool { return !slices.Contains(accounts, here) })
		if len(people) > 0 {
			jobs[id] = people
		}
	}
	return jobs, nil
}
