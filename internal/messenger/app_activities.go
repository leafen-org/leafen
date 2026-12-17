package messenger

import (
	"context"
	"slices"
	"strconv"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// An app's activity, as Slack's apps.activities.list and
// admin.apps.activities.list answer it: each step of people's workflows it
// was asked to do, when it began (function_execution_started) and how it
// ended (function_execution_result, with the app's word on why it couldn't),
// the newest first unless asked. Its makers ask by a configuration token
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
		from, _ := strconv.ParseInt(arg(call, "min_date_created"), 10, 64)
		to, _ := strconv.ParseInt(arg(call, "max_date_created"), 10, 64)
		most := 100
		if given, err := strconv.Atoi(arg(call, "limit")); err == nil && given > 0 {
			most = min(given, 1000)
		}
		activities := []map[string]any{}
		for _, app := range apps {
			runs, err := me.data.FunctionRunsOf(ctx, app.ID, from/1_000_000, to/1_000_000, 5000)
			if err != nil {
				return nil, err
			}
			manifest := map[string]string{}
			if list, err := functionsOf(ctx, me.data, app); err == nil {
				for _, one := range list {
					manifest[one.callback] = one.function.Title
				}
			}
			for _, run := range runs {
				activities = append(activities, runActivities(app.ID, run, cmpOr(manifest[run.Callback], run.Callback), admin)...)
			}
		}
		kept := []map[string]any{}
		for _, one := range activities {
			created := one["created"].(int64)
			if slices.Index(logLevels, one["level"].(string)) < least || from > 0 && created < from || to > 0 && created > to {
				continue
			}
			if !matches(call, one, "log_event_type", "event_type") || !matches(call, one, "source", "source") ||
				!matches(call, one, "component_type", "component_type") || !matches(call, one, "component_id", "component_id") ||
				!matches(call, one, "trace_id", "trace_id") {
				continue
			}
			kept = append(kept, one)
		}
		ascending := arg(call, "sort_direction") == "asc"
		slices.SortStableFunc(kept, func(a, b map[string]any) int {
			order := int(a["created"].(int64) - b["created"].(int64))
			if ascending {
				return order
			}
			return -order
		})
		start, _ := strconv.Atoi(arg(call, "cursor"))
		start = min(max(start, 0), len(kept))
		page, next := kept[start:min(start+most, len(kept))], ""
		if start+most < len(kept) {
			next = strconv.Itoa(start + most)
		}
		return slackapi.Result{"activities": page, "response_metadata": map[string]any{"next_cursor": next}}, nil
	}
}

// matches says whether an activity is what a filter of a call asks, if it
// asks.
func matches(call *slackapi.Call, one map[string]any, filter, field string) bool {
	want := arg(call, filter)
	return want == "" || one[field] == want
}

// runActivities are what one step an app was asked to do says in its log.
func runActivities(app string, run store.FunctionOutcome, title string, admin bool) []map[string]any {
	id := functionID(app, run.Callback)
	one := func(kind, level string, at int64, payload map[string]any) map[string]any {
		activity := map[string]any{"level": level, "event_type": kind, "source": "slack", "component_type": "functions", "component_id": id,
			"payload": payload, "created": at * 1_000_000, "trace_id": "Tr" + run.Run}
		if admin {
			activity["app_id"] = app
		}
		return activity
	}
	list := []map[string]any{one("function_execution_started", "info", run.StartedAt, map[string]any{"function_name": title, "function_type": "app"})}
	if run.EndedAt > 0 {
		payload, level := map[string]any{"function_name": title}, "info"
		if run.Error != "" {
			payload["error"], level = run.Error, "error"
		}
		list = append(list, one("function_execution_result", level, run.EndedAt, payload))
	}
	return list
}
