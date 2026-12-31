package app

import (
	"encoding/json"
	"fmt"
	"net/mail"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/countwords"
)

// The migration report says what became of each Notion person and
// integration the scan found that the plan maps to no member, as the plan
// chose (notion_migration_people.go), after the count of pages and rows they
// made or last changed: each outcome once, with how many and their names
// folded under it (notion_migration_report_groups.go). The report is a page,
// read by whoever its place is shared with — a guest, a visitor of a page on the
// web: it names nobody by their address, as it did those it invited
// (2026-12-30). One without a name, or named by an address alone, is counted.
// Whoever runs the move has the addresses in its plan.

var notionMigrationPeopleReportText = map[string]map[string]string{
	accountLanguageKo: {
		"head":                           "Notion 사람과 통합 %d명:",
		notionMigrationChoiceMember:      "멤버와 이음",
		notionMigrationChoiceKeep:        "Notion 이름으로 둠 — 값과 만든 것에 이 이름이 보이고, 값과 멘션은 " + notionMigrationPeoplePlaceLink(accountLanguageKo) + "에서 멤버와 이을 수 있습니다",
		"keepUnnamed":                    "‘알 수 없는 사용자’로 둠 — 파일에 이름이 없습니다. " + notionMigrationPeoplePlaceLink(accountLanguageKo) + "에서 멤버와 이을 수 있습니다",
		notionMigrationChoiceInvite:      "초대함 — 가입하면 값이 그 사람이 됩니다",
		notionMigrationChoiceClear:       "사람 값에서 뺌 — 멘션은 이름 그대로입니다",
		notionMigrationPersonIntegration: "통합 — 만든 것에 연결로 보입니다",
		"integrationClear":               "통합 — 사람 값에서 뺌",
		"nameless":                       "이름 없는 사람 %d명",
		"unnamed":                        "이름을 알 수 없는 사람",
		"group":                          "그중 %[2]d명: %[1]s",
		"notInvited":                     "아직 초대하지 못함 — Notion 이름으로 둠",
		"notInvitedWhy": "Notion 사람 %d명은 대기 중인 초대가 가득 차서(워크스페이스마다 최대 %d명) 아직 초대하지 못했습니다. " +
			"초대받은 사람이 들어오거나, [설정 → 사람](" + notionMigrationPeopleSettings + ")에서 대기 중인 초대를 취소하거나, 관리자가 계정을 만들어 준 뒤 다시 가져오면 남은 사람부터 이어서 초대합니다.",
		"inviteCancelled":  "초대를 취소함 — Notion 이름으로 둠",
		"inviteRefused":    "워크스페이스에 들이지 못함 — Notion 이름으로 둠",
		"inviteRefusedWhy": "Notion 사람 %d명은 이 서버나 그 사람이 속한 조직의 규칙 때문에 워크스페이스에 들이지 못했습니다. 관리자가 규칙을 바꾼 뒤 다시 가져오면 초대합니다.",
	},
	accountLanguageEn: {
		"head":                           "%d Notion people and integrations:",
		notionMigrationChoiceMember:      "matched to a member",
		notionMigrationChoiceKeep:        "kept by their Notion name — their values and what they made show it, and their values and mentions can be matched to a member in " + notionMigrationPeoplePlaceLink(accountLanguageEn),
		"keepUnnamed":                    "kept as “Unknown user” — the file doesn’t name them; they can be matched to a member in " + notionMigrationPeoplePlaceLink(accountLanguageEn),
		notionMigrationChoiceInvite:      "invited — their values become them once they join",
		notionMigrationChoiceClear:       "left out of person values — mentions keep their name",
		notionMigrationPersonIntegration: "an integration — what it made shows it as a connection",
		"integrationClear":               "an integration — left out of person values",
		"nameless":                       "%d without a name",
		"unnamed":                        "someone whose name isn’t known",
		"group":                          "%[2]d of them: %[1]s",
		"notInvited":                     "not invited yet — kept by their Notion name",
		"notInvitedWhy": "%d Notion people weren’t invited yet, as this workspace has as many invitations waiting as it keeps (%d). " +
			"Once those invited have joined, you cancel waiting invitations in [Settings → People](" + notionMigrationPeopleSettings + "), or an administrator makes their accounts, importing again invites the rest from there.",
		"inviteCancelled":  "their invitation was canceled — kept by their Notion name",
		"inviteRefused":    "not let into the workspace — kept by their Notion name",
		"inviteRefusedWhy": "%d Notion people weren’t let into the workspace, by this server’s rules or their organization’s. Once an administrator changes them, importing again invites them.",
	},
}

// notionMigrationPeopleToolWords is how the lines name the people of a tool's
// bundle: those a Leafen file names are no Notion people, and are kept by the
// name they had there.
var notionMigrationPeopleToolWords = strings.NewReplacer(
	"Notion 사람과 통합", "가져온 사람과 통합", "Notion 사람", "가져온 사람", "Notion 이름으로 둠", "원래 이름으로 둠",
	"Notion people", "imported people", "their Notion name", "the name they had",
)

// notionMigrationPeopleReportWords are the lines' words, for a move from
// Notion or from a tool's bundle.
func notionMigrationPeopleReportWords(language, tool string) map[string]string {
	text := notionMigrationPeopleReportText[language]
	if text == nil {
		text = notionMigrationPeopleReportText[accountLanguageEn]
	}
	if tool == "" {
		return text
	}
	named := make(map[string]string, len(text))
	for key, value := range text {
		named[key] = notionMigrationPeopleToolWords.Replace(value)
	}
	return moveSourceWords(named, tool)
}

// Notion people a run kept by their Notion name are matched to members later
// where every imported person is, Settings › People › Imported people
// (ImportedPeopleMapping.tsx), not on the import screen (2026-11-19: the plan
// told the agent "later in Settings' import", where a person found only the
// finished import's buttons). The report links there.

// notionMigrationPeoplePlace is that place's address: the people section,
// opened at its imported people.
const notionMigrationPeoplePlace = "/settings?section=people&part=imported-people"

// notionMigrationPeopleSettings is the people section's address, where the
// waiting invitations are listed and cancelled.
const notionMigrationPeopleSettings = "/settings?section=people"

// notionMigrationPeoplePlaceLink is that place named as the screen names it,
// linked, in the report's Markdown.
func notionMigrationPeoplePlaceLink(language string) string {
	if language == accountLanguageKo {
		return "[설정 → 사람 → 가져온 사용자](" + notionMigrationPeoplePlace + ")"
	}
	return "[Settings → People → Imported people](" + notionMigrationPeoplePlace + ")"
}

// notionMigrationPeopleKept counts the Notion people, not integrations, the
// plan leaves by their Notion name: those it keeps, and those it doesn't name.
func notionMigrationPeopleKept(plan notionMigrationPlan, summary notionMigrationSummary) int {
	chosen := map[string]string{}
	for _, person := range plan.People {
		chosen[notionMigrationSourceKey(person.NotionUserID)] = notionMigrationPersonChoice(person)
	}
	kept := 0
	for _, person := range summary.People {
		choice := chosen[notionMigrationSourceKey(person.ID)]
		if person.Type != notionMigrationPersonIntegration && (choice == "" || choice == notionMigrationChoiceKeep) {
			kept++
		}
	}
	return kept
}

// recordNotionMigrationPeopleKept keeps, as a run ends, how many Notion people
// it left by their Notion name, for the import screen to say where they are
// matched later, and what becomes of the mail of those it invited
// (notion_migration_people_mail.go).
func recordNotionMigrationPeopleKept(app core.App, job storedJob, migrationID string) error {
	stored, err := loadNotionMigration(app, job.Owner, job.WorkspaceID, migrationID)
	if err != nil {
		return err
	}
	plan := notionMigrationPlan{}
	if err := json.Unmarshal([]byte(stored.PlanJSON), &plan); err != nil {
		return err
	}
	summary, err := loadNotionMigrationSummary(app, stored)
	if err != nil {
		return err
	}
	kept := notionMigrationPeopleKept(plan, summary)
	mail, err := notionMigrationInviteMailOf(app, job.WorkspaceID, plan, summary)
	if err != nil {
		return err
	}
	return updateNotionMigrationRunReport(app, migrationID, func(report *notionMigrationRunReport) {
		report.PeopleKept = kept
		report.PeopleInvited, report.PeopleMailUnsent = mail.Invited, mail.Unsent
		report.PeopleMailLater, report.PeopleMailLaterUntil = mail.Later, mail.Until
	})
}

// notionMigrationNotInvitedLines says how many the plan invites the workspace
// didn't take, by why, with what lets them in (notion_migration_people_step.go).
func notionMigrationNotInvitedLines(language, tool string, passed notionMigrationPeoplePassed) []string {
	text := notionMigrationPeopleReportWords(language, tool)
	lines := []string{}
	waiting, refused := passed.notInvitedCounts()
	if waiting > 0 {
		lines = append(lines, countwords.Sprintf(text["notInvitedWhy"], waiting, maxWorkspaceMemberInvitations))
	}
	if refused > 0 {
		lines = append(lines, countwords.Sprintf(text["inviteRefusedWhy"], refused))
	}
	return lines
}

// notionMigrationPeopleReport writes the count of pages and rows a Notion
// person or integration matched to no member made or last changed, and what
// became of each person and integration the scan found; `passed` is those of
// the invited the workspace didn't take.
func notionMigrationPeopleReport(
	language, tool, authoredLine string, authored int, plan notionMigrationPlan, summary notionMigrationSummary,
	passed notionMigrationPeoplePassed, line func(string, ...any),
) {
	if authored > 0 {
		line("- "+authoredLine, authored)
	}
	text := notionMigrationPeopleReportWords(language, tool)
	if len(summary.People) == 0 {
		return
	}
	chosen := map[string]string{}
	for _, person := range plan.People {
		chosen[notionMigrationSourceKey(person.NotionUserID)] = notionMigrationPersonChoice(person)
	}
	line("- "+text["head"], len(summary.People))
	// Those of one outcome are one line, their names folded under it.
	grouping, lines, uncalled := newNotionMigrationReportGrouping(), map[string]string{}, map[string]int{}
	for _, person := range summary.People {
		// A name as the source's words (notionMigrationReportWords).
		name := notionMigrationPersonName(person.Name)
		nameless := name == ""
		if nameless {
			// As pages, boards and the imported people's list call them.
			name = cmpOr(notionUserPlaceholder(language, notionMigrationKeptID(person.ID)), text["unnamed"])
		}
		name = notionMigrationReportWords(name)
		choice := chosen[notionMigrationSourceKey(person.ID)]
		if choice == "" {
			choice = notionMigrationChoiceKeep
		}
		key, outcome := choice, text[choice]
		switch {
		case choice == notionMigrationChoiceKeep && nameless && notionMigrationStandIn(person.ID):
			key, outcome = "keepUnnamed", text["keepUnnamed"]
		case person.Type == notionMigrationPersonIntegration && choice == notionMigrationChoiceClear:
			key, outcome = "integrationClear", text["integrationClear"]
		case person.Type == notionMigrationPersonIntegration:
			key, outcome = notionMigrationPersonIntegration, text[notionMigrationPersonIntegration]
		case passed.PeopleNotInvited[canonicalNotionID(person.ID)] != "":
			switch passed.PeopleNotInvited[canonicalNotionID(person.ID)] {
			case errorCodeWorkspaceMemberInvitationsFull:
				key = "notInvited"
			case notionMigrationInviteCancelled:
				key = "inviteCancelled"
			default:
				key = "inviteRefused"
			}
			outcome = text[key]
		}
		// The name the screens call one kept without a name by finds them there;
		// one invited, or named by an address, has none to be called by.
		if nameless && (choice != notionMigrationChoiceKeep || strings.TrimSpace(person.Name) != "") {
			uncalled[key]++
			continue
		}
		grouping.add(key, name, 1)
		lines[key] = fmt.Sprintf("%s: %s", name, outcome)
	}
	for _, key := range workspaceExportSortedKeys(uncalled) {
		counted := countwords.Sprintf(text["nameless"], uncalled[key])
		grouping.add(key, counted, uncalled[key])
		lines[key] = fmt.Sprintf("%s: %s", counted, text[key])
	}
	writeNotionMigrationReportGroups(line, language, 1, grouping.list(nil, func(group *notionMigrationReportGroup) {
		group.Say = countwords.Sprintf(text["group"], text[group.Key], group.Count)
		if group.Total == 1 {
			group.One = lines[group.Key]
		}
	}))
}

// notionMigrationPersonName is a person's name, "" for one the source calls by
// their address: Notion does those who gave it no other name.
func notionMigrationPersonName(name string) string {
	name = strings.TrimSpace(name)
	if address, err := mail.ParseAddress(name); err == nil && address.Address == name {
		return ""
	}
	return name
}
