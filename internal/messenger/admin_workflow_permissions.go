package messenger

import (
	"context"
	"errors"
	"strconv"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Who may run a workspace's workflows, as Slack's
// admin.workflows.permissions.lookup answers its administrators: for each
// workflow named (at most fifty), who_can_run — everyone of the workspace,
// its managers alone (the Web API's app collaborators), or the people chosen
// with its managers (named entities) — and whether that is all of it (complete,
// always: a workflow here has one rule, not one a trigger). One that isn't the
// workspace's isn't answered.

func (w *web) registerWorkflowPermissions(api *slackapi.API) {
	api.Handle(adminWorkflowsPermissionsLookupMethod, reading(w.workflowPermissions))
}

func (w *web) workflowPermissions(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	asked := listed(call, "workflow_ids")
	if len(asked) == 0 || len(asked) > 50 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if words := arg(call, "max_workflow_triggers"); words != "" {
		if most, err := strconv.Atoi(words); err != nil || most < 1 || most > 1000 {
			return nil, slackapi.Refuse("invalid_arguments")
		}
	}
	permissions := map[string]adminWorkflowPermissionWire{}
	for _, id := range asked {
		workflow, err := me.data.WorkflowByID(ctx, id)
		if errors.Is(err, store.ErrNotFound) || (err == nil && workflow.Workspace != me.workspace.ID) {
			continue
		} else if err != nil {
			return nil, err
		}
		managers, chosen, err := me.data.WorkflowPeople(ctx, workflow.ID)
		if err != nil {
			return nil, err
		}
		who := workflowWhoCanRunWire{UserIDs: []string{}, ChannelIDs: []string{}, TeamIDs: []string{}, OrgIDs: []string{}}
		switch workflow.Usable {
		case "everyone":
			who.PermissionType, who.TeamIDs = "everyone", []string{me.workspace.ID}
		case "managers":
			who.PermissionType, who.UserIDs = "app_collaborators", w.workflowPeopleIDs(ctx, me, managers)
		default:
			who.PermissionType, who.UserIDs = "named_entities", w.workflowPeopleIDs(ctx, me, append(managers, chosen...))
		}
		permissions[workflow.ID] = adminWorkflowPermissionWire{Complete: true, WhoCanRun: who}
	}
	return slackapi.Answer(adminWorkflowPermissionsAnswer{Permissions: permissions}), nil
}

// workflowPeopleIDs are people's IDs, of those still of the workspace.
func (w *web) workflowPeopleIDs(ctx context.Context, me caller, pks []int64) []string {
	ids := []string{}
	people, err := me.data.PeopleByPK(ctx, me.workspace, pks)
	if err != nil {
		return ids
	}
	for _, pk := range pks {
		if person, ok := people[pk]; ok {
			ids = append(ids, person.ID)
		}
	}
	return ids
}
