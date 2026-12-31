package platform

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"modernc.org/libc"
	"modernc.org/sqlite"
	sqlitelib "modernc.org/sqlite/lib"
)

// The platform's own tables in an app's file. What an app does later, the
// links it made, the text its people wrote for its mails, what it says of its
// guests' places and its rooms' documents go with its data — kept or undone in
// one batch with it, in the same backup, restored to the same moment —, and
// they say who a run is for and whom a link lets in, so the app's SQL neither
// reads nor changes them: their names start with hiddenPrefix, which the
// file's authorizer refuses to the app whatever way it names them, a view's
// or a trigger's too (hides), and a statement that gives a table of the app's
// such a name, or has one refer to the platform's, is undone (hiddenStays). They are made the first time a version
// that needs them is installed: the file of an app that does none of this
// stays as it is.
//
// hiddenSteps make and change them (appdata_hidden_steps.go), one step each
// and never taken back; how many a file has taken is in its keptSteps, apart
// from the app's own steps (user_version). A file restored from before a step
// takes it as it opens.

// hiddenPrefix starts the name of each of the platform's tables in an app's file.
const hiddenPrefix = "_leafen_"

// rawPages is SQLite's own table of the file's pages as they are, every
// table's bytes in them: no app reads it either.
const rawPages = "sqlite_dbpage"

// The names _leafen_kept keeps a value under.
const (
	// keptSteps is how many of hiddenSteps the file has taken.
	keptSteps = "steps"
	// keptRestored is the mark (restored_marks) the file was last brought up
	// to: another one there says it came back from a backup since.
	keptRestored = "restored"
)

// hiddenNames are the tables and indexes hiddenSteps make.
var hiddenNames = func() []string {
	names := []string{}
	for _, step := range hiddenSteps {
		for _, made := range regexp.MustCompile(`CREATE (?:UNIQUE )?(?:TABLE|INDEX) (_leafen_\w+)`).FindAllStringSubmatch(step, -1) {
			names = append(names, made[1])
		}
	}
	slices.Sort(names)
	return names
}()

// needsHidden says a version keeps something in the platform's tables of its app's file.
func (manifest Manifest) needsHidden() bool {
	guests := partOf(manifest.Guests)
	return len(manifest.Jobs) > 0 || len(guests.Actions) > 0 || len(guests.Places) > 0 || partOf(manifest.Realtime).Keep != "" ||
		len(partOf(partOf(manifest.Network).Mail).GuestsSay) > 0
}

// errHiddenTaken is an app's file with a table of the app's own under a name
// the platform keeps for its tables, from before it did.
var errHiddenTaken = errors.New("the app's data has a table whose name starts with " + hiddenPrefix + ", which the platform keeps for its own")

// makeHidden takes the steps of the platform's tables an app's file lacks,
// all in one transaction: where a version needs them, or the file has some.
func (data *appData) makeHidden(ctx context.Context, needed bool) error {
	if err := data.take(ctx); err != nil {
		return err
	}
	defer data.give()
	tx, err := data.conn.BeginTx(context.WithoutCancel(ctx), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	taken, has := 0, false
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM sqlite_schema WHERE name = '_leafen_kept'),
		EXISTS (SELECT 1 FROM sqlite_schema WHERE substr(lower(name), 1, ?) = ?)`, len(hiddenPrefix), hiddenPrefix).Scan(&taken, &has); err != nil {
		return err
	}
	if taken > 0 {
		if err := tx.QueryRowContext(ctx, `SELECT CAST(value AS INTEGER) FROM _leafen_kept WHERE name = ?`, keptSteps).Scan(&taken); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	switch theirs := has && taken == 0; {
	case theirs && needed:
		return errHiddenTaken
	case theirs:
		// Such an app goes on with its table as it did.
		data.theirs, data.readers.theirs = true, true
		return nil
	case taken == 0 && !needed, taken >= len(hiddenSteps):
		return nil
	}
	for _, step := range hiddenSteps[taken:] {
		if _, err := tx.ExecContext(ctx, step); err != nil {
			return fmt.Errorf("the platform's own tables in the app's data: %w", err)
		}
	}
	// A table of the app's from before may refer to one of these.
	data.altered = true
	if err := data.hiddenStays(); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO _leafen_kept (name, value) VALUES (?, ?) ON CONFLICT (name) DO UPDATE SET value = excluded.value`,
		keptSteps, fmt.Sprint(len(hiddenSteps))); err != nil {
		return err
	}
	return tx.Commit()
}

// hides answers what SQLite asks before the app's own SQL touches one of the
// platform's tables: no, or for what goes over every table of the file by
// itself (ANALYZE, REINDEX) to pass it by.
//
// within is the trigger or the view it is done in. The platform makes none, so
// one that touches its tables is the app's, whoever's statement runs it.
func (data *appData) hides(action sqlite.AuthorizerActionCode, arg1, arg2, within string) (answer sqlite.AuthorizerReturnCode, hidden bool) {
	if data.own && (action == sqlite.AuthAlterTable || action == sqlite.AuthCreateTable) {
		data.altered = true
	}
	if !data.own && within == "" || data.theirs {
		return sqlite.AuthorizerOK, false
	}
	names := []string{arg1}
	switch action {
	case sqlite.AuthFunction, sqlite.AuthRead, sqlite.AuthUpdate:
		// The second is a function's name, or a column's of the app's.
	default:
		names = append(names, arg2)
	}
	if !slices.ContainsFunc(names, func(name string) bool {
		return strings.HasPrefix(strings.ToLower(name), hiddenPrefix) || strings.EqualFold(name, rawPages)
	}) {
		return sqlite.AuthorizerOK, false
	}
	if action == sqlite.AuthAnalyze || action == sqlite.AuthReindex {
		return sqlite.AuthorizerIgnore, true
	}
	return sqlite.AuthorizerDeny, true
}

// hiddenStays says, before what the app's own SQL made or altered is kept,
// whether the platform's tables are those it made, and stand alone: renaming a
// table names the new one to no authorizer, and one of the app's under such a
// name would pass for the platform's; and a table that refers to one of them
// (a foreign key) would have a change of the platform's run on into the app's.
// The caller holds the turn.
func (data *appData) hiddenStays() error {
	if !data.altered || data.theirs {
		return nil
	}
	data.altered = false
	names, err := data.names(`SELECT name FROM sqlite_schema WHERE substr(lower(name), 1, 8) = '` + hiddenPrefix + `' ORDER BY name`)
	if err != nil {
		return err
	}
	if len(names) > 0 && !slices.Equal(names, hiddenNames) {
		return failure(failedSQL, "a name that starts with %s is the platform's own", hiddenPrefix)
	}
	refer, err := data.names(`SELECT made.name FROM sqlite_schema AS made, pragma_foreign_key_list(made.name) AS refers
		WHERE made.type = 'table' AND substr(lower(refers."table"), 1, 8) = '` + hiddenPrefix + `'`)
	if err != nil {
		return err
	}
	if len(refer) > 0 {
		return failure(failedSQL, "%s refers to a table whose name starts with %s, which is the platform's own", refer[0], hiddenPrefix)
	}
	return nil
}

// names reads a query of the platform's own of one column of names.
func (data *appData) names(query string) ([]string, error) {
	source, err := libc.CString(query)
	if err != nil {
		return nil, err
	}
	defer libc.Xfree(data.tls, source)
	compiled, _, err := data.compile(source)
	if err != nil {
		return nil, err
	}
	defer sqlitelib.Xsqlite3_finalize(data.tls, compiled)
	names := []string{}
	for {
		more, err := data.next(context.Background(), compiled)
		if err != nil || !more {
			return names, err
		}
		names = append(names, libc.GoString(sqlitelib.Xsqlite3_column_text(data.tls, compiled, 0)))
	}
}
