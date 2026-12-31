package app

import (
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/meant"
)

// An action that has records kept for a shorter time than they are now lets
// go of those past it, and no longer period set later brings them back. Its
// question said of a year of page analytics cut to a month that it could be
// changed back later, and of the audit log nothing. So one that shortens is
// final, and says what goes and how much of it there is now; one that keeps
// them as long, longer or for good is asked as any setting is.

// mcpShorterPeriod is how a route sets for how long an organization keeps
// some of its records.
type mcpShorterPeriod struct {
	// now is how many days they are kept, 0 for good.
	now func(app core.App, organizationID string) (int, error)
	// past reads the records from before a time ({:cutoff}) that no legal
	// hold keeps, as what lets go of them does.
	past func() string
	// gone says what goes, of so many days.
	gone mcpWords
}

var (
	mcpFeedPeriod = mcpShorterPeriod{
		now: func(app core.App, organizationID string) (int, error) {
			kept, err := loadOrganizationActivityRetention(app, organizationID)
			return kept.FeedDays, err
		},
		past: func() string {
			return `SELECT 1 FROM {{leafen_workspaces}} [[past_workspace]] JOIN {{leafen_workspace_activity}} [[past]] ON [[past]].[[workspace_id]] = [[past_workspace]].[[id]]
			WHERE [[past_workspace]].[[organization]] = {:organization} AND [[past]].[[last_at]] < {:cutoff} AND NOT ` +
				legalHoldKeepsSQL(legalHoldRecordSQL{Organization: "[[past]].[[organization_id]]", Workspace: "[[past]].[[workspace_id]]",
					Pages: []string{"[[past]].[[page_id]]"}, People: []string{"[[past]].[[actor_id]]"}})
		},
		gone: mcpWords{"%s 지난 업데이트 피드 기록은 영구 삭제되고, 기간을 다시 늘려도 돌아오지 않습니다.",
			"Updates feed entries older than %s are deleted for good, and a longer period later doesn’t bring them back."},
	}
	mcpAnalyticsPeriod = mcpShorterPeriod{
		now: func(app core.App, organizationID string) (int, error) {
			kept, err := loadOrganizationActivityRetention(app, organizationID)
			return kept.AnalyticsDays, err
		},
		past: func() string {
			return `SELECT 1 FROM {{leafen_workspaces}} [[past_workspace]] JOIN {{leafen_page_interactions}} [[past]] ON [[past]].[[workspace_id]] = [[past_workspace]].[[id]]
			WHERE [[past_workspace]].[[organization]] = {:organization} AND [[past]].[[interaction_type]] = 'page.viewed' AND [[past]].[[occurred_at]] < {:cutoff} AND NOT ` +
				legalHoldKeepsSQL(legalHoldRecordSQL{Organization: "[[past]].[[organization_id]]", Workspace: "[[past]].[[workspace_id]]",
					Pages: []string{"[[past]].[[page_id]]"}, People: []string{"[[past]].[[user_id]]"}})
		},
		gone: mcpWords{"%s 지난 페이지 조회 기록과 분석은 영구 삭제되고, 기간을 다시 늘려도 돌아오지 않습니다.",
			"Page views and analytics older than %s are deleted for good, and a longer period later doesn’t bring them back."},
	}
	mcpAuditLogPeriod = mcpShorterPeriod{
		now: func(app core.App, organizationID string) (int, error) {
			kept, err := loadOrganizationAuditRetentionPolicy(app, organizationID)
			return kept.RetentionDays, err
		},
		past: func() string {
			return `SELECT 1 FROM {{leafen_organization_audit_events}} [[past]] WHERE [[past]].[[organization_id]] = {:organization} AND [[past]].[[created]] < {:cutoff} AND NOT ` +
				legalHoldKeepsSQL(legalHoldRecordSQL{Organization: "[[past]].[[organization_id]]", Workspace: "[[past]].[[workspace_id]]",
					Pages:  []string{"[[past]].[[subject_id]]", "json_extract([[past]].[[metadata_json]], '$.pageId')"},
					People: []string{"[[past]].[[actor_id]]"}})
		},
		gone: mcpWords{"%s 지난 감사 로그 기록은 영구 삭제되고, 기간을 다시 늘려도 돌아오지 않습니다.",
			"Audit log entries older than %s are deleted for good, and a longer period later doesn’t bring them back."},
	}

	// How many there are now: none, some, or more than are counted.
	mcpPastNone = mcpWords{"지금 해당하는 기록은 없습니다.", "There are none that old now."}
	mcpPastSome = mcpWords{"지금 해당하는 기록: %s개", "Entries that old now: %s"}
	mcpPastMany = mcpWords{"지금 해당하는 기록: %s개 이상", "Entries that old now: %s or more"}
)

// mcpPastCounted is the most records past a period counted for its question.
const mcpPastCounted = 10_000

// mcpActionPeriodSet is the period a request sets, in days, and of what.
func mcpActionPeriodSet(operation string, body []byte) (mcpShorterPeriod, int, bool) {
	switch operation {
	case "POST " + organizationSettingsMutationPath:
		sent := organizationSettingsMutationInput{}
		if json.Unmarshal(body, &sent) != nil {
			return mcpShorterPeriod{}, 0, false
		}
		days, err := strconv.Atoi(sent.Value)
		switch sent.Action {
		case organizationSettingsActionFeedRetention:
			return mcpFeedPeriod, days, err == nil
		case organizationSettingsActionAnalyticsRetention:
			return mcpAnalyticsPeriod, days, err == nil
		}
	case "PUT " + auditRetentionUpdatePath:
		sent := auditRetentionUpdateInput{}
		return mcpAuditLogPeriod, sent.RetentionDays, json.Unmarshal(body, &sent) == nil
	}
	return mcpShorterPeriod{}, 0, false
}

// mcpActionShortens is the period a request makes shorter than it is, and
// whose, false for any other request. One whose period now can't be read is
// asked about as one that shortens it.
func mcpActionShortens(app core.App, operation, preview string) (period mcpShorterPeriod, days int, organizationID string, shortens bool) {
	path, body := mcpActionRequestParts(preview)
	period, days, sets := mcpActionPeriodSet(operation, body)
	if !sets || days <= 0 {
		return period, days, "", false
	}
	for _, value := range mcpActionPathValues(operation, path) {
		if value[0] == "organizationId" {
			organizationID = value[1]
		}
	}
	now, err := period.now(app, organizationID)
	return period, days, organizationID, err != nil || now == 0 || days < now
}

// mcpActionFinalNow says the action can't be undone once done, by what it
// does (mcpActionFinal) or as things are now.
func mcpActionFinalNow(app core.App, operation, preview string) bool {
	if _, body := mcpActionRequestParts(preview); mcpActionFinal(operation, body) {
		return true
	}
	_, _, _, shortens := mcpActionShortens(app, operation, preview)
	return shortens
}

// mcpShorterPeriodLines are what an action that shortens a period deletes,
// none for any other.
func mcpShorterPeriodLines(app core.App, operation, preview, language string) []meant.Line {
	period, days, organizationID, shortens := mcpActionShortens(app, operation, preview)
	if !shortens {
		return nil
	}
	said := mcpWords{fmt.Sprintf("%d일이", days), fmt.Sprintf("%d days", days)}
	if days == 1 {
		said[1] = "1 day"
	}
	lines := []meant.Line{mcpWords{fmt.Sprintf(period.gone[0], said[0]), fmt.Sprintf(period.gone[1], said[1])}.line(language)}
	count := 0
	// dropped read: the question goes without how many; what goes is said above
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM (` + period.past() + ` LIMIT {:most})`).Bind(dbx.Params{
		"organization": organizationID, "cutoff": activityRetentionCutoff(days, time.Now()), "most": mcpPastCounted,
	}).Row(&count); err != nil {
		return lines
	}
	if count == 0 {
		return append(lines, mcpPastNone.line(language))
	}
	words, number := mcpPastSome, databaseFormulaGroupThousands(strconv.Itoa(count))
	if count >= mcpPastCounted {
		words = mcpPastMany
	}
	return append(lines, mcpWords{fmt.Sprintf(words[0], number), fmt.Sprintf(words[1], number)}.line(language))
}
