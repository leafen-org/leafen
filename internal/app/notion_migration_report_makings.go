package app

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a migration's report is made of, kept beside it: what the run read,
// did and found, whoever may read it. The report is made of it by asking, of
// each thing it speaks of, whether those who read the report's page may hear
// it (notion_migration_told.go), so that once something is closed, or opened
// again, it is made anew (notion_migration_report_told_again.go) though what
// the run left behind is long gone (notion_import_retention.go).
//
// It holds what is closed to some. Nothing reads it but the making of its
// report: no answer, search, export, Leafen file or log. It goes with the
// report's page, stays in its workspace when the page is moved to another, and
// is on a backup and a standby as the rest of the database is.

type notionMigrationReportMakings struct {
	MigrationID, JobID, Owner, WorkspaceID string
	Language                               string
	Revision                               int
	// When it was written, on the clock of the person whose move it is.
	At       int64
	TimeZone string

	Plan             notionMigrationPlan
	Summary          notionMigrationSummary
	Report           notionMigrationRunReport
	Job              notionImportJob
	Origin           notionMigrationOrigin
	NotGiven         []notionMigrationNotGiven
	ImporterAuthored int
	Details          notionMigrationReportDetails
	Cleanup          []notionMigrationCleanupDatabase
	// What the run made of the source's databases and properties, and which
	// properties hold the files it names.
	Made        notionMigrationPlanMade
	FileColumns map[string][]string
}

// notionMigrationReportTold is a report as those who read its page may hear it.
type notionMigrationReportTold struct {
	Markdown string
	// Left is how much its lines say couldn't move as it was.
	Left     int
	Touched  notionMigrationTouchedPlaces
	Renamed  notionMigrationRenamedPages
	Reported []notionMigrationReportedProperty
	// Heard is what they were found to open, in short.
	Heard string
}

// tell makes the report for those who hear it.
func (makings notionMigrationReportMakings) tell(hearing *notionMigrationHearing) (notionMigrationReportTold, error) {
	told, details, report := notionMigrationReportTold{}, makings.Details, makings.Report
	zone := personZoneLocation(makings.TimeZone)
	details.Place = zone
	if err := details.toldTo(hearing, makings.Made, makings.FileColumns); err != nil {
		return told, err
	}
	var err error
	if report.Reported, err = notionMigrationReportedTold(
		hearing, storedNotionMigration{ID: makings.MigrationID, ImportJobID: makings.JobID}, report.Reported); err != nil {
		return told, err
	}
	origin, notGiven := makings.Origin, notionMigrationNotGivenTold(hearing, makings.NotGiven)
	origin.Losses = notionMigrationLossesTold(hearing, origin.Losses)
	cleanup := notionMigrationCleanupLines(makings.Language, makings.Cleanup, zone, hearing)
	// How much couldn't move as it was is counted by the lines that say it.
	told.Left = renderNotionMigrationReportNotMoved(func(string, ...any) {}, makings.Language, notionMigrationReportText[makings.Language],
		makings.Plan, makings.Summary, report, makings.Job, origin, makings.ImporterAuthored, details)
	report.LeftOut = &told.Left
	told.Markdown = renderNotionMigrationReport(makings.Language, makings.Revision, makings.Plan, makings.Summary, report, makings.Job, origin,
		time.UnixMilli(makings.At).In(zone), notGiven, makings.ImporterAuthored, details) + renderNotionMigrationCleanup(makings.Language, cleanup)
	if told.Markdown, err = notionMigrationReportTemplateMentions(hearing, makings.Language, told.Markdown); err != nil {
		return told, err
	}
	told.Touched, told.Renamed, told.Reported = details.Touched, details.Renamed, report.Reported
	told.Heard, err = hearing.heard()
	return told, err
}

// packed is them as they are kept.
func (makings notionMigrationReportMakings) packed() ([]byte, error) {
	var held bytes.Buffer
	writer := gzip.NewWriter(&held)
	if err := json.NewEncoder(writer).Encode(makings); err != nil {
		return nil, err
	}
	err := writer.Close()
	return held.Bytes(), err
}

func unpackNotionMigrationReportMakings(held []byte) (notionMigrationReportMakings, error) {
	makings := notionMigrationReportMakings{}
	reader, err := gzip.NewReader(bytes.NewReader(held))
	if err != nil {
		return makings, err
	}
	if err := json.NewDecoder(reader).Decode(&makings); err != nil {
		return makings, err
	}
	_, err = io.Copy(io.Discard, reader)
	return makings, err
}

// keepNotionMigrationReportMakings keeps them with the report they made, and
// what its readers were found to open, "" until the page says so.
func keepNotionMigrationReportMakings(app core.App, makings notionMigrationReportMakings, pageID, heard string) error {
	held, err := makings.packed()
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`
		INSERT INTO {{` + notionMigrationReportMakingsTable + `}} ([[migration_id]],[[workspace_id]],[[page_id]],[[heard]],[[makings]])
		VALUES ({:migration},{:workspace},{:page},{:heard},{:makings})
		ON CONFLICT ([[migration_id]]) DO UPDATE SET [[page_id]]=excluded.[[page_id]], [[heard]]=excluded.[[heard]], [[makings]]=excluded.[[makings]]
	`).Bind(dbx.Params{
		"migration": makings.MigrationID, "workspace": makings.WorkspaceID, "page": pageID, "heard": heard, "makings": held,
	}).Execute()
	return err
}

// heardNotionMigrationReport keeps what a report's readers were found to open,
// once its page says what they may hear.
func heardNotionMigrationReport(app core.App, migrationID, heard string) error {
	_, err := app.DB().NewQuery(`UPDATE {{` + notionMigrationReportMakingsTable + `}} SET [[heard]]={:heard} WHERE [[migration_id]]={:migration}`).
		Bind(dbx.Params{"heard": heard, "migration": migrationID}).Execute()
	return err
}

// readNotionMigrationReportMakings gathers them as the run's report is written.
func readNotionMigrationReportMakings(
	app core.App, job storedJob, payload notionImportJobPayload, stored storedNotionMigration, roots []notionImportRoot, now time.Time,
) (notionMigrationReportMakings, error) {
	makings := notionMigrationReportMakings{
		MigrationID: stored.ID, JobID: job.ID, Owner: job.Owner, WorkspaceID: job.WorkspaceID,
		Revision: stored.PlanRevision, At: now.UnixMilli(), TimeZone: loadAccountTimeZone(app, job.Owner), Report: emptyNotionMigrationRunReport(),
	}
	if err := json.Unmarshal([]byte(stored.PlanJSON), &makings.Plan); err != nil {
		return makings, err
	}
	if err := json.Unmarshal([]byte(stored.RunReport), &makings.Report); err != nil {
		return makings, err
	}
	var err error
	if makings.Summary, err = loadNotionMigrationSummary(app, stored); err != nil {
		return makings, err
	}
	// What Notion can't give is reported where the plan brings it, as the
	// plan's agenda lists it.
	check, err := checkNotionMigrationPlan(app, stored, makings.Summary, makings.Plan)
	if err != nil {
		return makings, err
	}
	makings.Summary.Issues = check.Agenda
	if makings.Job, err = notionImportResponse(app, job.ID, job.Owner, job.WorkspaceID); err != nil {
		return makings, err
	}
	if makings.Language, err = serverTextLanguage(app, job.Owner, nil); err != nil {
		return makings, err
	}
	if makings.Origin, err = readNotionMigrationOrigin(app, job, payload, stored.ConnectionID, makings.Language); err != nil {
		return makings, err
	}
	details, err := loadNotionMigrationReportDetails(app, job.ID, stored.ID)
	if err != nil {
		return makings, err
	}
	if payload.MigrationRerunSince > 0 {
		if makings.NotGiven, err = notionMigrationPagesNotGiven(app, job.ID, stored.ID); err != nil {
			return makings, err
		}
		if details.Renamed, err = loadNotionMigrationRenamedPages(app, job.Owner, job.ID, stored.ID); err != nil {
			return makings, err
		}
	}
	if makings.ImporterAuthored, err = notionImportRowsAuthoredByImporter(
		app, job.WorkspaceID, job.ID, stored.ID, makings.Origin.Tool, makings.Plan.People); err != nil {
		return makings, err
	}
	if details.Touched, err = loadNotionMigrationTouchedPlaces(app, job.Owner, job.WorkspaceID, payload.Touched); err != nil {
		return makings, err
	}
	if makings.Made, err = loadNotionMigrationPlanMade(app, job.ID, makings.Plan); err != nil {
		return makings, err
	}
	if makings.FileColumns, err = loadNotionMigrationFileColumns(app, job.ID, details.Files); err != nil {
		return makings, err
	}
	if makings.Cleanup, err = loadNotionMigrationCleanup(app, job.ID, makings.Plan, makings.Summary, now); err != nil {
		return makings, err
	}
	details.Expected, details.AfterScan, details.NotInvited = &check.Expected, payload.AfterScan, payload.notionMigrationPeoplePassed
	if details.UnknownWriters, err = notionMigrationUnknownWriters(app, job.WorkspaceID, stored.ID); err != nil {
		return makings, err
	}
	if details.InviteMail, err = notionMigrationInviteMailOf(app, job.WorkspaceID, makings.Plan, makings.Summary); err != nil {
		return makings, err
	}
	if details.BeyondScan, err = notionMigrationBeyondScan(app, stored.ID, roots); err != nil {
		return makings, err
	}
	// Nor is the plan's count, made once, held against a move made again after
	// one that finished: it reads what is there now, or another bundle than the
	// one scanned (2026-12-30: the window's end said a plan of 2 rows beside the
	// 7 it moved). One that goes on from a first that stopped is the move planned.
	details.BeyondScan = details.BeyondScan || payload.lastDone() > 0
	for index := range details.Files {
		details.Files[index].URLCipher = "" // an address to copy it from, which no report says
	}
	makings.Details = details
	return makings, nil
}
