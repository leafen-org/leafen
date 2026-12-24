package messenger

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strconv"

	"leafen.org/leafen/internal/messenger/appdoc"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// An app's activity, as Slack's apps.activities.list and
// admin.apps.activities.list answer it: each step of people's workflows it
// was asked to do, when it began (function_execution_started) and how it
// ended (function_execution_result, with the app's word on why it couldn't);
// each run of the workflows it brings, what started it (trigger_executed),
// when it began, who began it (actor) and how it ended; what the code of an app run on the server
// wrote on its console in each run (function_execution_output), and each
// deploy of that code (function_deployment, hosted_activity.go); the newest
// first unless asked. Its makers ask by a configuration token
// or its own token; the organization's administrators ask of any app.

func (w *web) registerAppActivities(api *slackapi.API) {
	api.Handle("apps.activities.list", reading(w.appActivities(false)))
	api.Handle("admin.apps.activities.list", reading(w.appActivities(true)))
}

var logLevels = []string{"trace", "debug", "info", "warn", "error", "fatal"}

func (w *web) appActivities(admin bool) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		var me caller
		var apps []store.App
		var err error
		switch {
		case admin:
			if me, err = w.adminOf(ctx, call); err != nil {
				return nil, err
			}
			if id := arg(call, "app_id"); id != "" {
				app, err := me.data.AppByID(ctx, id)
				if err != nil || app.Org != me.workspace.Org {
					return nil, slackapi.Refuse("invalid_app_id")
				}
				apps = []store.App{app}
			} else if apps, err = me.data.Apps(ctx, me.workspace.Org); err != nil {
				return nil, err
			}
			// Its lines are of every workspace it is in: read by whoever may
			// read its log in its settings.
			all, err := me.data.AllStandings(ctx, me.workspace.Org, me.user.PK)
			if err != nil {
				return nil, err
			}
			named := arg(call, "app_id") != ""
			apps = slices.DeleteFunc(apps, func(one store.App) bool { return !tends(all[one.ID]) })
			if named && len(apps) == 0 {
				return nil, slackapi.Refuse("no_permission")
			}
		case call.Token != nil && !call.Token.Config:
			if me, err = appMe(call); err != nil {
				return nil, err
			}
			if arg(call, "app_id") != me.app {
				return nil, slackapi.Refuse("invalid_app_id")
			}
			app, err := me.data.AppByID(ctx, me.app)
			if err != nil {
				return nil, found(err, "invalid_app_id")
			}
			apps = []store.App{app}
		default:
			var app store.App
			if me, app, _, err = w.app(ctx, call); err != nil {
				return nil, err
			}
			apps = []store.App{app}
		}
		least := slices.Index(logLevels, cmpOr(arg(call, "min_log_level"), "info"))
		if least < 0 {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		past, ok := activityPast(arg(call, "cursor"))
		if !ok {
			return nil, slackapi.Refuse("invalid_cursor")
		}
		asked := activityAsked{apps: map[string]store.App{}, least: least, ascending: arg(call, "sort_direction") == "asc", most: 100, past: past,
			event: arg(call, "log_event_type"), source: arg(call, "source"), kind: arg(call, "component_type"), component: arg(call, "component_id"), trace: arg(call, "trace_id")}
		asked.from, _ = strconv.ParseInt(arg(call, "min_date_created"), 10, 64)
		asked.to, _ = strconv.ParseInt(arg(call, "max_date_created"), 10, 64)
		if given, err := strconv.Atoi(arg(call, "limit")); err == nil && given > 0 {
			asked.most = min(given, 1000)
		}
		for _, app := range apps {
			asked.apps[app.ID] = app
		}
		if asked.component != "" {
			asked.componentOf(ctx, me.data)
		}
		if len(apps) == 0 {
			return slackapi.Result{"activities": []map[string]any{}, "response_metadata": map[string]any{"next_cursor": ""}}, nil
		}
		page, next, err := w.activityPage(ctx, me, asked, admin)
		if err != nil {
			return nil, err
		}
		for _, one := range page {
			// Every line says where it was and whether it ran within another.
			one["team_id"], one["enterprise_id"], one["parent_execution_id"] = me.workspace.ID, me.workspace.Org, ""
		}
		return slackapi.Result{"activities": page, "response_metadata": map[string]any{"next_cursor": next}}, nil
	}
}

// componentOf finds what the component asked is, of each app asked: one of
// its functions or workflows, by their function IDs, or a workflow, by its
// ID.
func (asked *activityAsked) componentOf(ctx context.Context, data *store.Store) {
	asked.functions, asked.flows, asked.workflows = map[string]string{}, map[string]string{}, map[string]string{}
	for id, app := range asked.apps {
		manifest := appdoc.Manifest{}
		_ = json.Unmarshal([]byte(app.Manifest), &manifest)
		for callback := range manifest.Functions {
			if functionID(id, callback) == asked.component {
				asked.functions[id] = callback
			}
		}
		for callback := range manifest.Workflows {
			if functionID(id, callback) == asked.component {
				asked.flows[id] = callback
			}
		}
	}
	if workflow, err := data.WorkflowByID(ctx, asked.component); err == nil && asked.apps[workflow.App].ID != "" {
		asked.workflows[workflow.App] = workflow.AppWorkflow
	}
}

// inSecond places a line of a run, which keeps when it began and ended to
// the second, within that second, as the run went: what starts at its
// beginning, in the order things start, and what ends at its end, in the
// order things end — so the lines of its steps, kept to the microsecond,
// read within them; the run itself as a function (function_type workflow)
// within its workflow's.
var inSecond = map[string]int64{"trigger_executed": 0, "workflow_function_started": 1, "workflow_execution_started": 2, "workflow_function_result": 999_998,
	"workflow_execution_result": 999_999}

// runActivities are what one step an app was asked to do says in its log.
func runActivities(app string, run store.FunctionOutcome, title string, admin bool) []map[string]any {
	id := functionID(app, run.Callback)
	one := func(kind, level string, at int64, payload map[string]any) map[string]any {
		activity := map[string]any{"level": level, "event_type": kind, "source": "slack", "component_type": "functions", "component_id": id,
			"payload": payload, "created": at, "trace_id": "Tr" + run.Run}
		if admin {
			activity["app_id"] = app
		}
		return activity
	}
	list := []map[string]any{one("function_execution_started", "info", run.StartedAt, map[string]any{"function_id": id, "function_name": title, "function_type": "app",
		"function_execution_id": run.ID})}
	if run.EndedAt > 0 {
		payload, level := map[string]any{"function_name": title, "function_type": "app", "function_execution_id": run.ID}, "info"
		if run.Error != "" {
			payload["error"], level = run.Error, "error"
		}
		list = append(list, one("function_execution_result", level, run.EndedAt, payload))
	}
	return list
}

// workflowActivities are what one run of a workflow an app brings says in
// its log, by the kind each is (its key in inSecond): what started it, the
// run begun and ended as a workflow and as a function of the app's.
func workflowActivities(app store.App, run store.Run, workflow store.Workflow, actor string, admin bool) map[string]map[string]any {
	manifest, trigger := appdoc.Manifest{}, appdoc.Trigger{}
	_ = json.Unmarshal([]byte(app.Manifest), &manifest)
	_ = json.Unmarshal([]byte(workflow.AppTrigger), &trigger)
	name := cmpOr(manifest.Workflows[workflow.AppWorkflow].Title, workflow.AppWorkflow)
	one := func(kind, event, level, component, id string, at int64, payload map[string]any) map[string]any {
		activity := map[string]any{"level": level, "event_type": event, "source": "slack", "component_type": component, "component_id": id,
			"payload": payload, "created": at*1_000_000 + inSecond[kind], "trace_id": "Tr" + run.ID}
		if admin {
			activity["app_id"] = app.ID
		}
		return activity
	}
	function, execution := functionID(app.ID, workflow.AppWorkflow), hashedID("Fx", 11, run.ID)
	// What started it is said of the workflow, the trigger named within.
	trip := map[string]any{}
	if trigger.Type == "shortcut" && actor != "" {
		trip["user_id"] = actor
	}
	started := map[string]any{"id": workflow.Link, "type": trigger.Type, "config": map[string]any{"name": trigger.Name, "description": trigger.Description},
		"trip_information": trip}
	said := map[string]map[string]any{
		"trigger_executed": one("trigger_executed", "trigger_executed", "info", "workflows", workflow.ID, run.StartedAt,
			map[string]any{"function_name": name, "trigger": started}),
		"workflow_function_started": one("workflow_function_started", "function_execution_started", "info", "functions", function, run.StartedAt,
			map[string]any{"function_id": function, "function_name": name, "function_type": "workflow", "function_execution_id": execution}),
		"workflow_execution_started": one("workflow_execution_started", "workflow_execution_started", "info", "workflows", workflow.ID, run.StartedAt,
			runStarted(name, actor)),
	}
	outcome, ended := map[string]string{"completed": "Success", "failed": "Error", "canceled": "Cancelled"}[run.Status]
	if !ended {
		return said
	}
	payload, as, level := map[string]any{"workflow_name": name, "exec_outcome": outcome}, map[string]any{"function_name": name, "function_type": "workflow",
		"function_execution_id": execution}, "info"
	if run.Error != "" {
		payload["error"], payload["error_extended"], as["error"], level = run.Error, nil, run.Error, "error"
	}
	said["workflow_function_result"] = one("workflow_function_result", "function_execution_result", level, "functions", function, run.UpdatedAt, as)
	said["workflow_execution_result"] = one("workflow_execution_result", "workflow_execution_result", level, "workflows", workflow.ID, run.UpdatedAt, payload)
	return said
}

// runStarted is what a run's beginning says: its workflow, and who started it
// (actor) where someone did.
func runStarted(name, actor string) map[string]any {
	payload := map[string]any{"workflow_name": name}
	if actor != "" {
		payload["actor"] = actor
	}
	return payload
}

// runActors are who started runs, by their user IDs: a person, or, where no
// one did, the app's bot, as of a run a webhook started.
func runActors(ctx context.Context, me caller, runs []store.AppRun) (func(store.AppRun) string, error) {
	pks, bots := []int64{}, map[string]int64{}
	for _, run := range runs {
		pk := run.StartedBy
		if pk == 0 {
			if _, seen := bots[run.App]; !seen {
				one, err := me.data.InstallationIn(ctx, run.App, me.workspace)
				if err != nil {
					one, _ = me.data.OrgInstallation(ctx, run.App, me.workspace.Org)
				}
				bots[run.App] = one.BotUser
			}
			pk = bots[run.App]
		}
		if pk != 0 && !slices.Contains(pks, pk) {
			pks = append(pks, pk)
		}
	}
	actors := map[int64]string{}
	if len(pks) > 0 {
		people, err := me.data.PeopleByPK(ctx, me.workspace, pks)
		if err != nil {
			return nil, err
		}
		for pk, person := range people {
			actors[pk] = person.ID
		}
	}
	return func(run store.AppRun) string { return actors[cmp.Or(run.StartedBy, bots[run.App])] }, nil
}

// outputActivity is what one run of an app's code wrote, as its log says it.
func outputActivity(app string, output store.AppOutput, admin bool) map[string]any {
	activity := map[string]any{"level": "info", "event_type": "function_execution_output", "source": "slack", "component_type": "functions",
		"component_id": output.Component, "payload": map[string]any{"log": output.Log}, "created": output.At, "trace_id": output.Trace}
	if admin {
		activity["app_id"] = app
	}
	return activity
}

// keptActivity is a line of an app's activity kept as it was said — a step
// of its workflow begun or ended, one of the built-in functions within it, a
// request of its datastore (workflow_step_activity.go) — as its log says it.
func keptActivity(app string, kind appActivityKind, line store.StepLine, admin bool) map[string]any {
	activity := map[string]any{"level": line.Level, "event_type": kind.event, "source": "slack", "component_type": kind.component, "component_id": line.Component,
		"payload": line.Payload, "created": line.At, "trace_id": line.Trace}
	if admin {
		activity["app_id"] = app
	}
	return activity
}
