package app

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
)

// durableJobTurnBudget is how long one job's turn goes on with its next
// windows before the runner moves on to other work.
const durableJobTurnBudget = 150 * time.Millisecond

// durableJobTurnAlone is how long the turn of a job of short windows goes on
// while no other job waits for the runner (durableJobAlone). The wait after
// a turn that ended for no one's sake was most of such a job: a wiki of 300
// pages took twice as long in windows a quarter the size. A job whose
// windows hold the write connection longer waits after each turn: going on
// without, people's saves met one of its windows nearly every time.
const durableJobTurnAlone = 2 * time.Second

// applyDurableJobTurn runs a job's windows one after another, each settled
// as it ends, while the turn stays short and the job only paused for the
// ordinary wait between windows (durableJobReadyDelay), not for one it chose
// (the limits of where it reads from, an operation it waits for). Each window
// was one turn, followed by that wait, so the wait took nearly all of a large
// job: a workspace export of 100,000 rows listed four windows of 32 a second,
// some 13 minutes (2026-11-11). Each window is its own transaction, and
// people's edits still go first between them (write_lane.go).
//
// A window that failed ends the turn: its job takes the rest its failure
// chose (undo_retry.go) in the runner's next turns, never at once. A retry
// a quarter second later looked like the ordinary wait, so the turn took it
// straight away and a page copy's, a block move's or a wiki change's three
// attempts went within a few milliseconds of each other, undoing the work
// over a hiccup of a moment.
func (r *durableJobRunner) applyDurableJobTurn(ctx context.Context, jobID string) error {
	began := time.Now()
	for {
		applyErr := r.apply(ctx, jobID)
		if err := r.settleReadyJob(ctx, jobID, applyErr); err != nil {
			return err
		}
		took := time.Since(began)
		if applyErr != nil || took >= durableJobTurnAlone || ctx.Err() != nil {
			return nil
		}
		if took >= durableJobTurnBudget {
			if alone, err := r.durableJobAlone(jobID); err != nil || !alone {
				return err
			}
		}
		again, err := r.durableJobGoesOn(jobID)
		if err != nil || !again {
			return err
		}
		yieldToPeople(ctx)
	}
}

// durableJobAlone says whether a job may go on past its turn's time: it is
// one whose windows are sized by the time they hold the write connection for
// (write_steps.go), a wiki's change or a page's copy, and no other job is
// ready for the runner its turn holds.
func (r *durableJobRunner) durableJobAlone(jobID string) (bool, error) {
	var alone bool
	err := r.app.DB().NewQuery(`
		SELECT EXISTS (SELECT 1 FROM {{leafen_jobs}} WHERE [[id]] = {:id} AND [[kind]] IN ({:wiki}, {:copy}))
			AND NOT EXISTS (
				SELECT 1 FROM {{leafen_jobs}}
				WHERE [[status]] = 'queued' AND [[not_before]] <= {:now} AND [[id]] <> {:id} AND [[kind]] <> {:notion}
			)
	`).Bind(dbx.Params{
		"id": jobID, "now": r.clock.now().UnixMilli(),
		"wiki": wikiMutationJobKind, "copy": pageDuplicationJobKind, "notion": notionImportJobKind,
	}).Row(&alone)
	return alone, err
}

// durableJobGoesOn says whether a job whose window just went through may take
// its next one at once: it is still queued, waits no longer than the ordinary
// pause, and, when it imports from Notion, only applies what it read there
// (its reads of Notion keep their own pace).
func (r *durableJobRunner) durableJobGoesOn(jobID string) (bool, error) {
	job := struct {
		Kind      string `db:"kind"`
		Status    string `db:"status"`
		NotBefore int64  `db:"not_before"`
		Phase     string `db:"phase"`
	}{}
	err := r.app.DB().NewQuery(`
		SELECT [[kind]], [[status]], [[not_before]],
			CASE WHEN json_valid([[payload_json]]) THEN COALESCE(json_extract([[payload_json]], '$.phase'), '') ELSE '' END AS [[phase]]
		FROM {{leafen_jobs}} WHERE [[id]] = {:id}
	`).Bind(dbx.Params{"id": jobID}).One(&job)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if job.Status != durableJobStatusQueued || job.NotBefore > r.clock.now().Add(durableJobReadyDelay).UnixMilli() {
		return false, nil
	}
	return job.Kind != notionImportJobKind || job.Phase == notionImportPhaseApply, nil
}
