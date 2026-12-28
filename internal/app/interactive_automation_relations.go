package app

import (
	"context"
	"encoding/json"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
)

// A relation a run sets holds what a person setting it would leave. A step's
// value names only pages of the relation's database that whoever the run runs
// as may open: one that is gone, of another database or closed to them stops
// the run at that step, said the same of each, so no one learns from an
// automation of a page they can't open. A page the row's relation holds
// already stays, as in anyone's edit (database_relation_held_targets.go).
//
// A button's change goes through the page's own mutation
// (applyContentGraphMutationContext), which keeps relations whole. A database
// automation writes its page inside its run, so it settles them here the same
// way: a row of another page's database may be named, a two-way relation's
// other side follows, in this database at once and in another by the pair's
// runner, a relation held to one page keeps the last given, and a Parent item
// moves its row. Before, a page of another page's database stopped every run
// with no reason said, and the other side of a two-way relation stayed as it
// was (2026-12-23).

// interactiveAutomationRelationTargets are the relations and pages a run's
// steps named so far, each judged once however many rows a step sets.
type interactiveAutomationRelationTargets struct {
	// relationSources is the database each relation property relates to.
	relationSources map[string]string
	// relationPagesOpen is whether a page is one of a database's that the run may name.
	relationPagesOpen map[[2]string]bool
	relationAccess    *relationTargetPageAccess
	// awaited is the first of the run's steps that names a page it adds which
	// isn't written before the step's own row, by its place among those
	// planned, from 1 (planInteractiveAutomationActionTurn).
	awaited, step int
}

// relationTargetsRefusal is why a run can't set the row's relation to the
// pages the cell names, or nil; a page the run adds, too, is one of the
// relation's database.
func (plan *interactiveAutomationPlan) relationTargetsRefusal(
	property interactiveAutomationProperty, expression interactiveAutomationValueExpression,
	row *plannedInteractiveAutomationRow, cell interactiveAutomationRowValue,
) error {
	if property.Type != graphValueTypeRelation || plan.formulas == nil {
		return nil
	}
	named := graphRelationRowIDs(json.RawMessage(cell.Value))
	added := map[string]*plannedInteractiveAutomationRow{}
	named = slices.DeleteFunc(named, func(id string) bool {
		if page, planned := plan.Rows[id]; planned && page.Insert {
			added[id] = page
		}
		return added[id] != nil
	})
	if len(named) == 0 && len(added) == 0 {
		return nil
	}
	closed, err := plan.closedRelationTargets(property.ID, named)
	if err != nil {
		return err
	}
	// A page this run adds is there once it is written: with the row, or
	// before it where it goes to the run's own page. One it adds to any other
	// page is written after, and the step waits for it.
	for id, page := range added {
		if page.DatabaseID != plan.relationSources[property.ID] {
			closed = append(closed, id)
		} else if page.PageID != row.PageID && page.PageID != plan.pageID && plan.awaited == 0 {
			plan.awaited = plan.step
		}
	}
	if len(closed) == 0 {
		return nil
	}
	held, err := plan.heldItems(row, property.ID)
	if err != nil {
		return err
	}
	for _, id := range closed {
		if !slices.Contains(held, id) {
			return automationNotFound("%s names a page the relation's database doesn't have, or that you can't open", automationValueField(expression))
		}
	}
	return nil
}

// closedRelationTargets are those of the pages that a run can't name in the
// relation: gone, of another database, or closed to whoever it runs as.
func (plan *interactiveAutomationPlan) closedRelationTargets(propertyID string, named []string) ([]string, error) {
	app, authorization, targets := plan.formulas.app, plan.formulas.authorization, &plan.interactiveAutomationRelationTargets
	if targets.relationAccess == nil {
		targets.relationSources, targets.relationPagesOpen = map[string]string{}, map[[2]string]bool{}
		targets.relationAccess = newRelationTargetPageAccess(app, authorization.Workspace.PrincipalID, authorization, authorization.Page.Id)
	}
	source, known := targets.relationSources[propertyID]
	if !known {
		config := ""
		if err := app.DB().NewQuery(`SELECT [[config]] FROM {{leafen_database_properties}} WHERE [[owner]] = {:owner} AND [[id]] = {:id}`).
			Bind(dbx.Params{"owner": authorization.Workspace.OwnerID, "id": propertyID}).Row(&config); err != nil {
			return nil, err
		}
		source = graphRelationTarget(graphValueTypeRelation, json.RawMessage(config))
		targets.relationSources[propertyID] = source
	}
	unjudged := map[string]struct{}{}
	for _, id := range named {
		if _, judged := targets.relationPagesOpen[[2]string{source, id}]; !judged {
			unjudged[id] = struct{}{}
		}
	}
	rows, err := loadRelationTargetRows(app, unjudged)
	if err != nil {
		return nil, err
	}
	hidden, err := relationTargetRowsHidden(app, authorization.Workspace.PrincipalID, rows, false)
	if err != nil {
		return nil, err
	}
	for id := range unjudged {
		targets.relationPagesOpen[[2]string{source, id}] = false
	}
	for _, row := range rows {
		if row.Owner != authorization.Workspace.OwnerID || row.DataSourceID != source {
			continue
		}
		open := !hidden[row.ID] && targets.relationAccess.rowReadable(row.ID, row.PageID)
		if targets.relationAccess.failed != nil {
			return nil, targets.relationAccess.failed
		}
		if !open {
			// On a page an operation holds for a while, it waits as that page's other changes do.
			if err := relationTargetHeld(app, authorization.Workspace.PrincipalID, row.PageID, nil); err != nil {
				return nil, err
			}
		}
		targets.relationPagesOpen[[2]string{source, row.ID}] = open
	}
	return slices.DeleteFunc(slices.Clone(named), func(id string) bool { return targets.relationPagesOpen[[2]string{source, id}] }), nil
}

// interactiveAutomationSettledRelations is a run's change of its page with
// its rows' relations settled.
type interactiveAutomationSettledRelations struct {
	operations []graphOperation
	// sources and rows are what the relations name on other pages.
	sources, rows map[string]graphEntityReference
	// own are the rows the run names itself, not only a relation's other side.
	own map[string]struct{}
	// pairWork is what the other sides in other databases take.
	pairWork []databaseRelationPairWork
}

// settleInteractiveAutomationRelations settles the relations a run writes to
// its page as a person's change of the same rows would.
func settleInteractiveAutomationRelations(
	app core.App, authorization pageAuthorization, operations []graphOperation,
) (interactiveAutomationSettledRelations, error) {
	owner, principal, pageID := authorization.Workspace.OwnerID, authorization.Workspace.PrincipalID, authorization.Page.Id
	settled := interactiveAutomationSettledRelations{operations: operations, sources: map[string]graphEntityReference{}}
	if err := keepTrashedRelationTargets(app, settled.operations, false); err != nil {
		return settled, err
	}
	_, err := keepClosedRelationTargets(context.Background(), app, principal, authorization.Workspace.WorkspaceID, settled.operations)
	if err != nil {
		return settled, err
	}
	if settled.own, err = graphOperationOwnRows(app, owner, settled.operations); err != nil {
		return settled, err
	}
	if settled.operations, err = normalizeDatabaseDependencies(app, owner, pageID, settled.operations); err != nil {
		return settled, err
	}
	if settled.operations, err = normalizeDatabaseSubitemParents(app, owner, settled.operations); err != nil {
		return settled, err
	}
	if settled.operations, _, err = mirrorDatabaseRelationPairs(app, owner, settled.operations, false); err != nil {
		return settled, err
	}
	if settled.rows, _, err = authorizeRelationTargetReferences(
		app, principal, authorization, pageID, settled.operations, settled.sources, false,
	); err != nil {
		return settled, err
	}
	if _, err = validateGraphMutationWithAllReferenceCachesMode(
		app, owner, authorization.Workspace.WorkspaceID, pageID, settled.operations,
		nil, settled.sources, nil, nil, nil, settled.rows, false, false,
	); err != nil {
		return settled, err
	}
	settled.pairWork, err = planDatabaseRelationPairWork(app, owner, settled.operations)
	return settled, err
}

// admitPairWork records what the relations' other sides in other databases
// take, in the run's transaction.
func (settled interactiveAutomationSettledRelations) admitPairWork(app core.App, authorization pageAuthorization) error {
	return admitDatabaseRelationPairWork(app, authorization.Workspace.OwnerID, authorization.Workspace.WorkspaceID,
		authorization.Workspace.PrincipalID, "automation-run:"+security.RandomString(20), settled.pairWork)
}
