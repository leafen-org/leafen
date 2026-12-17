package app

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// sqlTraceDirEnvironment names a directory where a server writes each
// different statement its data database runs, one per line, to a file named
// for the process: those of its connections (sqlite_statement_cache.go), read
// snapshots' among them, and an agent's SQL queries' own
// (database_sql_query_connection.go). A query-plan audit reads them to find
// statements that scan a growing table. It is off unless set.
//
// A statement is written as its connection compiles it: a value bound to it
// is "?", and a value the statement writes itself stays — a status a partial
// index names, a column's number in ORDER BY. Taken from the query builder's
// log, which writes the bound values into the statement, every value had to
// become "?", and the audit could not plan a statement that names a partial
// index (INDEXED BY) or orders by a column's number.
const sqlTraceDirEnvironment = "LEAFEN_SQL_TRACE_DIR"

// sqlTraceMigrating is set while a start runs and checks the schema
// migrations, whose statements read whole tables once by design; the trace
// writes those to a file of their own so the audit keeps them apart.
var sqlTraceMigrating atomic.Bool

// sqlTraceWrite writes a statement to the trace, set while there is one.
var sqlTraceWrite atomic.Pointer[func(string)]

// sqlTraceRan traces a statement a data connection runs or prepares; with no
// trace it does nothing.
func sqlTraceRan(statement string) {
	if write := sqlTraceWrite.Load(); write != nil {
		(*write)(statement)
	}
}

// A list of bound values, which a statement has as many of as it was given.
var sqlTraceLists = regexp.MustCompile(`(?i)\bIN\s*\(\s*\?(?:\s*,\s*\?)*\s*\)`)

// sqlTraceStatement is a statement as the trace keeps it: on one line,
// without its comments, and a list of bound values as one. A "--" comment
// kept on the joined line hid the rest of its statement from the audit,
// which could not plan it.
func sqlTraceStatement(statement string) string {
	statement = strings.Join(strings.Fields(sqlTraceWithoutComments(statement)), " ")
	return sqlTraceLists.ReplaceAllString(statement, "IN (?)")
}

func registerSQLTrace(pb *pocketbase.PocketBase) {
	dir := strings.TrimSpace(os.Getenv(sqlTraceDirEnvironment))
	if dir == "" {
		return
	}
	pb.OnBootstrap().BindFunc(func(event *core.BootstrapEvent) error {
		if err := event.Next(); err != nil {
			return err
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		files := [2]*os.File{}
		for kind, name := range []string{"sql-%d.log", "sql-%d-migration.log"} {
			file, err := os.OpenFile(
				filepath.Join(dir, fmt.Sprintf(name, os.Getpid())), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600,
			)
			if err != nil {
				return err
			}
			files[kind] = file
		}
		var mutex sync.Mutex
		seen := [2]map[string]struct{}{{}, {}}
		write := func(statement string) {
			kind := 0
			if sqlTraceMigrating.Load() {
				kind = 1
			}
			line := sqlTraceStatement(statement)
			mutex.Lock()
			defer mutex.Unlock()
			if _, done := seen[kind][line]; done {
				return
			}
			seen[kind][line] = struct{}{}
			_, _ = files[kind].WriteString(line + "\n")
		}
		sqlTraceWrite.Store(&write)
		return nil
	})
}

// sqlTraceWithoutComments is a statement with each comment — "--" to its
// line's end, or "/* … */" — a space, outside its quoted values and names.
func sqlTraceWithoutComments(statement string) string {
	var kept strings.Builder
	for at := 0; at < len(statement); {
		rest := statement[at:]
		switch {
		case rest[0] == '\'' || rest[0] == '"' || rest[0] == '`':
			// A quote doubled inside stays in it.
			end := 1
			for end < len(rest) && (rest[end] != rest[0] || end+1 < len(rest) && rest[end+1] == rest[0]) {
				if rest[end] == rest[0] {
					end++
				}
				end++
			}
			end = min(end+1, len(rest))
			kept.WriteString(rest[:end])
			at += end
		case strings.HasPrefix(rest, "--"):
			end := strings.IndexByte(rest, '\n')
			if end < 0 {
				end = len(rest)
			}
			kept.WriteByte(' ')
			at += end
		case strings.HasPrefix(rest, "/*"):
			end := strings.Index(rest[2:], "*/")
			if end < 0 {
				end = len(rest)
			} else {
				end += 4
			}
			kept.WriteByte(' ')
			at += end
		default:
			kept.WriteByte(rest[0])
			at++
		}
	}
	return kept.String()
}
