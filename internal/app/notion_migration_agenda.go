package app

import (
	"slices"
	"strings"

	"leafen.org/leafen/internal/countwords"
)

// What the plan's agenda says beside the scan's issues (settleAgenda): all
// that this move won't bring as it is, item by item, so the person hears it
// before they approve and the report lists it again — not only what the
// scan met, but what Leafen can't bring yet: how pages and views look until
// they are read in the person's Notion (notion_migration_formats_read.go),
// the Notion people no member stands for, and what no Notion move brings
// (who sees what, version history, automations) — and each formula or
// rollup a merge or a split brings beside its target's of the name.

const (
	// How pages, templates and views look — with a view's own default
	// template, forms' words and views' conditions on deleted properties —
	// when nothing has read them in the person's signed-in Notion yet: all
	// the reader hands in (notion_migration_formats_read.go) but the blocks
	// with comments and their resolved discussions, which the estimate and
	// the report say apart.
	notionMigrationAgendaFormatsNotRead = "formats_not_read"
	// A Notion person the plan maps to no member: their values keep the
	// Notion name, and what they made shows the person importing.
	notionMigrationAgendaPersonNotMember = "person_not_member"
	// What no Notion move brings.
	notionMigrationAgendaSharingNotMoved     = "sharing_not_moved"
	notionMigrationAgendaHistoryNotMoved     = "history_not_moved"
	notionMigrationAgendaAutomationsNotMoved = "automations_not_moved"
	// How a property's number shows, which a reading brings
	// (notion_migration_formats_numbers.go): said once while none has come,
	// for a plan that brings a number, a formula or a rollup.
	notionMigrationAgendaNumberDisplay = "number_display_not_given"
	// The comments left on database templates, which Leafen's templates have
	// no place for: an item for each template, for a plan bringing comments.
	notionMigrationAgendaTemplateComments = "template_comments_not_moved"
)

// notionMigrationScanAgenda is the scan's issues to settle under a plan: a
// connection Notion keeps comments from matters only to a plan bringing them.
func notionMigrationScanAgenda(plan notionMigrationPlan, issues []notionMigrationIssue) []notionMigrationIssue {
	kept := make([]notionMigrationIssue, 0, len(issues))
	for _, issue := range issues {
		if issue.Code != notionMigrationIssueCommentsUnreadable || plan.Comments == "import" {
			kept = append(kept, issue)
		}
	}
	return kept
}

// notionMigrationLeftItems are the agenda's items beyond the scan's issues.
func (c *notionMigrationPlanChecker) notionMigrationLeftItems(plan notionMigrationPlan, summary notionMigrationSummary) []notionMigrationIssue {
	items := []notionMigrationIssue{}
	chosen := map[string]string{}
	for _, person := range plan.People {
		chosen[notionMigrationSourceKey(person.NotionUserID)] = notionMigrationPersonChoice(person)
	}
	for _, person := range summary.People {
		choice, named := chosen[notionMigrationSourceKey(person.ID)]
		if !named {
			choice = notionMigrationChoiceKeep
		}
		if person.Type == notionMigrationPersonIntegration || choice == notionMigrationChoiceMember || choice == notionMigrationChoiceInvite {
			continue
		}
		items = append(items, notionMigrationIssue{
			Code: notionMigrationAgendaPersonNotMember, SourceID: person.ID, SourceTitle: person.Name, Detail: choice,
		})
	}
	// A formula or rollup a merge or a split brings beside its target's of
	// the name (notion_migration_merge_computed_plan.go).
	databases := map[string]notionMigrationDatabase{}
	for _, database := range summary.Databases {
		databases[notionMigrationSourceKey(database.ID)] = database
	}
	items = append(items, newNotionMergePlanColumns(plan, databases).besideItems()...)
	// A bundle from another tool has no Notion to read or share from.
	if strings.TrimSpace(c.stored.SourceLabel) != "" {
		return items
	}
	reader, found, err := loadNotionMigrationFormatsReader(c.app, c.stored.ID)
	if err != nil {
		c.err = err
	}
	if !found || reader.ReadAt == 0 {
		items = append(items, notionMigrationIssue{Code: notionMigrationAgendaFormatsNotRead})
	} else {
		// Views' conditions on deleted properties (notion_migration_formats_deleted_filters.go).
		items = append(items, c.notionMigrationDeletedFilterItems(reader)...)
	}
	items = append(items, c.notionMigrationNotGivenItems(plan, summary, found && reader.ReadAt > 0)...)
	for _, code := range []string{
		notionMigrationAgendaSharingNotMoved, notionMigrationAgendaHistoryNotMoved, notionMigrationAgendaAutomationsNotMoved,
	} {
		items = append(items, notionMigrationIssue{Code: code})
	}
	return items
}

// notionMigrationNotGivenItems are what the databases the plan brings hold
// that Notion's API doesn't give: how their numbers show, until its looks
// are read, and the comments on their templates.
func (c *notionMigrationPlanChecker) notionMigrationNotGivenItems(plan notionMigrationPlan, summary notionMigrationSummary, read bool) []notionMigrationIssue {
	items, numbers := []notionMigrationIssue{}, false
	for _, database := range summary.Databases {
		if included, known := c.included[notionMigrationSourceKey(database.ID)]; known && !included {
			continue
		}
		properties := database.Properties
		for _, source := range database.DataSources {
			properties = append(slices.Clone(properties), source.Properties...)
		}
		numbers = numbers || slices.ContainsFunc(properties, func(property notionMigrationProperty) bool {
			return property.Type == "number" || property.Type == "formula" || property.Type == "rollup"
		})
		if plan.Comments != "import" {
			continue
		}
		for _, template := range database.Templates {
			items = append(items, notionMigrationIssue{
				Code: notionMigrationAgendaTemplateComments, SourceID: database.ID, SourceTitle: database.Title, Detail: template.Name,
			})
		}
	}
	if numbers && !read {
		items = append(items, notionMigrationIssue{Code: notionMigrationAgendaNumberDisplay})
	}
	return items
}

// notionMigrationIssueLine is a report label with its count, or the label
// alone for what is said once.
func notionMigrationIssueLine(label string, count int) string {
	if strings.Contains(label, "%") {
		return countwords.Sprintf(label, count)
	}
	return label
}

func init() {
	for code, words := range map[string][2]string{
		notionMigrationAgendaFormatsNotRead: {
			"Notion 화면에서 꾸밈을 읽지 않았습니다 — 페이지·행·템플릿의 전체 너비·작은 글씨·글꼴, 페이지 배치, 보드 열 순서·숨김·색과 머리의 개수·계산, 줄바꿈, 표·타임라인 바닥 계산, 손으로 정한 행 순서, 폼 제목·설명·질문은 리펜 기본값으로 오고, 한 보기에만 정한 기본 템플릿은 데이터베이스의 기본 템플릿으로 오며, 폼은 응답을 받지 않는 채로 옵니다. Notion에서 지운 속성을 가리키는 보기 조건이 있는지도 알 수 없습니다",
			"How Notion looks wasn’t read in Notion — pages’, rows’ and templates’ full width, small text and font, page layouts, board columns’ order, hiding and colors and their heads’ counts or calculation, wrap, tables’ and timelines’ foot calculations, rows put in order by hand and forms’ titles, descriptions and questions come at Leafen’s defaults, a default template set for one view only comes as the database’s default, and forms come taking no answers. Whether views’ conditions name properties deleted in Notion can’t be told either",
		},
		notionMigrationAgendaPersonNotMember: {
			"리펜 멤버로 잇지 않은 Notion 사람 %d명 — 사람 값은 Notion 이름으로 남고, 그 사람이 만들거나 고친 행은 옮긴 사람으로 보입니다",
			"%d Notion people no member stands for — their values keep the Notion name, and rows they made or changed show the person importing",
		},
		notionMigrationAgendaSharingNotMoved: {
			"공유·권한은 옮기지 않습니다 — 리펜에서는 팀스페이스와 공유가 누가 보는지 정합니다",
			"Sharing and permissions don’t move — in Leafen, teamspaces and shares decide who sees what",
		},
		notionMigrationAgendaHistoryNotMoved: {
			"버전 기록은 옮기지 않습니다 — 옮긴 때의 내용만 옵니다",
			"Version history doesn’t move — the content comes as it is at the move",
		},
		notionMigrationAgendaNumberDisplay: {
			"숫자 속성의 막대·원형 표시와 소수점 자리, 수식·롤업의 숫자 형식은 Notion이 주지 않아 기본값으로 옵니다 — 리펜에서 그 속성의 설정으로 정할 수 있습니다",
			"Numbers come at Leafen’s defaults, as Notion doesn’t give a property’s bar or ring and decimal places, nor a formula’s or rollup’s number format — set them in each property’s settings in Leafen",
		},
		notionMigrationAgendaTemplateComments: {
			"데이터베이스 템플릿 %d개에 단 댓글은 옮기지 않습니다 — 리펜 템플릿에는 댓글을 두는 자리가 없으니, 필요한 댓글은 Notion에서 확인하세요",
			"Comments on database templates don’t move (%d) — a Leafen template has no place for them, so check any you need in Notion",
		},
		notionMigrationAgendaAutomationsNotMoved: {
			"자동화는 옮기지 못합니다 — Notion이 연결에 주지 않습니다",
			"Automations don’t move — Notion doesn’t give them to a connection",
		},
	} {
		notionMigrationReportText[accountLanguageKo]["issue:"+code] = words[0]
		notionMigrationReportText[accountLanguageEn]["issue:"+code] = words[1]
	}
}
