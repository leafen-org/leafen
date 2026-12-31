package app

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The databases an earlier version brought whose cells say verified and whose
// pages don't, noted as the server was updated (database_verification_naming_schema.go).
// The job runner takes them one at a time, one it began first: it has the
// database name its pair, and then its pages be as verified as their cells
// say, a window of rows at a time. Once the pair is named every change to a
// cell reaches its page, so people go on working in it meanwhile, and a server
// stopped halfway goes on from where it was. Nobody edited anything: no page or
// row is changed later than it was, and nothing is told. One that ran out isn't
// announced; one yet to is reminded of when it does.

const (
	verificationFollowNaming = "naming"
	verificationFollowPages  = "pages:"
	verificationFollowWindow = 500
)

// verificationFollowScan paces it as the bodies' filling is
// (child_page_block_backfill.go).
type verificationFollowScan struct {
	pending bool
	next    time.Time
}

func (r *durableJobRunner) scanVerificationFollow(ctx context.Context, now time.Time, scan *verificationFollowScan) {
	if !scan.pending || now.Before(scan.next) {
		return
	}
	more, err := followEarlierVerifications(r.app, now)
	scan.pending, scan.next = more || err != nil, now
	if err != nil {
		scan.next = now.Add(time.Minute)
		if ctx.Err() == nil && !logRunnerTurnWait(r.app, "database.verification", err) {
			logDurableJobDiagnostic(
				r.app, errorCodeJobRunnerFailed, newDiagnosticReference(), "", "database.verification", "follow", err,
			)
		}
		return
	}
	if more {
		r.notify()
	}
}

// waitingVerification is a noted database and how far it has come.
type waitingVerification struct {
	ID           string `db:"id"`
	OwnerID      string `db:"owner"`
	PageID       string `db:"page_id"`
	Verification string `db:"wiki_verification_property_id"`
	Follow       string `db:"verification_follow"`
}

// followEarlierVerifications takes the next step of the noted databases, and
// says whether there may be more.
func followEarlierVerifications(app core.App, now time.Time) (bool, error) {
	waiting := waitingVerification{}
	err := app.DB().NewQuery(`
		SELECT [[id]], [[owner]], [[page_id]], [[wiki_verification_property_id]], [[verification_follow]] FROM {{leafen_data_sources}}
		WHERE [[verification_follow]] != '' ORDER BY [[verification_follow]] DESC, [[id]] LIMIT 1
	`).One(&waiting)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	step := waiting.name
	if waiting.Follow != verificationFollowNaming {
		step = waiting.window
	}
	err = step(app, now)
	if err != nil && !storageFailure(err) {
		app.Logger().Warn("a database's pages couldn't be as verified as its cells say, and stay as they are", "dataSourceId", waiting.ID, "error", err)
		err = waiting.comeTo(app, "")
	}
	return true, err
}

// comeTo notes how far the database has come, "" for through.
func (waiting waitingVerification) comeTo(app core.App, follow string) error {
	_, err := app.DB().NewQuery(`UPDATE {{leafen_data_sources}} SET [[verification_follow]] = {:follow} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"follow": follow, "id": waiting.ID}).Execute()
	return err
}

// name has the database name its pair, unless a cell holds what no version
// wrote, and tells the server's log how many pages verified, or given owners,
// on their own keep that as their cells.
func (waiting waitingVerification) name(app core.App, _ time.Time) error {
	const its = `[[source]].[[id]] = {:id}`
	unnamed, err := unnamedVerifications(app, its, dbx.Params{"id": waiting.ID})
	if err != nil {
		return err
	}
	if len(unnamed) > 0 {
		unread, err := unnamed[0].holdsUnread(app)
		if err != nil {
			return err
		}
		if unread {
			app.Logger().Warn("a database's cells hold a verification of no form Leafen writes, and its pages stay as they were", "dataSourceId", waiting.ID)
			return waiting.comeTo(app, "")
		}
	}
	carried := 0
	err = app.RunInTransaction(func(txApp core.App) error {
		// Somebody may have named one, or deleted it, meanwhile.
		unnamed, err := unnamedVerifications(txApp, its, dbx.Params{"id": waiting.ID})
		if err != nil {
			return err
		}
		if len(unnamed) == 0 {
			return waiting.comeTo(txApp, "")
		}
		if carried, err = unnamed[0].name(txApp); err != nil {
			return err
		}
		return waiting.comeTo(txApp, verificationFollowPages)
	})
	if err == nil && carried > 0 {
		app.Logger().Info("a database's cells took what its pages were verified with on their own", "dataSourceId", waiting.ID, "pages", carried)
	}
	return err
}

// window has the pages of the next rows be as verified as their cells say. A
// page whose cell changed since the pair was named is so already.
func (waiting waitingVerification) window(app core.App, now time.Time) error {
	return app.RunInTransaction(func(txApp core.App) error {
		params := dbx.Params{
			"owner": waiting.OwnerID, "page": waiting.PageID, "property": waiting.Verification,
			"after": strings.TrimPrefix(waiting.Follow, verificationFollowPages), "limit": verificationFollowWindow, "now": now.UnixMilli(),
		}
		const cells = `{{leafen_database_row_values}} AS [[cell]]
			WHERE [[cell]].[[owner]] = {:owner} AND [[cell]].[[page_id]] = {:page} AND [[cell]].[[property_id]] = {:property} AND [[cell]].[[row_id]] > {:after}`
		rows := []string{}
		if err := txApp.DB().NewQuery(`SELECT [[cell]].[[row_id]] FROM ` + cells + ` ORDER BY [[cell]].[[row_id]] LIMIT {:limit}`).Bind(params).Column(&rows); err != nil {
			return err
		}
		if len(rows) == 0 {
			return waiting.comeTo(txApp, "")
		}
		params["through"] = rows[len(rows)-1]
		if err := settleEarlierVerifications(
			txApp, waiting.OwnerID, waiting.PageID, waiting.Verification, strings.TrimPrefix(waiting.Follow, verificationFollowPages), rows[len(rows)-1],
		); err != nil {
			return err
		}
		const said = `(SELECT [[cell]].[[row_id]], COALESCE(json_extract([[cell]].[[value]], '$.date.start'), '') AS [[start]],
				COALESCE(json_extract([[cell]].[[value]], '$.verified_by'), '') AS [[verified_by]], COALESCE(json_extract([[cell]].[[value]], '$.date.end'), '') AS [[end]]
			FROM ` + cells + ` AND [[cell]].[[row_id]] <= {:through} AND json_extract([[cell]].[[value]], '$.state') = 'verified') AS [[said]]`
		const apart = `[[page]].[[id]] = [[said]].[[row_id]] AND ([[page]].[[verified_at]] != [[said]].[[start]]
			OR [[page]].[[verified_by]] != [[said]].[[verified_by]] OR [[page]].[[verification_expires_at]] != [[said]].[[end]])`
		// Its reminder, for one yet to run out, is of the verification the page then has.
		if _, err := txApp.DB().NewQuery(`
			INSERT INTO {{leafen_wiki_verification_queue}}
				([[page_id]], [[generation]], [[workspace_id]], [[due_at]], [[status]], [[attempts]], [[next_attempt_at]],
				 [[lease_token]], [[lease_until]], [[error_code]], [[expired_at]], [[completed_at]], [[created_at]], [[updated_at]])
			SELECT [[page]].[[id]], [[page]].[[wiki_verification_generation]] + 1, [[page]].[[workspace]],
				CAST(unixepoch([[said]].[[end]], 'subsec') * 1000 AS INTEGER), 'ready', 0, CAST(unixepoch([[said]].[[end]], 'subsec') * 1000 AS INTEGER), '', 0, '', 0, 0, {:now}, {:now}
			FROM ` + said + ` JOIN {{leafen_pages}} AS [[page]] ON ` + apart + `
			WHERE CAST(unixepoch([[said]].[[end]], 'subsec') * 1000 AS INTEGER) > {:now}
		`).Bind(params).Execute(); err != nil {
			return err
		}
		if _, err := txApp.DB().NewQuery(`
			UPDATE {{leafen_pages}} AS [[page]] SET [[wiki_verification_generation]] = [[page]].[[wiki_verification_generation]] + 1,
				[[verified_at]] = [[said]].[[start]], [[verified_by]] = [[said]].[[verified_by]], [[verification_expires_at]] = [[said]].[[end]]
			FROM ` + said + ` WHERE ` + apart).Bind(params).Execute(); err != nil {
			return err
		}
		notifyWikiVerificationAfterCommit(txApp)
		if len(rows) < verificationFollowWindow {
			return waiting.comeTo(txApp, "")
		}
		return waiting.comeTo(txApp, verificationFollowPages+rows[len(rows)-1])
	})
}

// holdsUnread is whether a Verification cell of the database holds what no
// version wrote.
func (found unnamedVerification) holdsUnread(app core.App) (bool, error) {
	var unread bool
	err := app.DB().NewQuery(`
		SELECT EXISTS (
			SELECT 1 FROM {{leafen_database_row_values}}
			WHERE [[owner]] = {:owner} AND [[page_id]] = {:page} AND [[property_id]] = {:property}
				AND NOT CASE WHEN NOT json_valid([[value]]) THEN FALSE
					WHEN json_type([[value]]) = 'null' THEN TRUE
					WHEN json_type([[value]]) != 'object' THEN FALSE
					WHEN json_extract([[value]], '$.state') = 'unverified' THEN TRUE
					ELSE COALESCE(json_extract([[value]], '$.state') IN ('verified', 'expired')
						AND COALESCE(json_type([[value]], '$.date'), 'null') IN ('null', 'object')
						AND COALESCE(json_type([[value]], '$.date.start'), 'null') IN ('null', 'text')
						AND unixepoch(` + verificationCellStart("{{leafen_database_row_values}}") + `) IS NOT NULL
						AND COALESCE(json_type([[value]], '$.verified_by'), 'null') IN ('null', 'text')
						AND (json_extract([[value]], '$.state') = 'verified' AND COALESCE(json_type([[value]], '$.date.end'), 'null') = 'null'
							OR unixepoch(json_extract([[value]], '$.date.end')) IS NOT NULL), FALSE) END)
	`).Bind(dbx.Params{"owner": found.OwnerID, "page": found.PageID, "property": found.Verification}).Row(&unread)
	return unread, err
}
