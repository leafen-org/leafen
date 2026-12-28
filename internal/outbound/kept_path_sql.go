package outbound

import (
	"database/sql/driver"

	"modernc.org/sqlite"
)

// leafen_kept_path is KeptPath in a database's SQL: the step that hides, in
// the records kept before calls were kept so, what a new one hides goes by it.
func init() {
	sqlite.MustRegisterDeterministicScalarFunction("leafen_kept_path", 1,
		func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			if path, ok := args[0].(string); ok {
				return KeptPath(path), nil
			}
			return args[0], nil
		})
}

// HidePathsKept is the statement that brings the paths a record of calls kept
// before to what is kept of them now.
func HidePathsKept(table string) string {
	return `UPDATE ` + table + ` SET path = leafen_kept_path(path) WHERE path <> leafen_kept_path(path);`
}
