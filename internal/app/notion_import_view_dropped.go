package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a view's conversion sets aside it keeps as Notion gave it, beside why
// (2026-12-09: a move's check said two views' filters had 2 conditions in
// Notion and 1 in Leafen, and nothing said which condition didn't come, so
// the agent asked the person to read each view's filter off Notion — which a
// person who left Notion can't). Each place that reports a view's setting
// aside reports it here: a filter's condition, a sort or a filter-bar pill
// one by one, any other setting whole. A migration keeps them with the view
// (its ledger, notionMigrationLedgerViewDropped), and its check names them
// under the difference they make (runReport.verify.remaining[].dropped), in
// Notion's own words and as the person reads them.

const (
	notionImportViewSettingFilter = "filter"
	notionImportViewSettingSorts  = "sorts"
	// A migration's ledger kind: what each view it made set aside, by the
	// view's staged source.
	notionMigrationLedgerViewDropped = "view_dropped"
	// How long the Notion side of one kept setting may be: a longer one is
	// kept shortened, as JSON that still reads — its first items — and says
	// so (cut), its say made from it whole (notionImportViewDroppedShortened).
	notionImportViewDroppedBytes = 4 << 10
)

// notionImportViewReasons are why a view didn't come whole: each reason, and
// each part of a setting set aside with why (drop), kept as Notion gave it
// under a key of its own that sorted leaves out.
type notionImportViewReasons map[string]struct{}

// notionImportViewDroppedMark starts the key of a part set aside.
const notionImportViewDroppedMark = "\x00dropped\x00"

func (reasons notionImportViewReasons) add(reason string) { reasons[reason] = struct{}{} }

// drop gives a reason with the part of a setting it sets aside. A hidden
// property gone from Notion's database is nothing to make again: hiding it
// changes nothing.
func (reasons notionImportViewReasons) drop(setting, reason string, part any) {
	reasons.add(reason)
	if part == nil || reason == notionImportIssueViewStaleHiddenProperty {
		return
	}
	given, err := json.Marshal(part)
	if err != nil {
		return
	}
	kept, err := json.Marshal(notionMigrationVerifyDropped{Setting: setting, Notion: string(given), Why: reason})
	if err == nil {
		reasons[notionImportViewDroppedMark+string(kept)] = struct{}{}
	}
}

// sorted are the reasons, without the parts set aside.
func (reasons notionImportViewReasons) sorted() []string {
	result := make([]string, 0, len(reasons))
	for reason := range reasons {
		if !strings.HasPrefix(reason, notionImportViewDroppedMark) {
			result = append(result, reason)
		}
	}
	sort.Strings(result)
	return result
}

// dropped are the parts set aside, in the order of their settings.
func (reasons notionImportViewReasons) dropped() []notionMigrationVerifyDropped {
	keys := []string{}
	for reason := range reasons {
		if strings.HasPrefix(reason, notionImportViewDroppedMark) {
			keys = append(keys, reason)
		}
	}
	sort.Strings(keys)
	dropped := make([]notionMigrationVerifyDropped, 0, len(keys))
	for _, key := range keys {
		kept := notionMigrationVerifyDropped{}
		if json.Unmarshal([]byte(strings.TrimPrefix(key, notionImportViewDroppedMark)), &kept) == nil {
			dropped = append(dropped, kept)
		}
	}
	return dropped
}

// notionTerms is a part of a view's filter the conversion pointed at the
// imported properties, said again by the Notion properties it names.
func (converter *notionImportViewConverter) notionTerms(part any) any {
	switch typed := part.(type) {
	case map[string]any:
		said := make(map[string]any, len(typed))
		for key, value := range typed {
			said[key] = converter.notionTerms(value)
			if text, named := value.(string); named && key == "property" {
				for notionID, id := range converter.notionIDs {
					if id == text {
						said[key] = notionID
					}
				}
			}
		}
		return said
	case []any:
		said := make([]any, len(typed))
		for index, value := range typed {
			said[index] = converter.notionTerms(value)
		}
		return said
	}
	return part
}

// keepNotionImportViewDropped keeps in a migration's ledger what a view it
// made set aside, each part said too by the names its Notion database gives
// its properties; a view made again with nothing set aside keeps nothing.
func keepNotionImportViewDropped(app core.App, migrationID, workspaceID, jobID, viewSourceID, dataSourceKey, viewID string, reasons notionImportViewReasons) error {
	if migrationID == "" {
		return nil
	}
	dropped := reasons.dropped()
	if len(dropped) == 0 {
		_, err := app.DB().NewQuery(`DELETE FROM {{leafen_notion_migration_ledger}} WHERE [[migration_id]]={:migrationId} AND [[source_id]]={:sourceId} AND [[kind]]={:kind}`).
			Bind(dbx.Params{"migrationId": migrationID, "sourceId": viewSourceID, "kind": notionMigrationLedgerViewDropped}).Execute()
		return err
	}
	staged := []struct {
		SourceID string `db:"source_id"`
		Title    string `db:"title"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[source_id]], [[title]] FROM {{leafen_notion_import_sources}}
		WHERE [[job_id]]={:jobId} AND [[kind]] IN ('property','issue') AND [[parent_source_id]]={:key} AND instr([[source_id]], ':property:')>0
	`).Bind(dbx.Params{"jobId": jobID, "key": dataSourceKey}).All(&staged); err != nil {
		return err
	}
	names := map[string]string{}
	for _, property := range staged {
		_, notionID, _ := strings.Cut(property.SourceID, ":property:")
		notionID, _, _ = strings.Cut(notionID, "#")
		names[notionImportPropertyKey(notionID)] = property.Title
	}
	for index := range dropped {
		var part any
		if json.Unmarshal([]byte(dropped[index].Notion), &part) == nil {
			dropped[index].Say = notionViewDroppedSay(dropped[index].Setting, part, names)
			dropped[index].Notion, dropped[index].Cut = notionImportViewDroppedShortened(dropped[index].Notion, part)
		}
	}
	state, err := json.Marshal(dropped)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`
		INSERT INTO {{leafen_notion_migration_ledger}} ([[migration_id]],[[workspace_id]],[[source_id]],[[kind]],[[native_id]],[[state]])
		VALUES ({:migrationId},{:workspaceId},{:sourceId},{:kind},{:viewId},{:state})
		ON CONFLICT ([[migration_id]],[[source_id]],[[kind]]) DO UPDATE SET [[native_id]]=excluded.[[native_id]],[[state]]=excluded.[[state]]
	`).Bind(dbx.Params{
		"migrationId": migrationID, "workspaceId": workspaceID, "sourceId": viewSourceID,
		"kind": notionMigrationLedgerViewDropped, "viewId": viewID, "state": string(state),
	}).Execute()
	return err
}

// notionViewDroppedSay says a part of a view's setting as a person reads it:
// a filter's conditions by their properties' names, the conditions as
// Notion's API words them ("상태 select equals 진행"), a sort by its
// property and direction, any other setting by its name and value.
func notionViewDroppedSay(setting string, part any, names map[string]string) string {
	name := func(reference any) string {
		text, _ := reference.(string)
		return cmpOr(names[notionImportPropertyKey(text)], text)
	}
	object, _ := part.(map[string]any)
	switch setting {
	case notionImportViewSettingFilter, "quick_filters":
		return notionViewDroppedCondition(object, name)
	case notionImportViewSettingSorts:
		subject := name(object["property"])
		if timestamp, ok := object["timestamp"].(string); ok {
			subject = timestamp
		}
		return strings.TrimSpace(subject + " " + fmt.Sprint(object["direction"]))
	}
	// A map's keys in words ("zoom level \"decade\""), the properties it
	// names by their names.
	return strings.TrimSpace(setting + " " + notionViewDroppedOperators(notionViewDroppedNamed(part, name)))
}

// notionViewDroppedNamed is a setting with each property it names by
// Notion's ID named as its database names it.
func notionViewDroppedNamed(part any, name func(any) string) any {
	switch typed := part.(type) {
	case map[string]any:
		named := make(map[string]any, len(typed))
		for key, value := range typed {
			if _, reference := value.(string); reference && (key == "property" || strings.HasSuffix(key, "property_id")) {
				named[key] = name(value)
				continue
			}
			named[key] = notionViewDroppedNamed(value, name)
		}
		return named
	case []any:
		named := make([]any, len(typed))
		for index, value := range typed {
			named[index] = notionViewDroppedNamed(value, name)
		}
		return named
	}
	return part
}

// notionViewDroppedCondition says a filter's condition or group of them; a
// filter-bar pill is its property's condition, keyed by the property.
func notionViewDroppedCondition(object map[string]any, name func(any) string) string {
	for _, conjunction := range []string{"and", "or"} {
		if children, ok := object[conjunction].([]any); ok {
			said := []string{}
			for _, child := range children {
				inner, _ := child.(map[string]any)
				said = append(said, notionViewDroppedCondition(inner, name))
			}
			return "(" + strings.Join(said, " "+conjunction+" ") + ")"
		}
	}
	subject, rest := "", map[string]any{}
	for key, value := range object {
		switch {
		case key == "property":
			subject = name(value)
		case key == "timestamp":
			subject, _ = value.(string)
		default:
			rest[key] = value
		}
	}
	keys := make([]string, 0, len(rest))
	for key := range rest {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	said := []string{}
	for _, key := range keys {
		condition, _ := rest[key].(map[string]any)
		if subject == "" && condition != nil && len(rest) == 1 {
			// A filter-bar pill: its key is the property.
			subject = name(key)
			for kind, inner := range condition {
				said = append(said, kind+" "+notionViewDroppedOperators(inner))
			}
			continue
		}
		said = append(said, key+" "+notionViewDroppedOperators(rest[key]))
	}
	return strings.TrimSpace(subject + " " + strings.Join(said, " "))
}

// notionViewDroppedOperators says a condition's operators and operands:
// "is_not_empty" as "is not empty", a word quoted, a relative date by its
// name.
func notionViewDroppedOperators(value any) string {
	condition, ok := value.(map[string]any)
	if !ok {
		encoded, _ := json.Marshal(value)
		return notionViewDroppedShort(string(encoded))
	}
	operators := make([]string, 0, len(condition))
	for operator := range condition {
		operators = append(operators, operator)
	}
	sort.Strings(operators)
	said := []string{}
	for _, operator := range operators {
		words := strings.ReplaceAll(operator, "_", " ")
		switch operand := condition[operator].(type) {
		case bool:
			if !operand {
				words += " false"
			}
		case string:
			words += fmt.Sprintf(" %q", operand)
		case float64:
			words += " " + fmt.Sprint(operand)
		case map[string]any:
			if len(operand) == 0 {
				break
			}
			words += " " + notionViewDroppedOperators(operand)
		default:
			encoded, _ := json.Marshal(operand)
			words += " " + notionViewDroppedShort(string(encoded))
		}
		said = append(said, words)
	}
	return strings.Join(said, ", ")
}

func notionViewDroppedShort(text string) string {
	if runes := []rune(text); len(runes) > 200 {
		return string(runes[:200]) + "…"
	}
	return text
}

// viewsDropped puts what each view set aside under the check's differences
// in the setting it differs in: Notion's filter's conditions and quick
// filters under its filter, its sorts under its sorts, its shown properties
// under its columns and widths, a group under its group. What no such
// difference takes — a setting the check doesn't compare (a chart's type, a
// form left open, a timeline's zoom, a card's preview), or one it compares
// that came out alike — is the view's difference of its own, the other
// settings: how many Notion had that didn't come, each named, why each
// part's own (2026-12-09: those stood in the ledger and nowhere a person or
// an agent reads).
func (v *notionMigrationVerifier) viewsDropped() error {
	kept := []struct {
		ViewID string `db:"native_id"`
		State  string `db:"state"`
	}{}
	if err := v.app.DB().NewQuery(`SELECT [[native_id]], [[state]] FROM {{leafen_notion_migration_ledger}} WHERE [[migration_id]]={:migrationId} AND [[kind]]={:kind}`).
		Bind(dbx.Params{"migrationId": v.migrationID, "kind": notionMigrationLedgerViewDropped}).All(&kept); err != nil || len(kept) == 0 {
		return err
	}
	byView, placed := map[string][]notionMigrationVerifyDropped{}, map[string][]bool{}
	for _, view := range kept {
		dropped := []notionMigrationVerifyDropped{}
		if json.Unmarshal([]byte(view.State), &dropped) == nil {
			byView[view.ViewID], placed[view.ViewID] = dropped, make([]bool, len(dropped))
		}
	}
	for index, difference := range v.remaining {
		if difference.Kind != notionMigrationVerifyKindView && difference.Kind != notionMigrationVerifyKindLinkedView {
			continue
		}
		for at, dropped := range byView[difference.ID] {
			if slices.Contains(notionMigrationVerifyDroppedSettings[difference.Setting], dropped.Setting) {
				v.remaining[index].Dropped = append(v.remaining[index].Dropped, dropped)
				placed[difference.ID][at] = true
			}
		}
	}
	for _, view := range v.compared {
		others, whys := []notionMigrationVerifyDropped{}, []string{}
		for at, dropped := range byView[view.ID] {
			if !placed[view.ID][at] {
				others = append(others, dropped)
				if !slices.Contains(whys, dropped.Why) {
					whys = append(whys, dropped.Why)
				}
			}
		}
		if len(others) == 0 {
			continue
		}
		sort.Strings(whys)
		view.Setting, view.Notion, view.Leafen = notionMigrationVerifySettingOther, fmt.Sprint(len(others)), "0"
		view.Reason, view.Dropped = strings.Join(whys, ","), others
		v.differ(view)
	}
	return nil
}

// notionMigrationVerifyDroppedSettings are the Notion settings each setting
// the check compares a view by is made of.
var notionMigrationVerifyDroppedSettings = map[string][]string{
	notionMigrationVerifySettingFilter:  {notionImportViewSettingFilter, "quick_filters"},
	notionMigrationVerifySettingSorts:   {notionImportViewSettingSorts},
	notionMigrationVerifySettingColumns: {"properties", "table_properties"},
	notionMigrationVerifySettingWidths:  {"properties", "table_properties"},
	notionMigrationVerifySettingGroup:   {"group_by", "sub_group_by"},
}

// notionImportViewDroppedShortened is the Notion side of a part set aside as
// kept: whole up to notionImportViewDroppedBytes, else shortened to JSON that
// still reads — a list's first items, an object with its largest list or
// object shortened so — and cut true. One that can't be shortened so stays
// whole: never JSON broken off mid-way.
func notionImportViewDroppedShortened(given string, part any) (string, bool) {
	if len(given) <= notionImportViewDroppedBytes {
		return given, false
	}
	shortened, cut := notionJSONShortened(part, notionImportViewDroppedBytes)
	encoded, err := json.Marshal(shortened)
	if !cut || err != nil || len(encoded) >= len(given) {
		return given, false
	}
	return string(encoded), true
}

// notionJSONShortened is a JSON value within about room bytes: a list's
// first items that fit, or an object with its largest list or object
// shortened to fit; and whether anything was left out.
func notionJSONShortened(value any, room int) (any, bool) {
	size := func(part any) int {
		encoded, _ := json.Marshal(part)
		return len(encoded)
	}
	whole := size(value)
	if whole <= room {
		return value, false
	}
	switch typed := value.(type) {
	case []any:
		kept, used := []any{}, 2
		for _, item := range typed {
			item, _ = notionJSONShortened(item, room-used-1)
			if used+size(item)+1 > room {
				break
			}
			kept = append(kept, item)
			used += size(item) + 1
		}
		return kept, true
	case map[string]any:
		largest, largestSize := "", 0
		for key, child := range typed {
			switch child.(type) {
			case []any, map[string]any:
				if childSize := size(child); childSize > largestSize {
					largest, largestSize = key, childSize
				}
			}
		}
		if largest == "" {
			return value, false
		}
		child, cut := notionJSONShortened(typed[largest], room-(whole-largestSize))
		if !cut {
			return value, false
		}
		shortened := make(map[string]any, len(typed))
		for key, item := range typed {
			shortened[key] = item
		}
		shortened[largest] = child
		return shortened, true
	}
	return value, false
}
