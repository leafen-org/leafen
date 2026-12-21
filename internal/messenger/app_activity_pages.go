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

// appActivityKind is a kind of line of an app's activity: its event, of what,
// whether it can say a failure, and how the time its rows keep makes when it
// was (the time × scale + offset, in microseconds).
type appActivityKind struct {
	event, component string
	failing          bool
	scale, offset    int64
}

var appActivityKinds = []appActivityKind{
	{"function_execution_started", "functions", false, 1_000_000, inSecond["function_execution_started"]},
	{"function_execution_result", "functions", true, 1_000_000, inSecond["function_execution_result"]},
	{"trigger_executed", "workflows", false, 1_000_000, inSecond["trigger_executed"]},
	{"workflow_execution_started", "workflows", false, 1_000_000, inSecond["workflow_execution_started"]},
	{"workflow_execution_result", "workflows", true, 1_000_000, inSecond["workflow_execution_result"]},
	{"function_execution_output", "functions", false, 1, 0},
	{"function_deployment", "functions", false, 1, 0},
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
	switch kind.event {
	case "function_deployment":
		if asked.component != "" && asked.component != "Fn00" || asked.trace != "" && asked.trace != "Tr00" {
			return page, false
		}
	case "function_execution_output":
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
			page.Of = map[string]string{}
			for id := range asked.apps {
				if named, ok := strings.CutPrefix(asked.component, functionID(id, "")); ok && named != "" {
					page.Of[id] = named
				}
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
	event, id, _ := strings.Cut(line.key, ":")
	at := floorDiv(line.created-kind.offset, kind.scale)
	exact := at*kind.scale+kind.offset == line.created
	switch {
	case !exact && ascending:
		return &store.ActivityPast{Time: at}
	case !exact:
		return &store.ActivityPast{Time: at + 1}
	case kind.event == event:
		return &store.ActivityPast{Time: at, ID: &id}
	case (kind.event > event) == ascending:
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
		lines = append(lines, activityLine{created: one["created"].(int64), key: kind.event + ":" + id, line: one})
	}
	switch kind.event {
	case "function_execution_started", "function_execution_result":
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
	case "trigger_executed", "workflow_execution_started", "workflow_execution_result":
		runs, of, err := me.data.AppRunPage(ctx, page, kind.failing)
		if err != nil {
			return nil, err
		}
		actors, err := runActors(ctx, me, runs)
		if err != nil {
			return nil, err
		}
		for _, run := range runs {
			said := workflowActivities(apps[run.App], store.Run{ID: run.ID, Workflow: run.Workflow, Status: run.Status, Error: run.Error,
				StartedAt: run.StartedAt, UpdatedAt: run.UpdatedAt}, of[run.Workflow], actors[run.StartedBy], admin)
			for _, one := range said {
				if one["event_type"] == kind.event {
					add(run.ID, one)
				}
			}
		}
	default:
		function := ""
		if kind.event == "function_execution_output" {
			function = asked.component
		}
		kept, err := me.data.ActivityLinePage(ctx, page, kind.event, function)
		if err != nil {
			return nil, err
		}
		for _, one := range kept {
			if kind.event == "function_deployment" {
				add(fmt.Sprintf("%020d", one.ID), deploymentActivity(one.App, one.Deployment(), admin))
			} else {
				add(fmt.Sprintf("%020d", one.ID), outputActivity(one.App, one.Output(), admin))
			}
		}
	}
	return lines, nil
}
