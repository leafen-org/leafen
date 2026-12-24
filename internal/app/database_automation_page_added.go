package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// databaseAutomationPageAddedDelay is how long a "페이지 추가" automation
// waits after the page is made before it runs, with the page as it is then:
// what was typed in it meanwhile, a title typed in its first seconds among
// it. The wait is the run's job's not_before, so a restart
// keeps it.
const databaseAutomationPageAddedDelay = 4 * time.Second

// refreshDatabaseAutomationAddedPages gives each page-added candidate the
// page as it is when the automation runs, which it waited for: its trigger
// is judged by it and its actions read its values then (RunSnapshotJSON)
// and run at that time — what was typed meanwhile is the adding's
// (databaseAutomationEditFoldedIntoAdding) — while the view it was added
// to is judged as it was added. A page gone or in the trash by then runs
// nothing; its candidates come back in gone.
func refreshDatabaseAutomationAddedPages(
	app core.App, candidates []databaseAutomationEvaluationCandidate,
) (gone map[int]bool, err error) {
	events := []plannedDatabaseAutomationEvent{}
	for _, candidate := range candidates {
		if databaseAutomationAddedPageWaits(candidate) {
			events = append(events, plannedDatabaseAutomationEvent{RowID: candidate.RowID})
		}
	}
	gone = map[int]bool{}
	if len(events) == 0 {
		return gone, nil
	}
	snapshots, err := loadDatabaseAutomationEventSnapshots(app, events)
	if err != nil {
		return nil, err
	}
	present, err := loadDatabaseAutomationLiveRows(app, events)
	if err != nil {
		return nil, err
	}
	for index := range candidates {
		candidate := &candidates[index]
		if !databaseAutomationAddedPageWaits(*candidate) {
			continue
		}
		if _, live := present[candidate.RowID]; !live {
			gone[index] = true
			continue
		}
		encoded, err := json.Marshal(snapshots[candidate.RowID])
		if err != nil {
			return nil, err
		}
		candidate.RunSnapshotJSON = string(encoded)
		// It runs, and reads "now", when its wait ends.
		candidate.EventCreated += databaseAutomationPageAddedDelay.Milliseconds()
	}
	return gone, nil
}

func databaseAutomationAddedPageWaits(candidate databaseAutomationEvaluationCandidate) bool {
	return candidate.EventType == databaseAutomationTriggerRowAdded
}

// databaseAutomationTriggerRow is the row a candidate's trigger is judged
// by, and the properties it edited: as the edit left it, or a page added
// as its automation runs, each property then holding a value edited by the
// adding (databaseAutomationTriggerMatches) — so "페이지 추가 및 이름 포함"
// runs for a new row whose name was typed after it was made.
func databaseAutomationTriggerRow(candidate databaseAutomationEvaluationCandidate) (map[string]graphRowValue, string) {
	values := map[string]graphRowValue{}
	if candidate.RunSnapshotJSON == "" {
		_ = json.Unmarshal([]byte(candidate.RowSnapshotJSON), &values)
		return values, candidate.ChangedPropertyIDs
	}
	_ = json.Unmarshal([]byte(candidate.RunSnapshotJSON), &values)
	changed := strings.Split(candidate.ChangedPropertyIDs, "\x00")
	for propertyID := range values {
		changed = append(changed, propertyID)
	}
	return values, strings.Join(changed, "\x00")
}

// databaseAutomationEditFoldedIntoAdding is whether a property edit is part
// of its page's adding: made while the page's "페이지 추가"
// automations wait (databaseAutomationPageAddedDelay), by an automation
// there as the page was added, whose adding then reads what the edit left
// (databaseAutomationTriggerRow), so the edit runs nothing apart. A name
// typed into a new row runs "페이지 추가 및 이름 포함", "이름 포함" and
// "페이지 추가 또는 이름 포함" each once; typed later, the last two run
// again.
func databaseAutomationEditFoldedIntoAdding(
	app core.App, state *databaseAutomationEvaluationState, candidate databaseAutomationEvaluationCandidate,
) (bool, error) {
	if candidate.EventType != databaseAutomationTriggerPropertyEdited || candidate.RowID == "" {
		return false, nil
	}
	added, known := state.rowsAdded[candidate.RowID]
	if !known {
		var created []int64
		// When it was made, not its place among the rows made (database_row_made_order.go).
		err := app.DB().NewQuery(`SELECT [[created]] FROM {{leafen_database_row_pages}} WHERE [[row_id]] = {:id}`).
			Bind(dbx.Params{"id": candidate.RowID}).Column(&created)
		if err != nil {
			return false, err
		}
		if len(created) == 1 {
			added = created[0]
		}
		state.rowsAdded[candidate.RowID] = added
	}
	return added > 0 && candidate.DefinitionCreated <= added &&
		candidate.EventCreated < added+databaseAutomationPageAddedDelay.Milliseconds(), nil
}

func loadDatabaseAutomationLiveRows(
	app core.App, events []plannedDatabaseAutomationEvent,
) (map[string]struct{}, error) {
	params := dbx.Params{}
	placeholders := make([]string, 0, len(events))
	for _, event := range events {
		key := fmt.Sprintf("liveRow%d", len(placeholders))
		params[key] = event.RowID
		placeholders = append(placeholders, "{:"+key+"}")
	}
	rows := []string{}
	err := app.DB().NewQuery(`
		SELECT [[id]] FROM {{leafen_database_rows}}
		WHERE [[id]] IN (` + strings.Join(placeholders, ",") + `)
			AND ` + databaseRowNotTrashedSQL("[[id]]") + `
	`).Bind(params).Column(&rows)
	if err != nil {
		return nil, err
	}
	present := make(map[string]struct{}, len(rows))
	for _, id := range rows {
		present[id] = struct{}{}
	}
	return present, nil
}
