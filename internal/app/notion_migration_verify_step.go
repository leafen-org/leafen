package app

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/countwords"
)

// The check against Notion is a step of the run of its own, after
// everything else the run makes and before its report, which says what it
// found; a run is done only once it has passed (notion_migration_verify.go).

const notionMigrationStepVerify = "verify"

// verifyNotionMigrationRun checks a run's import and keeps what it found in
// the run's report.
func verifyNotionMigrationRun(app core.App, jobID, migrationID string) (notionMigrationVerify, error) {
	planJSON := ""
	if err := app.DB().NewQuery(`SELECT [[plan_json]] FROM {{leafen_notion_migrations}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": migrationID}).Row(&planJSON); err != nil {
		return notionMigrationVerify{}, err
	}
	plan := notionMigrationPlan{}
	if planJSON != "" {
		if err := json.Unmarshal([]byte(planJSON), &plan); err != nil {
			return notionMigrationVerify{}, err
		}
	}
	verify, err := checkNotionMigration(app, jobID, migrationID, plan)
	if err != nil {
		return notionMigrationVerify{}, err
	}
	return verify, updateNotionMigrationRunReport(app, migrationID, func(report *notionMigrationRunReport) {
		report.Verify = &verify
	})
}

// loadNotionMigrationVerify is what a migration's last check found, in its
// owner's language, for its report page.
func loadNotionMigrationVerify(app core.App, migrationID string) (*notionMigrationVerify, string, error) {
	stored := struct {
		Owner  string `db:"owner"`
		Report string `db:"run_report_json"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[owner]], [[run_report_json]] FROM {{leafen_notion_migrations}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": migrationID}).One(&stored); err != nil {
		return nil, "", err
	}
	report := emptyNotionMigrationRunReport()
	if json.Unmarshal([]byte(stored.Report), &report) != nil || report.Verify == nil {
		return nil, "", nil
	}
	language, err := serverTextLanguage(app, stored.Owner, nil)
	return report.Verify, language, err
}

// notionMigrationVerifyText is the report's words for the check, in the
// person's language.
var notionMigrationVerifyText = map[string]map[string]string{
	accountLanguageKo: {
		"title": "원본과 대조", "checked": "Notion에서 읽은 것과 견줘 본 것: 행 %d개, 템플릿 %d개, 데이터베이스 보기 %d개, 페이지·행 페이지 안의 연결된 보기 %d개.",
		"same": "다른 점이 없습니다.", "comparedSame": "견준 것은 모두 같습니다.",
		"notGiven": "Notion이 이 연결에 주지 않아 대조하지 못한 것 %d개: %s. 자리와 Notion 주소는 위 “옮기지 못한 것”의 첫 줄에 있습니다.",
		"differ":   "다른 점 %d개:", "more": "그 밖에 %d개가 더 있습니다.",
		"line":  "%s · %s · %s: Notion %s · 리펜 %s — %s",
		"group": "%s · %s — %s: %d개", "item": "%s: Notion %s · 리펜 %s",
		"closed": "%s · %s · %s — %s", "closedNote": "값 없이 페이지만 적은 것은 일부 사람에게 닫힌 속성이나 페이지에 있습니다. 그 페이지를 열어 확인하세요.",
		"unchecked": "Notion이 연결에 주지 않아 견주지 못한 것(리펜 기본값으로 둠): %s.",
		"kind:rows": "행", "kind:templates": "템플릿", "kind:view": "보기", "kind:linked_view": "연결된 보기", "kind:relation": "관계",
		"kind:cell": "칸", "kind:column": "나눈 대상의 열", "kind:subitem": "하위 항목", "setting:parent": "상위 항목", "setting:related": "이어진 행", "setting:empty_in_notion": "Notion에서는 빈 칸",
		"setting:one_way": "한쪽만 이어짐", "setting:computed": "계산된 값(수식·롤업)", "setting:count": "개수", "setting:missing": "만들어지지 않음", "setting:columns": "보이는 열", "setting:widths": "열 너비",
		"setting:sorts": "정렬", "setting:row_order": "행 순서", "setting:filter": "필터 조건", "setting:group": "그룹", "setting:other": "그 밖의 보기 설정",
		"reason:changed_meanwhile":    "리펜에서 휴지통으로 옮겨지거나 지워졌습니다",
		"reason:not_made":             "만들어지지 않았습니다",
		"reason:property_not_brought": "옮기지 않은 속성을 가리킵니다(계획에서 보고서로 보냈거나 리펜에 없는 유형)",
		"reason:unexplained":          "까닭을 아직 모릅니다",
		"reason:plan_changed":         "계획이 바꾼 것입니다 — 계획이 바꾼 속성(유형, 옵션 이름, 글로 남김, 보고서로 보냄, 다른 관계로 모음, 다른 관계를 모아 받는 관계, 합친 대상과 같이 쓰는 열)을 읽거나, 계획이 다른 속성의 행을 함께 담게 한 양방향 관계의 반대편입니다",
		"reason:kept_as_changed":      "그 뒤 리펜에서 이 설정을 편집하셔서 그대로 두었습니다",
		"reason:kept_unsure":          "앞선 실행이 무엇을 이었는지 남은 기록이 없어 어느 쪽이 바꾼 것인지 알 수 없습니다. 리펜의 것을 그대로 두었습니다",
		"reason:leafen_only":          "리펜에만 값이 있습니다(리펜에서 넣은 값이거나, Notion에서 비운 칸을 따라 비우지 않던 이전 버전의 실행이 남긴 값)",
		"left:page":                   "페이지 너비·글꼴 %d", "left:database_page": "전체 페이지 데이터베이스 너비·글꼴 %d", "left:rows": "행 페이지 너비·글꼴 %d", "left:database": "행 페이지 레이아웃 %d",
		"left:board": "보드 열 %d", "left:form": "폼 질문·응답 받기 %d", "left:row_order": "손으로 정한 행 순서 %d",
		"left:template": "템플릿 너비·글꼴 %d", "left:groups": "보기 그룹 %d", "left:wrap": "표 줄바꿈 %d",
		"left:view_template": "보기에만 정한 기본 템플릿 %d", "left:group_calculation": "보드 그룹 머리 계산 %d",
		"left:calculations":      "표·타임라인 바닥 계산 %d",
		"left:wrap+calculations": "표 줄바꿈·바닥 계산 %d",
		"left:number_display":    "숫자 속성의 표시 %d",
		"left:other":             "그 밖의 꾸밈 %d",
		"untitled":               "제목 없음",
		"again":                  "오지 않은 보기 설정은 리펜에서 그 보기를 열어 다시 정할 수 있습니다.",
		"dropped":                " — Notion에 있고 오지 않은 것: %s",
	},
	accountLanguageEn: {
		"title": "Checked against Notion", "checked": "Compared with what was read from Notion: %d rows, %d templates, %d database views, %d linked views in pages and row pages.",
		"same": "Nothing differs.", "comparedSame": "What was compared is the same.",
		"notGiven": "Not checked, as Notion didn’t give them to this connection — %d: %s. Where each was, with its address in Notion, is on the first line of what didn’t move, above.",
		"differ":   "%d differences:", "more": "And %d more.",
		"line":  "%s · %s · %s: Notion %s · Leafen %s — %s",
		"group": "%s · %s — %s: %d", "item": "%s: Notion %s · Leafen %s",
		"closed": "%s · %s · %s — %s", "closedNote": "Where only a page is named, what differs is in a property or a page closed to some people. Open that page to look.",
		"unchecked": "Not compared, as Notion doesn’t give it to a connection (left at Leafen’s defaults): %s.",
		"kind:rows": "rows", "kind:templates": "templates", "kind:view": "view", "kind:linked_view": "linked view", "kind:relation": "relation",
		"kind:cell": "cell", "kind:column": "column in a split’s target", "kind:subitem": "sub-item", "setting:parent": "its parent", "setting:related": "related rows", "setting:empty_in_notion": "empty in Notion",
		"setting:one_way": "one way only", "setting:computed": "computed value (formula or rollup)", "setting:count": "count", "setting:missing": "not made", "setting:columns": "shown columns", "setting:widths": "column widths",
		"setting:sorts": "sorts", "setting:row_order": "order of rows", "setting:filter": "filter conditions", "setting:group": "group", "setting:other": "other view settings",
		"reason:changed_meanwhile":    "moved to the trash or deleted in Leafen",
		"reason:not_made":             "not made",
		"reason:property_not_brought": "names a property that didn’t come (sent to the report by the plan, or of a type Leafen has none for)",
		"reason:unexplained":          "no known reason yet",
		"reason:plan_changed":         "the plan’s doing — it reads a property the plan changes (its type, option names, kept as text, sent to the report, a relation gathered into another or one others are gathered into, or a column shared with the merge target), or it is the other side of a two-way relation the plan has also hold another property’s rows",
		"reason:kept_as_changed":      "this setting was changed in Leafen since, so it was left as it is",
		"reason:kept_unsure":          "nothing says what the run before linked, so which side changed it isn’t known: what Leafen has was left as it is",
		"reason:leafen_only":          "only Leafen holds a value (put there in Leafen, or left by a run of an earlier version that didn’t empty what Notion emptied)",
		"left:page":                   "pages’ width and font %d", "left:database_page": "full-page databases’ width and font %d", "left:rows": "row pages’ width and font %d", "left:database": "row page layouts %d",
		"left:board": "board columns %d", "left:form": "form questions and who may answer %d", "left:row_order": "rows’ hand order %d",
		"left:template": "templates’ width and font %d", "left:groups": "view groups %d", "left:wrap": "tables’ wrap %d",
		"left:view_template": "views’ own default templates %d", "left:group_calculation": "board group heads’ calculation %d",
		"left:calculations":      "table and timeline foot calculations %d",
		"left:wrap+calculations": "tables’ wrap and foot calculations %d",
		"left:number_display":    "number properties’ display %d",
		"left:other":             "other looks %d",
		"untitled":               "Untitled",
		"again":                  "What didn’t come of a view’s settings can be set again in Leafen, in that view.",
		"dropped":                " — in Notion and didn’t come: %s",
	},
}

// notionMigrationVerifyGroups are the check's differences by what differs and
// why, each with the database, view or linked view it is of and the two
// values: as many as each group has in all, as the check counted them, and
// the ones the check kept listed under it — a group none of whose
// differences it kept is its line alone. A check from before it counted its
// groups counts what it kept. Their words from the source are as they are,
// as the agent's status gives them; the report writes them as words
// (notionMigrationVerifyGroupsWith).
func notionMigrationVerifyGroups(verify *notionMigrationVerify, language, tool string, reasons map[string]string) []notionMigrationReportGroup {
	return notionMigrationVerifyGroupsWith(verify, language, tool, reasons, notionMigrationPlainWords)
}

// notionMigrationVerifyGroupsWith are the groups, what came from the source —
// a title, the two values, a setting as Notion gave it — written by words.
func notionMigrationVerifyGroupsWith(verify *notionMigrationVerify, language, tool string, reasons map[string]string, words func(string) string) []notionMigrationReportGroup {
	if verify == nil {
		return nil
	}
	text := notionMigrationVerifyWords(language, tool)
	why := func(reason string) string {
		said := []string{}
		for _, code := range strings.Split(reason, ",") {
			said = append(said, cmpOr(text["reason:"+code], notionMigrationReasonLabel(reasons, code)))
		}
		return strings.Join(said, "; ")
	}
	grouping, lines := newNotionMigrationReportGrouping(), map[string]string{}
	for _, difference := range verify.Remaining {
		title := text["untitled"]
		if named := strings.TrimSpace(difference.Title); named != "" {
			title = words(named)
		}
		notion, leafen := words(cmpOr(difference.Notion, "-")), words(cmpOr(difference.Leafen, "-"))
		key := notionMigrationVerifyGroupKey(difference.Kind, difference.Setting, difference.Reason)
		if difference.Closed {
			page, named := "", words(difference.Title)
			if difference.About != nil {
				page = difference.About.Page
			}
			if named != "" {
				grouping.add(key, named, 1)
			} else {
				named = grouping.addClosed(key, page, 1)
			}
			lines[key] = countwords.Sprintf(text["closed"], named, text["kind:"+difference.Kind], text["setting:"+difference.Setting], why(difference.Reason))
			continue
		}
		// What of Notion's setting didn't come, in the person's words
		// (notion_import_view_dropped_words.go), its first part followed by …
		// where it was shortened. What Notion gave, as JSON, is the agent's.
		dropped := []string{}
		for _, part := range difference.Dropped {
			if part.Closed {
				continue
			}
			say := words(part.Say)
			if part.Cut {
				say += " …"
			}
			dropped = append(dropped, say)
		}
		said := ""
		if len(dropped) > 0 {
			said = countwords.Sprintf(text["dropped"], strings.Join(dropped, "; "))
		}
		grouping.add(key, countwords.Sprintf(text["item"], title, notion, leafen)+said, 1)
		lines[key] = countwords.Sprintf(text["line"], title, text["kind:"+difference.Kind], text["setting:"+difference.Setting],
			notion, leafen, why(difference.Reason)) + said
	}
	keys := []string{}
	for _, counted := range verify.RemainingGroups {
		key := notionMigrationVerifyGroupKey(counted.Kind, counted.Setting, counted.Reason)
		grouping.tally(key, counted.Count, counted.Count)
		keys = append(keys, key)
	}
	return grouping.list(keys, func(group *notionMigrationReportGroup) {
		parts := strings.SplitN(group.Key, "\x00", 3)
		group.Say = countwords.Sprintf(text["group"], text["kind:"+parts[0]], text["setting:"+parts[1]], why(parts[2]), group.Count)
		switch {
		case len(group.Items) == 0:
			group.One = group.Say
		case group.Total == 1:
			group.One = lines[group.Key]
		}
	})
}

// notionMigrationVerifyWords is the check's words in the person's language,
// naming the move's source (bundle_source_words.go).
func notionMigrationVerifyWords(language, tool string) map[string]string {
	text := notionMigrationVerifyText[language]
	if text == nil {
		text = notionMigrationVerifyText[accountLanguageEn]
	}
	return moveSourceWords(text, tool)
}

// notionMigrationVerifyCompared is whether the check had anything to compare:
// rows, templates or views, which a move of pages alone has none of.
func notionMigrationVerifyCompared(verify *notionMigrationVerify) bool {
	return verify.Rows+verify.Templates+verify.Views+verify.LinkedViews > 0 || verify.RemainingTotal > 0
}

// renderNotionMigrationVerify writes the check's section of the report,
// against the move's source: Notion, or the tool a bundle came from. The
// check compares rows, templates and views, and what it compared it counts
// first; a move of pages alone gives it nothing to compare, and a line of
// zeros and "Nothing differs." would say it compared the pages. So that
// check says only what it couldn't compare, and with nothing of that either
// the section is left out, as the report leaves out every line whose counts
// are all zero (notionMigrationReportCountLines).
func renderNotionMigrationVerify(
	verify *notionMigrationVerify, notGiven []storedNotionImportBlockIssue, language string, reasons map[string]string, tool string,
	notMoved int, line func(string, ...any),
) {
	if verify == nil {
		return
	}
	text := notionMigrationVerifyWords(language, tool)
	// What Notion doesn't give a connection is Notion's alone: a bundle
	// carries what its tool has, so nothing of it is left uncompared.
	left := []string{}
	for _, kind := range verify.Unchecked {
		if tool != "" {
			break
		}
		// A kind with no words of its own here goes as one of the others.
		format := cmpOr(text["left:"+kind.Kind], text["left:other"])
		left = append(left, strings.Replace(format, "%d", strconv.Itoa(kind.Count), 1))
	}
	compared := notionMigrationVerifyCompared(verify)
	if !compared && len(left) == 0 && verify.NotGiven == 0 {
		return
	}
	line("")
	line("## %s", text["title"])
	switch {
	case !compared:
	case verify.RemainingTotal == 0:
		line("- "+text["checked"], verify.Rows, verify.Templates, verify.Views, verify.LinkedViews)
		// With something not moved, only what was compared is the same.
		if notMoved > 0 {
			line("- %s", text["comparedSame"])
		} else {
			line("- %s", text["same"])
		}
	default:
		line("- "+text["checked"], verify.Rows, verify.Templates, verify.Views, verify.LinkedViews)
		line("- "+text["differ"], verify.RemainingTotal)
		writeNotionMigrationReportGroups(line, language, 1, notionMigrationVerifyGroupsWith(verify, language, tool, reasons, notionMigrationReportWords))
		// Each group says how many more it has than it lists; a check from
		// before it counted its groups says it once.
		if more := verify.RemainingTotal - len(verify.Remaining); more > 0 && len(verify.RemainingGroups) == 0 {
			line("\t- "+text["more"], more)
		}
		if slices.ContainsFunc(verify.Remaining, func(difference notionMigrationVerifyDifference) bool { return len(difference.Dropped) > 0 }) {
			line("- %s", text["again"])
		}
		if slices.ContainsFunc(verify.Remaining, notionMigrationVerifyDifference.pointed) {
			line("- %s", text["closedNote"])
		}
	}
	if verify.NotGiven > 0 {
		line("- "+text["notGiven"], verify.NotGiven, notionMigrationVerifyNotGivenNames(notGiven, language, tool))
	}
	if len(left) > 0 {
		line("- "+text["unchecked"], strings.Join(left, ", "))
	}
}
