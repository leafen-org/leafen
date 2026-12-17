package smoke

// The query guard's cases whose table or column names are quoted or
// otherwise disguised, a step of TestSQLQueryGuard's walk
// (query_guard_test.go).

import (
	"fmt"
	"testing"
)

// A server table named in quotes, in brackets, under a schema, or inside
// the marks a query builder reads, is still no table a query reads; a
// column so named is no column; a text holding such marks reads as itself;
// and a WITH table named in quotes as a server table reads only itself.
func (g *queryGuard) refusesDisguisedNames(t *testing.T) {
	tasks := g.tasks
	for _, table := range []string{
		`"users"`, `"_superusers"`, `"sqlite_master"`, `"leafen_mcp_connections"`,
		`main.users`, `"main"."users"`, `main."users"`, `temp.sqlite_master`, `"main".sqlite_master`,
		`[users]`, "`users`", `"{{users}}"`, `"{{_superusers}}"`, `"{{leafen_mcp_connections}}"`,
	} {
		for _, statement := range []string{
			`SELECT * FROM %[2]s`,
			`SELECT * FROM "%[1]s" JOIN %[2]s ON 1 = 1`,
			`SELECT "Name" FROM "%[1]s" WHERE "Name" IN (SELECT 1 FROM %[2]s)`,
			`WITH kept AS (SELECT * FROM %[2]s) SELECT * FROM kept`,
		} {
			refusedAs(t, g.session, []string{tasks}, fmt.Sprintf(statement, tasks, table), "LEAFEN_MCP_TOOL_INVALID")
		}
	}
	for _, column := range []string{`"{{users}}"`, `"[[email]]"`, `"[[tokenKey]]"`, `"{{_superusers}}"`} {
		refusedAs(t, g.session, []string{tasks}, fmt.Sprintf(`SELECT %s FROM "%s"`, column, tasks), "LEAFEN_MCP_TOOL_INVALID")
	}
	for _, text := range []string{"{:owner}", "{{users}}", "[[email]]"} {
		read := g.answered(t, []string{tasks}, fmt.Sprintf(`SELECT '%s' AS "said" FROM "%s" LIMIT 1`, text, tasks))
		if len(read.Results) != 1 || fmt.Sprint(read.Results[0]["said"]) != text {
			t.Fatalf("the text %q read as %v", text, read.Results)
		}
	}
	shadowed := g.answered(t, []string{tasks},
		fmt.Sprintf(`WITH "users" AS (SELECT 'only this' AS "email") SELECT "email" FROM "users" JOIN "%s" ON 1 = 1`, tasks))
	if len(shadowed.Results) != len(taskNames) {
		t.Fatalf(`a WITH table named "users" joined with the tasks answered %d rows`, len(shadowed.Results))
	}
	for _, row := range shadowed.Results {
		if fmt.Sprint(row["email"]) != "only this" {
			t.Fatalf(`a WITH table named "users" answered %v`, shadowed.Results)
		}
	}
}
