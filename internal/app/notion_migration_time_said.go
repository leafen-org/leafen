package app

import (
	"encoding/json"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A running migration's time left is one number wherever it shows — the
// person's inbox, Leafen's import screen and its Completed row, the agent's
// status answer with its runReport.estimate (2026-11-23: one move said about
// 16 hours in the inbox, 364 minutes and "about 6 hours 4 minutes" in its
// status, and an end about 13 hours away in the same answer's estimate) —
// the run's one reckoning (notionMigrationMinutesLeft), and the line saying
// why it is far from the time said, where it is (notionMigrationLeftSay):
//
//   - the run's pace ends it later than said: the later end's reason
//     (notion_migration_estimate_run.go), which moves the time said;
//   - its pace ends it in less than half the time the end said still leaves:
//     which stage went faster than the longer end it was reckoned at. The
//     end said stands (an earlier end is never promised,
//     notion_migration_estimate_early.go), so this holds as long as the pace
//     does, and goes when the pace comes back near it.
//
// The notices a run leaves in the inbox carry its time left in their head;
// every look at the run keeps those heads to the one number, quietly — no
// push, the notice keeps its time and whether it was read — and the run's
// one notice of its time (the later one) says the line beside it. As the run
// ends, the heads lose their time.

// notionMigrationFasterLeast is how much earlier than the end said the pace
// must end a run before the time left says why: less is a few minutes either
// way near the end.
const notionMigrationFasterLeast = 10 * time.Minute

// notionMigrationFaster reports whether a running migration's pace ends it in
// less than half the time the end said still leaves.
func notionMigrationFaster(estimate notionMigrationEstimate, now time.Time) bool {
	end, paced := notionMigrationShownEnd(estimate)
	if !paced || estimate.EndsAt == 0 {
		return false
	}
	at := now.UnixMilli()
	left, said := end-at, estimate.EndsAt-at
	return said > 0 && left*2 < said && said-left >= notionMigrationFasterLeast.Milliseconds()
}

// notionMigrationFasterStage is the stage that went faster, and whether it
// has ended: the stage a later end was reckoned for, once it ended — it went
// faster than that reckoning, which put the end said where it is (2026-11-23:
// a reading said slower at its start went fast later, and the time left fell
// from 30 minutes to 8 while making had only begun); else the first that
// ended in under half the longer end it was reckoned at; else the one the
// run is in.
func notionMigrationFasterStage(estimate notionMigrationEstimate) (string, bool) {
	order := []string{notionMigrationStageReading, notionMigrationStageCreating, notionMigrationStageComments}
	ended := func(stage string) bool {
		now, of := slices.Index(order, estimate.Stage), slices.Index(order, stage)
		return of >= 0 && (now < 0 || of < now)
	}
	if stage := notionMigrationLaterStage(estimate.Reason); estimate.ChangedAt > 0 && ended(stage) {
		return stage, true
	}
	took := map[string][2]int64{
		notionMigrationStageReading:  {estimate.ReadMs, int64(estimate.ReadMinutes)},
		notionMigrationStageCreating: {estimate.MakeMs, int64(estimate.MakeMinutes)},
		notionMigrationStageComments: {estimate.CommentsMs, int64(estimate.CommentMinutes)},
	}
	for _, stage := range order {
		if ms, minutes := took[stage][0], took[stage][1]; ended(stage) && ms > 0 && minutes > 0 && ms*2 < minutes*time.Minute.Milliseconds() {
			return stage, true
		}
	}
	return estimate.Stage, false
}

// notionMigrationLaterStage is the stage a later end's reason was reckoned
// for (notion_migration_estimate_run.go).
func notionMigrationLaterStage(reason string) string {
	switch reason {
	case "slower_reading", "more_found":
		return notionMigrationStageReading
	case "slower_making":
		return notionMigrationStageCreating
	case "slower_comments":
		return notionMigrationStageComments
	}
	return ""
}

// notionMigrationLeftReason is why a running migration's time left is far
// from the time said, as its estimate's reason: faster_reading,
// faster_creating, faster_comments or faster; the later end's reason; ""
// for none.
func notionMigrationLeftReason(estimate notionMigrationEstimate, now time.Time) string {
	if notionMigrationFaster(estimate, now) {
		switch stage, _ := notionMigrationFasterStage(estimate); stage {
		case notionMigrationStageReading, notionMigrationStageCreating, notionMigrationStageComments:
			return "faster_" + stage
		}
		return "faster"
	}
	if estimate.ChangedAt > 0 {
		return estimate.Reason
	}
	return ""
}

// notionMigrationLeftSay is the line beside a running migration's time left,
// in the person's language: why it is far from the time said; "" when it
// isn't.
func notionMigrationLeftSay(language string, estimate notionMigrationEstimate, now time.Time) string {
	switch {
	case notionMigrationFaster(estimate, now):
		return notionMigrationFasterSaid(estimate, false).in(language)
	case estimate.ChangedAt > 0:
		return estimate.Say
	}
	return ""
}

// notionMigrationFasterSaid is the line for a run whose pace ends it well
// before the end said: which stage went faster; done, for one that ended so.
func notionMigrationFasterSaid(estimate notionMigrationEstimate, done bool) saidWords {
	why := saysPaceFastSoFar
	switch stage, ended := notionMigrationFasterStage(estimate); {
	case stage == notionMigrationStageReading && ended:
		why = saysPaceWasFastReading
	case stage == notionMigrationStageReading:
		why = saysPaceFastReading
	case stage == notionMigrationStageCreating && ended:
		why = saysPaceWasFastMaking
	case stage == notionMigrationStageCreating:
		why = saysPaceFastMaking
	case stage == notionMigrationStageComments && ended:
		why = saysPaceWasFastComments
	case stage == notionMigrationStageComments:
		why = saysPaceFastComments
	}
	if done {
		return saysMigrationWasFasterLine(why)
	}
	return saysMigrationFasterLine(why)
}

// notionMigrationSlowerSaid is the line for a later end: that it takes
// longer and why, with no time of its own. How long it still takes is the
// time left beside it — the run's one reckoning, which the window, the card,
// the Completed row, the notice's head and the agent's next all say
// (notionMigrationMinutesLeft); a count of its own here, taken at the change
// and generous, stood next to it as a second time — "about 35 minutes more,
// about 45 in all" over "about 22 minutes left" — and grew stale as the run
// went on (2026-11-20). It says nothing where its counts weren't kept, as a
// run's begun before they were.
func notionMigrationSlowerSaid(estimate notionMigrationEstimate) saidWords {
	why := saysPaceSlowMaking
	switch estimate.Reason {
	case "more_found":
		if estimate.ReasonFound == 0 {
			return saidWords{}
		}
		why = saysPaceMoreFound(saidCount(estimate.ReasonFound), saidCount(estimate.ReasonCounted))
	case "slower_reading":
		why = saysPaceSlowReading
	case "slower_comments":
		if estimate.ReasonCounted == 0 {
			return saidWords{}
		}
		why = saysPaceSlowComments(estimate.ReasonCounted)
	}
	return saysMigrationSlowerLine(why)
}

// notionMigrationTimeNoticeTitle is the head of a run's one notice of its
// time: later, or sooner, than said; done, as it ended.
func notionMigrationTimeNoticeTitle(faster, done bool) saidWords {
	switch {
	case faster && done:
		return saysMigrationWasFaster
	case faster:
		return saysMigrationFaster
	case done:
		return saysMigrationWasSlower
	}
	return saysMigrationSlower
}

// notionMigrationNoticeHead is a notice's head with a run's time left (left
// minutes, of a run share thousandths gone), or without one (left 0).
func notionMigrationNoticeHead(title saidWords, left, share int) saidWords {
	return saidBeside(title, notionMigrationLeft(left, share))
}

// notionMigrationStageNoticeKinds are the stages whose ended notices carry
// a run's time left.
var notionMigrationStageNoticeKinds = []string{notionMigrationStageReading, notionMigrationStageCreating, notionMigrationStageComments}

// keepNotionMigrationNoticeHeads keeps the run's notices to its time left now,
// said beside the share of its time gone as the import screen's bar shows
// it, and its time notice to whether it ends sooner than said, with the line
// why; as the run ends (left 0), the heads without a time, and a done run's
// time notice as it ended. Quietly, writing only what changed.
func keepNotionMigrationNoticeHeads(
	app core.App, job storedJob, migrationID string, estimate notionMigrationEstimate, left int, faster, done bool, now time.Time,
) error {
	language, err := serverTextLanguage(app, job.Owner, nil)
	if err != nil {
		return err
	}
	changed, share := int64(0), notionMigrationTimeShare(estimate, now)
	// A bundle's move says its tool where Notion's says Notion (bundle_source_words.go).
	source := moveSourceOf(app, migrationID)
	// A notice from before it kept what it says (noticeSaid) has its words alone.
	set := func(kind string, title, line saidWords) error {
		said := noticeSaying(title, line, source)
		words, err := json.Marshal(title)
		if err != nil {
			return err
		}
		query := `UPDATE {{leafen_notifications}} SET [[title]]={:title}, [[updated_at]]={:now},
				[[preview_spans]]=CASE WHEN [[preview_spans]] LIKE '{"said":%' THEN json_set([[preview_spans]], '$.said.title', json({:words})) ELSE [[preview_spans]] END
			WHERE [[id]]={:id} AND [[title]]<>{:title}`
		params := dbx.Params{"id": appNoticeID("notion-migration-"+kind, migrationID, job.ID), "title": said.titleIn(language, ""), "words": string(words), "now": now.UnixMilli()}
		if !line.nothing() {
			query = `UPDATE {{leafen_notifications}} SET [[title]]={:title}, [[preview]]={:preview}, [[preview_spans]]={:kept}, [[updated_at]]={:now}
				WHERE [[id]]={:id} AND ([[title]]<>{:title} OR [[preview]]<>{:preview})`
			params["preview"], params["kept"] = said.lineIn(language, ""), keptNoticeSaid(said)
		}
		result, err := app.DB().NewQuery(query).Bind(params).Execute()
		if err != nil {
			return err
		}
		if rows, err := result.RowsAffected(); err == nil {
			changed += rows
		}
		return nil
	}
	for _, ended := range notionMigrationStageNoticeKinds {
		title, _ := notionMigrationStageNotice(ended, "")
		if err := set("stage-"+ended, notionMigrationNoticeHead(title, left, share), saidWords{}); err != nil {
			return err
		}
	}
	if estimate.ChangedAt > 0 {
		line := saidWords{}
		switch {
		case (left > 0 || done) && faster:
			line = notionMigrationFasterSaid(estimate, done)
		case left > 0:
			line = notionMigrationSlowerSaid(estimate)
		}
		if err := set("later", notionMigrationNoticeHead(notionMigrationTimeNoticeTitle(faster, done), left, share), line); err != nil {
			return err
		}
	}
	if changed > 0 {
		noteWorkspaceNotices(app, map[[2]string]struct{}{{job.WorkspaceID, job.Owner}: {}})
	}
	return nil
}

// settleNotionMigrationNoticeHeads takes a run's time left out of its
// notices' heads as it ends: done, or stopped or canceled.
func settleNotionMigrationNoticeHeads(app core.App, job storedJob, migrationID string, done bool) error {
	stored, err := loadNotionMigration(app, job.Owner, job.WorkspaceID, migrationID)
	if err != nil {
		return err
	}
	// As stored: an ended run's wire says no later end (notionMigrationWire).
	report := emptyNotionMigrationRunReport()
	if stored.RunReport == "" || json.Unmarshal([]byte(stored.RunReport), &report) != nil || report.Estimate == nil {
		return nil
	}
	// A done run's time notice says it ended sooner than said when it ended
	// well before the end said, else later; a stopped one's keeps its way.
	estimate, now := *report.Estimate, time.Now()
	sooner := notionMigrationFaster(estimate, now)
	if done {
		sooner = estimate.EndsAt-now.UnixMilli() >= notionMigrationFasterLeast.Milliseconds()
	}
	if err := keepNotionMigrationNoticeHeads(app, job, migrationID, estimate, 0, sooner, done, now); err != nil {
		return err
	}
	if !done {
		// A stopped run's notices keep the import window, which says why and
		// how to go on.
		return nil
	}
	top, err := notionMigrationRunTopPage(app, stored, job.ID)
	if err != nil || top == "" {
		return err
	}
	return retargetNotionMigrationNotices(app, job, migrationID, top, now)
}

// retargetNotionMigrationNotices has a done run's stage and time notices open
// the moved content, where they opened the live import window while it ran;
// quietly, as the heads are kept: no push, the notice's time and whether it
// was read stay.
func retargetNotionMigrationNotices(app core.App, job storedJob, migrationID, pageID string, now time.Time) error {
	opened, err := pageNotificationTarget(app, pageID)
	if err != nil || opened == "" {
		return err
	}
	target := workspacePath(app, job.WorkspaceID, opened)
	ids := []any{}
	for _, kind := range append([]string{"later"}, notionMigrationStageKindsNoticed()...) {
		ids = append(ids, appNoticeID("notion-migration-"+kind, migrationID, job.ID))
	}
	result, err := app.DB().NewQuery(`UPDATE {{leafen_notifications}} SET [[target]]={:target}, [[page_id]]={:page}, [[updated_at]]={:now}
		WHERE [[id]] IN ({:a},{:b},{:c},{:d}) AND ([[target]]<>{:target} OR [[page_id]]<>{:page})`).
		Bind(dbx.Params{"target": target, "page": pageID, "now": now.UnixMilli(), "a": ids[0], "b": ids[1], "c": ids[2], "d": ids[3]}).Execute()
	if err != nil {
		return err
	}
	if rows, err := result.RowsAffected(); err == nil && rows > 0 {
		noteWorkspaceNotices(app, map[[2]string]struct{}{{job.WorkspaceID, job.Owner}: {}})
	}
	return nil
}

// notionMigrationStageKindsNoticed are the stage notices' kinds.
func notionMigrationStageKindsNoticed() []string {
	kinds := make([]string, 0, len(notionMigrationStageNoticeKinds))
	for _, ended := range notionMigrationStageNoticeKinds {
		kinds = append(kinds, "stage-"+ended)
	}
	return kinds
}

// settleNotionMigrationNoticeHeadsOfJob settles a canceled import's
// migration notices, if a migration ran it.
func settleNotionMigrationNoticeHeadsOfJob(app core.App, jobID, ownerID string) {
	job, err := loadStoredJob(app, jobID, ownerID)
	// dropped read: notice heads only; unread, they settle at the next notice
	if err != nil {
		return
	}
	payload := notionImportJobPayload{}
	if json.Unmarshal([]byte(job.PayloadJSON), &payload) != nil || payload.MigrationID == "" {
		return
	}
	if err := settleNotionMigrationNoticeHeads(app, job, payload.MigrationID, false); err != nil {
		logDurableJobDiagnostic(app, errorCodeJobRunnerFailed, "", jobID, "notion-migration.notice", "settle", err)
	}
}

// notionMigrationEstimateLeftFields is a running migration's estimate as its
// short status says it: endsAt, the end its time left counts down to, and
// why that is far from the time said (reason, say), with neither the range
// said as it began nor that sentence (minMinutes, maxMinutes; detail gives
// the estimate as stored) — an end 13 hours away beside a time left of six
// said two times at once.
func notionMigrationEstimateLeftFields(fields map[string]any, estimate notionMigrationEstimate, language string, now time.Time) {
	end, _ := notionMigrationShownEnd(estimate)
	fields["endsAt"] = float64(end)
	delete(fields, "minMinutes")
	delete(fields, "maxMinutes")
	fields["say"] = notionMigrationLeftSay(language, estimate, now)
	fields["reason"] = notionMigrationLeftReason(estimate, now)
}
