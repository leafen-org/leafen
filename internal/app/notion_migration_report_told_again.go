package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An import's report says no more than those who read its page may hear, as
// they could when it was written. What is closed after that — a salary's
// property, a page, a row: tidying what came, most often — stood in the report
// until the import was run again (2026-12-30). So once who may read something
// changes, each report is told again of what it was made of
// (notion_migration_report_makings.go) for those who read it now: what is
// closed to some goes, and what is opened again comes back. The lines a person
// wrote or changed stay, as when a run writes it again, and what the report
// said before is in its page's history, for those who may edit the page.
//
// The change that closes something doesn't wait for it, and many closed one
// after another are told of once. A server nothing is written on reads
// nothing for it (dataWritten).

const (
	// notionMigrationReportsLook is how often it looks, and
	// notionMigrationReportsGather how long it goes on waiting for the changes
	// to end.
	notionMigrationReportsLook   = 5 * time.Second
	notionMigrationReportsGather = 20 * time.Second
	// notionMigrationReportsStart is how long after a start every report is
	// asked of once: something may have been closed as the server stopped.
	notionMigrationReportsStart = 20 * time.Second
	// A report that couldn't be told, its page held or changing, is tried
	// again so often, and so many times until something changes again.
	notionMigrationReportsRest  = 30 * time.Second
	notionMigrationReportsTries = 10
)

// notionMigrationReportsFollow is how far the reports follow who may read what.
type notionMigrationReportsFollow struct {
	// written is what was written as access was read (dataWritten), and told the
	// access the reports were told by.
	written uint64
	told    string
	// changed is another one, first seen at since.
	changed string
	since   time.Time
	tries   int
	// away are the reports left as they were, their pages in the trash or in
	// another workspace: they are told once they are back.
	away []string
}

func (r *durableJobRunner) followNotionMigrationReports(ctx context.Context, done chan struct{}) {
	defer close(done)
	follow, rest := notionMigrationReportsFollow{}, notionMigrationReportsStart
	for waitUnlessStopped(ctx, rest) && (!serverWorkHeld(r.app) || waitWhileServerWorkHeld(ctx, r.app)) {
		rest = r.lookAtNotionMigrationReports(ctx, &follow, time.Now())
	}
}

// lookAtNotionMigrationReports tells the reports again if who may read what
// changed, and says how long to rest.
func (r *durableJobRunner) lookAtNotionMigrationReports(ctx context.Context, follow *notionMigrationReportsFollow, now time.Time) time.Duration {
	written := dataWritten(r.app)
	if follow.told != "" && follow.changed == "" && written == follow.written {
		return notionMigrationReportsLook
	}
	access, err := notionMigrationReportsAccess(r.app, r.reportsWritten.Load(), follow.away)
	// dropped read: unread, this look is skipped and the next one looks again
	if err != nil {
		return notionMigrationReportsLook
	}
	follow.written = written
	if access == follow.told {
		follow.changed = ""
		return notionMigrationReportsLook
	}
	if follow.told != "" && access != follow.changed {
		if follow.changed == "" {
			follow.since = now
		}
		if follow.changed, follow.tries = access, 0; now.Sub(follow.since) < notionMigrationReportsGather {
			return notionMigrationReportsLook
		}
	}
	away, left := r.tellNotionMigrationReportsAgain(ctx)
	if follow.tries++; left != nil && ctx.Err() == nil && follow.tries < notionMigrationReportsTries {
		follow.changed, follow.since = access, now
		if follow.told == "" {
			follow.told = "-"
		}
		return notionMigrationReportsRest
	}
	if left != nil && ctx.Err() == nil {
		r.app.Logger().Warn("an import's report couldn't be told again, and stays as it is until who may read something changes", "error", left)
	}
	follow.away, follow.told, follow.changed, follow.tries = away, access, "", 0
	return max(notionMigrationReportsLook, min(10*time.Since(now), notionMigrationReportsRest))
}

// notionMigrationReportsAccess is who may read what, in short: of pages
// (ygo_access_revision_schema.go), and of databases' properties; how many
// reports were written, each asked of once more after it; and which of those
// away are back.
func notionMigrationReportsAccess(app core.App, written int64, away []string) (string, error) {
	var pages, rules, changed, exceptions int64
	err := app.DB().NewQuery(`SELECT `+accessRevisionSQL+`,
		(SELECT COUNT(*) FROM {{leafen_database_property_access}}),
		(SELECT COALESCE(SUM([[updated_at]]), 0) FROM {{leafen_database_property_access}}),
		(SELECT COUNT(*) FROM {{leafen_database_property_access_exceptions}})`).Row(&pages, &rules, &changed, &exceptions)
	access := fmt.Sprint(pages, "/", rules, "/", changed, "/", exceptions, "/", written)
	for _, migrationID := range away {
		kept, found, readErr := loadNotionMigrationReportKept(app, migrationID, "''")
		if readErr == nil && found {
			found, readErr = kept.stands(app)
		}
		if err = errors.Join(err, readErr); found {
			access += "/" + migrationID
		}
	}
	return access, err
}

// tellNotionMigrationReportsAgain asks every report kept with what it was made
// of, and says which are away and what kept one from being told.
func (r *durableJobRunner) tellNotionMigrationReportsAgain(ctx context.Context) (away []string, err error) {
	migrations := []string{}
	if err := r.app.DB().NewQuery(`SELECT [[migration_id]] FROM {{` + notionMigrationReportMakingsTable + `}} ORDER BY [[migration_id]]`).
		Column(&migrations); err != nil {
		return nil, err
	}
	failed := []error{}
	for _, migrationID := range migrations {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		// A defect in one is its own; the others are told all the same.
		stands := true
		if err := guardedError(r.app, "import report told again", func() (err error) {
			stands, err = r.tellNotionMigrationReportAgain(ctx, migrationID)
			return err
		}); err != nil {
			failed = append(failed, fmt.Errorf("%s: %w", migrationID, err))
		} else if !stands {
			away = append(away, migrationID)
		}
	}
	return away, errors.Join(failed...)
}

// notionMigrationReportKept is a report as it is kept with what it was made of.
type notionMigrationReportKept struct {
	PageID      string `db:"page_id"`
	WorkspaceID string `db:"workspace_id"`
	Heard       string `db:"heard"`
	Makings     []byte `db:"makings"`
}

func loadNotionMigrationReportKept(app core.App, migrationID, makings string) (notionMigrationReportKept, bool, error) {
	kept := notionMigrationReportKept{}
	found, err := queryOne(app.DB().NewQuery(`
		SELECT [[page_id]], [[workspace_id]], [[heard]], `+makings+` AS [[makings]] FROM {{`+notionMigrationReportMakingsTable+`}} WHERE [[migration_id]]={:id}
	`).Bind(dbx.Params{"id": migrationID}), &kept)
	return kept, found, err
}

// stands is whether the report's page is where it is told again: out of the
// trash, and in the workspace it is of.
func (kept notionMigrationReportKept) stands(app core.App) (bool, error) {
	workspace := ""
	stands, err := queryRow(app.DB().NewQuery(`SELECT [[workspace]] FROM {{leafen_pages}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": kept.PageID}), &workspace)
	if err != nil || !stands || workspace != kept.WorkspaceID {
		return false, err
	}
	away, err := notionImportPageTakenAway(app, kept.PageID)
	return !away, err
}

// tellNotionMigrationReportAgain makes a report anew where those who read its
// page open more, or less, than when it was last told. One in the trash or
// moved to another workspace is left as it is, and said not to stand.
func (r *durableJobRunner) tellNotionMigrationReportAgain(ctx context.Context, migrationID string) (stands bool, err error) {
	notionMigrationReportWrites.Lock()
	defer notionMigrationReportWrites.Unlock()
	kept, found, err := loadNotionMigrationReportKept(r.app, migrationID, "[[makings]]")
	if err != nil || !found {
		return true, err
	}
	if stands, err := kept.stands(r.app); err != nil || !stands {
		return stands, err
	}
	makings, err := unpackNotionMigrationReportMakings(kept.Makings)
	if err != nil {
		return true, err
	}
	told, err := makings.tell(newNotionMigrationReportHearing(r.app, makings.Owner, makings.WorkspaceID, kept.PageID))
	if err != nil || told.Heard == kept.Heard {
		return true, err
	}
	workspace, err := r.app.FindRecordById(workspacesCollection, kept.WorkspaceID)
	if err != nil {
		return true, err
	}
	system := systemJobSubjectFor(workspace)
	if err := r.writeNotionMigrationReportPage(ctx, notionMigrationReportPageWrite{
		JobID: makings.JobID, MigrationID: migrationID, PageID: kept.PageID, Writer: system.actorID(), Reader: makings.Owner,
		Upkeep: true, Markdown: told.Markdown, Authorize: systemPageBodyWrite(system, kept.PageID),
	}); err != nil {
		return true, err
	}
	makings.Report.Reported = notionMigrationReportedAsTold(makings.Report.Reported, told.Reported)
	return true, keepNotionMigrationReportMakings(r.app, makings, kept.PageID, told.Heard)
}
