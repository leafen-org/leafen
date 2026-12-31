package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A migration's run again leaves what its source didn't change as the run
// that made it left it. What that run brought short, on a Leafen that
// couldn't bring it yet, would so stay short however often the move is run
// again. So each run keeps in the ledger which conversion of Leafen's it was
// started with (notionImportConversion), and the first run again on a newer
// one gives the views and properties it keeps what the conversions since
// bring besides: it converts each as both would, and gives it only the
// settings the two differ in, each only where it still stands as the older
// one left it. A setting a person changed in Leafen since stays theirs, and
// the check says what of it didn't come, and that it was kept
// (notionMigrationVerifyKeptAsChanged). Run again on the same Leafen, nothing
// is corrected, so what a person takes away after a correction stays away.

// notionImportConversion numbers how Leafen converts what it reads of a view
// and a property. A change to it that what was moved before should take too
// goes up by one here, and the converter keeps, under its number, what it did
// before (notionImportViewConverter.lacks).
//
//	1: a filter-bar filter with nothing chosen yet comes; a chart drawing
//	   each row keeps its two properties; sub-items nest, by a relation held
//	   to one page, which stays held to one, in views hiding that relation; a
//	   rollup per status group counts its group.
//	2: sub-items nest by a relation told apart by more than its one-page side
//	   (notion_import_subitem_pair.go).
//	3: sub-items no view could say are on nest by the relation turning them on
//	   makes, and where that isn't sure a view says so
//	   (notion_import_subitems_unsaid.go).
const notionImportConversion = 3

// notionMigrationVerifyKeptAsChanged is why a view lacks a setting an earlier
// version didn't bring and a run again would, had nobody changed it in Leafen.
const notionMigrationVerifyKeptAsChanged = "kept_as_changed"

// The ledger's entry of the conversion a migration's last finished run was
// started with.
const (
	notionMigrationLedgerConversion       = "conversion"
	notionMigrationLedgerConversionSource = "run"
)

// notionImportCorrecting is what a link turn knows of the conversion the runs
// before were brought up to, once read, how many views and properties it
// corrected, which the turn adds to the run's report, and the data sources
// whose sub-items it put under their parents.
type notionImportCorrecting struct {
	conversion *int
	corrected  int
	nested     map[string]bool
}

// loadNotionMigrationConversion is the conversion what a migration moved was
// last brought up to; 0 for a move from before it was kept.
func loadNotionMigrationConversion(app core.App, migrationID string) (int, error) {
	state, err := notionMigrationLedgerState(app, migrationID, notionMigrationLedgerConversionSource, notionMigrationLedgerConversion)
	if err != nil || state == "" {
		return 0, err
	}
	known, err := strconv.Atoi(state)
	if err != nil {
		return 0, nil
	}
	return known, nil
}

// keepNotionMigrationConversion keeps, as a run ends, the conversion it was
// started with. One started before runs kept it, or resumed from such a
// Leafen's stop, keeps none: what it made is for the next run to correct.
func keepNotionMigrationConversion(app core.App, payload notionImportJobPayload) error {
	if payload.MigrationID == "" || payload.Conversion == 0 {
		return nil
	}
	_, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_notion_migration_ledger}}
			([[migration_id]],[[workspace_id]],[[source_id]],[[kind]],[[native_id]],[[page_id]],[[state]])
		SELECT [[id]], [[workspace_id]], {:sourceId}, {:kind}, '', '', {:conversion}
		FROM {{leafen_notion_migrations}} WHERE [[id]]={:migrationId}
		ON CONFLICT ([[migration_id]],[[source_id]],[[kind]]) DO UPDATE SET [[state]]=excluded.[[state]]
	`).Bind(dbx.Params{
		"migrationId": payload.MigrationID, "sourceId": notionMigrationLedgerConversionSource,
		"kind": notionMigrationLedgerConversion, "conversion": strconv.Itoa(payload.Conversion),
	}).Execute()
	return err
}

// earlierConversion is the conversion what this run keeps was made by, and
// whether this run corrects it: a run again, on a newer one.
func (linker *notionImportLinker) earlierConversion() (int, bool, error) {
	if linker.payload.MigrationRerunSince <= 0 || linker.payload.Conversion == 0 {
		return 0, false, nil
	}
	if linker.conversion == nil {
		known, err := loadNotionMigrationConversion(linker.app, linker.payload.MigrationID)
		if err != nil {
			return 0, false, err
		}
		linker.conversion = &known
	}
	return *linker.conversion, *linker.conversion < linker.payload.Conversion, nil
}

// correctView brings a view an earlier run made, which its source hasn't changed
// since, up to date: what conversions since that run's bring besides, once,
// and its sub-items' order as their parents name them now
// (notion_import_subitem_order.go). One a person made another kind of view, or
// moved to another database, is theirs.
func (linker *notionImportLinker) correctView(source storedNotionSource, plan notionImportViewPlan, viewID string) error {
	if plan.Type == graphViewTypeDashboard {
		return nil
	}
	if plan.LinkedBlock != "" && plan.Type == graphViewTypeForm {
		plan.Type = graphViewTypeTable
	}
	view, pageID, found, err := linker.madeView(viewID)
	if err != nil || !found || view.Type != plan.Type {
		return err
	}
	dataSourceKey := cmpOr(plan.DataSourceKey, source.ParentSourceID)
	dataSourceID, err := linker.lookup(dataSourceKey, "data_source")
	if err != nil || dataSourceID == "" || dataSourceID != view.DataSourceID {
		return err
	}
	sourcePageID, err := linker.dataSourcePage(dataSourceID)
	if err != nil {
		return err
	}
	converter, err := linker.viewConverter(dataSourceID, dataSourceKey, sourcePageID)
	if err != nil {
		return err
	}
	earlier, corrects, err := linker.earlierConversion()
	if err != nil {
		return err
	}
	if err := linker.knowViewSubitems(converter, source.SourceID); err != nil { // notion_import_subitem_order.go
		return err
	}
	config := maps.Clone(view.Config)
	if config == nil {
		config = map[string]any{}
	}
	unread := converter.subitemsUnread
	if !corrects && unread == nil {
		// The rows it came with since, or moved since, go under their parents,
		// once a turn for all the views of their data source.
		if converter.subitemsNest && !linker.nested[dataSourceID] {
			if err := linker.nestSubitems(dataSourceID, sourcePageID, *converter.subitems); err != nil {
				return err
			}
			if linker.nested == nil {
				linker.nested = map[string]bool{}
			}
			linker.nested[dataSourceID] = true
		}
		if err := converter.placeSubitems(plan.Type, config); err != nil {
			return err
		}
		if !notionImportSameSetting(config["rowOrder"], view.Config["rowOrder"]) {
			if _, err = linker.saveView(pageID, viewID, view, config); err != nil {
				return err
			}
		}
		return linker.keepViewSubitems(converter, source.SourceID, viewID, view.Type, config)
	}
	base := withNotionImportTitleHidden(importViewBase(nil), plan)
	delete(base, "rowOrder")
	if order, kept := view.Config["rowOrder"]; kept {
		base["rowOrder"] = order
	}
	// Made by an earlier conversion, or before the reading named the relation
	// its sub-items nest by (notion_migration_formats_subitems.go).
	was := unread
	if corrects {
		was = converter.asOf(earlier)
	}
	before, lost, err := was.settings(plan, base)
	if err != nil {
		return err
	}
	now, reasons, err := converter.settings(plan, base)
	if err != nil {
		return err
	}
	kept := correctNotionImportSettings(config, before, now)
	// Its sub-items' order, which both conversions read as it is now.
	if err := converter.placeSubitems(plan.Type, config); err != nil {
		return err
	}
	corrected := !notionImportSameSetting(config, view.Config)
	if corrected {
		taken, err := linker.saveView(pageID, viewID, view, config)
		if err != nil {
			return err
		}
		if !taken {
			// Refused, it stays as it was, and the check says what it lacks.
			return nil
		}
		linker.corrected++
	}
	// What it sets aside may be told more exactly since, too.
	_, unsaid := reasons[notionImportIssueViewSubitemsNotSaid]
	if corrected || unsaid || len(kept) > 0 || !slices.EqualFunc(lost.dropped(), reasons.dropped(), notionMigrationVerifyDropped.same) {
		if err := linker.settleCorrectedView(source, viewID, reasons, notionImportStillLost(lost, reasons, kept, config, converter)); err != nil {
			return err
		}
	}
	if err := linker.subitemsOn(converter, dataSourceID); err != nil { // notion_import_subitems.go
		return err
	}
	return linker.keepViewSubitems(converter, source.SourceID, viewID, view.Type, config)
}

// settings is a staged view's config as the converter converts it, read back.
func (converter *notionImportViewConverter) settings(plan notionImportViewPlan, base map[string]any) (map[string]any, notionImportViewReasons, error) {
	encoded, reasons, err := converter.config(plan, base)
	if err != nil {
		return nil, nil, err
	}
	config := map[string]any{}
	return config, reasons, json.Unmarshal(encoded, &config)
}

// correctNotionImportSettings gives a view's config what the newer conversion
// brings (now) and the one that made it didn't (before), where it still holds
// what that one gave it, and names the settings a person changed since, which
// it leaves. The properties it hides besides join those it hides.
func correctNotionImportSettings(config, before, now map[string]any) map[string]bool {
	kept := map[string]bool{}
	settings := maps.Clone(before)
	maps.Copy(settings, now)
	for _, setting := range slices.Sorted(maps.Keys(settings)) {
		was, is := before[setting], now[setting]
		if notionImportSameSetting(was, is) || notionImportSameSetting(config[setting], is) {
			continue
		}
		if setting == "hiddenProperties" {
			hidden, _ := config[setting].([]any)
			more, _ := is.([]any)
			known, _ := was.([]any)
			for _, id := range more {
				if !slices.Contains(known, id) && !slices.Contains(hidden, id) {
					hidden = append(slices.Clone(hidden), id)
				}
			}
			config[setting] = hidden
			continue
		}
		if !notionImportSameSetting(config[setting], was) {
			kept[setting] = true
			continue
		}
		if is == nil {
			delete(config, setting)
		} else {
			config[setting] = is
		}
	}
	return kept
}

// notionImportSameSetting reports whether two settings say the same: one that
// isn't there says what an empty one does.
func notionImportSameSetting(left, right any) bool {
	said := func(setting any) string {
		encoded, err := json.Marshal(setting)
		if err != nil {
			return fmt.Sprint(setting)
		}
		if text := string(encoded); text != "[]" && text != "{}" {
			return text
		}
		return "null"
	}
	return said(left) == said(right)
}

// notionImportStillLost are the parts the conversion that made a view set
// aside (lost) and this one brings, which the view, its settings changed in
// Leafen since (kept), still lacks.
func notionImportStillLost(
	lost, reasons notionImportViewReasons, kept map[string]bool, config map[string]any, converter *notionImportViewConverter,
) []notionMigrationVerifyDropped {
	if len(kept) == 0 {
		return nil
	}
	still := []notionMigrationVerifyDropped{}
	now := reasons.dropped()
	for _, part := range lost.dropped() {
		if slices.ContainsFunc(now, func(other notionMigrationVerifyDropped) bool {
			return other.Setting == part.Setting && other.Notion == part.Notion
		}) {
			continue
		}
		switch {
		case part.Setting == notionImportViewSettingQuickFilters:
			if !kept["quickFilters"] || converter.filterBarHolds(part.Notion, config) {
				continue
			}
		case strings.HasSuffix(part.Setting, "_axis_property_id"):
			if !slices.ContainsFunc(slices.Collect(maps.Keys(kept)), func(setting string) bool { return strings.HasPrefix(setting, "chart") }) {
				continue
			}
		default:
			continue
		}
		part.Why = notionMigrationVerifyKeptAsChanged
		still = append(still, part)
	}
	return still
}

// filterBarHolds reports whether a view's filter bar holds a filter of the
// property a filter-bar filter Notion gave names.
func (converter *notionImportViewConverter) filterBarHolds(given string, config map[string]any) bool {
	named := map[string]any{}
	if json.Unmarshal([]byte(given), &named) != nil {
		return false
	}
	filters, _ := config["quickFilters"].([]any)
	for key := range named {
		property, found := converter.property(key)
		if found && !slices.ContainsFunc(filters, func(item any) bool {
			filter, _ := item.(map[string]any)
			return filter["propertyId"] == property.ID
		}) {
			return false
		}
	}
	return true
}

// settleCorrectedView has a corrected view answer for what this conversion of
// it sets aside alone, as a view made again does, and for what it still lacks
// as a person changed it.
func (linker *notionImportLinker) settleCorrectedView(
	source storedNotionSource, viewID string, reasons notionImportViewReasons, still []notionMigrationVerifyDropped,
) error {
	if err := forgetNotionMigrationViewIssues(linker.app, linker.payload.MigrationID, source.SourceID); err != nil {
		return err
	}
	for _, reason := range reasons.sorted() {
		if err := recordNotionImportViewIssue(linker.app, linker.job.ID, source.SourceID, reason); err != nil {
			return err
		}
	}
	for _, part := range still {
		if encoded, err := json.Marshal(part); err == nil {
			reasons[notionImportViewDroppedMark+string(encoded)] = struct{}{}
		}
	}
	return keepNotionImportViewDropped(linker.app, linker.payload.MigrationID, linker.job.WorkspaceID, source.SourceID, viewID, reasons)
}

// madeView reads a view a run made, with the page it is on; none for one a
// person deleted.
func (linker *notionImportLinker) madeView(viewID string) (databaseViewAuthority, string, bool, error) {
	pageID := ""
	err := linker.app.DB().NewQuery(`SELECT [[page_id]] FROM {{leafen_database_views}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": viewID}).Row(&pageID)
	if errors.Is(err, sql.ErrNoRows) {
		return databaseViewAuthority{}, "", false, nil
	}
	if err != nil {
		return databaseViewAuthority{}, "", false, err
	}
	view, found, err := loadDatabaseViewRecord(linker.app, pageID, viewID)
	return view, pageID, found, err
}

// saveView gives a view a run made new settings where it stands, nothing else
// of it changed; false when Leafen refuses them.
func (linker *notionImportLinker) saveView(pageID, viewID string, view databaseViewAuthority, config map[string]any) (bool, error) {
	encoded, err := json.Marshal(config)
	if err != nil {
		return false, err
	}
	return linker.saveCorrected(pageID, graphOperation{Kind: graphOperationKindUpsertView, View: &graphDatabaseView{
		ID: viewID, DataSourceID: view.DataSourceID, ContainerID: view.ContainerID, Type: view.Type, Name: view.Name,
		Position: view.Position, Config: encoded,
	}})
}

// saveCorrected writes a view or a property a run made with its new settings;
// false when Leafen refuses it, which leaves it as it was.
func (linker *notionImportLinker) saveCorrected(pageID string, operation graphOperation) (bool, error) {
	matcher := &notionMigrationFormatsMatcher{app: linker.app, job: linker.job, payload: linker.payload, batches: linker.documents}
	err := matcher.apply(pageID, []graphOperation{operation})
	refused := &notionImportRefusedError{}
	if errors.As(err, &refused) {
		return false, nil
	}
	return err == nil, err
}

// addNotionMigrationCorrected adds what a link turn corrected to its run's
// report.
func addNotionMigrationCorrected(app core.App, migrationID string, corrected int) error {
	if migrationID == "" || corrected == 0 {
		return nil
	}
	return updateNotionMigrationRunReport(app, migrationID, func(report *notionMigrationRunReport) { report.Corrected += corrected })
}
