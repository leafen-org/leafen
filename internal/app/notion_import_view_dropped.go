package app

import (
	"database/sql"
	"encoding/json"
	"errors"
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
// aside reports it here: a filter's condition, a sort, a filter-bar pill or
// a shown property one by one, any other setting whole. A migration keeps them with the view
// (its ledger, notionMigrationLedgerViewDropped), and its check names them
// under the difference they make (runReport.verify.remaining[].dropped), as
// Notion gave them for the agent and in the person's words
// (notion_import_view_dropped_words.go), which are all the report says.

const (
	notionImportViewSettingFilter       = "filter"
	notionImportViewSettingSorts        = "sorts"
	notionImportViewSettingQuickFilters = "quick_filters"
	// A migration's ledger kind: what each view it made set aside, by the
	// view's staged source.
	notionMigrationLedgerViewDropped = "view_dropped"
	// How long the Notion side of one kept setting may be: a longer one is
	// kept shortened, as JSON that still reads — its first items — and says
	// so (cut; notionImportViewDroppedShortened).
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
// made set aside, as Notion gave it; a view made again with nothing set aside
// keeps nothing. The check says each part in the person's words (viewsDropped).
func keepNotionImportViewDropped(app core.App, migrationID, workspaceID, viewSourceID, viewID string, reasons notionImportViewReasons) error {
	if migrationID == "" {
		return nil
	}
	dropped := reasons.dropped()
	if len(dropped) == 0 {
		_, err := app.DB().NewQuery(`DELETE FROM {{leafen_notion_migration_ledger}} WHERE [[migration_id]]={:migrationId} AND [[source_id]]={:sourceId} AND [[kind]]={:kind}`).
			Bind(dbx.Params{"migrationId": migrationID, "sourceId": viewSourceID, "kind": notionMigrationLedgerViewDropped}).Execute()
		return err
	}
	for index := range dropped {
		var part any
		if json.Unmarshal([]byte(dropped[index].Notion), &part) == nil {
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
		SourceID string `db:"source_id"`
		ViewID   string `db:"native_id"`
		State    string `db:"state"`
	}{}
	if err := v.app.DB().NewQuery(`SELECT [[source_id]], [[native_id]], [[state]] FROM {{leafen_notion_migration_ledger}} WHERE [[migration_id]]={:migrationId} AND [[kind]]={:kind}`).
		Bind(dbx.Params{"migrationId": v.migrationID, "kind": notionMigrationLedgerViewDropped}).All(&kept); err != nil || len(kept) == 0 {
		return err
	}
	byView, placed := map[string][]notionMigrationVerifyDropped{}, map[string][]bool{}
	names := map[string]map[string]string{}
	for _, view := range kept {
		dropped := []notionMigrationVerifyDropped{}
		if json.Unmarshal([]byte(view.State), &dropped) == nil {
			known, err := v.droppedPropertyNames(view.SourceID, names)
			if err != nil {
				return err
			}
			for index := range dropped {
				sayNotionViewDropped(&dropped[index], v.language, known)
			}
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

// sayNotionViewDropped says a part a view set aside in the person's words, by
// the names its database gives its properties in this run. One an earlier
// run's words already say keeps them where the database no longer names a
// property of it.
func sayNotionViewDropped(dropped *notionMigrationVerifyDropped, language string, names map[string]string) {
	var part any
	if json.Unmarshal([]byte(dropped.Notion), &part) != nil {
		return
	}
	if said, named := notionViewDroppedWords(language, dropped.Setting, part, names); named || dropped.Say == "" {
		dropped.Say = said
	}
}

// droppedPropertyNames are the names a staged view's data source gives its
// properties, by their Notion IDs, read once for each data source (known).
func (v *notionMigrationVerifier) droppedPropertyNames(viewSourceID string, known map[string]map[string]string) (map[string]string, error) {
	key := ""
	if err := v.app.DB().NewQuery(`
		SELECT COALESCE(NULLIF(json_extract([[text]], '$.dataSourceKey'), ''), [[parent_source_id]]) FROM {{leafen_notion_import_sources}}
		WHERE [[job_id]]={:jobId} AND [[source_id]]={:sourceId} AND [[kind]]='view'
	`).Bind(dbx.Params{"jobId": v.jobID, "sourceId": viewSourceID}).Row(&key); errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	if names, read := known[key]; read {
		return names, nil
	}
	staged := []struct {
		SourceID string `db:"source_id"`
		Title    string `db:"title"`
	}{}
	if err := v.app.DB().NewQuery(`
		SELECT [[source_id]], [[title]] FROM {{leafen_notion_import_sources}}
		WHERE [[job_id]]={:jobId} AND [[kind]] IN ('property','issue') AND [[parent_source_id]]={:key} AND instr([[source_id]], ':property:')>0
	`).Bind(dbx.Params{"jobId": v.jobID, "key": key}).All(&staged); err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, property := range staged {
		_, notionID, _ := strings.Cut(property.SourceID, ":property:")
		notionID, _, _ = strings.Cut(notionID, "#")
		names[notionImportPropertyKey(notionID)] = property.Title
	}
	known[key] = names
	return names, nil
}

// notionMigrationVerifyDroppedSettings are the Notion settings each setting
// the check compares a view by is made of.
var notionMigrationVerifyDroppedSettings = map[string][]string{
	notionMigrationVerifySettingFilter:  {notionImportViewSettingFilter, notionImportViewSettingQuickFilters},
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
