package organization

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A place a sign-in's groups claim gave on a company group runs out
// (internal/app/sso_groups_claim.go). Nothing counts it from that moment;
// this sweep takes it off the list, keeps that it ran out in the group's
// record, and tells the organizations and the apps given to the group, a
// bounded turn at a time. It also gives the claim's time to the people of a
// group the claim took over from the directory, whose places had none.

const (
	companyGroupExpiryBatch = 256
	// companyGroupExpiryLook is how long the sweep waits at most between
	// looks: the next place to run out may have been given since.
	companyGroupExpiryLook  = 10 * time.Minute
	companyGroupExpiryPause = 50 * time.Millisecond
	companyGroupExpiryRetry = time.Minute
)

type companyGroupExpiryRunner struct {
	app core.App

	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
}

func (runner *companyGroupExpiryRunner) Start() {
	runner.mu.Lock()
	defer runner.mu.Unlock()
	if runner.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	runner.cancel, runner.done = cancel, make(chan struct{})
	go leafen.RunGuardedLoop(ctx, runner.app, "company group places sweep", runner.done, runner.run)
}

func (runner *companyGroupExpiryRunner) Shutdown(ctx context.Context) error {
	runner.mu.Lock()
	cancel, done := runner.cancel, runner.done
	runner.cancel, runner.done = nil, nil
	runner.mu.Unlock()
	if cancel == nil {
		return nil
	}
	cancel()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("company group places sweep: %w", ctx.Err())
	}
}

func (runner *companyGroupExpiryRunner) run(ctx context.Context, done chan struct{}) {
	defer close(done)
	for {
		wait, err := sweepCompanyGroupPlaces(ctx, runner.app, time.Now().UTC())
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			if !leafen.LogRunnerTurnWait(runner.app, "company-group.expiry", err) {
				runner.app.Logger().Warn("leafen: a sweep of company group places that ran out failed; it is tried again", "error", err)
			}
			wait = companyGroupExpiryRetry
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

// sweepCompanyGroupPlaces takes a turn of the places that ran out by now off
// their lists and dates a turn of those with no time on claimed groups, and
// says how long until the next turn.
func sweepCompanyGroupPlaces(ctx context.Context, app core.App, now time.Time) (time.Duration, error) {
	at := now.UnixMilli()
	ended, err := endCompanyGroupPlaces(ctx, app, at)
	if err != nil {
		return 0, err
	}
	dated, err := dateClaimedGroupPlaces(ctx, app, at)
	if err != nil {
		return 0, err
	}
	if ended == companyGroupExpiryBatch || dated == companyGroupExpiryBatch {
		return companyGroupExpiryPause, nil
	}
	var next int64
	if err := app.DB().NewQuery(`SELECT COALESCE(MIN([[expires_at]]), 0) FROM {{leafen_company_group_members}} WHERE [[expires_at]] > 0`).
		WithContext(ctx).Row(&next); err != nil {
		return 0, err
	}
	if next == 0 {
		return companyGroupExpiryLook, nil
	}
	return min(companyGroupExpiryLook, max(companyGroupExpiryPause, time.Until(time.UnixMilli(next)))), nil
}

func endCompanyGroupPlaces(ctx context.Context, app core.App, at int64) (int, error) {
	// Nothing to end is told without the write.
	var due bool
	if err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_company_group_members}} WHERE [[expires_at]] > 0 AND [[expires_at]] <= {:at})`).
		Bind(dbx.Params{"at": at}).WithContext(ctx).Row(&due); err != nil || !due {
		return 0, err
	}
	ended := 0
	err := app.RunInTransaction(func(txApp core.App) error {
		rows := []struct {
			RowID        int64  `db:"row_id"`
			GroupID      string `db:"group_id"`
			UserID       string `db:"user_id"`
			ConnectionID string `db:"connection_id"`
			Name         string `db:"display_name"`
			InUse        int    `db:"in_use"`
		}{}
		if err := txApp.DB().NewQuery(`SELECT [[member]].[[rowid]] AS [[row_id]], [[member]].[[group_id]], [[member]].[[user_id]],
				[[group]].[[connection_id]], [[group]].[[display_name]], [[member]].[[generation]] = [[group]].[[active_generation]] AS [[in_use]]
			FROM {{leafen_company_group_members}} [[member]] JOIN {{leafen_company_groups}} [[group]] ON [[group]].[[id]] = [[member]].[[group_id]]
			WHERE [[member]].[[expires_at]] > 0 AND [[member]].[[expires_at]] <= {:at}
			ORDER BY [[member]].[[expires_at]], [[member]].[[rowid]] LIMIT {:limit}`).
			Bind(dbx.Params{"at": at, "limit": companyGroupExpiryBatch}).WithContext(ctx).All(&rows); err != nil {
			return err
		}
		ended = len(rows)
		ids, people := make([]int64, 0, len(rows)), []string{}
		left, names := map[string][]string{}, map[string]leafen.CompanyGroupChange{}
		for _, row := range rows {
			ids = append(ids, row.RowID)
			if row.InUse == 0 {
				continue
			}
			people = append(people, row.UserID)
			left[row.GroupID] = append(left[row.GroupID], row.UserID)
			names[row.GroupID] = leafen.CompanyGroupChange{GroupID: row.GroupID, ConnectionID: row.ConnectionID, Detail: row.Name}
		}
		encoded, err := json.Marshal(ids)
		if err != nil {
			return err
		}
		if _, err := txApp.DB().NewQuery(`DELETE FROM {{leafen_company_group_members}} WHERE [[rowid]] IN (SELECT [[value]] FROM json_each({:ids}))`).
			Bind(dbx.Params{"ids": string(encoded)}).WithContext(ctx).Execute(); err != nil {
			return err
		}
		for groupID, gone := range left {
			group := names[groupID]
			if err := leafen.RecordCompanyGroupPeople(txApp, leafen.CompanyGroupChange{GroupID: groupID, ConnectionID: group.ConnectionID,
				Change: leafen.CompanyGroupLeft, Source: leafen.CompanyGroupChangeByExpiry}, gone, at); err != nil {
				return err
			}
			if err := leafen.RecordCompanyGroupAudit(txApp, "", "claim.groups.expired", group.ConnectionID, groupID, group.Detail, 0, len(gone)); err != nil {
				return err
			}
			if err := leafen.CompanyGroupsSynced(txApp, nil, []string{groupID}, at); err != nil {
				return err
			}
		}
		return leafen.CompanyPeopleChanged(txApp, people, slices.Sorted(maps.Keys(left)), at)
	})
	return ended, err
}

// dateClaimedGroupPlaces gives a turn of the places with no time on claimed
// groups the connection's time from now.
func dateClaimedGroupPlaces(ctx context.Context, app core.App, at int64) (int, error) {
	rows := []struct {
		RowID int64 `db:"row_id"`
		Until int64 `db:"until"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[member]].[[rowid]] AS [[row_id]], {:at} + 86400000 * [[claim]].[[valid_days]] AS [[until]]
		FROM {{leafen_company_groups}} [[group]]
		JOIN {{leafen_sso_groups_claims}} [[claim]] ON [[claim]].[[connection_id]] = [[group]].[[connection_id]]
		JOIN {{leafen_company_group_members}} [[member]] ON [[member]].[[group_id]] = [[group]].[[id]] AND [[member]].[[generation]] = [[group]].[[active_generation]]
		WHERE [[group]].[[source]] = 'claim' AND [[member]].[[expires_at]] = 0 LIMIT {:limit}`).
		Bind(dbx.Params{"at": at, "limit": companyGroupExpiryBatch}).WithContext(ctx).All(&rows); err != nil || len(rows) == 0 {
		return 0, err
	}
	encoded, err := json.Marshal(rows)
	if err != nil {
		return 0, err
	}
	_, err = app.DB().NewQuery(`UPDATE {{leafen_company_group_members}} SET [[expires_at]] = (
			SELECT json_extract([[each]].[[value]], '$.Until') FROM json_each({:rows}) [[each]]
			WHERE json_extract([[each]].[[value]], '$.RowID') = {{leafen_company_group_members}}.[[rowid]])
		WHERE [[expires_at]] = 0 AND [[rowid]] IN (SELECT json_extract([[value]], '$.RowID') FROM json_each({:rows}))`).
		Bind(dbx.Params{"rows": string(encoded)}).WithContext(ctx).Execute()
	return len(rows), err
}
