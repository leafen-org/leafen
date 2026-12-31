package app

import (
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/countwords"
)

// notionMigrationReportCommentsStopped says in the report that the person
// stopped the comments (notion_migration_comments_stop.go).
var notionMigrationReportCommentsStopped = map[string]string{
	accountLanguageKo: "댓글: 옮기는 도중에 멈추셨습니다. 그때까지 옮긴 댓글은 남고, 나머지는 Notion에 있습니다. 다시 실행하면 댓글을 처음부터 다시 묻습니다.",
	accountLanguageEn: "Comments: stopped on the way, as asked. The comments moved until then stay; the rest are in Notion. A run again asks for comments again from the start.",
}

// notionMigrationReportCommentsNone says in the report that a run asked
// for comments and moved none — Notion gave none, or a run before moved them
// (they count once): Notion gives a connection only the discussions not
// resolved, so one resolved stays in Notion (2026-11-16: a
// real run asked 11,300 blocks and moved 0 while its top page had a
// discussion, and its report said nothing of comments' count; a resolved
// discussion on a synthetic page — Notion's own record of it resolved —
// came back empty from Notion's comments API, an open one beside it came).
var notionMigrationReportCommentsNone = map[string]string{
	accountLanguageKo: "댓글: 이번 실행에서 새로 옮긴 댓글은 0개입니다 — Notion이 이 연결에 준 해결되지 않은 댓글 가운데 아직 옮기지 않은 것이 없었습니다.",
	accountLanguageEn: "Comments: no new comments moved this run — of the unresolved comments Notion gave this connection, none were left to move.",
}

// notionMigrationReportResolved says in the report how many resolved
// discussions stayed in Notion — its API gives a connection only those not
// resolved — as a reading of the person's Notion counted them on what the
// run moved: some (perhaps more, where the reading couldn't read every
// page), none where it could read all (then nothing is said), or not counted.
var notionMigrationReportResolved = map[string]map[string]string{
	accountLanguageKo: {
		"some":     "해결된 토론 %d개는 Notion이 이 연결에 주지 않아 옮기지 않았으니 Notion에서 확인하세요.",
		"someMore": "해결된 토론 %d개는 Notion이 이 연결에 주지 않아 옮기지 않았습니다. 리펜이 Notion에서 읽지 못한 페이지에 더 있을 수 있으니 Notion에서 확인하세요.",
		"noneRead": "해결된 토론은 Notion이 이 연결에 주지 않습니다. 리펜이 Notion에서 읽은 페이지에는 없었지만 읽지 못한 페이지에 있을 수 있으니 Notion에서 확인하세요.",
		"unknown":  "해결된 토론은 Notion이 이 연결에 주지 않아 옮기지 않았습니다. 리펜이 Notion에서 읽지 않아 몇 개인지 모르니 Notion에서 확인하세요.",
	},
	accountLanguageEn: {
		"some":     "%d resolved discussions didn’t move, as Notion doesn’t give them to a connection; check them in Notion.",
		"someMore": "%d resolved discussions didn’t move, as Notion doesn’t give them to a connection. There may be more on pages Leafen couldn’t read in Notion; check them in Notion.",
		"noneRead": "Notion doesn’t give resolved discussions to a connection. The pages Leafen read in Notion had none, but pages it couldn’t read may; check them in Notion.",
		"unknown":  "Resolved discussions didn’t move, as Notion doesn’t give them to a connection. Leafen didn’t read your Notion, so it doesn’t know how many; check them in Notion.",
	},
}

// notionMigrationReportPageThreads says in the report on how many pages the
// comments left on the page itself came each as a thread of its own: Notion's
// API gives them as one discussion without saying which answers which, and
// a resolved thread's among them while another is open
// (notion_migration_comment_threads.go).
var notionMigrationReportPageThreads = map[string]string{
	accountLanguageKo: "페이지 자체(데이터베이스 페이지는 속성 포함)에 단 댓글은 하나하나 따로 토론으로 들어왔습니다(그런 댓글이 둘 이상인 페이지 %d개). Notion이 이 연결에 그 댓글들을 한 토론으로 주면서 어느 것이 어느 것의 답글인지 알려 주지 않고, 열린 것이 하나라도 있으면 해결된 것까지 주기 때문이니, 답글과 해결 여부는 Notion에서 확인하세요.",
	accountLanguageEn: "Comments left on a page itself (on a database page, on its properties too) came in each as a discussion of its own (pages with more than one: %d). Notion gives them to a connection as one discussion, without saying which answers which and with the resolved ones too while one is open; check their replies and what was resolved in Notion.",
}

// notionMigrationReportCommentLines are the report's lines on comments: those
// that didn't move — none given, those Notion didn't give, a stop — which the
// report says among the first things, and that none moved, when the run
// asked and Notion gave none, with what Notion's comments lack and the
// resolved discussions left, said later — only when the run's plan brought
// comments. How many moved it says with what moved
// (notionMigrationReportCommentsMoved).
func notionMigrationReportCommentLines(
	language string, text map[string]string, report notionMigrationRunReport, tool string, resolved notionMigrationResolvedLeft,
	pageThreads int,
) (missed, said []string) {
	if report.CommentsUnavailable {
		return []string{text["comments"]}, nil
	}
	if tool == "" && report.CommentsImported == 0 && report.CommentsUnreadable == 0 && !report.CommentsStopped &&
		notionMigrationCommentsAsked(report) {
		said = append(said, cmpOr(notionMigrationReportCommentsNone[language], notionMigrationReportCommentsNone[accountLanguageEn]))
	}
	if report.CommentsUnreadable > 0 {
		missed = append(missed, countwords.Sprintf(text["commentsUnreadable"], report.CommentsUnreadable))
	}
	if report.CommentsStopped {
		missed = append(missed, cmpOr(notionMigrationReportCommentsStopped[language], notionMigrationReportCommentsStopped[accountLanguageEn]))
	}
	// Notion gives a block's comments without the text they point at, and
	// only those not resolved.
	asked := notionMigrationCommentsAsked(report) || report.CommentsImported > 0 || report.CommentsUnreadable > 0 || report.CommentsStopped
	if tool == "" && asked {
		line := text["commentsPageOnly"] + " " + notionMigrationReportResolvedSentence(language, resolved)
		if pageThreads > 0 {
			line = strings.TrimSpace(line) + " " + fmt.Sprintf(cmpOr(notionMigrationReportPageThreads[language], notionMigrationReportPageThreads[accountLanguageEn]), pageThreads)
		}
		said = append(said, strings.TrimSpace(line))
	}
	return missed, said
}

// notionMigrationReportToolComments says how many of a tool's bundle's
// comments moved and by whose name they read, and how many of them the
// bundle doesn't say the writer of.
var notionMigrationReportToolComments = map[string]map[string]string{
	accountLanguageKo: {
		"done":    "댓글 %d개를 옮겼습니다. 다른 사람이 쓴 댓글은 쓴 사람의 이름으로 보이고, 이름과 시각이 댓글 첫 줄에 있습니다.",
		"unknown": "그중 %d개는 파일에 쓴 사람의 이름이 없어 ‘알 수 없는 사용자’로 보입니다.",
	},
	accountLanguageEn: {
		"done":    "%d comments moved. One someone else wrote shows its writer’s name, and says who wrote it and when on its first line.",
		"unknown": "Comments shown as by “Unknown user”, as the file doesn’t name who wrote them: %d.",
	},
}

// notionMigrationReportCommentsMoved is the report's line on the comments
// that moved, among what moved (2026-12-30: it stood under what didn't, and
// said each comment names its writer where none did).
func notionMigrationReportCommentsMoved(
	language string, text map[string]string, report notionMigrationRunReport, tool string, unknown int,
) []string {
	if report.CommentsUnavailable || report.CommentsImported == 0 {
		return nil
	}
	if tool == "" {
		return []string{countwords.Sprintf(text["commentsDone"], report.CommentsImported)}
	}
	words := notionMigrationReportToolComments[language]
	if words == nil {
		words = notionMigrationReportToolComments[accountLanguageEn]
	}
	line := countwords.Sprintf(words["done"], report.CommentsImported)
	if unknown > 0 {
		line += " " + fmt.Sprintf(words["unknown"], unknown)
	}
	return []string{line}
}

// notionMigrationUnknownWriters counts the comments a migration moved whose
// writer nothing names.
func notionMigrationUnknownWriters(app core.App, workspaceID, migrationID string) (int, error) {
	count := 0
	err := app.DB().NewQuery(`
		SELECT COUNT(*) FROM {{leafen_notion_migration_ledger}} AS [[ledger]]
		JOIN {{leafen_imported_comment_authors}} AS [[kept]] ON [[kept]].[[comment_id]]=[[ledger]].[[native_id]]
		WHERE [[ledger]].[[migration_id]]={:migrationId} AND [[ledger]].[[kind]]={:kind}
			AND instr([[kept]].[[source_id]], '` + workspaceImportPersonPrefix + `')=1
			AND NOT EXISTS (SELECT 1 FROM {{leafen_workspace_moved_people}} AS [[person]]
				WHERE [[person]].[[workspace_id]]={:workspaceId} AND [[person]].[[person_id]]=[[kept]].[[source_id]] AND [[person]].[[name]]!='')
	`).Bind(dbx.Params{"workspaceId": workspaceID, "migrationId": migrationID, "kind": notionMigrationLedgerComment}).Row(&count)
	return count, err
}

func notionMigrationReportResolvedSentence(language string, resolved notionMigrationResolvedLeft) string {
	words := notionMigrationReportResolved[language]
	if words == nil {
		words = notionMigrationReportResolved[accountLanguageEn]
	}
	switch {
	case !resolved.Counted:
		return words["unknown"]
	case resolved.Count > 0 && resolved.Partial:
		return countwords.Sprintf(words["someMore"], resolved.Count)
	case resolved.Count > 0:
		return countwords.Sprintf(words["some"], resolved.Count)
	case resolved.Partial:
		return words["noneRead"]
	}
	return ""
}

// notionMigrationCommentsAsked is whether a run's plan brought comments: its
// estimate, kept as the run started, gives their minutes only then.
func notionMigrationCommentsAsked(report notionMigrationRunReport) bool {
	return report.Estimate != nil && report.Estimate.CommentMinutes > 0
}
