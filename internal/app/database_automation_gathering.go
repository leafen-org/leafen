package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page added to a database, or edited in it, doesn't set its automations off
// at once: the run waits a moment and takes in what else is changed in the page
// meanwhile, however many edits that is, and runs once for the page as it is
// then. "30" typed as "3" and "0" is 30, not 3 and then 30; a name typed into a
// new page is the new page's. The conditions are judged by the page as it is
// then too, and a value put back to what it was isn't edited. Edits don't put
// the run off: those made after it began wait for a run of their own.
//
// The wait is the run's job's not_before, which a restart keeps. Each edit is
// an event of its own with a run of its own; whichever run comes to an
// automation and a page first settles all that page's events that wait for the
// automation (Folded), so an event that waits longer — a page held while it is
// copied, a long run not yet at its page — is run for once as well.

const (
	// databaseAutomationEditDelay is how long an edit waits before it runs the
	// automations that wait on it.
	databaseAutomationEditDelay = 3 * time.Second
	// databaseAutomationPageAddedDelay is how long a page added waits, in which
	// its first values are typed: the edits made meanwhile are the adding's.
	databaseAutomationPageAddedDelay = 4 * time.Second
)

// databaseAutomationWaitOf is how long an event waits before its run.
func databaseAutomationWaitOf(eventType string) time.Duration {
	if eventType == databaseAutomationTriggerRowAdded {
		return databaseAutomationPageAddedDelay
	}
	return databaseAutomationEditDelay
}

// databaseAutomationEdit is what an edit's event keeps of its page: what each
// property it changed held before it, "" for nothing. One that isn't there —
// a person's row in People, whose values its sync wrote — was changed all the
// same.
type databaseAutomationEdit struct {
	Version int               `json:"v"`
	Was     map[string]string `json:"was,omitempty"`
}

// databaseAutomationWaitingEvent is an event of a page that some automation
// may still wait to run for.
type databaseAutomationWaitingEvent struct {
	ID              string `db:"id"`
	RowID           string `db:"row_id"`
	EventType       string `db:"event_type"`
	ActorID         string `db:"actor_id"`
	Changed         string `db:"changed_property_ids"`
	RowSnapshotJSON string `db:"row_snapshot_json"`
	Frontier        int    `db:"captured_frontier"`
	Created         int64  `db:"created"`
	// SetOffBy is the agent that made it, "" for anyone else (automationSetOffBy).
	SetOffBy string `db:"set_off_by"`
}

// gather gives each candidate the page as it is now and what was changed in
// it since the first of the events its automation waits on, which is what set
// the run off: who made it, and when its wait was over. A page gone or in the
// trash by now runs nothing; its candidates come back in gone.
func (state *databaseAutomationEvaluationState) gather(
	app core.App, jobID string, candidates []databaseAutomationEvaluationCandidate,
) (gone map[int]bool, err error) {
	gone = map[int]bool{}
	rows := []plannedDatabaseAutomationEvent{}
	for _, candidate := range candidates {
		if candidate.EventType != databaseAutomationScheduleEvent {
			rows = append(rows, plannedDatabaseAutomationEvent{RowID: candidate.RowID})
		}
	}
	if len(rows) == 0 {
		return gone, nil
	}
	values, err := loadDatabaseAutomationEventSnapshots(app, rows)
	if err != nil {
		return nil, err
	}
	present, err := loadDatabaseAutomationLiveRows(app, rows)
	if err != nil {
		return nil, err
	}
	waiting, settled, err := loadDatabaseAutomationWaitingEvents(app, candidates[0].PageID, rows)
	if err != nil {
		return nil, err
	}
	begun, err := databaseAutomationTurnsOf(app, jobID)
	if err != nil {
		return nil, err
	}
	for index := range candidates {
		candidate := &candidates[index]
		if candidate.EventType == databaseAutomationScheduleEvent {
			continue
		}
		if _, live := present[candidate.RowID]; !live {
			gone[index] = true
			continue
		}
		candidate.Values = values[candidate.RowID]
		if turns, found := begun[automationStableID("hao", candidate.EventID, candidate.DefinitionID)]; found {
			candidate.resume(turns)
			continue
		}
		events := []databaseAutomationWaitingEvent{}
		for _, event := range waiting[candidate.RowID] {
			if event.Frontier >= candidate.UpdatedFrontier && !settled[[2]string{event.ID, candidate.DefinitionID}] {
				events = append(events, event)
			}
		}
		if slices.ContainsFunc(events, func(event databaseAutomationWaitingEvent) bool { return event.ID == candidate.EventID }) {
			candidate.takeIn(events)
		}
	}
	return gone, nil
}

// takeIn makes a candidate the run for all of its page's events its automation
// waits on, the first first.
func (candidate *databaseAutomationEvaluationCandidate) takeIn(events []databaseAutomationWaitingEvent) {
	first := events[0]
	candidate.Events = events
	candidate.EventType, candidate.ActorID, candidate.RowSnapshotJSON = first.EventType, first.ActorID, first.RowSnapshotJSON
	// It runs, and reads "now", when the wait of the first ends.
	candidate.EventCreated = first.Created + databaseAutomationWaitOf(first.EventType).Milliseconds()
	changed, seen := []string{}, map[string]bool{"": true}
	for _, event := range events {
		if event.ID != candidate.EventID {
			candidate.Folded = append(candidate.Folded, event.ID)
		}
		edit := databaseAutomationEdit{}
		if event.EventType != databaseAutomationTriggerRowAdded {
			// dropped read: an event from before edits kept what they changed says nothing of it, and all it names was changed
			_ = json.Unmarshal([]byte(event.RowSnapshotJSON), &edit)
		}
		for propertyID := range strings.SplitSeq(event.Changed, "\x00") {
			if seen[propertyID] {
				continue
			}
			seen[propertyID] = true
			if was, kept := edit.Was[propertyID]; !kept || first.EventType == databaseAutomationTriggerRowAdded ||
				!databaseRowNotificationSameValue(was, string(candidate.Values[propertyID].Value)) {
				changed = append(changed, propertyID)
			}
		}
	}
	if first.EventType == databaseAutomationTriggerRowAdded {
		// Each property that holds a value was edited by the adding
		// (databaseAutomationTriggerMatches): "페이지 추가 및 이름 포함" runs for a
		// new row whose name was typed after it was made.
		for propertyID := range candidate.Values {
			if !seen[propertyID] {
				changed = append(changed, propertyID)
			}
		}
	}
	candidate.ChangedPropertyIDs = strings.Join(changed, "\x00")
}

// resume makes a candidate the next turn of a run that began: for whoever set
// it off then, at the time it had. Its conditions were judged as it began.
func (candidate *databaseAutomationEvaluationCandidate) resume(turns databaseAutomationFilterProgress) {
	candidate.Begun, candidate.SetOffBy = true, turns.SetOffBy
	switch {
	case turns.At > 0:
		candidate.EventCreated, candidate.ActorID = turns.At, turns.ActorID
	case candidate.EventType == databaseAutomationTriggerRowAdded:
		candidate.EventCreated += databaseAutomationPageAddedDelay.Milliseconds()
	}
}

// settleFolded ends the wait of the events a candidate's run took in.
func (candidate databaseAutomationEvaluationCandidate) settleFolded(app core.App) error {
	for _, id := range candidate.Folded {
		folded := candidate
		folded.EventID = id
		if err := insertDatabaseAutomationOutcome(app, folded, databaseAutomationOutcomeStale, "", "{}"); err != nil {
			return err
		}
	}
	return nil
}

// loadDatabaseAutomationWaitingEvents reads the events of pages in the runs
// still to come on their database's page, in the order they were made, a
// page's adding first, and which of them each automation has settled.
func loadDatabaseAutomationWaitingEvents(app core.App, pageID string, rows []plannedDatabaseAutomationEvent) (
	map[string][]databaseAutomationWaitingEvent, map[[2]string]bool, error,
) {
	ids := make([]string, len(rows))
	for index, row := range rows {
		ids[index] = row.RowID
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, nil, err
	}
	const from = `
		FROM {{leafen_jobs}} [[job]] INDEXED BY [[idx_leafen_jobs_ready]]
		JOIN {{leafen_database_automation_events}} [[event]]
			INDEXED BY [[idx_leafen_database_automation_events_job_id]] ON [[event]].[[job_id]] = [[job]].[[id]]`
	const which = `
		WHERE [[job]].[[status]] = 'queued' AND [[job]].[[kind]] = {:kind} AND [[job]].[[page_id]] = {:pageId}
			AND [[event]].[[event_type]] <> 'schedule' AND [[event]].[[row_id]] IN (SELECT [[value]] FROM json_each({:rows}))`
	params := dbx.Params{"kind": databaseAutomationEventJobKind, "pageId": pageID, "rows": string(encoded)}
	events := []databaseAutomationWaitingEvent{}
	if err := app.DB().NewQuery(`
		SELECT [[event]].[[id]], [[event]].[[row_id]], [[event]].[[event_type]], [[event]].[[actor_id]],
			[[event]].[[changed_property_ids]], [[event]].[[row_snapshot_json]], [[event]].[[captured_frontier]], [[event]].[[created]],
			COALESCE(json_extract([[job]].[[payload_json]], '$.setOffBy'), '') AS [[set_off_by]]` +
		from + which + `
		ORDER BY [[event]].[[event_type]] <> 'row_added', [[event]].[[created]], [[event]].[[id]]
	`).Bind(params).All(&events); err != nil {
		return nil, nil, err
	}
	outcomes := []struct {
		EventID      string `db:"event_id"`
		DefinitionID string `db:"definition_id"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[outcome]].[[event_id]], [[outcome]].[[definition_id]]` + from + `
		JOIN {{leafen_database_automation_outcomes}} [[outcome]] ON [[outcome]].[[event_id]] = [[event]].[[id]]` + which).
		Bind(params).All(&outcomes); err != nil {
		return nil, nil, err
	}
	waiting, settled := map[string][]databaseAutomationWaitingEvent{}, map[[2]string]bool{}
	for _, event := range events {
		waiting[event.RowID] = append(waiting[event.RowID], event)
	}
	for _, outcome := range outcomes {
		settled[[2]string{outcome.EventID, outcome.DefinitionID}] = true
	}
	return waiting, settled, nil
}

// waitsOutPageAdding puts a run off while a page it is about was just added
// and waits yet: the edits in it are the adding's, and run with it.
func waitsOutPageAdding(app core.App, job storedJob) (bool, error) {
	now, until := time.Now().UTC().UnixMilli(), int64(0)
	if err := app.DB().NewQuery(`
		SELECT COALESCE(MAX([[adding]].[[not_before]]), 0)
		FROM {{leafen_jobs}} [[adding]] INDEXED BY [[idx_leafen_jobs_ready]]
		JOIN {{leafen_database_automation_events}} [[added]]
			INDEXED BY [[idx_leafen_database_automation_events_job_id]] ON [[added]].[[job_id]] = [[adding]].[[id]]
		WHERE [[adding]].[[status]] = 'queued' AND [[adding]].[[not_before]] > {:now} AND [[adding]].[[id]] <> {:job}
			AND [[adding]].[[kind]] = {:kind} AND [[adding]].[[page_id]] = {:pageId} AND [[adding]].[[chunk_count]] = 0
			AND [[added]].[[event_type]] = 'row_added'
			AND [[added]].[[row_id]] IN (SELECT [[row_id]] FROM {{leafen_database_automation_events}} WHERE [[job_id]] = {:job})
	`).Bind(dbx.Params{"now": now, "job": job.ID, "kind": databaseAutomationEventJobKind, "pageId": job.PageID}).Row(&until); err != nil || until <= now {
		return false, err
	}
	return true, putOffJob(app, job.ID, min(time.Duration(until-now)*time.Millisecond, databaseAutomationPageAddedDelay))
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
