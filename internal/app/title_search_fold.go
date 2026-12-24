package app

import (
	"database/sql/driver"

	"modernc.org/sqlite"
)

// leafen_folded is foldSearchText in the data database's SQL: where a list
// of pages, databases, files or people is narrowed by the words typed, a name
// holds them as search finds them — "cafe" finds "Café", "line" "ＬＩＮＥ",
// either side and in any case — as a public site's search, a form's related
// pages and people, the documents list, an agent's catalog and the databases
// a CSV may be merged into narrow theirs.
func init() {
	sqlite.MustRegisterDeterministicScalarFunction("leafen_folded", 1,
		func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			if text, ok := args[0].(string); ok {
				return foldSearchText(text), nil
			}
			return args[0], nil
		})
}
