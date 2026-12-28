package app

import (
	"encoding/json"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"
)

// A view grouped by a property may hide some of its groups, and a board some
// of its sub-groups: their rows are nowhere on its screen but as a hidden
// group's name and count. An export leaves out a row every group of which its
// view hides. A group goes by the key the screen gives it (web
// tableGrouping.ts tableGrouper and tableGroupsOf, tableDateGroups.ts
// dateGroup), which the view's settings name it by.

// exportNoGroups are the keys of the group for no value: a table's and a
// board's, which mean the same in either's settings.
var exportNoGroups = []string{"__no_group__", "__none"}

// withoutHiddenGroups is rows less those the view's hidden groups and
// sub-groups hold alone. A sub-item nested under a row goes with it.
func (document *workspaceExportDocument) withoutHiddenGroups(view *workspaceExportDocView, rows []*workspaceExportDocRow) []*workspaceExportDocRow {
	rows = document.withoutGroupsHidden(view, view.Config, mapString(view.Config, "groupBy"), rows)
	if sub, _ := view.Config["subGroup"].(map[string]any); sub != nil && view.Type == "board" {
		rows = document.withoutGroupsHidden(view, sub, mapString(view.Config, "subGroupBy"), rows)
	}
	return rows
}

func (document *workspaceExportDocument) withoutGroupsHidden(
	view *workspaceExportDocView, config map[string]any, groupBy string, rows []*workspaceExportDocRow,
) []*workspaceExportDocRow {
	hidden := map[string]bool{}
	for _, key := range mapStrings(config, "hiddenGroups") {
		hidden[key] = true
		if slices.Contains(exportNoGroups, key) {
			hidden[exportNoGroups[0]] = true
		}
	}
	at := slices.IndexFunc(document.Properties[view.DataSourceID], func(property *workspaceExportDocProperty) bool { return property.ID == groupBy })
	if len(hidden) == 0 || at < 0 {
		return rows
	}
	grouper := newWorkspaceExportGrouper(document, document.Properties[view.DataSourceID][at], config)
	byID := map[string]*workspaceExportDocRow{}
	if mode, _ := viewSubitems(view.Config); mode == "show" && document.Subitems[view.DataSourceID] {
		for _, row := range rows {
			byID[row.ID] = row
		}
	}
	shown := make([]*workspaceExportDocRow, 0, len(rows))
	for _, row := range rows {
		under := row
		for steps := 0; byID[under.ParentRowID] != nil && steps <= len(rows); steps++ {
			under = byID[under.ParentRowID]
		}
		if slices.ContainsFunc(grouper.keys(under), func(key string) bool { return !hidden[key] }) {
			shown = append(shown, row)
		}
	}
	return shown
}

// workspaceExportGrouper gives a property's groups as a view keys them.
type workspaceExportGrouper struct {
	document *workspaceExportDocument
	property *workspaceExportDocProperty
	config   map[string]any
	today    time.Time
	// fallback and statusKeys are a status's: what a row that sets none
	// reads, and the group each option stands in.
	fallback   string
	statusKeys map[string]string
	options    map[string]bool
}

func newWorkspaceExportGrouper(
	document *workspaceExportDocument, property *workspaceExportDocProperty, config map[string]any,
) *workspaceExportGrouper {
	now := time.Now().In(document.exportLocation())
	grouper := &workspaceExportGrouper{
		document: document, property: property, config: config, options: map[string]bool{},
		today: time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC),
	}
	encoded, _ := json.Marshal(property.Config)
	parsed := struct {
		Options []struct {
			ID             string `json:"id"`
			Group          string `json:"group"`
			StandsForGroup bool   `json:"standsForGroup"`
		} `json:"options"`
		StatusGroups []struct {
			ID        string   `json:"id"`
			Name      string   `json:"name"`
			OptionIDs []string `json:"optionIds"`
		} `json:"statusGroups"`
	}{}
	_ = json.Unmarshal(encoded, &parsed)
	for _, option := range parsed.Options {
		grouper.options[option.ID] = true
	}
	if property.Type != graphValueTypeStatus {
		return grouper
	}
	grouper.fallback, grouper.statusKeys = databaseStatusDefaultOptionID(string(encoded)), map[string]string{}
	byGroup := mapString(config, "groupByMode") == "group" && len(parsed.StatusGroups) > 0
	for _, option := range parsed.Options {
		of := slices.IndexFunc(parsed.StatusGroups, func(group struct {
			ID        string   `json:"id"`
			Name      string   `json:"name"`
			OptionIDs []string `json:"optionIds"`
		}) bool {
			return group.Name == option.Group
		})
		if of < 0 {
			for index := range parsed.StatusGroups {
				if slices.Contains(parsed.StatusGroups[index].OptionIDs, option.ID) {
					of = index
					break
				}
			}
		}
		switch {
		case byGroup:
			grouper.statusKeys[option.ID] = parsed.StatusGroups[max(of, 0)].ID
		case option.StandsForGroup && of >= 0:
			// An option standing for its whole group shows under its group's first.
			first := ""
			for _, other := range parsed.Options {
				if first == "" && !other.StandsForGroup && slices.Contains(parsed.StatusGroups[of].OptionIDs, other.ID) {
					first = other.ID
				}
			}
			grouper.statusKeys[option.ID] = first
		default:
			grouper.statusKeys[option.ID] = option.ID
		}
	}
	return grouper
}

// keys are the groups a row stands in: one for each of its tags, people or
// related pages and for each value a rollup shows, else its one group.
func (grouper *workspaceExportGrouper) keys(row *workspaceExportDocRow) []string {
	property := grouper.property
	wrapper, _ := row.Values[property.ID].(map[string]any)
	value := wrapper["value"]
	keys := []string{}
	add := func(key string) {
		if key != "" && !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
	}
	each := func(prefix string) {
		ids := workspaceExportStrings(value)
		if id, one := value.(string); one && id != "" {
			ids = []string{id}
		}
		for _, id := range ids {
			if prefix == "" && !grouper.options[id] {
				id = "unknown:" + id
			}
			add(prefix + id)
		}
	}
	switch property.Type {
	case graphValueTypeTitle, graphValueTypeRichText, graphValueTypeURL, graphValueTypeEmail, graphValueTypePhone:
		add(grouper.text(databaseQueryValueText(value)))
	case graphValueTypeNumber:
		if number, ok := value.(float64); ok {
			add(grouper.number(number))
		}
	case graphValueTypeCheckbox:
		add(exportCheckboxGroup(value == true))
	case graphValueTypeSelect:
		each("")
	case graphValueTypeMultiSelect:
		each("")
	case graphValueTypeStatus:
		id, _ := value.(string)
		key, known := grouper.statusKeys[id]
		if !known {
			key, known = grouper.statusKeys[grouper.fallback]
		}
		if known {
			add(key)
		}
	case graphValueTypePerson:
		each("person:")
	case graphValueTypeCreatedBy:
		value = row.CreatedBy
		each("person:")
	case graphValueTypeLastEditedBy:
		value = row.LastEditedBy
		each("person:")
	case graphValueTypeRelation:
		each("page:")
	case graphValueTypeDate:
		add(grouper.date(value))
	case graphValueTypeCreatedTime:
		add(grouper.date(float64(row.Created)))
	case graphValueTypeLastEditedTime:
		add(grouper.date(float64(row.Updated)))
	case graphValueTypeFormula, graphValueTypeRollup:
		computed, held := grouper.document.computedValues(row)[property.ID]
		var worked any
		if held && json.Unmarshal(computed.Value, &worked) == nil {
			members, several := worked.([]any)
			if !several || property.Type == graphValueTypeFormula {
				members = []any{worked}
			}
			for _, member := range members {
				add(grouper.computed(member, computed.Text))
			}
		}
	default:
		add(prefixedGroup("value:", databaseQueryValueText(value)))
	}
	if len(keys) == 0 {
		return exportNoGroups[:1]
	}
	return keys
}

func exportCheckboxGroup(checked bool) string {
	if checked {
		return "checked"
	}
	return "unchecked"
}

func prefixedGroup(prefix, text string) string {
	if text = strings.TrimSpace(text); text == "" {
		return ""
	}
	return prefix + text
}

// computed is the group of a value a formula or a rollup worked out.
func (grouper *workspaceExportGrouper) computed(value any, text string) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case bool:
		return exportCheckboxGroup(typed)
	case float64:
		if grouper.property.Type == graphValueTypeRollup && mapString(grouper.config, "numberGroupBy") != "range" {
			return "value:" + databaseFormulaNumberText(typed)
		}
		return grouper.number(typed)
	case map[string]any:
		if _, dated := typed["start"]; dated {
			return grouper.date(typed)
		}
		if name, named := typed["name"].(string); named {
			return grouper.text(name)
		}
		return grouper.text(databaseQueryValueText(typed))
	case string:
		return grouper.text(typed)
	}
	return grouper.text(text)
}

func (grouper *workspaceExportGrouper) text(text string) string {
	text = strings.TrimSpace(text)
	if text == "" || mapString(grouper.config, "textGroupBy") != "letter" {
		return prefixedGroup("value:", text)
	}
	first := []rune(text)[0]
	if first > unicode.MaxASCII || !unicode.IsLetter(first) && !unicode.IsDigit(first) {
		return "letter:other"
	}
	return "value:" + string(unicode.ToUpper(first))
}

func (grouper *workspaceExportGrouper) number(number float64) string {
	if mapString(grouper.config, "numberGroupBy") != "range" {
		return "number:" + databaseFormulaNumberText(number)
	}
	given, _ := grouper.config["numberGroupRange"].(map[string]any)
	read := func(key string, fallback float64) float64 {
		if value, ok := given[key].(float64); ok {
			return value
		}
		return fallback
	}
	start, end, step := read("start", 0), read("end", 1000), read("step", 100)
	if end = max(start, end); step <= 0 {
		step = 100
	}
	if number < start || number > end {
		return "number-out-of-range"
	}
	return "range:" + databaseFormulaNumberText(start+math.Floor((number-start)/step)*step)
}

// date is the group of the day a date shows on for the person exporting.
func (grouper *workspaceExportGrouper) date(value any) string {
	day, err := time.Parse("2006-01-02", databaseQueryDateKey(value, grouper.document.exportLocation()))
	if err != nil {
		return ""
	}
	// A month as the screen counts it, from 0.
	month := func(prefix string) string {
		return prefix + day.Format("2006-") + databaseFormulaNumberText(float64(day.Month()-1))
	}
	const written = "Mon Jan 02 2006"
	switch mapString(grouper.config, "dateGroupBy") {
	case "day":
		return "day:" + day.Format(written)
	case "week":
		starts := time.Sunday
		if first, _ := grouper.config["startDayOfWeek"].(float64); first == 1 {
			starts = time.Monday
		}
		return "week:" + day.AddDate(0, 0, -int((day.Weekday()-starts+7)%7)).Format(written)
	case "month":
		return month("month:")
	case "year":
		return "year:" + day.Format("2006")
	}
	days := int(math.Round(day.Sub(grouper.today).Hours() / 24))
	for _, relative := range []struct {
		key      string
		from, to int
	}{
		{"past30", -30, -8}, {"past7", -7, -2}, {"yesterday", -1, -1}, {"today", 0, 0},
		{"tomorrow", 1, 1}, {"next7", 2, 7}, {"next30", 8, 30},
	} {
		if days >= relative.from && days <= relative.to {
			return "relative:" + relative.key
		}
	}
	return month("relative:month:")
}
