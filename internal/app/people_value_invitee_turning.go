package app

import (
	"context"
	"database/sql"
	"errors"
	"maps"
	"slices"
	"strconv"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// peopleValueInviteeTurning is a workspace being gone over for the invitees
// whose accounts are here: everyone of it who can be turned at once, so that
// many who come in together, or a workspace gone over again for all who ever
// did, are read of its pages once. It is kept in memory alone: a server
// started again reads the pages that still name one, those turned naming
// them no more.
type peopleValueInviteeTurning struct {
	workspaceID string
	// change names this going over among the changes of the pages it turns.
	change string
	// people are the accounts by invitee, emails the addresses.
	people peopleNamedHere
	emails map[string]string
	// again says they had come in before, and are gone over once more
	// (goOverJoinedInviteesAgain, turnInviteesNamedAgain).
	again bool
	pages []peopleNamedPage
	// turned counts how often a page was turned: one that names someone still
	// does in words alone, which stay.
	turned map[string]int
	// held are those a page that failed names: they aren't done yet.
	held map[string]time.Time
}

const (
	// peopleValueInviteesAtOnce is how many are turned in one going over.
	peopleValueInviteesAtOnce = 200
	// peopleValueInviteePageTurns is how often a page still found naming
	// someone is turned in one going over.
	peopleValueInviteePageTurns = 2
	// peopleValueInviteeApartPart is how many titles, templates, automations
	// and comments one write takes.
	peopleValueInviteeApartPart = 100
)

type peopleValueInviteeWork struct {
	ID          string `db:"id"`
	WorkspaceID string `db:"workspace_id"`
	Email       string `db:"email"`
	AccountID   string `db:"account_id"`
	Joined      bool   `db:"joined"`
}

// peopleValueInviteesToTurnSQL lists the invitees still to turn whose
// account is here: the one they came in as, or else the one that proved
// their address, while the address is someone's of the workspace. Those who
// left it or whose invitation was taken back, and a moved workspace's until
// it has let them in, are left (peopleValueInviteeHereSQL).
func peopleValueInviteesToTurnSQL() string {
	return `
		SELECT [[invitee]].[[id]], [[invitee]].[[workspace_id]], [[invitee]].[[email]], [[invitee]].[[created_at]],
			[[invitee]].[[joined_user_id]] != '' AS [[joined]],
			` + peopleValueInviteeAccountSQL() + ` AS [[account_id]]
		FROM {{leafen_people_value_invitees}} [[invitee]]
		WHERE [[invitee]].[[converted_at]] = 0
			AND ([[invitee]].[[joined_user_id]] != '' AND [[invitee]].[[joined_user_id]] IN (SELECT [[id]] FROM {{users}})
				OR EXISTS (SELECT 1 FROM {{leafen_account_emails}} [[proof]]
					WHERE [[proof]].[[email]] = [[invitee]].[[email]] AND ` + provenAccountEmailInSQL("[[proof]].", "[[invitee]].[[workspace_id]]") + `))
			AND ` + peopleValueInviteeHereSQL("[[invitee]].[[workspace_id]]", "[[invitee]].[[email]]", "[[invitee]].[[joined_user_id]]")
}

// runTurn does the next step: it finds a workspace someone came into, turns
// the next page of the one it goes over, or ends it once no page is left. A
// page that fails rests and the others go on; whom it names is done only once
// it is turned too, the workspace read again for them then.
func (runner *peopleValueInviteeRunner) runTurn(ctx context.Context) (time.Duration, error) {
	now := time.Now()
	if looked, err := runner.settleTurn(ctx); err != nil {
		if ctx.Err() != nil {
			return -1, err
		}
		logRunnerTurnError(runner.app, errorCodeJobRunnerFailed, "people-rule-waits", err)
	} else if looked {
		return 0, nil
	}
	if turning := runner.turning; turning != nil && turning.again {
		// Someone who has just come in doesn't wait for those gone over again.
		if arrived, err := runner.someoneJustCameIn(ctx, now); err != nil {
			return -1, err
		} else if arrived {
			runner.turning = nil
		}
	}
	if runner.turning == nil {
		found, err := runner.nextTurning(ctx, now)
		if err != nil {
			return -1, err
		}
		if !found {
			return runner.untilNextTurning(ctx, now)
		}
	}
	turning := runner.turning
	if len(turning.pages) == 0 {
		if err := runner.readPages(ctx, turning, now); err != nil {
			return -1, err
		}
	}
	if len(turning.pages) == 0 {
		runner.turning = nil
		if err := guardedError(runner.app, "people value invitee", func() error { return runner.endTurning(ctx, turning) }); err != nil {
			if ctx.Err() == nil {
				for id := range turning.people {
					runner.rests.failed(id, err, time.Now())
				}
			}
			return -1, err
		}
		return 0, nil
	}
	page := turning.pages[0]
	key := itemRestKey(turning.workspaceID, page.id)
	if err := guardedError(runner.app, "people value invitee", func() error {
		return runner.turnPage(ctx, turning, page)
	}); err != nil && !isPermissionDenied(err) && !isRecordMissing(err) {
		if ctx.Err() == nil && runner.pageRests.failed(key, err, time.Now()) {
			_, until := runner.pageRests.resting(key, time.Now())
			turning.hold(page.people, until)
			turning.turned[page.id]++
			turning.pages = turning.pages[1:]
		}
		return -1, err
	}
	runner.pageRests.done(key)
	turning.turned[page.id]++
	turning.pages = turning.pages[1:]
	return 0, nil
}

func isRecordMissing(err error) bool {
	return errors.Is(err, sql.ErrNoRows)
}

func (turning *peopleValueInviteeTurning) hold(people peopleNamedHere, until time.Time) {
	for id := range people {
		if until.After(turning.held[id]) {
			turning.held[id] = until
		}
	}
}

// nextTurning begins the next workspace, that of whoever waits longest, those
// who have just come in before those gone over again.
func (runner *peopleValueInviteeRunner) nextTurning(ctx context.Context, now time.Time) (bool, error) {
	first, params := peopleValueInviteeWork{}, dbx.Params{}
	err := runner.rests.pick("[[waiting]].[[id]]", params, now, func(among string) error {
		return runner.app.DB().NewQuery(`SELECT [[waiting]].* FROM (` + peopleValueInviteesToTurnSQL() + `) [[waiting]]
			WHERE TRUE` + among + ` ORDER BY [[waiting]].[[joined]], [[waiting]].[[created_at]], [[waiting]].[[id]] LIMIT 1`).
			WithContext(ctx).Bind(params).One(&first)
	})
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	together := []peopleValueInviteeWork{}
	params = dbx.Params{"workspaceId": first.WorkspaceID, "joined": first.Joined, "first": first.ID, "limit": peopleValueInviteesAtOnce}
	if err := runner.app.DB().NewQuery(`SELECT [[waiting]].* FROM (` + peopleValueInviteesToTurnSQL() + ` AND [[invitee]].[[workspace_id]] = {:workspaceId}) [[waiting]]
		WHERE [[waiting]].[[joined]] = {:joined}` + runner.rests.leavesOut("[[waiting]].[[id]]", params, now) + `
		ORDER BY [[waiting]].[[id]] != {:first}, [[waiting]].[[created_at]], [[waiting]].[[id]] LIMIT {:limit}`).
		WithContext(ctx).Bind(params).All(&together); err != nil {
		return false, err
	}
	turning := &peopleValueInviteeTurning{
		workspaceID: first.WorkspaceID, change: strconv.FormatInt(now.UnixMicro(), 36), again: first.Joined,
		people: peopleNamedHere{}, emails: map[string]string{}, turned: map[string]int{}, held: map[string]time.Time{},
	}
	for _, invitee := range append(together, first) {
		turning.people[invitee.ID], turning.emails[invitee.ID] = invitee.AccountID, invitee.Email
	}
	runner.turning = turning
	return true, nil
}

func (runner *peopleValueInviteeRunner) someoneJustCameIn(ctx context.Context, now time.Time) (bool, error) {
	params, arrived := dbx.Params{}, 0
	err := runner.app.DB().NewQuery(`SELECT COUNT(*) FROM (SELECT 1 FROM (` + peopleValueInviteesToTurnSQL() + ` AND [[invitee]].[[joined_user_id]] = '') [[waiting]]
		WHERE TRUE` + runner.rests.leavesOut("[[waiting]].[[id]]", params, now) + ` LIMIT 1)`).WithContext(ctx).Bind(params).Row(&arrived)
	return arrived > 0, err
}

// untilNextTurning is how long no one is to be turned: until woken, and while
// any invitee waits for an account a minute at most.
func (runner *peopleValueInviteeRunner) untilNextTurning(ctx context.Context, now time.Time) (time.Duration, error) {
	waiting := 0
	if err := runner.app.DB().NewQuery(`SELECT COUNT(*) FROM (SELECT 1 FROM {{leafen_people_value_invitees}}
		WHERE [[converted_at]] = 0 LIMIT 1)`).WithContext(ctx).Row(&waiting); err != nil {
		return -1, err
	}
	if waiting > 0 {
		return runner.rests.wait(peopleValueInviteeWaitingPoll, now), nil
	}
	return -1, nil
}

// readPages reads the pages still to turn: at first all that name one, and
// once those are turned the ones a change named one on meanwhile.
func (runner *peopleValueInviteeRunner) readPages(ctx context.Context, turning *peopleValueInviteeTurning, now time.Time) error {
	pages, err := pagesNamingPeople(ctx, runner.app, turning.workspaceID, turning.people)
	if err != nil {
		return err
	}
	for _, page := range pages {
		if resting, until := runner.pageRests.resting(itemRestKey(turning.workspaceID, page.id), now); len(resting) > 0 {
			turning.hold(page.people, until)
		} else if turning.turned[page.id] < peopleValueInviteePageTurns {
			turning.pages = append(turning.pages, page)
		}
	}
	return nil
}

func (runner *peopleValueInviteeRunner) turnPage(ctx context.Context, turning *peopleValueInviteeTurning, page peopleNamedPage) error {
	workspace, err := runner.app.FindRecordById(workspacesCollection, turning.workspaceID)
	if err != nil {
		return err
	}
	change := "people-invitee:" + turning.change + ":" + strconv.Itoa(turning.turned[page.id]) + ":" + page.id
	return runner.ygo.namePeopleOnPage(ctx, systemJobSubjectFor(workspace), change, page.id, page.people)
}

// endTurning turns what the workspace keeps apart from its pages, and
// records those done whom no page that failed names.
func (runner *peopleValueInviteeRunner) endTurning(ctx context.Context, turning *peopleValueInviteeTurning) error {
	records, err := peopleNamedApart(runner.app, turning.workspaceID, turning.people)
	if err != nil {
		return err
	}
	for part := range slices.Chunk(records, peopleValueInviteeApartPart) {
		yieldToPeople(ctx)
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := runner.app.RunInTransaction(func(txApp core.App) error {
			waiting, err := loadPeopleRuleWaiting(txApp, turning.workspaceID)
			if err != nil {
				return err
			}
			_, err = namePeopleApart(txApp, part, turning.people, waiting)
			return err
		}); err != nil {
			return err
		}
	}
	for _, id := range slices.Sorted(maps.Keys(turning.people)) {
		if until, held := turning.held[id]; held {
			runner.rests.hold(id, until)
			continue
		}
		if err := runner.app.RunInTransaction(func(txApp core.App) error {
			return endPeopleValueInvitee(txApp, turning.workspaceID, id, turning.people[id])
		}); err != nil {
			return err
		}
		runner.rests.done(id)
		if err := refreshPersonMentions(ctx, runner.app, turning.people[id], turning.emails[id], turning.workspaceID); err != nil {
			return err
		}
	}
	return nil
}

// endPeopleValueInvitee records an invitee turned. The people an import
// brought who were matched to the invitation (imported_people_invited.go)
// are the account now, for what it brings next, and what they made is a
// member's as it would be had they been matched to the member. Of an account
// that isn't one, the match goes on naming the invitation. Those matched to
// the account already are read too: a page that waited isn't mapped yet
// (people_rule_waits.go).
func endPeopleValueInvitee(app core.App, workspaceID, inviteeID, accountID string) error {
	params, paired := dbx.Params{"workspaceId": workspaceID, "id": inviteeID, "account": accountID, "now": time.Now().UnixMilli()}, []string{}
	if err := app.DB().NewQuery(`SELECT [[source_id]] FROM {{leafen_imported_people_pairs}}
		WHERE [[workspace_id]] = {:workspaceId} AND [[target_id]] IN ({:id}, {:account})`).Bind(params).Column(&paired); err != nil {
		return err
	}
	if len(paired) > 0 {
		members, err := eligibleImportedPeopleTargets(app, workspaceID, []string{accountID})
		if err != nil {
			return err
		}
		if members[accountID] {
			pairs := map[string]string{}
			for _, source := range paired {
				if validImportedPeopleSourceID(source) {
					pairs[source] = accountID
				}
			}
			if err := mapImportedPeoplePairs(app, workspaceID, pairs, true); err != nil {
				return err
			}
			if _, err := app.DB().NewQuery(`UPDATE {{leafen_imported_people_pairs}} SET [[target_id]] = {:account}
				WHERE [[workspace_id]] = {:workspaceId} AND [[target_id]] = {:id}`).Bind(params).Execute(); err != nil {
				return err
			}
		}
	}
	_, err := app.DB().NewQuery(`UPDATE {{leafen_people_value_invitees}}
		SET [[joined_user_id]] = {:account}, [[converted_at]] = {:now} WHERE [[id]] = {:id}`).Bind(params).Execute()
	return err
}
