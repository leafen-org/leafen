package app

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A migration's run that stops says so where the person and their agent look
// — the run's status, the top of its report page and their inbox — with the
// step it stopped at, what it was changing, why in words, whether trying
// again is safe and what to do (2026-11-16: a real run stopped after two
// hours with an error code and a reference only, its report reading as if it
// had ended, and "run it again" read everything from Notion again). Trying
// again goes on from the step that stopped, as the job kept it; a run from
// the start reads all of Notion again and says so.

// notionImportTargetError names what a step was changing when it stopped.
type notionImportTargetError struct {
	kind, id string
	err      error
}

func (e *notionImportTargetError) Error() string { return e.err.Error() }
func (e *notionImportTargetError) Unwrap() error { return e.err }

// notionImportAt names the page, row or block a failed write was for.
func notionImportAt(kind, id string, err error) error {
	if err == nil || id == "" {
		return err
	}
	return &notionImportTargetError{kind: kind, id: id, err: err}
}

// notionImportStage is the step a run's job is at, as its failure names it.
func notionImportStage(app core.App, job storedJob, payload notionImportJobPayload) string {
	switch {
	case payload.Phase == notionImportPhaseScope:
		return "read"
	case payload.StampingRows:
		return "finish"
	case payload.Restructuring:
		steps, err := notionMigrationRestructures(app, job.Owner, payload)
		if err != nil || payload.RestructureIndex >= len(steps) {
			return "plan"
		}
		switch steps[payload.RestructureIndex].Kind {
		case notionMigrationStepComments:
			return "comments"
		case notionMigrationStepMovePage, notionMigrationStepMoveDatabase:
			return "moves"
		case notionMigrationStepPeople:
			return "people"
		case notionMigrationStepPlace, notionMigrationStepRemove:
			return "rerun"
		case notionMigrationStepLedger:
			return "ledger"
		case notionMigrationStepVerify:
			return "verify"
		case notionMigrationStepFormats, notionMigrationStepBundleSettings:
			return "formats"
		case notionMigrationStepReportPage:
			return "report"
		}
		return "plan"
	case payload.Publishing:
		return "publish"
	case payload.Linking || payload.LinkingViews:
		return "link"
	}
	return "make"
}

// notionImportStages name the steps for the agent, and in the report and the
// notice in the person's language.
var notionImportStages = map[string]saidWords{
	"read": saysStagesRead, "make": saysStagesMake, "link": saysStagesLink, "publish": saysStagesPublish, "plan": saysStagesPlan,
	"comments": saysStagesComments, "moves": saysStagesMoves, "people": saysStagesPeople, "rerun": saysStagesRerun, "formats": saysStagesFormats,
	"ledger": saysStagesLedger, "verify": saysStagesVerify, "report": saysStagesReport, "finish": saysStagesFinish,
}

func notionImportStageSaid(stage string) saidWords {
	if said, ok := notionImportStages[stage]; ok {
		return said
	}
	return saysStagesMake
}

func notionImportStageName(language, stage string) string {
	return notionImportStageSaid(stage).in(language)
}

// notionImportFailureCauseReason says in words what a cause the job's own
// code doesn't name was, or "".
func notionImportFailureCauseReason(cause string) string {
	switch cause {
	case errorCodeDatabaseRowPageInTrash, errorCodePageInTrash:
		return "a page or row it was changing had been moved to the trash during the run"
	case errorCodeDatabaseRowPageNotFound, errorCodePageNotFound:
		return "a page or row it was changing had been deleted during the run"
	}
	return ""
}

// notionImportRetrySafe is whether trying the same run again can go through
// as things are, and what to do first when it can't.
func notionImportRetrySafe(code string) (bool, string) {
	switch code {
	case errorCodeNotionMigrationPlanConflict, errorCodeNotionMigrationPlanBlocked, errorCodeNotionMigrationInvalid:
		return false, "the plan has to be checked and agreed again first; then a run from the start"
	case errorCodeNotionImportTokenRejected, errorCodeNotionImportConnectionFailed, errorCodeNotionImportConnectionNotFound:
		return false, "Notion is connected again first, with its token got again in the conversation as at first; then trying again goes on from where it stopped"
	case errorCodeNotionImportScopeFailed:
		return false, "the person shares the pages with the Notion connection again first; then trying again goes on from where it stopped"
	case errorCodeNotionImportProviderBlocked:
		return false, "Notion support lifts the block on the connection's API access first; then trying again goes on from where it stopped"
	}
	return true, ""
}

// notionMigrationRunFailureOf is what a failed run's job says of its stop.
func notionMigrationRunFailureOf(
	app core.App, job storedJob, payload notionImportJobPayload, source, reference, code string, cause error,
) notionMigrationRunFailure {
	failure := notionMigrationRunFailure{
		Stage: notionImportStage(app, job, payload), Code: code, CauseCode: diagnosticCauseCode(cause, code),
		DiagnosticReference: reference, At: time.Now().UTC().UnixMilli(),
	}
	target, refused := &notionImportTargetError{}, &notionImportItemRefusedError{}
	if errors.As(cause, &target) {
		failure.TargetKind, failure.TargetID = target.kind, target.id
	} else if errors.As(cause, &refused) {
		failure.TargetKind, failure.TargetID = refused.source.Kind, refused.source.SourceID
	}
	failure.Reason = notionImportFailureReason(code, source)
	if why := notionImportFailureCauseReason(failure.CauseCode); why != "" && code == errorCodeJobRunnerFailed {
		failure.Reason = why
	}
	// A refusal says what the graph checked and why, another cause its own
	// words (notion_import_left_out.go).
	if words := notionImportRefusalWords(cause); words != "" {
		failure.Reason = "Leafen refused what it was making: " + words
	} else if words := notionImportCauseWords(cause); words != "" {
		failure.Reason += ": " + words
	}
	safe, first := notionImportRetrySafe(code)
	failure.RetrySafe = safe
	stage := notionImportStageName(accountLanguageEn, failure.Stage)
	failure.Retry = "Trying again goes on from " + stage + ": what already moved stays, and nothing done before it is read from Notion or made again."
	if !safe {
		failure.Retry = "Not as things are: " + first + "."
	}
	return failure
}

// recordNotionImportFailure keeps a failed migration run's stop in its
// report, puts it at the top of the report page once the run's pages show,
// and tells the person in their inbox. A plain import's card says its stop
// already (notionImportFailure.ts).
func (r *durableJobRunner) recordNotionImportFailure(ctx context.Context, jobID, reference, code string, cause error) {
	job, err := loadStoredJob(r.app, jobID, "")
	// dropped read: unread, this failure isn't added to the job's record; the job's own failure stands
	if err != nil || job.Kind != notionImportJobKind {
		return
	}
	payload := notionImportJobPayload{}
	if json.Unmarshal([]byte(job.PayloadJSON), &payload) != nil || payload.MigrationID == "" {
		return
	}
	stored, err := loadNotionMigration(r.app, job.Owner, job.WorkspaceID, payload.MigrationID)
	// dropped read: unread, this failure isn't added to the move's record; the job's own failure stands
	if err != nil {
		return
	}
	language, _ := serverTextLanguage(r.app, job.Owner, nil) // dropped read: words only; unread, the source's name takes the default language
	failure := notionMigrationRunFailureOf(r.app, job, payload, stored.from(r.app).in(language), reference, code, cause)
	if err := updateNotionMigrationRunReport(r.app, payload.MigrationID, func(report *notionMigrationRunReport) {
		report.Failure = &failure
	}); err != nil {
		logDurableJobDiagnostic(r.app, code, reference, jobID, "notion-migration.failure", "record", err)
		return
	}
	if payload.Restructuring || payload.StampingRows {
		if err := r.writeNotionMigrationReport(ctx, r.app, job, payload); err != nil {
			logDurableJobDiagnostic(r.app, code, reference, jobID, "notion-migration.failure", "report", err)
		}
	}
	if err := notifyNotionMigrationFailure(r.app, job, payload.MigrationID, failure); err != nil {
		logDurableJobDiagnostic(r.app, code, reference, jobID, "notion-migration.failure", "notice", err)
	}
	if err := settleNotionMigrationNoticeHeads(r.app, job, payload.MigrationID, false); err != nil {
		logDurableJobDiagnostic(r.app, code, reference, jobID, "notion-migration.failure", "notice-heads", err)
	}
}

// notifyNotionMigrationFailure tells the person who ran it in their inbox,
// once for this stop: the report page opens from it while there is one, the
// import screen otherwise.
func notifyNotionMigrationFailure(app core.App, job storedJob, migrationID string, failure notionMigrationRunFailure) error {
	language, err := serverTextLanguage(app, job.Owner, nil)
	if err != nil {
		return err
	}
	report, err := loadNotionMigration(app, job.Owner, job.WorkspaceID, migrationID)
	if err != nil {
		return err
	}
	run := emptyNotionMigrationRunReport()
	if err := json.Unmarshal([]byte(report.RunReport), &run); err != nil {
		return err
	}
	pageID, target := workspaceNoticePagePrefix+job.WorkspaceID, "/settings?section=import&source=notion"
	if run.ReportPageID != "" {
		// dropped read: a notice's link only; unread, it opens the import settings
		if opened, err := pageNotificationTarget(app, run.ReportPageID); err == nil && opened != "" {
			pageID, target = run.ReportPageID, opened
		}
	}
	// Opened in the migration's workspace, whichever the app shows then (person_links.go).
	target = workspacePath(app, job.WorkspaceID, target)
	title, line := notionMigrationStoppedNotice(failure)
	stamp := strconv.FormatInt(failure.At, 10)
	_, err = upsertProductNotifications(context.Background(), app, []productNotificationProjection{productNotificationProjection{
		ID: appNoticeID("notion-migration-failed", migrationID, job.ID, stamp), EventID: appNoticeID("notion-migration-failed-event", job.ID, stamp),
		WorkspaceID: job.WorkspaceID, UserID: job.Owner, ActivityKey: "notion-migration-failed:" + migrationID + ":" + stamp,
		Kind: "system", PageID: pageID, Target: target, OccurredAt: failure.At, Personal: true,
	}.saying(language, title, line, moveSourceOf(app, migrationID))}, failure.At)
	return err
}

type notionMigrationFailureWords struct{ Title, Line string }

// notionMigrationFailureCallout is a stop as the report's first line says
// it, with a link to the page or row it was changing.
func notionMigrationFailureCallout(language string, failure notionMigrationRunFailure) string {
	words := notionMigrationFailureText(language, failure)
	callout := "**" + words.Title + "** — " + words.Line
	if failure.TargetID != "" && (failure.TargetKind == "page" || failure.TargetKind == "row") {
		open := map[string]string{accountLanguageKo: "멈춘 곳 열기"}[language]
		callout += " [" + cmpOr(open, "Open where it stopped") + "](/p/" + failure.TargetID + ")"
	}
	return callout
}

// notionMigrationFailureText is a stop as the report's top says it, in the
// person's language: as their notice does (notionMigrationStoppedNotice), and
// in English with what the agent reads of it, which has more to it.
func notionMigrationFailureText(language string, failure notionMigrationRunFailure) notionMigrationFailureWords {
	title, line := notionMigrationStoppedNotice(failure)
	if language == accountLanguageKo {
		return notionMigrationFailureWords{Title: title.in(language), Line: line.in(language)}
	}
	said := fmt.Sprintf("It stopped while %s: %s.", notionImportStageName(accountLanguageEn, failure.Stage), failure.Reason)
	if failure.RetrySafe {
		said += " " + saysMigrationGoesOnLine.in(language)
	} else {
		said += " Trying again as things are stops at the same place — " + failure.Retry
	}
	return notionMigrationFailureWords{Title: title.in(language), Line: said}
}

// notionMigrationStoppedNotice is a stop as the person's notice says it:
// where, why, and what trying again does.
func notionMigrationStoppedNotice(failure notionMigrationRunFailure) (title, line saidWords) {
	again := saysMigrationStopsAgainLine
	if failure.RetrySafe {
		again = saysMigrationGoesOnLine
	}
	return saysMigrationStopped, saidSentences(saysMigrationStoppedLine(notionImportStageSaid(failure.Stage), notionMigrationStoppedWhy(failure)), again)
}

// notionMigrationStoppedWhy is a stop's reason, as the import window says its
// failures; its code picks it, as the run report keeps the reason in English
// for the agent.
func notionMigrationStoppedWhy(failure notionMigrationRunFailure) saidWords {
	switch failure.CauseCode {
	case errorCodeDatabaseRowPageInTrash, errorCodePageInTrash:
		if failure.Code == errorCodeJobRunnerFailed {
			return saysStoppedTrashed
		}
	case errorCodeDatabaseRowPageNotFound, errorCodePageNotFound:
		if failure.Code == errorCodeJobRunnerFailed {
			return saysStoppedDeleted
		}
	}
	switch failure.Code {
	case errorCodeNotionImportProviderFailed:
		return saysStoppedProvider
	case errorCodeNotionImportProviderBlocked:
		return saysStoppedBlocked
	case errorCodeNotionImportTokenRejected:
		return saysStoppedToken
	case errorCodeNotionImportConnectionFailed, errorCodeNotionImportConnectionNotFound:
		return saysStoppedConnection
	case errorCodeNotionImportScopeFailed:
		return saysStoppedScope
	case errorCodeNotionImportFileCopyRequired, errorCodeNotionImportFilePermanent:
		return saysStoppedFile
	case errorCodeNotionMigrationPlanConflict:
		return saysStoppedPlanChanged
	case errorCodeNotionMigrationPlanBlocked, errorCodeNotionMigrationInvalid:
		return saysStoppedPlanBlocked
	case errorCodeImportedPeopleMappingFailed:
		return saysStoppedPeople
	case errorCodeNotionImportCreateFailed, errorCodeNotionMigrationFailed:
		return saysStoppedCreate
	}
	return saysStoppedLeafen
}

// notionMigrationStoppedNext is what a stopped run's status tells the agent
// to do: why, where, and the two ways on with what each costs — going on
// from where it stopped, about how long that takes, and a run from the start
// with the sentence it says first (again, notion_migration_run_again.go),
// which the agent tells the person before either.
func notionMigrationStoppedNext(migration notionMigration, job *notionImportJob, startedAt, stoppedAt int64, again string) string {
	failure := migration.RunReport.Failure
	code := ""
	if job != nil {
		code = job.ErrorCode
	}
	minutes := ""
	if stoppedAt > startedAt && startedAt > 0 {
		minutes = " (this run went " + notionMigrationDuration(accountLanguageEn, int((stoppedAt-startedAt)/60000+1)) + " before it stopped)"
	}
	resume, step := "", "read"
	if failure != nil {
		step = failure.Stage
	}
	if left := notionMigrationResumeMinutes(migration.RunReport.Estimate, step, job); left > 0 {
		resume = " (about " + notionMigrationDuration(accountLanguageEn, left) + " from there)"
	}
	tell := " Which way, and how long it takes, is the person's choice."
	if again != "" {
		tell = fmt.Sprintf(" Which way, and how long it takes, is the person's choice; a run from the start says first: %q", again)
	}
	if failure == nil {
		return "Stopped: " + notionImportFailureReason(code, migration.Source) + " (" + cmpOr(code, errorCodeJobRunnerFailed) + "); their inbox says so too. " +
			"leafen_notion_migration_run with resume true goes on from where it stopped" + resume +
			"; without resume it reads everything from Notion again" + minutes + ", writing only what changed." + tell
	}
	next := "Stopped while " + notionImportStageName(accountLanguageEn, failure.Stage) + ": " + failure.Reason + " (" + failure.Code
	if failure.CauseCode != "" && failure.CauseCode != failure.Code {
		next += ", cause " + failure.CauseCode
	}
	next += ")"
	if failure.TargetID != "" {
		next += ", at the " + failure.TargetKind + " " + failure.TargetID
	}
	next += "; their inbox and the report page (report_link) say why. "
	if failure.RetrySafe {
		return next + "To go on: leafen_notion_migration_run with resume true" + resume + " — " + failure.Retry +
			" Only if the person wants everything brought from Notion again, leafen_notion_migration_run without resume: it reads all of Notion again" + minutes +
			", and leaves what didn't change as it is, writing only what changed." + tell
	}
	return next + failure.Retry + " Then leafen_notion_migration_run with resume true goes on from where it stopped" + resume +
		"; without resume it reads all of Notion again" + minutes + ", writing only what changed." + tell
}

// resumeNotionMigrationRun has a migration's stopped run try again from the
// step it stopped at.
func resumeNotionMigrationRun(ctx context.Context, app core.App, ownerID, workspaceID, id string) (notionMigration, error) {
	stored, err := loadNotionMigration(app, ownerID, workspaceID, id)
	if err != nil {
		return notionMigration{}, err
	}
	if stored.RunState != notionMigrationRunFailed || stored.ImportJobID == "" {
		return notionMigration{}, errNotionMigrationNothingToResume
	}
	runner, ok := app.Store().Get(durableJobRunnerStoreKey).(*durableJobRunner)
	if !ok || runner == nil {
		return notionMigration{}, errNotionMigrationNothingToResume
	}
	if err := settleNotionMigration(userKeyApp{App: app, ctx: ctx}, stored); err != nil {
		return notionMigration{}, err
	}
	outcome, err := runner.retryNotionImport(ctx, app, stored.ImportJobID, ownerID, workspaceID)
	if err != nil {
		return notionMigration{}, err
	}
	if outcome.missing || outcome.unavailable {
		return notionMigration{}, errNotionMigrationNothingToResume
	}
	runner.notify()
	if stored, err = loadNotionMigration(app, ownerID, workspaceID, id); err != nil {
		return notionMigration{}, err
	}
	return notionMigrationWireWithTop(app, stored)
}

// errNotionMigrationNothingToResume is a migration whose run didn't stop, or
// whose stopped run can't go on (its import was let go): it runs from the start.
var errNotionMigrationNothingToResume = errors.New("notion migration has no stopped run to resume")

// retryNotionImport has a failed import's job try again from where it was:
// over the connection that reaches its source now, unless retention has
// claimed what it made. It writes through app, the request's. An ID that
// isn't the person's own import into this workspace is answered not found
// (retryOwnedStoredJob), with nothing of the job it names read or changed
// first (2026-11-26: an unknown ID reached the left-out step, which read the
// job of any owner and answered its missing row as a 500 "Couldn't restart
// the import.").
func (r *durableJobRunner) retryNotionImport(ctx context.Context, app core.App, jobID, ownerID, workspaceID string) (storedJobControlOutcome, error) {
	if err := carryNotionImportJobOnConnection(ctx, app, jobID, ownerID, workspaceID); err != nil {
		return storedJobControlOutcome{}, err
	}
	outcome, err := r.retryOwnedStoredJob(
		app, jobID, ownerID, notionImportJobKind, workspaceID,
		func(txApp core.App) error {
			if _, authorizeErr := authorizeWorkspace(txApp, ownerID, workspaceID, permissionWorkspaceWrite); authorizeErr != nil {
				return authorizeErr
			}
			job, loadErr := loadStoredJob(txApp, jobID, ownerID)
			if errors.Is(loadErr, sql.ErrNoRows) || loadErr == nil && !ownedJobMatches(job, notionImportJobKind, workspaceID) {
				return nil
			}
			if loadErr != nil {
				return loadErr
			}
			claimed, claimErr := notionImportRetentionOwnsJob(ctx, txApp, jobID)
			if claimErr != nil {
				return claimErr
			}
			if claimed {
				return errNotionImportRetentionClaimed
			}
			// What it left out and hasn't passed yet is tried again
			// (notion_import_left_out.go).
			return retryNotionImportLeftOut(txApp, jobID)
		},
		nil,
	)
	if errors.Is(err, errNotionImportRetentionClaimed) {
		outcome.unavailable = true
		err = nil
	}
	return outcome, err
}

// notionMigrationRunEnd is when a migration's last run ended, its report
// showing a stop only while the run is stopped: trying again takes it away.
// A run's time said — the first, or its later end and why — is said only
// while it goes (2026-11-22: a done move's status still said "예상보다
// 길어지고 있습니다 … 그동안 다른 일을 하셔도 됩니다", which an agent could pass
// on as it was); what the stages took stays, for the run again's estimate.
func notionMigrationRunEnd(stored storedNotionMigration, report *notionMigrationRunReport) int64 {
	if stored.RunState != notionMigrationRunFailed {
		report.Failure = nil
	}
	if stored.RunState != notionMigrationRunRunning && report.Estimate != nil {
		ended := *report.Estimate
		ended.Say, ended.Reason, ended.ChangedAt = "", "", 0
		report.Estimate = &ended
	}
	return notionMigrationRunEndedAt(stored, *report)
}

// notionMigrationRunEndedAt is when a migration's last run ended, done or
// stopped; 0 while one runs or before any. A plan saved since moves the
// migration's updated time and not this (2026-11-13: the 완료됨 row's
// "완료 · 시각" followed an agent's plan change). A run done before its
// report kept the time ended when its job last changed.
func notionMigrationRunEndedAt(stored storedNotionMigration, report notionMigrationRunReport) int64 {
	switch stored.RunState {
	case notionMigrationRunDone:
		return cmp.Or(report.EndedAt, stored.JobChanged, stored.UpdatedAt)
	case notionMigrationRunFailed:
		return cmp.Or(stored.JobChanged, stored.RunStarted, stored.UpdatedAt)
	}
	return 0
}
