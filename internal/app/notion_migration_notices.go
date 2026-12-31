package app

import (
	"context"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A migration's run tells the person, in their inbox and by push, as each
// stage ends — Notion read, the content in Leafen, the comments — and when it
// is done, checked against Notion, or stopped (notion_migration_failure.go),
// so nobody has to keep the conversation open, and the agent needn't ask
// every few minutes (2026-11-16: a real move ended with no word from Leafen,
// and its agent posted over twenty progress messages). The run sees its
// stage every half minute (notion_migration_estimate_run.go); when stages
// passed between two looks, the last that ended is told — what comes next
// is the stage it is in now — and once the run is done only the end is.

// notionMigrationStageOrder is the order a run's stages come in.
var notionMigrationStageOrder = []string{
	notionMigrationStageReading, notionMigrationStageCreating, notionMigrationStageComments, notionMigrationStageVerifying,
}

// notifyNotionMigrationStagesEnded tells the person of the last stage that
// ended between the one the run was seen in and the one it is in now (a
// stage passed unseen would say "now making" of content made already).
func notifyNotionMigrationStagesEnded(app core.App, job storedJob, migrationID string, estimate notionMigrationEstimate, from, to string) error {
	start, end := slices.Index(notionMigrationStageOrder, from), slices.Index(notionMigrationStageOrder, to)
	if start < 0 || end <= start {
		return nil
	}
	return notifyNotionMigrationStage(app, job, migrationID, notionMigrationStageOrder[end-1], to, estimate)
}

// notifyNotionMigrationStage tells the person a stage ended, once a run. It
// opens the person's live view of the move, Leafen's import window, while
// the run goes, so they get the link at every stage whatever their agent
// says (agents kept the address to their own thinking); as the run ends,
// the moved content
// (settleNotionMigrationNoticeHeads).
func notifyNotionMigrationStage(app core.App, job storedJob, migrationID, ended, now string, estimate notionMigrationEstimate) error {
	at := time.Now()
	title, line := notionMigrationStageNotice(ended, now)
	// Kept to the time left as the run goes (notion_migration_time_said.go).
	title = notionMigrationNoticeHead(title, notionMigrationMinutesLeft(&estimate, at), notionMigrationTimeShare(estimate, at))
	return upsertNotionMigrationNotice(app, job, migrationID, "stage-"+ended, "", title, line)
}

// notifyNotionMigrationDone tells the person the move is done and how it ended
// (import_ending.go), and opens its report.
func notifyNotionMigrationDone(app core.App, job storedJob, migrationID string) error {
	stored, err := loadNotionMigration(app, job.Owner, job.WorkspaceID, migrationID)
	if err != nil {
		return err
	}
	migration, err := notionMigrationWire(app, stored)
	if err != nil {
		return err
	}
	title, line := saysMigrationDone, notionMigrationEnding(migration.RunReport).saidWithReport()
	// An agent's move goes on in Leafen alone once the agent's turn ends:
	// the person tells it the move ended, and it checks and reports, as the
	// import window says too (NotionMigrationDraftView).
	if stored.AgentHandoff {
		line = saidSentences(line, saysMigrationDoneAgentLine)
	}
	pageID := migration.RunReport.ReportPageID
	if pageID == "" {
		if pageID, err = notionMigrationRunTopPage(app, stored, job.ID); err != nil {
			return err
		}
	}
	// The run's earlier notices lose their time left (notion_migration_time_said.go).
	if err := settleNotionMigrationNoticeHeads(app, job, migrationID, true); err != nil {
		return err
	}
	return upsertNotionMigrationNotice(app, job, migrationID, "done", pageID, title, line)
}

// upsertNotionMigrationNotice puts a run's notice in the person's inbox,
// with a push, once for this run and kind: opening the page when there is
// one, the import screen otherwise.
func upsertNotionMigrationNotice(app core.App, job storedJob, migrationID, kind, pageID string, title, line saidWords) error {
	language, err := serverTextLanguage(app, job.Owner, nil)
	if err != nil {
		return err
	}
	target, noticePage := "/settings?section=import&source=notion", workspaceNoticePagePrefix+job.WorkspaceID
	if pageID != "" {
		// dropped read: a notice's link only; unread, it opens the import settings
		if opened, err := pageNotificationTarget(app, pageID); err == nil && opened != "" {
			target, noticePage = opened, pageID
		}
	}
	// Opened in the migration's workspace, whichever the app shows then (person_links.go).
	target = workspacePath(app, job.WorkspaceID, target)
	now := time.Now().UTC().UnixMilli()
	_, err = upsertProductNotifications(context.Background(), app, []productNotificationProjection{productNotificationProjection{
		ID: appNoticeID("notion-migration-"+kind, migrationID, job.ID), EventID: appNoticeID("notion-migration-"+kind+"-event", job.ID),
		WorkspaceID: job.WorkspaceID, UserID: job.Owner, ActivityKey: "notion-migration-" + kind + ":" + migrationID + ":" + job.ID,
		Kind: "system", PageID: noticePage, Target: target, OccurredAt: now, Personal: true,
		// A bundle's move says its tool where Notion's says Notion (bundle_source_words.go).
	}.saying(language, title, line, moveSourceOf(app, migrationID))}, now)
	return err
}

// notionMigrationStageNotice is what a stage's end says: what is done, then
// what comes. Its head has the run's time left beside it
// (notionMigrationNoticeHead), where it is seen at a glance (2026-11-20: the
// time left at the end of a long line went unseen).
func notionMigrationStageNotice(ended, now string) (title, line saidWords) {
	switch {
	case ended == notionMigrationStageReading:
		return saysMigrationRead, saysMigrationReadLine
	case ended == notionMigrationStageCreating && now == notionMigrationStageComments:
		return saysMigrationMade, saysMigrationMadeCommentsLine
	case ended == notionMigrationStageCreating:
		return saysMigrationMade, saysMigrationMadeLine
	}
	return saysMigrationComments, saysMigrationCommentsLine
}

// notionMigrationLeft is a run's time left (minutes, 0 for none) as its
// notices' heads and its stage lines say it, by the one rule the import
// screen says it by too (notionMigrationAlmostDone): "약 40분 남음"; in its
// last minute, "곧 끝남" once the bar beside it (share, thousandths) is past
// half, else "약 1분 남음" — so the first line, said before any of the run
// has gone (share 0), says about a minute; nothing with none.
func notionMigrationLeft(left, share int) saidWords {
	switch {
	case notionMigrationAlmostDone(left, share):
		return saysLeftSoon
	case left > 0:
		return saysLeftAbout(notionMigrationDurationSaid(left))
	}
	return saidWords{}
}

// notifyNotionMigrationLater tells the person the run ends later than it
// said, why and how long it still takes: one notice a run, which a later
// change rewrites without telling them again, and whose head and line keep
// to the time left as the run goes (notion_migration_time_said.go).
func notifyNotionMigrationLater(app core.App, job storedJob, migrationID string, estimate notionMigrationEstimate, now time.Time) error {
	title := notionMigrationNoticeHead(saysMigrationSlower, notionMigrationMinutesLeft(&estimate, now), notionMigrationTimeShare(estimate, now))
	return upsertNotionMigrationNotice(app, job, migrationID, "later", "", title, notionMigrationSlowerSaid(estimate))
}

// notionMigrationRunTopPage is the page a run made of the migration's first
// root, once it shows: the ledger's, or this run's own before the ledger has
// it — so its link is there as soon as the content is, not only at the end —
// or, before a run's first turn, the stopped runs' it takes over.
func notionMigrationRunTopPage(app core.App, stored storedNotionMigration, jobID string) (string, error) {
	if top, err := notionMigrationImportTop(app, stored); err != nil || top != "" {
		return top, err
	}
	if jobID == "" {
		return "", nil
	}
	if top, err := notionMigrationJobTopPage(app, stored, jobID); err != nil || top != "" {
		return top, err
	}
	return notionMigrationTakenOverTop(app, stored, jobID)
}
