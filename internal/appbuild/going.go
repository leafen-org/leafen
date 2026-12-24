package appbuild

import (
	"bytes"
	"fmt"
	"regexp"
)

// A call that will come to mean something else answers installed apps as
// before until the next minor release after the one that says so and for at
// least 90 days (docs/apps.md "Versions and compatibility"), and `leafen app
// validate` and `build` warn of it meanwhile. Here are those told from an
// app's files rather than its manifest, for both kinds of apps.

// MyTasksUntil is the earliest day an app's read of my-tasks that names no
// scope may give the tasks My tasks shows, as everyone else's does since
// MyTasksAnnounced, rather than the person's own in every task database. The
// server's side is myTasksAsked (internal/app/database_my_tasks_paged.go).
const (
	MyTasksAnnounced = "0.10.3"
	MyTasksUntil     = "2027-04-01"
)

var (
	// /my-tasks itself, in one workspace or across them, not what is under it (/my-tasks/sources).
	myTasksAddress = regexp.MustCompile(`/my-tasks(?:[^/]|$)`)
	// Every Go worker carries these words of Go's own runtime, whatever it asks.
	runtimeScopes = []byte("types from different scopes")
)

// Going says what a file of an app's package, named name, asks that Leafen
// will answer otherwise, and what to write instead; "" for none. It goes by
// the words in the file: a file that says "scope" of something else is let by.
func Going(name string, file []byte) string {
	if !myTasksAddress.Match(file) || bytes.Contains(bytes.ReplaceAll(file, runtimeScopes, nil), []byte("scope")) {
		return ""
	}
	return fmt.Sprintf("%s reads my-tasks and names no scope: add scope=all for the person's own tasks in every task database, or "+
		"scope=sources&assignee=me for those My tasks shows them. Without one an app gets every one of them, as before Leafen %s, "+
		"only until the next minor release and at least %s; then, as others do, those My tasks shows", name, MyTasksAnnounced, MyTasksUntil)
}
