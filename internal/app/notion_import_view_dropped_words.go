package app

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// What of a view's setting didn't come, said to the person: the setting's
// name, the properties it names by their names, and a condition's operators
// and values as Leafen's own filter says them — never the API's keys, a
// property's ID or the setting's JSON, which the agent reads in the part
// itself (runReport.verify.remaining[].dropped[].notion). A setting the table
// has no name for says that it is one Leafen doesn't know, and a value that
// is an ID says what it names, so a setting or value the API adds later
// reads as words too.

// notionViewDroppedSettingNames name the settings a view's conversion can
// set aside: Korean, English.
var notionViewDroppedSettingNames = map[string][2]string{
	notionImportViewSettingFilter:       {"필터", "filter"},
	notionImportViewSettingQuickFilters: {"필터 막대의 필터", "filter bar’s filter"},
	notionImportViewSettingSorts:        {"정렬", "sort"},
	"properties":                        {"보이는 속성", "shown property"},
	"table_properties":                  {"타임라인 표의 속성", "property in the timeline’s table"},
	"group_by":                          {"그룹화 기준", "group"},
	"sub_group_by":                      {"하위 그룹화 기준", "sub-group"},
	"subtasks":                          {"하위 항목 설정", "sub-items setting"},
	"cover":                             {"카드 미리 보기", "card preview"},
	"cover_size":                        {"카드 크기", "card size"},
	"cover_aspect":                      {"카드 이미지 맞춤", "card image fit"},
	"card_layout":                       {"카드 레이아웃", "card layout"},
	"wrap_cells":                        {"줄바꿈", "wrap"},
	"frozen_column_index":               {"고정한 열", "frozen columns"},
	"show_vertical_lines":               {"세로선 표시", "vertical lines"},
	"show_weekends":                     {"주말 표시", "weekends shown"},
	"view_range":                        {"캘린더 범위", "calendar range"},
	"date_property_id":                  {"날짜 속성", "date property"},
	"end_date_property_id":              {"종료일 속성", "end date property"},
	"show_table":                        {"타임라인 표 보기", "timeline’s table shown"},
	"preference":                        {"타임라인 확대 단위", "timeline zoom"},
	"arrows_by":                         {"타임라인 종속 화살표", "timeline dependency arrows"},
	"color_by":                          {"색 기준", "color by"},
	"conditional_colors":                {"조건부 색", "conditional colors"},
	"map_by":                            {"지도 기준 속성", "map by"},
	"height":                            {"높이", "height"},
	"is_form_closed":                    {"폼 응답 받기", "form taking answers"},
	"anonymous_submissions":             {"폼 익명 응답", "form’s anonymous answers"},
	"submission_permissions":            {"폼 응답자의 자기 응답 권한", "form respondents’ access to their answers"},
	"chart_type":                        {"차트 유형", "chart type"},
	"x_axis":                            {"차트 X축", "chart’s X axis"},
	"y_axis":                            {"차트 Y축", "chart’s Y axis"},
	"x_axis_property_id":                {"차트 X축 속성", "chart’s X axis property"},
	"y_axis_property_id":                {"차트 Y축 속성", "chart’s Y axis property"},
	"stack_by":                          {"차트 묶음 기준", "chart’s stacks"},
	"value":                             {"차트의 숫자", "chart’s number"},
	"sort":                              {"차트 정렬", "chart’s sort"},
	"color_theme":                       {"차트 색", "chart colors"},
	"color_by_value":                    {"차트 값에 따른 색", "chart colored by value"},
	"hide_empty_groups":                 {"빈 그룹 숨기기", "hidden empty groups"},
	"legend_position":                   {"차트 범례", "chart’s legend"},
	"show_data_labels":                  {"차트 데이터 레이블", "chart’s data labels"},
	"axis_labels":                       {"차트 축 이름", "chart’s axis names"},
	"grid_lines":                        {"차트 눈금선", "chart’s grid lines"},
	"cumulative":                        {"차트 누적", "chart’s running total"},
	"smooth_line":                       {"차트의 부드러운 선", "chart’s smooth line"},
	"hide_line_fill_area":               {"차트 선 아래 채우기", "fill under the chart’s line"},
	"group_style":                       {"차트 막대 배치", "chart’s bar layout"},
	"y_axis_min":                        {"차트 Y축 최솟값", "chart’s lowest Y value"},
	"y_axis_max":                        {"차트 Y축 최댓값", "chart’s highest Y value"},
	"donut_labels":                      {"도넛 차트 레이블", "donut’s labels"},
	"hide_title":                        {"제목 숨기기", "hidden title"},
	"reference_lines":                   {"차트 기준선", "chart’s reference lines"},
	"caption":                           {"차트 캡션", "chart’s caption"},
	"rows":                              {"대시보드 배치", "dashboard layout"},
}

// notionViewDroppedConditionNames say a filter's operators, the kinds of
// value a formula or rollup is read as and the relative days, as Leafen's
// filter menu does. An empty one goes unsaid: a formula's "string", a
// rollup's "any".
var notionViewDroppedConditionNames = map[string][2]string{
	"equals": {"같음", "is"}, "does_not_equal": {"같지 않음", "is not"},
	"contains": {"포함", "contains"}, "does_not_contain": {"포함하지 않음", "does not contain"},
	"starts_with": {"다음으로 시작", "starts with"}, "ends_with": {"다음으로 끝남", "ends with"},
	"is_empty": {"비어 있음", "is empty"}, "is_not_empty": {"비어 있지 않음", "is not empty"},
	"greater_than": {"초과", "greater than"}, "greater_than_or_equal_to": {"이상", "greater than or equal to"},
	"less_than": {"미만", "less than"}, "less_than_or_equal_to": {"이하", "less than or equal to"},
	"before": {"이전", "is before"}, "after": {"이후", "is after"},
	"on_or_before": {"당일 또는 이전", "is on or before"}, "on_or_after": {"당일 또는 이후", "is on or after"},
	"this_week": {"이번 주", "this week"}, "past_week": {"지난 주", "past week"}, "next_week": {"다음 주", "next week"},
	"past_month": {"지난달", "past month"}, "next_month": {"다음 달", "next month"},
	"past_year": {"지난해", "past year"}, "next_year": {"다음 해", "next year"},
	"relative_to_today": {"오늘 기준", "is relative to today"},
	"any":               {"", ""}, "every": {"모든 값이", "every value"}, "none": {"어떤 값도 아님", "no value"},
	"status": {"", ""}, "string": {"", ""}, "number": {"", ""}, "checkbox": {"", ""}, "date": {"", ""}, "select": {"", ""},
	"multi_select": {"", ""}, "people": {"", ""}, "relation": {"", ""}, "rich_text": {"", ""}, "title": {"", ""},
	"url": {"", ""}, "email": {"", ""}, "phone_number": {"", ""}, "files": {"", ""}, "formula": {"", ""}, "rollup": {"", ""},
	"unique_id": {"", ""}, "created_time": {"", ""}, "last_edited_time": {"", ""}, "created_by": {"", ""},
	"last_edited_by": {"", ""}, "verification": {"", ""}, "place": {"", ""}, "button": {"", ""},
}

// notionViewDroppedValueNames say the values the API gives by a name of its
// own: a relative day, the reader, an order.
var notionViewDroppedValueNames = map[string][2]string{
	"today": {"오늘", "today"}, "tomorrow": {"내일", "tomorrow"}, "yesterday": {"어제", "yesterday"},
	"one_week_ago": {"1주 전", "one week ago"}, "one_week_from_now": {"1주 뒤", "one week from now"},
	"one_month_ago": {"한 달 전", "one month ago"}, "one_month_from_now": {"한 달 뒤", "one month from now"},
	"me":        {"보는 사람 본인", "whoever looks"},
	"ascending": {"오름차순", "ascending"}, "descending": {"내림차순", "descending"},
	"created_time": {"생성 일시", "created time"}, "last_edited_time": {"최종 편집 일시", "last edited time"},
	"table": {"표", "table"}, "board": {"보드", "board"}, "page_cover": {"페이지 커버", "page cover"},
	"page_content": {"페이지 콘텐츠", "page content"}, "page_content_first": {"페이지 콘텐츠", "page content"},
	"day": {"일", "day"}, "week": {"주", "week"}, "month": {"월", "month"}, "quarter": {"분기", "quarter"}, "year": {"연", "year"},
	"hours": {"시간", "hours"}, "manual": {"직접 정한 순서", "by hand"},
	"parents": {"상위 항목만", "parents only"}, "parents_and_subitems": {"상위 및 하위 항목", "parents and sub-items"}, "subitems": {"하위 항목만", "sub-items only"},
}

// notionViewDroppedSubitemNames say how a view shows sub-items, as its
// sub-items settings do.
var notionViewDroppedSubitemNames = map[string][2]string{
	"show": {"토글 안에 넣기", "nested in toggle"}, "hidden": {"숨김", "hidden"},
	"flattened": {"펼친 목록", "flattened list"}, "disabled": {"사용 안 함", "disabled"},
}

var notionViewDroppedTexts = map[string][2]string{
	"unknown_setting":  {"리펜이 아직 모르는 보기 설정", "a view setting Leafen doesn’t know yet"},
	"unknown_property": {"이름을 알 수 없는 속성", "a property whose name isn’t known"},
	"no_condition":     {"정한 조건 없음", "no condition set"},
	"and":              {" 그리고 ", " and "},
	"or":               {" 또는 ", " or "},
	"on":               {"켜짐", "on"},
	"off":              {"꺼짐", "off"},
	"a_person":         {"한 사람", "a person"},
	"a_page":           {"한 페이지", "a page"},
	"checked":          {"체크됨", "checked"},
	"unchecked":        {"체크 안 됨", "not checked"},
	"cut":              {" 등", " and more"},
}

var notionViewDroppedID = regexp.MustCompile(`(?i)^(?:notion-user:)?[0-9a-f]{8}-?(?:[0-9a-f]{4}-?){3}[0-9a-f]{12}$`)

// notionViewDroppedKey is a key of the API's own, words joined by "_".
var notionViewDroppedKey = regexp.MustCompile(`^[a-z0-9]+(?:_[a-z0-9]+)+$`)

// notionViewDroppedShown bounds how many values or conditions a part names.
const notionViewDroppedShown = 20

// notionViewDroppedSpeaker says parts in one language, by the names their
// database gives its properties, and knows whether each had one.
type notionViewDroppedSpeaker struct {
	at     int
	names  map[string]string
	missed bool
}

// notionViewDroppedWords says a part of a view's setting that didn't come as
// the person reads it: "필터 ‘상태’(같음 “진행”)", "filter “Status” (is
// “Doing”)", a filter-bar filter with nothing chosen yet as that, any other
// setting by its name and the property or choice it names. The second value
// is whether every property the part names has a name in names, by its ID.
func notionViewDroppedWords(language, setting string, part any, names map[string]string) (string, bool) {
	speaker := &notionViewDroppedSpeaker{names: names}
	if language != accountLanguageKo {
		speaker.at = 1
	}
	return speaker.setting(setting, part), !speaker.missed
}

func (speaker *notionViewDroppedSpeaker) text(key string) string {
	return notionViewDroppedTexts[key][speaker.at]
}

func (speaker *notionViewDroppedSpeaker) quoted(words string) string {
	return "“" + notionViewDroppedShort(words) + "”"
}

// property is a property by its name, in the quotes a name takes.
func (speaker *notionViewDroppedSpeaker) property(reference any) string {
	id, _ := reference.(string)
	name := strings.TrimSpace(speaker.names[notionImportPropertyKey(id)])
	if name == "" {
		speaker.missed = true
		return speaker.text("unknown_property")
	}
	return speaker.name(name)
}

func (speaker *notionViewDroppedSpeaker) name(name string) string {
	return [2]string{"‘" + name + "’", "“" + name + "”"}[speaker.at]
}

// choice is a setting's choice: one the API names by a key of its own reads
// as words ("unknown_preview" as “unknown preview”).
func (speaker *notionViewDroppedSpeaker) choice(choice string) string {
	if notionViewDroppedKey.MatchString(choice) && notionViewDroppedValueNames[choice][0] == "" {
		choice = strings.ReplaceAll(choice, "_", " ")
	}
	return speaker.value(choice)
}

// with puts what is said of a subject in parentheses after it.
func (speaker *notionViewDroppedSpeaker) with(subject, said string) string {
	if said == "" {
		return subject
	}
	return subject + [2]string{"(", " ("}[speaker.at] + said + ")"
}

func (speaker *notionViewDroppedSpeaker) setting(setting string, part any) string {
	named, known := notionViewDroppedSettingNames[setting]
	name := named[speaker.at]
	if !known {
		return speaker.with(speaker.text("unknown_setting"), speaker.choice(setting))
	}
	object, _ := part.(map[string]any)
	switch setting {
	case notionImportViewSettingFilter, notionImportViewSettingQuickFilters:
		return name + " " + speaker.condition(object)
	case notionImportViewSettingSorts:
		subject := ""
		if timestamp, ok := object["timestamp"].(string); ok {
			subject = speaker.value(timestamp)
		} else {
			subject = speaker.property(object["property"])
		}
		direction, _ := object["direction"].(string)
		return name + " " + speaker.with(subject, speaker.named(direction))
	}
	return speaker.with(name, speaker.detail(setting, part))
}

// detail is what a setting that is neither a filter nor a sort names: its
// properties, or else its choice.
func (speaker *notionViewDroppedSpeaker) detail(setting string, part any) string {
	if strings.HasSuffix(setting, "_property_id") || setting == "map_by" {
		return speaker.property(part)
	}
	properties, choices := []string{}, []string{}
	var walk func(key string, value any)
	walk = func(key string, value any) {
		switch typed := value.(type) {
		case map[string]any:
			keys := make([]string, 0, len(typed))
			for inner := range typed {
				keys = append(keys, inner)
			}
			sort.Strings(keys)
			for _, inner := range keys {
				walk(inner, typed[inner])
			}
			if given, ok := typed["property_name"].(string); ok && typed["property_id"] == nil {
				properties = append(properties, speaker.name(given))
			}
		case []any:
			for _, item := range typed {
				walk(key, item)
			}
		case string:
			if key == "property" || strings.HasSuffix(key, "property_id") {
				if named := speaker.property(typed); !slices.Contains(properties, named) {
					properties = append(properties, named)
				}
			} else if shown, known := notionViewDroppedSubitemNames[typed]; known && key == "display_mode" {
				choices = append(choices, shown[speaker.at])
			} else if !strings.HasSuffix(key, "property_name") && typed != "" {
				choices = append(choices, speaker.choice(typed))
			}
		case bool:
			if key == setting {
				choices = append(choices, speaker.text(map[bool]string{true: "on", false: "off"}[typed != (setting == "is_form_closed")]))
			}
		case float64:
			if key == setting {
				choices = append(choices, fmt.Sprint(typed))
			}
		}
	}
	walk(setting, part)
	if len(properties) > 0 {
		return speaker.list(properties)
	}
	return speaker.list(choices)
}

// list is as many of what is said as a part names, the rest told as more.
func (speaker *notionViewDroppedSpeaker) list(said []string) string {
	if len(said) > notionViewDroppedShown {
		return strings.Join(said[:notionViewDroppedShown], ", ") + speaker.text("cut")
	}
	return strings.Join(said, ", ")
}

// condition says a filter's condition or group of them; a filter-bar filter
// is its property's condition, keyed by the property.
func (speaker *notionViewDroppedSpeaker) condition(object map[string]any) string {
	for _, conjunction := range []string{"and", "or"} {
		if children, ok := object[conjunction].([]any); ok {
			said := []string{}
			for _, child := range children[:min(len(children), notionViewDroppedShown)] {
				inner, _ := child.(map[string]any)
				said = append(said, speaker.condition(inner))
			}
			joined := strings.Join(said, speaker.text(conjunction))
			if len(children) > notionViewDroppedShown {
				joined += speaker.text("cut")
			}
			return "(" + joined + ")"
		}
	}
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	subject, said := "", []string{}
	if property, given := object["property"]; given {
		subject = speaker.property(property)
	} else if timestamp, given := object["timestamp"].(string); given {
		subject = speaker.value(timestamp)
	}
	for _, key := range keys {
		if key == "property" || key == "timestamp" {
			continue
		}
		if subject == "" && len(keys) == 1 {
			// A filter-bar filter: its key is the property, and one with
			// nothing chosen yet holds no condition.
			subject = speaker.property(key)
			condition, _ := object[key].(map[string]any)
			for kind, inner := range condition {
				said = append(said, speaker.operators(kind, inner))
			}
			if len(condition) == 0 {
				said = append(said, speaker.text("no_condition"))
			}
			continue
		}
		said = append(said, speaker.operators(key, object[key]))
	}
	if subject == "" {
		subject = speaker.text("unknown_property")
	}
	return speaker.with(subject, strings.Join(slices.DeleteFunc(said, func(one string) bool { return one == "" }), ", "))
}

// operators say what a condition of a kind of value asks: each operator and
// its value, a formula's or rollup's by the value it is read as.
func (speaker *notionViewDroppedSpeaker) operators(kind string, value any) string {
	condition, ok := value.(map[string]any)
	if !ok {
		return speaker.value(value)
	}
	operators := make([]string, 0, len(condition))
	for operator := range condition {
		operators = append(operators, operator)
	}
	sort.Strings(operators)
	said := []string{}
	for _, operator := range operators {
		words := speaker.named(operator)
		operand := condition[operator]
		if inner, nested := operand.(map[string]any); nested {
			if inner["kind"] == "leafen.current_user" {
				// "me", as the conversion points it at whoever looks.
				words = strings.TrimSpace(words + " " + speaker.value("me"))
			} else if len(inner) > 0 {
				words = strings.TrimSpace(words + " " + speaker.operators(operator, inner))
			}
		} else if checked, isCheck := operand.(bool); isCheck {
			// "is empty" and the like are asked by true; a checkbox by its state.
			if operator == "equals" || operator == "does_not_equal" {
				words = speaker.text(map[bool]string{true: "checked", false: "unchecked"}[checked == (operator == "equals")])
			}
		} else if operand != nil {
			words = strings.TrimSpace(words + " " + speaker.operand(kind, operand))
		}
		if words != "" {
			said = append(said, words)
		}
	}
	return speaker.list(said)
}

// operand is a condition's value: a person or a page by what it is, as the
// condition holds only its ID.
func (speaker *notionViewDroppedSpeaker) operand(kind string, operand any) string {
	if items, many := operand.([]any); many {
		said := make([]string, 0, len(items))
		for _, item := range items {
			said = append(said, speaker.operand(kind, item))
		}
		return speaker.list(said)
	}
	text, ok := operand.(string)
	if !ok {
		return speaker.value(operand)
	}
	switch kind {
	case "relation":
		return speaker.text("a_page")
	case "people", "created_by", "last_edited_by":
		if text != "me" {
			return speaker.text("a_person")
		}
		return speaker.value(text)
	case "date", "created_time", "last_edited_time":
		return speaker.value(text)
	}
	// Any other word is the person's own: an option called "today" stays that.
	if notionViewDroppedID.MatchString(strings.TrimSpace(text)) {
		return speaker.text("a_page")
	}
	return speaker.quoted(text)
}

// value is a setting's value: one the API gives by a name of its own by
// Leafen's, any other as given.
func (speaker *notionViewDroppedSpeaker) value(value any) string {
	switch typed := value.(type) {
	case string:
		if named, known := notionViewDroppedValueNames[typed]; known {
			return named[speaker.at]
		}
		return speaker.quoted(typed)
	case bool:
		return speaker.text(map[bool]string{true: "on", false: "off"}[typed])
	case nil:
		return ""
	case float64, json.Number:
		return fmt.Sprint(typed)
	case []any:
		said := make([]string, 0, len(typed))
		for _, item := range typed {
			said = append(said, speaker.value(item))
		}
		return speaker.list(said)
	}
	return ""
}

// named is an operator or a direction in words; one the table has no name
// for goes unsaid.
func (speaker *notionViewDroppedSpeaker) named(key string) string {
	if named, known := notionViewDroppedConditionNames[key]; known {
		return named[speaker.at]
	}
	return notionViewDroppedValueNames[key][speaker.at]
}
