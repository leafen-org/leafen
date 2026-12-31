package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A migration is one road that ends on its own (2026-11-16: in a real move
// the person had to step in eight times — the run ended at making the
// content, formats, templates and the check against Notion were steps after
// it that the agent could leave out, and the status said where the run was,
// never what was still to do). Its status says where the road is and what is
// still to do on it, in the road's order:
//
//	connect → scan → one confirmation → run (content, formats, templates,
//	comments) → the check against Notion → one report → finish
//
// Leafen runs what it can itself; the agent's part is the confirmation, the
// report and the finish, and between them nothing waits on the person.
//
// The status says facts, short, each time it is asked (2026-11-23: answers
// of 3–5 KB repeated every stage still to come and told the agent its turn
// and tone — "don't end your turn", "tell them first, as it is", "say no
// other time", "don't send them progress messages" — which an agent minding
// several things can't keep, and a careful one distrusts): the stage now,
// the one time left (notion_migration_time_said.go), where the person
// watches it, what Leafen tells them itself, what waiting can do, and why a
// run ended or stopped. The stages still to come are said once, as the run
// starts (its answer), and with detail (mcp_answer_rule.go: an answer says
// what is so and leads only to Leafen's own tools).

// notionMigrationFlowNext is what is left on a migration's road, and where it
// is; steps says the run's stages still to come, and runRead that the agent
// read the guide's part on the run lately (notion_migration_guide_read.go).
func notionMigrationFlowNext(app core.App, ownerID string, migration notionMigration, job *notionImportJob, steps, runRead bool) string {
	switch {
	case migration.Status == notionMigrationStatusScanning:
		return "The scan isn't done: leafen_notion_migration_scan goes on with it, until its status is scanned."
	case migration.RunState == notionMigrationRunRunning:
		return notionMigrationRunningNext(app, ownerID, migration, job, steps)
	case migration.RunState == notionMigrationRunDone:
		return notionMigrationDoneNext(migration, runRead)
	case migration.RunState == notionMigrationRunFailed:
		started, stopped := int64(0), migration.RunEndedAt
		// dropped read: words only; unread, the run's start goes unsaid
		if stored, err := loadStoredJob(app, migration.ImportJobID, ownerID); err == nil {
			started = stored.Created
		}
		return notionMigrationStoppedNext(migration, job, started, stopped, notionMigrationRunAgainSentence(app, ownerID, migration))
	}
	return "Not running yet: leafen_notion_migration_plan's confirm is the one confirmation (where the move goes, the Notion people no member stands for, what moves), " +
		"each with a recommendation; the answer goes into the plan, and leafen_notion_migration_run runs it on the person's yes."
}

// notionMigrationRunningNext says where a run is: its stage, how its time
// stands against the time said, with why when it is far from it, and — once,
// or with detail — what it still does on its own; led by what its stage_line
// is, a fact, as every answer read while the run goes says it
// (notion_migration_person_lines.go). How far it is and the time left are
// said as where they show (notionMigrationRunningFacts), not as numbers: an
// answer read in the middle of the agent's turn that carried them was passed
// on to the person at each status (2026-12-02, isolated agents, Korean and
// Japanese), while Leafen's window and inbox already say them.
func notionMigrationRunningNext(app core.App, ownerID string, migration notionMigration, job *notionImportJob, steps bool) string {
	next := "Running."
	// dropped read: words only; unread, the stage goes unsaid
	if stored, err := loadStoredJob(app, migration.ImportJobID, ownerID); err == nil {
		payload := notionImportJobPayload{}
		if json.Unmarshal([]byte(stored.PayloadJSON), &payload) == nil {
			stage := notionImportStage(app, stored, payload)
			next = "Now: " + notionImportStageName(accountLanguageEn, stage) + "."
			if stage == "comments" && payload.CommentsLast {
				next += " The content is all in Leafen and in its place, for the person to look over; only the comments, the check against Notion and the report are left."
			}
			if after := notionMigrationStepsAfter(payload.notionMigrationRunOrder, stage, payload.MigrationRerunSince > 0); steps && len(after) > 0 {
				next += " Then, on its own: " + strings.Join(after, ", ") + "."
			}
		}
	}
	if job != nil {
		if where := notionImportProgressText(*job, time.Now()); where != "" {
			next += " " + where
		}
	}
	// The person's language, and Korean or English for the server's words
	// (serverTextLanguage): the stage's line goes by the first
	// (notion_migration_person_lines.go).
	person := personLanguageCode(app, ownerID, nil)
	language := textLanguageOfCode(person)
	lead := ""
	if notionMigrationStageLine(person, notionMigrationStatusStage(migration, job)) != "" {
		lead = notionMigrationStageLineSaid(person) + ". "
	}
	return lead + next + notionMigrationEstimateNextOf(migration.RunReport.Estimate, language) + notionMigrationRunningFacts
}

// notionMigrationRunningFacts is what holds through a run: Leafen tells the
// person of each stage itself, its notices opening their live view, while the
// agent follows the run (notion_migration_person_lines.go; 2026-11-21: an
// agent ran the move, said the inbox would tell them, and gave the link only
// when asked where to see it; 2026-11-19: the window said the agent was on it
// while it idled, so Leafen's import window says itself that Leafen goes on
// alone and the person tells their agent the end, migration.agentRunning).
const notionMigrationRunningFacts = " How far it is and the time left show in Leafen's import window as they change, and each stage's notice says the time left then; " +
	"detail true gives them here too (import.progress, stage_line). " +
	"Leafen tells the person itself, in their inbox and by push, as each stage ends — each notice opening their live view — and when the move is done or stops; " +
	"nothing waits on them. pages_link, once there, is the moved content to look over meanwhile. wait_seconds (at most 45) answers as soon as the run ends. " +
	"The move goes on in Leafen without this conversation: its window tells the person they can close it, and that once it is done they tell their agent, which then checks the result and reports."

// notionMigrationEstimateNext is how a running migration's time stands, with
// the line why in English (notionMigrationEstimateNextOf).
func notionMigrationEstimateNext(estimate *notionMigrationEstimate) string {
	return notionMigrationEstimateNextOf(estimate, accountLanguageEn)
}

// notionMigrationEstimateNextOf is how a running migration's time stands
// against the time said at the start: within it, or, when the one time left
// Leafen's screen and the person's inbox show (notion_migration_time_left.go)
// is far from it, why — the line the screen and the inbox show beside it
// (notion_migration_time_said.go), in the person's language. The time left
// itself is where it shows (notionMigrationRunningFacts). Leafen weighs the
// time itself; the counts don't make another.
func notionMigrationEstimateNextOf(estimate *notionMigrationEstimate, language string) string {
	if estimate == nil || estimate.EndsAt == 0 {
		return ""
	}
	now := time.Now()
	// Leafen tells the person itself, as the window does: a later end in
	// its one notice of the time, with push; a sooner one in the heads of its
	// notices, quietly (notion_migration_time_said.go).
	if say := notionMigrationLeftSay(language, *estimate, now); say != "" {
		if notionMigrationFaster(*estimate, now) {
			return fmt.Sprintf(" It ends sooner than said at the start, as Leafen's import window says beside the time left (runReport.estimate.say): %q; "+
				"their inbox's notices keep to the time left.", say)
		}
		return fmt.Sprintf(" It ends later than said at the start: Leafen's inbox tells the person so, with the time left and why, as its import window does "+
			"(runReport.estimate.say): %q", say)
	}
	return " It is within the time said at the start (runReport.estimate)."
}

// notionMigrationStepsAfter names the steps a run still takes after one.
func notionMigrationStepsAfter(order notionMigrationRunOrder, stage string, again bool) []string {
	after, passed := []string{}, false
	for _, step := range notionMigrationRunStepsOf(order) {
		switch {
		case step == stage:
			passed = true
		case passed && (step != "rerun" || again):
			after = append(after, notionImportStageName(accountLanguageEn, step))
		}
	}
	return after
}

// notionMigrationAfterNext is what follows a move from Notion, as the
// report's last line and Leafen's import window say it (migration.afterDone;
// 2026-11-22: after a move both Notion and Leafen got new pages, nobody
// having said that a run again brings Notion's changes or that Notion is
// better left read-only).
const notionMigrationAfterNext = " What follows it, as Leafen's import window says: if the person keeps writing in Notion, running this same migration again — " +
	"Leafen's import screen, Completed › Import changes again, or an agent — brings only what is new or changed; once everything has moved, " +
	"Notion is best made read-only or left. What they write in Leafen doesn't go back to Notion."

// notionMigrationDoneNext is what follows a run that ended: one report to
// the person, then the finish, which gives the structure rights back. It
// says what this answer's state calls for: why the moved counts differ from
// the plan's only when they do, a run again's tally only after one
// (2026-12-11: agents named the done answer's 3 KB of report order and
// every case at once hard to find the next step in). A person who asked to
// move from Notion after the run ended, in a conversation that didn't run
// it, has it read without migration_id (mcp_notion_migration_latest.go),
// which leads with the run again (notionMigrationAskedAgain). Where the agent
// read the guide's part on the run lately, the report's order is its section
// 6's, named in brief.
func notionMigrationDoneNext(migration notionMigration, runRead bool) string {
	// The run checks itself against Notion before it is done; one that ran
	// before the check was a step is checked first.
	verify := migration.RunReport.Verify
	if verify == nil {
		return "Done, but not yet checked against Notion. leafen_notion_migration_verify checks it."
	}
	if next := notionMigrationVerifyNext(*verify); next != notionMigrationVerifiedNext {
		return "Done and checked against Notion (runReport.verify). " + next
	}
	report := "Done and checked against Notion (runReport.verify). Left: one report to the person, with the moved content (" + notionMigrationLinkMark +
		") and the \"Import report\" page (report_link), "
	if runRead {
		return report + "grouped and said as the guide's section 6 says " + notionMigrationGuideReadAgain("run") +
			"; what moved is runReport.moved, the counts Leafen's import window and the report say" + notionMigrationMovedSaid(migration.RunReport) +
			", with the comments it moved (runReport.commentsImported, 0 where Notion gave none left to move)." + notionMigrationAfterNext
	}
	return report + "its first sentence ended as given (how it ended), then grouped as that page is — " +
		"first what Notion didn't give the connection (not_whole.not_given, each with its notion_url in import_issues), to look at before they close Notion, " +
		"then what didn't move at all (files not copied, as file_groups says them; comments Notion didn't give; a people mapping that failed; values sent aside), " +
		"then what didn't come whole, as not_whole says it — the counts Leafen's finish screen and the report show, each item by its say and count — " +
		"then what still differs from Notion (check_groups; a view's says what of its Notion setting didn't come, which list differences gives under dropped, as Notion gives it and as read) and what stays at Leafen's defaults (formats_left_groups, forms), then what moved " +
		"(runReport.moved, the counts Leafen's import window and the report say" + notionMigrationMovedSaid(migration.RunReport) +
		") with the comments it moved (runReport.commentsImported, 0 where Notion gave none left to move), " +
		"what came differently, and what, if anything, is left for them. " +
		"The report page says each kind in one line by its say and count, folding which pages, views or items under it." +
		notionMigrationAfterNext
}

// notionMigrationMovedSaid is why what a run moved differs from what its plan
// brings, when it does (runReport.moved.planned), and a run again's tally of
// what it made new, changed and left as it was; "" for neither.
func notionMigrationMovedSaid(report notionMigrationRunReport) string {
	said := ""
	if moved := report.Moved; moved != nil && moved.Planned != nil {
		fewer, more := notionMigrationMovedDiffers(notionMigrationRunCounts{Pages: moved.Pages, Databases: moved.Databases, Rows: moved.Rows}, *moved.Planned)
		said += "; runReport.moved.planned is what the plan brought"
		if fewer {
			said += "; fewer moved: Notion didn't give them at the run — deleted or moved in Notion since the scan, or a source not shared with this connection"
		}
		if more {
			said += "; more moved: the run found them in rows' bodies beyond the scan, or they were made since"
		}
	}
	if tally := report.Tally; tally != nil && (tally.Changed != notionMigrationTallyCounts{} || tally.Kept != notionMigrationTallyCounts{}) {
		said += "; as a run again, what it made new, changed and left as it was (runReport.tally)"
	}
	if over := report.Overwritten; over != nil {
		said += "; runReport.overwritten is what somebody had changed in Leafen and the source changed too, where the source's version stands now, each with what it said before (was)"
	}
	if report.Corrected > 0 {
		said += "; runReport.corrected views and properties an earlier version of Leafen moved short took the settings they lacked"
	}
	return said
}
