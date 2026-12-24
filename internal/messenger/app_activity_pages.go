package messenger

import (
	"cmp"
	"context"
	"encoding/base64"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/messenger/store"
)

// An app's activity is read a page at a time, to its end: each kind of line
// is read as kept, in the order of when it was, past where the page before
// stopped and filtered as asked, as many as the page shows, and the kinds
// put together in one order. Its cursor is the last line given: when it was
// and the key that tells lines of one moment apart.

// appActivityKind is a kind of line of an app's activity: its name, which
// its key and, where kept as said, its rows go by; its event, of what, where
// it is read from, whether it can say a failure, and how the time its rows
// keep makes when it was (the time × scale + offset, in microseconds).
type appActivityKind struct {
	name, event, component string
	from                   activitySource
	failing                bool
	scale, offset          int64
}

// activitySource is where a kind of line of an app's activity is read from:
// lines kept as said, the steps apps were asked to do, or the runs of the
// workflows they bring.
type activitySource int

const (
	keptLines activitySource = iota
	functionRuns
	workflowRuns
)

var appActivityKinds = []appActivityKind{
	{"function_execution_started", "function_execution_started", "functions", functionRuns, false, 1, 0},
	{"function_execution_result", "function_execution_result", "functions", functionRuns, true, 1, 0},
	{"workflow_function_started", "function_execution_started", "functions", workflowRuns, false, 1_000_000, inSecond["workflow_function_started"]},
	{"workflow_function_result", "function_execution_result", "functions", workflowRuns, true, 1_000_000, inSecond["workflow_function_result"]},
	{"trigger_executed", "trigger_executed", "workflows", workflowRuns, false, 1_000_000, inSecond["trigger_executed"]},
	{"workflow_execution_started", "workflow_execution_started", "workflows", workflowRuns, false, 1_000_000, inSecond["workflow_execution_started"]},
	{"workflow_execution_result", "workflow_execution_result", "workflows", workflowRuns, true, 1_000_000, inSecond["workflow_execution_result"]},
	{"function_execution_output", "function_execution_output", "functions", keptLines, false, 1, 0},
	{"function_deployment", "function_deployment", "functions", keptLines, false, 1, 0},
	{"workflow_step_started", "workflow_step_started", "workflows", keptLines, false, 1, 0},
	{"workflow_step_execution_result", "workflow_step_execution_result", "workflows", keptLines, true, 1, 0},
	{"slack_function_started", "function_execution_started", "functions", keptLines, false, 1, 0},
	{"slack_function_result", "function_execution_result", "functions", keptLines, true, 1, 0},
	{"datastore_request_result", "datastore_request_result", "datastore", keptLines, false, 1, 0},
}

// activityLine is a line of an app's activity with what orders it.
type activityLine struct {
	created int64
	key     string
	line    map[string]any
}

// activityAsked is what a call asks of an app's activity.
type activityAsked struct {
	apps                map[string]store.App
	least               int
	from, to            int64
	ascending           bool
	most                int
	past                *activityLine
	event, source, kind string
	component, trace    string
	// functions, flows and workflows are, by app, what the component asked
	// is: a function (its callback), a workflow as a function, or a workflow
	// (its name in the manifest).
	functions, flows, workflows map[string]string
}

// activityPage is a page of the apps' activity as asked, and the cursor
// of the page after it, "" at the end.
func (w *web) activityPage(ctx context.Context, me caller, asked activityAsked, admin bool) ([]map[string]any, string, error) {
	lines := []activityLine{}
	titles := map[string]map[string]string{}
	for _, kind := range appActivityKinds {
		page, ok := asked.pageOf(kind)
		if !ok {
			continue
		}
		read, err := activityOf(ctx, me, kind, page, asked, titles, admin)
		if err != nil {
			return nil, "", err
		}
		lines = append(lines, read...)
	}
	slices.SortFunc(lines, func(a, b activityLine) int {
		order := cmp.Or(cmp.Compare(a.created, b.created), strings.Compare(a.key, b.key))
		if asked.ascending {
			return order
		}
		return -order
	})
	next := ""
	if len(lines) > asked.most {
		lines = lines[:asked.most]
		last := lines[len(lines)-1]
		next = base64.RawURLEncoding.EncodeToString(fmt.Appendf(nil, "%d:%s", last.created, last.key))
	}
	page := make([]map[string]any, len(lines))
	for at, one := range lines {
		page[at] = one.line
	}
	return page, next, nil
}

// activityPast is where a cursor says the page before stopped; ok false for
// one no page gave.
func activityPast(cursor string) (*activityLine, bool) {
	if cursor == "" {
		return nil, true
	}
	said, err := base64.RawURLEncoding.DecodeString(cursor)
	created, key, found := strings.Cut(string(said), ":")
	at, bad := strconv.ParseInt(created, 10, 64)
	if err != nil || !found || bad != nil || !strings.Contains(key, ":") {
		return nil, false
	}
	return &activityLine{created: at, key: key}, true
}

// pageOf is the page a kind of line is read by, as asked; false where none
// of the kind is.
func (asked activityAsked) pageOf(kind appActivityKind) (store.ActivityPage, bool) {
	page := store.ActivityPage{Ascending: asked.ascending, Most: asked.most + 1}
	if asked.event != "" && asked.event != kind.event || asked.source != "" && asked.source != "slack" || asked.kind != "" && asked.kind != kind.component {
		return page, false
	}
	// Above info, only a failure's line is said; nothing is fatal.
	if info := slices.Index(logLevels, "info"); asked.least > info {
		if !kind.failing || asked.least > slices.Index(logLevels, "error") {
			return page, false
		}
		page.Failed = true
	}
	for id := range asked.apps {
		page.Apps = append(page.Apps, id)
	}
	switch {
	case kind.name == "function_deployment":
		if asked.component != "" && asked.component != "Fn00" || asked.trace != "" && asked.trace != "Tr00" {
			return page, false
		}
	case kind.from == keptLines:
		page.Run = asked.trace
	default:
		if asked.trace != "" {
			run, ok := strings.CutPrefix(asked.trace, "Tr")
			if !ok {
				return page, false
			}
			page.Run = run
		}
		if asked.component != "" {
			switch page.Of = asked.functions; {
			case kind.component == "workflows":
				page.Of = asked.workflows
			case kind.from == workflowRuns:
				page.Of = asked.flows
			}
			if len(page.Of) == 0 {
				return page, false
			}
		}
	}
	if asked.from > 0 {
		page.From = -floorDiv(kind.offset-asked.from, kind.scale)
	}
	if asked.to > 0 {
		// None of a kind ends before its first.
		if page.To = floorDiv(asked.to-kind.offset, kind.scale); page.To <= 0 {
			return page, false
		}
	}
	if asked.past != nil {
		page.Past = kind.past(*asked.past, asked.ascending)
	}
	return page, true
}

// past is where a kind's rows go on from, past a line: those of a time
// whose lines come after it, all of them, none or those past an ID.
func (kind appActivityKind) past(line activityLine, ascending bool) *store.ActivityPast {
	name, id, _ := strings.Cut(line.key, ":")
	at := floorDiv(line.created-kind.offset, kind.scale)
	exact := at*kind.scale+kind.offset == line.created
	switch {
	case !exact && ascending:
		return &store.ActivityPast{Time: at}
	case !exact:
		return &store.ActivityPast{Time: at + 1}
	case kind.name == name:
		return &store.ActivityPast{Time: at, ID: &id}
	case (kind.name > name) == ascending:
		// All of that time come after it.
		if ascending {
			return &store.ActivityPast{Time: at - 1}
		}
		return &store.ActivityPast{Time: at + 1}
	}
	return &store.ActivityPast{Time: at}
}

// floorDiv is a divided by b, rounded down.
func floorDiv(a, b int64) int64 {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

// activityOf reads a page of a kind of line and says each as the app's
// activity does.
func activityOf(ctx context.Context, me caller, kind appActivityKind, page store.ActivityPage, asked activityAsked, titles map[string]map[string]string,
	admin bool) ([]activityLine, error) {
	apps := asked.apps
	lines := []activityLine{}
	add := func(id string, one map[string]any) {
		lines = append(lines, activityLine{created: one["created"].(int64), key: kind.name + ":" + id, line: one})
	}
	switch kind.from {
	case functionRuns:
		runs, err := me.data.FunctionRunPage(ctx, page, kind.failing)
		if err != nil {
			return nil, err
		}
		for _, run := range runs {
			title, read := titles[run.App]
			if !read {
				title = map[string]string{}
				if list, err := functionsOf(ctx, me.data, apps[run.App]); err == nil {
					for _, one := range list {
						title[one.callback] = one.function.Title
					}
				}
				titles[run.App] = title
			}
			said := runActivities(run.App, run, cmpOr(title[run.Callback], run.Callback), admin)
			if kind.failing {
				add(run.ID, said[len(said)-1])
			} else {
				add(run.ID, said[0])
			}
		}
	case workflowRuns:
		runs, of, err := me.data.AppRunPage(ctx, page, kind.failing)
		if err != nil {
			return nil, err
		}
		actor, err := runActors(ctx, me, runs)
		if err != nil {
			return nil, err
		}
		for _, run := range runs {
			said := workflowActivities(apps[run.App], store.Run{ID: run.ID, Workflow: run.Workflow, Status: run.Status, Error: run.Error,
				StartedAt: run.StartedAt, UpdatedAt: run.UpdatedAt}, of[run.Workflow], actor(run), admin)
			if one, ok := said[kind.name]; ok {
				add(run.ID, one)
			}
		}
	default:
		function := ""
		if kind.name != "function_deployment" {
			function = asked.component
		}
		kept, err := me.data.ActivityLinePage(ctx, page, kind.name, function)
		if err != nil {
			return nil, err
		}
		for _, one := range kept {
			switch kind.name {
			case "function_deployment":
				add(fmt.Sprintf("%020d", one.ID), deploymentActivity(one.App, one.Deployment(), admin))
			case "function_execution_output":
				add(fmt.Sprintf("%020d", one.ID), outputActivity(one.App, one.Output(), admin))
			default:
				add(fmt.Sprintf("%020d", one.ID), keptActivity(one.App, kind, one.Step(), admin))
			}
		}
	}
	return lines, nil
}
