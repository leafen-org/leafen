package app

import "context"

// Leafen does some work for an app that isn't the app's own: it makes the
// app's data from its manifest, and a person's own root page as them.
// Those calls go through the router with the account's or the person's key
// (newAppDataSession, makeAppPersonData), but they are the server's own
// work, not calls the app makes from its screen, its workers or its tools:
// they draw on no budget of the app's (app_platform_budget.go) and don't
// count in its use. Counted as the app's, an administrator who gave an app
// back to an organization of three hundred people waited about ninety
// seconds, its work queued half a second apiece behind the app account's
// writes once its first 120 were spent. Letting the app's people into its
// teamspaces makes no request at all (joinAppTeamspaces).

type appLeafenWorkKey struct{}

// withAppLeafenWork marks the calls made with ctx as Leafen's own work.
func withAppLeafenWork(ctx context.Context) context.Context {
	return context.WithValue(ctx, appLeafenWorkKey{}, true)
}

// appLeafenWork says whether a call made with ctx is Leafen's own work.
func appLeafenWork(ctx context.Context) bool {
	own, _ := ctx.Value(appLeafenWorkKey{}).(bool)
	return own
}

// carryAppLeafenWork gives to the mark from has, for an inner request made
// for it.
func carryAppLeafenWork(from, to context.Context) context.Context {
	if appLeafenWork(from) {
		return withAppLeafenWork(to)
	}
	return to
}
