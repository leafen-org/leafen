package app

import (
	"cmp"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

type databaseAutomationEvaluationCandidate struct {
	EventID string `db:"event_id"`
	OwnerID string `db:"owner"`
	// ActorID is who set it off — the person a notification to "whoever
	// triggered" reaches, none for an anonymous form's response; RunnerID
	// is whose rights it runs with: whoever last saved or turned it on.
	ActorID            string `db:"actor_id"`
	RunnerID           string `db:"runner_id"`
	WorkspaceID        string `db:"workspace_id"`
	PageID             string `db:"page_id"`
	DatabaseID         string `db:"database_id"`
	RowID              string `db:"row_id"`
	EventType          string `db:"event_type"`
	ChangedPropertyIDs string `db:"changed_property_ids"`
	// RowSnapshotJSON is a page's values as it was added, and what an edit
	// changed (databaseAutomationEdit).
	RowSnapshotJSON string `db:"row_snapshot_json"`
	// Values are the page's as the run comes to it (gather), which its trigger
	// is judged by. The actions read the page for themselves, as it is while
	// they are worked out (interactiveAutomationTriggerRowValues).
	Values map[string]graphRowValue `db:"-"`
	// Folded are the page's other events the run takes in, and Begun says it
	// goes on with a run that began in an earlier turn.
	Folded []string `db:"-"`
	Begun  bool     `db:"-"`
	// Events are all it takes in, its own too, and SetOffBy the agents behind
	// it who read what came from outside (outside_automations_kept.go).
	Events             []databaseAutomationWaitingEvent `db:"-"`
	SetOffBy           []automationSetOffBy             `db:"-"`
	EventCreated       int64                            `db:"event_created"`
	CapturedFrontier   int                              `db:"captured_frontier"`
	DefinitionID       string                           `db:"definition_id"`
	DefinitionRevision int                              `db:"definition_revision"`
	UpdatedFrontier    int                              `db:"updated_frontier"`
	DefinitionStatus   string                           `db:"definition_status"`
	TriggerType        string                           `db:"trigger_type"`
	ScopeType          string                           `db:"scope_type"`
	ViewID             string                           `db:"view_id"`
	TriggerJSON        string                           `db:"trigger_json"`
	ActionJSON         string                           `db:"action_json"`
	// DefinitionName is what the automation, or a button, is called: the
	// name its notifications say they come from.
	DefinitionName string `db:"definition_name"`
}

type databaseAutomationEvaluationState struct {
	authorizations map[string]pageAuthorization
	dlpScanners    map[string]organizationDLPContentScanner
	inactive       map[string]struct{}
	viewContexts   map[string]databaseQueryContext
	// statusProperties are the status properties a condition names a group of (databaseAutomationStatusGroupsAsOptions).
	statusProperties map[string]storedDatabaseQueryProperty
	// graphChange gathers what the chunk's automations changed in its page's graph (database_automation_changed_parts.go).
	graphChange *databaseAutomationGraphChange
	// readers are the property access rules for whom the automations run as (triggerClosed).
	readers map[string]*databasePropertyAccessReader
	// held are the automations a step of which meets a held page now (database_automation_held.go).
	held databaseAutomationsHeld
}

type databaseAutomationRowHeader struct {
	ID                string `db:"id"`
	Position          string `db:"position"`
	SubitemParentID   string `db:"subitem_parent_id"`
	SubitemChildCount int    `db:"subitem_child_count"`
}

func newDatabaseAutomationEvaluationState(graphChange *databaseAutomationGraphChange) *databaseAutomationEvaluationState {
	return &databaseAutomationEvaluationState{
		authorizations:   map[string]pageAuthorization{},
		dlpScanners:      map[string]organizationDLPContentScanner{},
		inactive:         map[string]struct{}{},
		viewContexts:     map[string]databaseQueryContext{},
		statusProperties: map[string]storedDatabaseQueryProperty{},
		graphChange:      graphChange,
		readers:          map[string]*databasePropertyAccessReader{},
		held:             databaseAutomationsHeld{},
	}
}

// evaluateDatabaseAutomationJobChunk evaluates a chunk of a run's events
// against the automations waiting on them, in the transaction of the
// source's page room (doc), and reports whether it changed the page, what it
// changed gathered in graphChange.
func evaluateDatabaseAutomationJobChunk(txApp core.App, doc *crdt.Doc, jobID string, graphChange *databaseAutomationGraphChange) (bool, error) {
	current, err := loadStoredJob(txApp, jobID, "")
	if errors.Is(err, sql.ErrNoRows) || err == nil && current.Status != durableJobStatusQueued {
		return false, nil
	}
	if err != nil || current.Kind != databaseAutomationEventJobKind {
		return false, err
	}
	// Held for a while, its page takes its automations' changes once that is over.
	if waits, err := waitsOutPageHold(txApp, current.ID, current.PageID); err != nil || waits {
		return false, err
	}
	var sourceTrashed int
	if err := txApp.DB().NewQuery(`
		SELECT EXISTS (
			SELECT 1 FROM {{leafen_database_automation_events}} AS [[event]]
			WHERE [[event]].[[job_id]] = {:jobId}
				AND NOT (` + databaseSourceNotTrashedSQL("[[event]].[[database_id]]") + `)
		)
	`).Bind(dbx.Params{"jobId": current.ID}).Row(&sourceTrashed); err != nil {
		return false, err
	}
	if sourceTrashed == 1 {
		return false, putOffJob(txApp, current.ID, durableJobReadyDelay)
	}
	if waits, err := waitsOutPageAdding(txApp, current); err != nil || waits {
		return false, err
	}
	state := newDatabaseAutomationEvaluationState(graphChange)
	chunk, err := state.evaluateNext(txApp, doc, current.ID)
	if err != nil {
		return false, err
	}
	changed := chunk.changed
	remaining, err := hasDatabaseAutomationEvaluationCandidates(txApp, current.ID, state.held.definitions())
	if err != nil {
		return false, err
	}
	now := time.Now().UTC().UnixMilli()
	status := durableJobStatusCompleted
	notBefore := now
	processed := current.Processed
	switch {
	case remaining:
		status = durableJobStatusQueued
		notBefore = time.UnixMilli(now).Add(durableJobReadyDelay).UnixMilli()
	case len(state.held) > 0:
		// Only those whose step meets a held page are left (database_automation_held.go).
		status, remaining = durableJobStatusQueued, true
		notBefore = time.UnixMilli(now).Add(state.held.wait()).UnixMilli()
	default:
		processed = current.Total
	}
	cursor := cmp.Or(chunk.cursor, current.Cursor)
	_, err = txApp.DB().NewQuery(`
		UPDATE {{leafen_jobs}} SET [[status]] = {:status}, [[not_before]] = {:notBefore},
			[[cursor]] = {:cursor}, [[processed_items]] = {:processed},
			[[chunk_count]] = [[chunk_count]] + 1, [[updated]] = {:updated}
		WHERE [[id]] = {:id} AND [[status]] = 'queued'
	`).Bind(dbx.Params{
		"status": status, "notBefore": notBefore, "cursor": cursor,
		"processed": processed, "updated": now, "id": current.ID,
	}).Execute()
	if err != nil {
		return false, err
	}
	if !remaining {
		_, err = txApp.DB().NewQuery(`
			UPDATE {{leafen_database_automation_events}} SET [[status]] = 'completed', [[updated]] = {:updated}
			WHERE [[job_id]] = {:jobId};
			UPDATE {{leafen_database_automation_schedule_occurrences}}
			SET [[status]] = 'completed', [[updated]] = {:updated}
			WHERE [[job_id]] = {:jobId}
		`).Bind(dbx.Params{"updated": now, "jobId": current.ID}).Execute()
	}
	return changed, err
}

func evaluateDatabaseAutomationCandidate(
	app core.App, doc *crdt.Doc, state *databaseAutomationEvaluationState,
	candidate databaseAutomationEvaluationCandidate,
) (bool, error) {
	status := databaseAutomationOutcomeStale
	resultJSON := "{}"
	if _, inactive := state.inactive[candidate.DefinitionID]; inactive {
		return false, insertDatabaseAutomationOutcome(app, candidate, status, "", resultJSON)
	}
	if candidate.DefinitionStatus == databaseAutomationStatusActive &&
		candidate.UpdatedFrontier <= candidate.CapturedFrontier {
		trigger := databaseAutomationTrigger{}
		if json.Unmarshal([]byte(candidate.TriggerJSON), &trigger) != nil {
			return false, errDatabaseAutomationUnavailable
		}
		// One with a step that came in shut and still is does nothing, and stops for nobody (held_things_read.go).
		steps, waiting, err := stepsToRun(app, candidate.WorkspaceID, json.RawMessage(candidate.ActionJSON))
		if err != nil {
			return false, err
		}
		if len(waiting) > 0 {
			return false, insertDatabaseAutomationOutcome(app, candidate, status, "", resultJSON)
		}
		candidate.ActionJSON = string(steps)
		// A status's whole group is the options in it as it runs.
		databaseAutomationStatusGroupsAsOptions(app, state, candidate, &trigger)
		// One that waits on a value whoever it runs as doesn't see waits on it no
		// more, whatever the value is now (database_automation_closed_values.go).
		if closed, err := state.triggerClosed(app, candidate, trigger); err != nil {
			return false, err
		} else if closed {
			return pauseDatabaseAutomationFilteredCandidate(app, state, candidate, errAutomationTriggerClosed)
		}
		if candidate.Begun || databaseAutomationTriggerMatches(trigger, candidate.EventType, candidate.ChangedPropertyIDs, candidate.Values) {
			if !candidate.Begun {
				candidate.SetOffBy = candidate.setOffByAgents(trigger)
			}
			if unasked, err := candidate.writesUnasked(app); err != nil {
				return false, err
			} else if unasked {
				return false, insertDatabaseAutomationOutcome(app, candidate, status, databaseAutomationUnasked, resultJSON)
			}
			// What stops the automation is the step that fails, which its
			// panel names. It runs with the rights of whoever last saved or
			// turned it on, so it runs for anyone's change — a person
			// who may edit only the row, or read only the database, sets it
			// off without stopping it for everyone.
			reason, detail := databaseAutomationPausedReasonPermission, ""
			var stopped error
			authorization, err := state.authorize(app, candidate)
			// dropped read: words of the pause only; unread, it is paused for permission
			if err == nil {
				if closed, err := interactiveAutomationRowClosed(app, candidate.RunnerID, candidate.RowID); err != nil {
					return false, err
				} else if closed {
					return false, insertDatabaseAutomationOutcome(app, candidate, status, "", resultJSON)
				}
				reason = databaseAutomationPausedReasonView
				matchesView, viewErr := true, error(nil)
				if candidate.EventType != databaseAutomationScheduleEvent && !candidate.Begun {
					matchesView, viewErr = databaseAutomationViewMatches(app, state, authorization, candidate)
				}
				if viewErr != nil && viewErr.Error() == errorCodeDatabaseQueryPropertyHidden {
					reason = databaseAutomationPausedReasonProperty
				}
				if viewErr == nil && !matchesView {
					return false, insertDatabaseAutomationOutcome(app, candidate, status, "", resultJSON)
				}
				if viewErr == nil {
					reason = databaseAutomationPausedReasonAction
					normalized, normalizeErr := normalizeDatabaseAutomationDocument(json.RawMessage(candidate.ActionJSON))
					if normalizeErr != nil {
						viewErr, detail = normalizeErr, databaseAutomationPausedDetail(normalizeErr)
					}
					if normalizeErr == nil {
						sourceKind := interactiveAutomationSourceEvent
						if candidate.EventType == databaseAutomationScheduleEvent {
							sourceKind = interactiveAutomationSourceSchedule
						}
						source := interactiveAutomationSource{
							Kind: sourceKind, ID: candidate.DefinitionID,
							Document: json.RawMessage(candidate.ActionJSON), TriggerDatabaseID: candidate.DatabaseID,
							TriggerRowID: candidate.RowID, ActorID: candidate.ActorID,
						}
						outcomeID := automationStableID("hao", candidate.EventID, candidate.DefinitionID)
						if databaseAutomationRunsInTurns(normalized.Document) {
							changed, pending, result, err := advanceDatabaseAutomationFilteredActions(app, doc, state, authorization, candidate, source, normalized, outcomeID)
							if err == nil {
								if pending {
									return changed, nil
								}
								return changed, insertDatabaseAutomationOutcome(app, candidate, databaseAutomationOutcomeCompleted, "", result)
							}
							if errors.Is(err, errDatabaseAutomationUnasked) {
								return false, insertDatabaseAutomationOutcome(app, candidate, status, databaseAutomationUnasked, resultJSON)
							}
							var mutationError *databaseAutomationFilterMutationError
							if errors.As(err, &mutationError) {
								return false, err
							}
							return pauseDatabaseAutomationFilteredCandidate(app, state, candidate, err)
						}
						plan, planErr := planInteractiveAutomationActions(
							app, authorization, source, normalized.Document, outcomeID,
							time.UnixMilli(candidate.EventCreated).UTC(),
						)
						detail, stopped = databaseAutomationPausedDetail(planErr), planErr
						if planErr != nil {
							reason = databaseAutomationFailureReason(planErr)
						}
						if planErr == nil {
							if unasked, err := candidate.opensUnasked(app, plan); err != nil {
								return false, err
							} else if unasked {
								return false, insertDatabaseAutomationOutcome(app, candidate, status, databaseAutomationUnasked, resultJSON)
							}
							dlpScanner, dlpErr := state.dlpScanner(app, authorization)
							if dlpErr != nil {
								reason = databaseAutomationPausedReasonDlp
							} else {
								// What it changes reads as Leafen's, the system user's; the person's
								// authority ran it.
								plan.SystemAuthored = true
								changed, applyErr := state.applyPlan(app, doc, authorization, plan, dlpScanner)
								if applyErr == nil {
									applyErr = queueInteractiveAutomationOtherPageWrites(app, authorization, plan, outcomeID)
								}
								if applyErr == nil {
									applyErr = queueInteractiveAutomationTemplateRows(app, authorization, plan)
								}
								if applyErr == nil {
									deliveryIDs, deliveryErr := admitDatabaseAutomationDeliveries(
										app, candidate, plan.Deliveries, outcomeID,
										time.UnixMilli(candidate.EventCreated).UTC(), nil,
									)
									if deliveryErr != nil {
										reason = databaseAutomationPausedReasonDelivery
									} else {
										status = databaseAutomationOutcomeCompleted
										payload, _ := json.Marshal(map[string]any{
											"effects": plan.Effects, "deliveries": deliveryIDs,
										})
										if len(payload) <= databaseAutomationMaxResultBytes {
											resultJSON = string(payload)
											return changed, insertDatabaseAutomationOutcome(app, candidate, status, "", resultJSON)
										}
									}
								} else {
									reason, detail = databaseAutomationFailureReason(applyErr), databaseAutomationPausedDetail(applyErr)
								}
							}
						}
					}
				}
			}
			if databaseClosureAheadOf(app).asked() {
				return false, errDatabaseClosureAhead
			}
			if held := databaseAutomationHeldBy(stopped); held != nil {
				return false, held
			}
			status = databaseAutomationOutcomePaused
			paused, err := pauseDatabaseAutomationDefinition(app, candidate, reason, detail)
			if err != nil {
				return false, err
			}
			if !paused {
				return false, insertDatabaseAutomationOutcome(
					app, candidate, databaseAutomationOutcomeStale, "", resultJSON,
				)
			}
			state.inactive[candidate.DefinitionID] = struct{}{}
			return false, insertDatabaseAutomationOutcome(
				app, candidate, status, errorCodeDatabaseAutomationUnavailable, resultJSON,
			)
		}
	}
	return false, insertDatabaseAutomationOutcome(app, candidate, status, "", resultJSON)
}

func (state *databaseAutomationEvaluationState) authorize(
	app core.App, candidate databaseAutomationEvaluationCandidate,
) (pageAuthorization, error) {
	key := candidate.RunnerID + "\x00" + candidate.PageID
	if authorization, ok := state.authorizations[key]; ok {
		return authorization, nil
	}
	authorization, err := authorizeDatabaseAutomationSource(app, candidate.RunnerID, candidate.PageID, permissionWorkspaceWrite)
	if err != nil {
		return pageAuthorization{}, err
	}
	if authorization.Workspace.OwnerID != candidate.OwnerID ||
		authorization.Workspace.WorkspaceID != candidate.WorkspaceID {
		return pageAuthorization{}, errDatabaseAutomationUnavailable
	}
	state.authorizations[key] = authorization
	return authorization, nil
}

func (state *databaseAutomationEvaluationState) dlpScanner(
	app core.App, authorization pageAuthorization,
) (organizationDLPContentScanner, error) {
	organizationID := authorization.Workspace.Organization.OrganizationID
	if scanner, ok := state.dlpScanners[organizationID]; ok {
		return scanner, nil
	}
	scanner, err := newOrganizationDLPContentScanner(app, organizationID)
	if err != nil {
		return organizationDLPContentScanner{}, err
	}
	state.dlpScanners[organizationID] = scanner
	return scanner, nil
}

func databaseAutomationViewMatches(
	app core.App, state *databaseAutomationEvaluationState, authorization pageAuthorization,
	candidate databaseAutomationEvaluationCandidate,
) (bool, error) {
	if candidate.ScopeType == databaseAutomationScopeDatabase {
		return true, nil
	}
	if candidate.ScopeType != databaseAutomationScopeView || candidate.ViewID == "" {
		return false, errDatabaseAutomationUnavailable
	}
	contextKey := candidate.RunnerID + "\x00" + candidate.OwnerID + "\x00" + candidate.PageID + "\x00" +
		candidate.DatabaseID + "\x00" + candidate.ViewID
	queryContext, ok := state.viewContexts[contextKey]
	if !ok {
		queryContext = databaseQueryContext{}
		loaded, err := loadDatabaseQueryContext(app, storedDatabaseQueryJob{
			PrincipalID: candidate.RunnerID, ContentOwnerID: authorization.Workspace.OwnerID,
			WorkspaceID: candidate.WorkspaceID, PageID: candidate.PageID,
			DataSourceID: candidate.DatabaseID, ViewID: candidate.ViewID,
		})
		if err != nil {
			return false, err
		}
		// Whoever it runs as doesn't see what the view filters by: it stops (database_automation_closed_values.go).
		if closed, err := databaseAutomationViewClosed(app, candidate.RunnerID, candidate.DatabaseID, loaded.ViewConfig); err != nil {
			return false, err
		} else if closed {
			return false, errors.New(errorCodeDatabaseQueryPropertyHidden)
		}
		queryContext = loaded
		state.viewContexts[contextKey] = queryContext
	}
	referenceTime := time.UnixMilli(candidate.EventCreated).UTC().Format(time.RFC3339Nano)
	viewID := candidate.ViewID
	// The view's days ("today", "this week") are those of the person it runs
	// as, as its execution date's (executionDay), not UTC's.
	plan, err := compileDatabaseQueryPlan(databaseQueryRequest{
		DataSourceID: candidate.DatabaseID, ViewID: &viewID,
		TimeZone: personLocation(app, candidate.RunnerID).String(), ReferenceTime: &referenceTime, Limit: 1,
	}, queryContext)
	if err != nil {
		return false, err
	}
	header := databaseAutomationRowHeader{}
	err = app.DB().NewQuery(`
		SELECT [[id]], [[position]], [[subitem_parent_id]], [[subitem_child_count]]
		FROM {{leafen_database_rows}}
		WHERE [[owner]] = {:owner} AND [[page_id]] = {:pageId}
			AND [[data_source_id]] = {:databaseId} AND [[id]] = {:rowId}
			AND ` + databaseRowNotTrashedSQL("[[id]]") + `
	`).Bind(dbx.Params{
		"owner": candidate.OwnerID, "pageId": candidate.PageID,
		"databaseId": candidate.DatabaseID, "rowId": candidate.RowID,
	}).One(&header)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// A page added is in the view it was added to; an edited one, in the view it is in as it runs.
	values := candidate.Values
	if candidate.EventType == databaseAutomationTriggerRowAdded {
		values = map[string]graphRowValue{}
		if json.Unmarshal([]byte(candidate.RowSnapshotJSON), &values) != nil {
			return false, errDatabaseAutomationUnavailable
		}
	}
	row := storedDatabaseQueryRow{
		ID: header.ID, Position: header.Position,
		SubitemParentID: header.SubitemParentID, SubitemChildCount: header.SubitemChildCount,
		Values: values, Computed: map[string]databaseComputedValue{},
	}
	// The view's conditions read the row's formulas and rollups as its page
	// works them out, from every related row they reach, however many
	// (database_row_dependency_closure.go): read up to a hundred, a row
	// related to more failed the automation, and a rollup through a related
	// row's relation read that row without it.
	dependencies, err := loadDatabaseRowWholeDependencyClosure(
		app, candidate.OwnerID, candidate.PageID, row, queryContext, nil,
	)
	if err != nil {
		return false, err
	}
	_, matched, err := evaluateDatabaseQueryRow(
		row, dependencies, nil, queryContext, plan, candidate.ActorID, candidate.PageID,
	)
	return matched, err
}
