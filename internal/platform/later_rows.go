package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"time"

	"modernc.org/libc"
	sqlitelib "modernc.org/sqlite/lib"
)

// The lines of what an app does later, in its own file (_leafen_later,
// appdata_hidden_steps.go), as the platform reads and writes them. One set by
// a worker goes in within the worker's own transaction, so it is kept or
// undone with the batch it stands in (setLater); the runner's changes are
// transactions of their own (later_runs.go).
//
// Each time one is set it has a new round. The same ID set again while the one
// before runs is another round, so what came of the run that ends changes
// nothing of it; and the round names the work through its tries, for what may
// be done once alone (once).

// What a line's state is.
const (
	laterWaiting = "waiting"
	laterRunning = "running"
	// laterFailed is one whose tries ran out, and laterMissed one a restored
	// file had whose time had passed: they stay a while for the administrator.
	laterFailed = "failed"
	laterMissed = "missed"
	// laterHeld is one a backup unpacked on another server had, until its
	// administrator says that this server does it (later_restored.go).
	laterHeld = "held"
)

const (
	// laterEndedKept is how long one that failed or was missed stays, and
	// maxLaterEnded how many of an app's do.
	laterEndedKept = 7 * 24 * time.Hour
	maxLaterEnded  = 1000
	// laterNever is when an app with nothing waiting has something to do.
	laterNever = math.MaxInt64
)

// laterRow is a line.
type laterRow struct {
	ID, Action, Input string
	// Due is when it was asked for, and Next when it is tried next, 0 for at
	// once whatever the clock says; Began is when it was first tried, 0 before.
	Due, Next, Began int64
	Round            int64
	Tries            int
	// As says whose run it is: Person with the Grade of the agent that set it
	// going ("" for the person themself) and what they let the app do then
	// (Allowed); Guest with the link they came by and where it opened, and
	// First, what they set going, whose addresses hold (reachesOf); a person's
	// has byAgent for First where it wasn't them at a screen (byProgram).
	As                                 runKind
	Person, Grade, Allowed             string
	Guest, Link, Open, First, Language string
	// Moment is what runs it where no run asked for it (jobPart.On).
	Moment string
	// GoesOn is a piece of a long work: a run of the app's later jobs set it to
	// go at once. It stands behind what came due (later_line.go).
	GoesOn bool
}

// laterCount is what the platform knows of an app's lines without asking its
// file: how many there are and how large their inputs are together, the last
// round given, and when the first of what came due and of the pieces is next.
type laterCount struct {
	lines, bytes, round int64
	next                [2]int64
}

// laterRowsOf are the two rows a line stands in, as laterCount.next has them.
const (
	frontRow = 0
	backRow  = 1
)

// once names a line through all its tries, and no other, set anew under its ID
// or not: what is to come of it one time alone, a mail it sends, goes by it.
func (row laterRow) once() string { return row.ID + "\x00" + strconv.FormatInt(row.Round, 10) }

// once is the name of a run that may come again with the same work to do, the
// same each time, "" for one that doesn't. None comes again later than
// laterTriesWithin after the first.
func (run performance) once() string {
	if run.later == nil {
		return ""
	}
	return run.later.once()
}

func (row laterRow) stands() int {
	if row.GoesOn {
		return backRow
	}
	return frontRow
}

// laterAsk is one asked for, or dropped, by a run: a statement of a batch, or
// the whole of a leafen_later call.
type laterAsk struct {
	row  laterRow
	drop bool
}

// setLater puts a line in, takes the place of the one of its ID, or drops it,
// in the transaction there is, and answers as leafen_later does. The caller
// holds the turn.
func (data *appData) setLater(ctx context.Context, asked laterAsk) ([]byte, error) {
	was := int64(-1)
	err := data.platformRows(ctx, `SELECT octet_length(input) FROM _leafen_later WHERE id = ?`, []any{asked.row.ID}, func(column func(int) int64) {
		was = column(0)
	})
	if err != nil {
		return nil, err
	}
	if was >= 0 {
		data.letGo()
	}
	if asked.drop {
		if was >= 0 {
			data.later.lines--
			data.later.bytes -= was
			err = data.platformRows(ctx, `DELETE FROM _leafen_later WHERE id = ?`, []any{asked.row.ID}, nil)
		}
		return []byte("{}"), err
	}
	if was < 0 {
		// Another in the place of one that waits takes no more room.
		if data.diskLow != nil && data.diskLow() {
			return nil, failure(reasonDiskLow, "%s", errDiskLow.Message)
		}
		data.later.lines++
		was = 0
	}
	data.later.bytes += int64(len(asked.row.Input)) - was
	switch {
	case data.later.lines > maxLater:
		return nil, failure(reasonTooMany, "%d things wait to be done later in the app, as many as may: set one for many at one moment, and work through them in it", maxLater)
	case data.later.bytes > maxLaterBytes:
		return nil, failure(reasonTooMany, "the inputs of what waits to be done later hold more than %d MB together: keep what is large in the app's data", maxLaterBytes>>20)
	}
	// No other line had it, a restart or a file from a backup in between.
	data.later.round = max(data.later.round+1, appNow().UnixMicro())
	asked.row.Round = data.later.round
	data.later.next[asked.row.stands()] = min(data.later.next[asked.row.stands()], asked.row.Next)
	if err := data.platformRows(ctx, laterPut, asked.row.values(appNow()), nil); err != nil {
		return nil, err
	}
	return json.Marshal(laterSet{ID: asked.row.ID, Due: time.UnixMilli(asked.row.Due).UTC().Format(time.RFC3339)})
}

const laterPut = `INSERT INTO _leafen_later (id, action, input, due, next, tries, state, error, runs_as, person, grade, guest, link, open, first, language, moment, goes_on, made,
		round, allowed, began) VALUES (?, ?, ?, ?, ?, 0, 'waiting', '', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0)
	ON CONFLICT (id) DO UPDATE SET action = excluded.action, input = excluded.input, due = excluded.due, next = excluded.next, tries = 0, state = 'waiting', error = '',
		runs_as = excluded.runs_as, person = excluded.person, grade = excluded.grade, guest = excluded.guest, link = excluded.link, open = excluded.open, first = excluded.first,
		language = excluded.language, moment = excluded.moment, goes_on = excluded.goes_on, made = excluded.made, round = excluded.round, allowed = excluded.allowed, began = 0`

// values are a line's as laterPut takes them.
func (row laterRow) values(now time.Time) []any {
	goesOn := int64(0)
	if row.GoesOn {
		goesOn = 1
	}
	return []any{row.ID, row.Action, row.Input, row.Due, row.Next, string(row.As), row.Person, row.Grade, row.Guest, row.Link, row.Open, row.First, row.Language,
		row.Moment, goesOn, now.UnixMilli(), row.Round, row.Allowed}
}

// platformRows runs one of the platform's own statements in the transaction
// there is, through SQLite's own calls as the app's run there, and hands each
// row it answers to each. The caller holds the turn.
func (data *appData) platformRows(ctx context.Context, text string, args []any, each func(column func(int) int64)) error {
	data.wipe(true)
	source, err := libc.CString(text)
	if err != nil {
		return err
	}
	defer libc.Xfree(data.tls, source)
	compiled, _, err := data.compile(source)
	if err != nil {
		return err
	}
	defer sqlitelib.Xsqlite3_finalize(data.tls, compiled)
	if err := data.bind(compiled, args); err != nil {
		return err
	}
	for {
		more, err := data.next(ctx, compiled)
		if err != nil || !more {
			return err
		}
		if each != nil {
			each(func(index int) int64 { return sqlitelib.Xsqlite3_column_int64(data.tls, compiled, int32(index)) })
		}
	}
}

// keepHidden gives an app's file the platform's own tables where its version
// needs them, and reads what waits in them (later_rows.go).
func (service *Service) keepHidden(ctx context.Context, data *appData, manifest Manifest) error {
	if err := data.makeHidden(ctx, manifest.needsHidden()); err != nil {
		return err
	}
	if data.keepsLater.Load() {
		return nil
	}
	if err := data.take(ctx); err != nil {
		return err
	}
	defer data.give()
	data.wakeLater = service.wakeLater
	data.emptyLog = func() { service.emptyLogSoon(service.appFile(manifest.Slug)) }
	return data.countLater(ctx)
}

// countLater reads what is known of an app's lines from its file, once it has
// the platform's tables. The caller holds the turn, or has the file alone.
func (data *appData) countLater(ctx context.Context) error {
	has := false
	if err := data.conn.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM sqlite_schema WHERE name = '_leafen_later')`).Scan(&has); err != nil || !has || data.theirs {
		return err
	}
	counted := laterCount{next: [2]int64{laterNever, laterNever}}
	if err := data.conn.QueryRowContext(ctx, `SELECT count(*), coalesce(sum(octet_length(input)), 0), coalesce(max(round), 0) FROM _leafen_later`).
		Scan(&counted.lines, &counted.bytes, &counted.round); err != nil {
		return err
	}
	// Two servers of the same data, or a clock put back, give no round twice.
	counted.round = max(counted.round, data.later.round)
	data.later = counted
	if err := data.lookNext(ctx); err != nil {
		return err
	}
	data.keepsLater.Store(true)
	data.laterKept()
	return nil
}

// lookNext reads when the first of each row is next. The caller holds the turn.
func (data *appData) lookNext(ctx context.Context) error {
	for row := range data.later.next {
		at := sql.NullInt64{}
		if err := data.conn.QueryRowContext(ctx, `SELECT min(next) FROM _leafen_later WHERE state = 'waiting' AND goes_on = ?`, row).Scan(&at); err != nil {
			return err
		}
		if data.later.next[row] = laterNever; at.Valid {
			data.later.next[row] = at.Int64
		}
	}
	return nil
}

// laterKept has the runner know how the lines stand once a transaction that
// changed them is kept. The caller holds the turn.
func (data *appData) laterKept() {
	for row, at := range data.later.next {
		data.laterNext[row].Store(at)
	}
	data.laterChanges.Add(1)
	if data.wakeLater != nil {
		data.wakeLater()
	}
}

// changeLater is a transaction of the runner's on an app's lines: change says
// what was done, and the lines are counted anew where it says so.
func (data *appData) changeLater(ctx context.Context, change func(tx *sql.Tx) (lines, bytes int64, err error)) error {
	if err := data.take(ctx); err != nil {
		return err
	}
	defer data.give()
	tx, err := data.conn.BeginTx(context.WithoutCancel(ctx), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	lines, bytes, err := change(tx)
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	data.later.lines += lines
	data.later.bytes += bytes
	if err := data.lookNext(ctx); err != nil {
		return err
	}
	data.laterKept()
	return nil
}

const laterColumns = `id, action, input, due, next, began, round, tries, runs_as, person, grade, allowed, guest, link, open, first, language, moment, goes_on`

func (row *laterRow) scan(from interface{ Scan(...any) error }) error {
	return from.Scan(&row.ID, &row.Action, &row.Input, &row.Due, &row.Next, &row.Began, &row.Round, &row.Tries, &row.As, &row.Person, &row.Grade, &row.Allowed,
		&row.Guest, &row.Link, &row.Open, &row.First, &row.Language, &row.Moment, &row.GoesOn)
}

// firstLater is the line of a row whose turn it is, of those whose action the
// version installed does later; the others wait for a version that does.
func (data *appData) firstLater(ctx context.Context, row int, actions []string, now time.Time) (laterRow, bool, error) {
	if err := data.take(ctx); err != nil {
		return laterRow{}, false, err
	}
	defer data.give()
	named, _ := json.Marshal(actions)
	first := laterRow{}
	err := first.scan(data.conn.QueryRowContext(ctx, `SELECT `+laterColumns+` FROM _leafen_later WHERE state = 'waiting' AND goes_on = ? AND next <= ?
		AND action IN (SELECT value FROM json_each(?)) ORDER BY next, round LIMIT 1`, row, now.UnixMilli(), string(named)))
	if errors.Is(err, sql.ErrNoRows) {
		// What was next was set for later, or dropped: when the next is, is read anew.
		if err := data.lookNext(ctx); err != nil {
			return laterRow{}, false, err
		}
		for each, at := range data.later.next {
			data.laterNext[each].Store(at)
		}
		return laterRow{}, false, nil
	}
	return first, err == nil, err
}

// tryLater marks a line as under way and counts the try, or says that it was
// set anew or dropped since it was chosen.
func (data *appData) tryLater(ctx context.Context, each laterRow, now time.Time) error {
	return data.changeLater(ctx, func(tx *sql.Tx) (int64, int64, error) {
		result, err := tx.ExecContext(ctx, `UPDATE _leafen_later SET state = 'running', tries = tries + 1, began = CASE began WHEN 0 THEN ? ELSE began END
			WHERE id = ? AND round = ? AND state = 'waiting'`, now.UnixMilli(), each.ID, each.Round)
		if err != nil {
			return 0, 0, err
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return 0, 0, errors.Join(errLaterGone, err)
		}
		return 0, 0, nil
	})
}

// dropLater lets go of a line that is done, or no one's any more; one set anew
// meanwhile under its ID stays.
func (data *appData) dropLater(ctx context.Context, each laterRow) error {
	return data.dropLines(ctx, `id = ? AND round = ?`, each.ID, each.Round)
}

// dropLines lets go of the lines where holds.
func (data *appData) dropLines(ctx context.Context, where string, args ...any) error {
	return data.changeLater(ctx, func(tx *sql.Tx) (lines, bytes int64, err error) {
		if err := tx.QueryRowContext(ctx, `SELECT count(*), coalesce(sum(octet_length(input)), 0) FROM _leafen_later WHERE `+where, args...).Scan(&lines, &bytes); err != nil || lines == 0 {
			return 0, 0, err
		}
		defer data.letGo()
		_, err = tx.ExecContext(ctx, `DELETE FROM _leafen_later WHERE `+where, args...)
		return -lines, -bytes, err
	})
}

// failLater keeps why a try failed, and when the next is, or that it was the
// last: the fifth, or one after which the next would begin later than any may
// after the first.
func (data *appData) failLater(ctx context.Context, each laterRow, why string, now time.Time) error {
	tries, state := each.Tries+1, laterWaiting
	next := now.Add(time.Duration(tries*tries) * time.Minute).UnixMilli()
	if tries >= laterTries || each.Began > 0 && next-each.Began > laterTriesWithin.Milliseconds() {
		state, next = laterFailed, now.UnixMilli()
	}
	return data.changeLater(ctx, func(tx *sql.Tx) (int64, int64, error) {
		_, err := tx.ExecContext(ctx, `UPDATE _leafen_later SET state = ?, tries = ?, next = ?, error = ? WHERE id = ? AND round = ? AND state IN ('waiting', 'running')`,
			state, tries, next, why, each.ID, each.Round)
		return 0, 0, err
	})
}

// pastTries says that a line was first tried too long ago to be tried again:
// its app was stopped meanwhile, or its work held.
func (row laterRow) pastTries(now time.Time) bool {
	return row.Began > 0 && row.Began < now.Add(-laterTriesWithin).UnixMilli()
}

// failPast ends the lines that wait for a try past their time (pastTries),
// each saying why its last one failed.
func (data *appData) failPast(ctx context.Context, now time.Time) error {
	return data.changeLater(ctx, func(tx *sql.Tx) (int64, int64, error) {
		_, err := tx.ExecContext(ctx, `UPDATE _leafen_later SET state = 'failed', next = ? WHERE state = 'waiting' AND began > 0 AND began < ?`,
			now.UnixMilli(), now.Add(-laterTriesWithin).UnixMilli())
		return 0, 0, err
	})
}

// takeUpLater has the lines the server stopped in the middle of run again, as
// they may have done something or nothing; one that had its last try, or whose
// first was too long ago for another, failed.
func (data *appData) takeUpLater(ctx context.Context, now time.Time) error {
	if err := data.clockBack(ctx, now); err != nil {
		return err
	}
	return data.changeLater(ctx, func(tx *sql.Tx) (int64, int64, error) {
		_, err := tx.ExecContext(ctx, `UPDATE _leafen_later SET next = ?, error = CASE state WHEN 'running' THEN 'server_restarted' ELSE error END, state = 'failed'
			WHERE state IN ('waiting', 'running') AND began > 0 AND (state = 'running' AND tries >= ? OR began < ?)`,
			now.UnixMilli(), laterTries, now.Add(-laterTriesWithin).UnixMilli())
		if err == nil {
			_, err = tx.ExecContext(ctx, `UPDATE _leafen_later SET state = 'waiting', next = 0 WHERE state = 'running'`)
		}
		return 0, 0, err
	})
}

// clockBack has the lines that failed, and wait for longer than any does,
// tried now: the clock they went by was put back. What was asked for at a time
// waits for that time, whatever the clock.
func (data *appData) clockBack(ctx context.Context, now time.Time) error {
	return data.changeLater(ctx, func(tx *sql.Tx) (int64, int64, error) {
		_, err := tx.ExecContext(ctx, `UPDATE _leafen_later SET next = 0 WHERE state = 'waiting' AND tries > 0 AND next > ?`, now.Add(laterRetryMost).UnixMilli())
		return 0, 0, err
	})
}

// clearLater clears the lines that failed or were missed past their days, and
// the oldest past as many as are kept.
func (data *appData) clearLater(ctx context.Context, now time.Time) error {
	return data.dropLines(ctx, `state IN ('failed', 'missed') AND (next < ? OR id NOT IN
		(SELECT id FROM _leafen_later WHERE state IN ('failed', 'missed') ORDER BY next DESC LIMIT ?))`, now.Add(-laterEndedKept).UnixMilli(), maxLaterEnded)
}

// endPersonLater lets go of what waits to run as a person who left the app, or
// took back what they let it do; what runs as them now ends by itself.
func (data *appData) endPersonLater(ctx context.Context, person string) error {
	return data.dropLines(ctx, `runs_as = 'person' AND person = ? AND state <> 'running'`, person)
}

// laterPutOff is how long what waits for its person's answer (errAskedAnew) is
// put off by: they are asked as they open the app, and answering takes it up at
// once, but the way out may be shut again instead, which nothing here is told.
const laterPutOff = 10 * time.Minute

// putOffLater puts off all that came due for a person who is to be asked
// again what they let the app do; what needs nothing they let goes on.
func (data *appData) putOffLater(ctx context.Context, person string, now time.Time) error {
	return data.changeLater(ctx, func(tx *sql.Tx) (int64, int64, error) {
		_, err := tx.ExecContext(ctx, `UPDATE _leafen_later SET next = ? WHERE runs_as = 'person' AND person = ? AND state = 'waiting' AND next <= ?
			AND allowed NOT IN ('', '{}')`, now.Add(laterPutOff).UnixMilli(), person, now.UnixMilli())
		return 0, 0, err
	})
}

// takeUpPutOff has what was put off for a person run now, as they answered.
func (data *appData) takeUpPutOff(ctx context.Context, person string, now time.Time) error {
	return data.changeLater(ctx, func(tx *sql.Tx) (int64, int64, error) {
		_, err := tx.ExecContext(ctx, `UPDATE _leafen_later SET next = ? WHERE runs_as = 'person' AND person = ? AND state = 'waiting' AND due <= ? AND next > ?`,
			now.UnixMilli(), person, now.UnixMilli(), now.UnixMilli())
		return 0, 0, err
	})
}
