package store

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
)

// stepFunctionRunsEnded finds an app's steps by when they ended, as its
// activity reads their ends a page at a time.
const stepFunctionRunsEnded = `
CREATE INDEX function_runs_app_ended ON function_runs(app, ended_at) WHERE ended_at IS NOT NULL;
`

// stepFunctionRunsToTheMicrosecond keeps when an app's steps began and ended
// to the microsecond, as its activity orders them among the lines of their
// runs; those kept to the second before are placed as they were, at the
// start and near the end of their seconds.
const stepFunctionRunsToTheMicrosecond = `
ALTER TABLE function_runs ADD COLUMN started_us INTEGER NOT NULL DEFAULT 0;
ALTER TABLE function_runs ADD COLUMN ended_us INTEGER;
UPDATE function_runs SET started_us = started_at * 1000000 + 4,
	ended_us = CASE WHEN ended_at IS NULL THEN NULL ELSE ended_at * 1000000 + 999996 END;
DROP INDEX function_runs_app;
DROP INDEX function_runs_app_ended;
CREATE INDEX function_runs_app ON function_runs(app, started_us);
CREATE INDEX function_runs_app_ended ON function_runs(app, ended_us) WHERE ended_us IS NOT NULL;
`

// ActivityPage is a page of one kind of line of apps' activity, as kept:
// rows in the order of a time and their ID, those past where the page before
// stopped, as many as asked. Its asker reads each kind so and puts the pages
// together, so no page holds more than it shows and every line is reached.
type ActivityPage struct {
	// Apps are whose activity it is.
	Apps []string
	// From and To bound the time as the rows keep it, both kept; To 0 for no
	// end.
	From, To  int64
	Ascending bool
	// Past is where the page before stopped, nil for the first.
	Past *ActivityPast
	Most int
	// Failed keeps to the rows of what failed; Run to those of one run ("" for
	// any); Of, where not nil, to those of one function or workflow of each
	// app named in it: its callback, or the workflow's name in its manifest.
	Failed bool
	Run    string
	Of     map[string]string
}

// ActivityPast is where a page stopped: rows past a time and, of that time,
// past an ID — none of that time where there is no ID.
type ActivityPast struct {
	Time int64
	ID   *string
}

// keyset is a page's conditions on its rows' time and ID and its order, the
// ID compared as a number where numeric. The apps it is of come first: one
// alone by itself, so its rows come in their index's order.
func (page ActivityPage) keyset(app, at, id string, numeric bool) (string, []any, error) {
	where, args := app+` = ?`, []any{""}
	if len(page.Apps) == 1 {
		args[0] = page.Apps[0]
	} else {
		apps, err := json.Marshal(page.Apps)
		if err != nil {
			return "", nil, err
		}
		where, args[0] = app+` IN (SELECT value FROM json_each(?))`, string(apps)
	}
	where, args = where+` AND `+at+` >= ?`, append(args, page.From)
	if page.To > 0 {
		where, args = where+` AND `+at+` <= ?`, append(args, page.To)
	}
	beyond, order := "<", " DESC"
	if page.Ascending {
		beyond, order = ">", " ASC"
	}
	if past := page.Past; past != nil {
		if past.ID == nil {
			where, args = where+` AND `+at+` `+beyond+` ?`, append(args, past.Time)
		} else {
			var after any = *past.ID
			if numeric {
				number, err := strconv.ParseInt(*past.ID, 10, 64)
				if err != nil {
					return "", nil, err
				}
				after = number
			}
			// The time bounds the rows by itself, so its index finds where they start.
			where += ` AND ` + at + ` ` + beyond + `= ? AND (` + at + ` ` + beyond + ` ? OR ` + id + ` ` + beyond + ` ?)`
			args = append(args, past.Time, past.Time, after)
		}
	}
	return where + ` ORDER BY ` + at + order + `, ` + id + order + ` LIMIT ?`, append(args, page.Most), nil
}

// of is a condition keeping to the rows of the functions or workflows a page
// asks of, by their apps and names in two columns; "" where it asks of any.
func (page ActivityPage) of(app, name string) (string, []any) {
	if page.Of == nil {
		return "", nil
	}
	either, args := []string{"0"}, []any{}
	for one, named := range page.Of {
		either, args = append(either, `(`+app+` = ? AND `+name+` = ?)`), append(args, one, named)
	}
	return ` AND (` + strings.Join(either, " OR ") + `)`, args
}

// FunctionRunPage is a page of the steps apps were asked to do, by when they
// began, or, where ended, by when they ended — those of them that ended —,
// to the microsecond.
func (store *Store) FunctionRunPage(ctx context.Context, page ActivityPage, ended bool) ([]FunctionOutcome, error) {
	at := "started_us"
	if ended {
		at = "ended_us"
	}
	order, args, err := page.keyset("app", at, "id", false)
	if err != nil {
		return nil, err
	}
	where, more := `1`, []any{}
	if ended {
		where = `ended_us IS NOT NULL`
	}
	if page.Failed {
		where += ` AND error != ''`
	}
	if page.Run != "" {
		where, more = where+` AND run = ?`, append(more, page.Run)
	}
	only, named := page.of("app", "callback")
	rows, err := store.db.QueryContext(ctx, `SELECT id, run, step, app, callback, started_us, ifnull(ended_us, 0), error FROM function_runs
		WHERE `+where+only+` AND `+order, append(append(more, named...), args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []FunctionOutcome{}
	for rows.Next() {
		one := FunctionOutcome{}
		if err := rows.Scan(&one.ID, &one.Run, &one.Step, &one.App, &one.Callback, &one.StartedAt, &one.EndedAt, &one.Error); err != nil {
			return nil, err
		}
		list = append(list, one)
	}
	return list, rows.Err()
}

// AppRun is a run of a workflow an app brings, as its activity tells it.
type AppRun struct {
	ID, App, Workflow string
	Status, Error     string
	// StartedBy is who started it, 0 for none.
	StartedBy int64
	StartedAt int64
	// UpdatedAt is when it ended, where it did.
	UpdatedAt int64
}

// AppRunPage is a page of the runs of the workflows apps bring, by when they
// began, or, where ended, by when they ended — those of them that ended —,
// with the workflows they are of, taken away since or not.
func (store *Store) AppRunPage(ctx context.Context, page ActivityPage, ended bool) ([]AppRun, map[string]Workflow, error) {
	at := "r.started_at"
	if ended {
		at = "r.updated_at"
	}
	order, args, err := page.keyset("w.app", at, "r.id", false)
	if err != nil {
		return nil, nil, err
	}
	where, more := `w.app != ''`, []any{}
	if ended {
		where += ` AND r.status IN ('completed', 'failed', 'canceled')`
	}
	if page.Failed {
		where += ` AND r.error != ''`
	}
	if page.Run != "" {
		where, more = where+` AND r.id = ?`, append(more, page.Run)
	}
	only, named := page.of("w.app", "w.app_workflow")
	rows, err := store.db.QueryContext(ctx, `SELECT r.id, w.app, r.workflow, r.status, r.error, ifnull(r.started_by, 0), r.started_at, r.updated_at
		FROM workflow_runs AS r JOIN workflows AS w ON w.id = r.workflow WHERE `+where+only+` AND `+order, append(append(more, named...), args...)...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	runs, ids := []AppRun{}, []string{}
	for rows.Next() {
		one := AppRun{}
		if err := rows.Scan(&one.ID, &one.App, &one.Workflow, &one.Status, &one.Error, &one.StartedBy, &one.StartedAt, &one.UpdatedAt); err != nil {
			return nil, nil, err
		}
		runs, ids = append(runs, one), append(ids, one.Workflow)
	}
	if err := rows.Err(); err != nil || len(runs) == 0 {
		return runs, nil, err
	}
	asked, err := json.Marshal(ids)
	if err != nil {
		return nil, nil, err
	}
	all, err := store.workflows(ctx, `WHERE w.id IN (SELECT value FROM json_each(?))`, string(asked))
	if err != nil {
		return nil, nil, err
	}
	of := map[string]Workflow{}
	for _, one := range all {
		of[one.ID] = one
	}
	return runs, of, nil
}

// ActivityLine is one line of an app's activity kept as it was said: what
// the code of an app run on the server wrote, a deploy of it, or a step of
// its workflow begun or ended (app_step_lines.go).
type ActivityLine struct {
	ID      int64
	App     string
	Level   string
	Payload string
	// At is when, in microseconds.
	At int64
}

// ActivityLinePage is a page of the lines of a kind kept of apps' activity;
// Run keeps to those of a trace, Of to those of a function, by the IDs
// their lines say.
func (store *Store) ActivityLinePage(ctx context.Context, page ActivityPage, kind, function string) ([]ActivityLine, error) {
	order, args, err := page.keyset("app", "created_at", "id", true)
	if err != nil {
		return nil, err
	}
	where, more := `kind = ?`, []any{kind}
	if page.Run != "" {
		where, more = where+` AND json_extract(payload, '$.trace_id') = ?`, append(more, page.Run)
	}
	if function != "" {
		where, more = where+` AND json_extract(payload, '$.component_id') = ?`, append(more, function)
	}
	// Above info, only a failure's line.
	if page.Failed {
		where += ` AND level = 'error'`
	}
	rows, err := store.db.QueryContext(ctx, `SELECT id, app, level, payload, created_at FROM app_activity WHERE `+where+` AND `+order, append(more, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	lines := []ActivityLine{}
	for rows.Next() {
		one := ActivityLine{}
		if err := rows.Scan(&one.ID, &one.App, &one.Level, &one.Payload, &one.At); err != nil {
			return nil, err
		}
		lines = append(lines, one)
	}
	return lines, rows.Err()
}

// Output is what a line of an app's console says.
func (line ActivityLine) Output() AppOutput {
	said := map[string]string{}
	_ = json.Unmarshal([]byte(line.Payload), &said)
	return AppOutput{Log: said["log"], Trace: said["trace_id"], Component: said["component_id"], At: line.At}
}

// Deployment is what a line of an app's deploys says.
func (line ActivityLine) Deployment() Deployment {
	said := struct {
		Action string `json:"action"`
		Team   string `json:"team_id"`
		User   string `json:"user_id"`
		SizeKB int64  `json:"bundle_size_kb"`
	}{}
	_ = json.Unmarshal([]byte(line.Payload), &said)
	return Deployment{Action: said.Action, Team: said.Team, User: said.User, SizeKB: said.SizeKB, At: line.At}
}
