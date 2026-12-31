package app

import (
	"context"
	"database/sql/driver"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"modernc.org/sqlite"
)

// searchWorkspacePrincipals is the people and groups a share window, or a
// teamspace's "초대", finds by what is typed, at most limit of them: those of
// the workspace's directory (loadWorkspacePrincipalDirectory), in its order,
// whose name holds it as the people search reads a name (personNameHolds) or
// whose address, as the directory shows it, does — others' addresses only
// where the reader is shown them (othersShown), and never to an app
// (peopleToldAt). The windows read the
// directory a hundred at a time, and a name past the first hundred was found
// by no letter typed: the share window offered "<name>@gmail.com" for a
// colleague (2026-12-13). The read itself keeps only those found
// (principalHoldsSQL) and stops at limit: read whole and told apart here,
// every letter typed read the workspace's every person, group, guest and
// colleague (2026-12-14).
func searchWorkspacePrincipals(
	ctx context.Context, app core.App, workspaceID, readerID, words string, limit int, includeGuests, othersShown bool,
) ([]storedWorkspacePrincipalOption, error) {
	byApp := appCalls(ctx)
	return readWorkspacePrincipalDirectory(ctx, app, workspaceID, readerID, "", limit, includeGuests,
		workspacePrincipalsAmong{Words: words, OthersShown: othersShown && !byApp, App: byApp})
}

// principalHolds is whether a name or an address answers what was typed, as
// a people search finds someone: their name holds it (personNameHolds), or
// their address, as search folds both (foldSearchText).
func principalHolds(name, email, words string) bool {
	return personNameHolds(name, words) || strings.Contains(foldSearchText(email), peopleSearchTyped(words))
}

// principalHoldsSQL is principalHolds on a row of the directory: its label
// and its address (expressions), what was typed bound as words. The database
// can't fold a name as search does, so it asks the rule itself.
func principalHoldsSQL(label, email string) string {
	return `leafen_principal_holds(` + label + `, ` + email + `, {:words})`
}

func init() {
	sqlite.MustRegisterDeterministicScalarFunction("leafen_principal_holds", 3,
		func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			name, _ := args[0].(string)
			email, _ := args[1].(string)
			words, _ := args[2].(string)
			return principalHolds(name, email, words), nil
		})
}
