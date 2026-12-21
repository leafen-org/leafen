package store

import "strings"

// stepFeaturedElsewhere keeps, for a channel kept here and shared with other
// servers, the workflows of theirs its people there put at its top that
// people of other organizations may run: one list for the channel, as
// Slack's, each workflow run at its own server.
const stepFeaturedElsewhere = `
CREATE TABLE featured_elsewhere (
	conversation INTEGER NOT NULL REFERENCES conversations(pk) ON DELETE CASCADE,
	server TEXT NOT NULL REFERENCES remote_servers(id),
	link TEXT NOT NULL,
	workflow TEXT NOT NULL,
	title TEXT NOT NULL,
	about TEXT NOT NULL DEFAULT '',
	position INTEGER NOT NULL,
	added_at INTEGER NOT NULL,
	PRIMARY KEY (conversation, server, link)
) STRICT, WITHOUT ROWID;
`

// ElsewhereWorkflow is a workflow of another server's in one of the lists
// of a channel kept here (channel_workflows.go).
type ElsewhereWorkflow struct {
	Server, Link, Workflow, Title, About string
}

// shapedLike says whether another server's ID is one of a kind its first
// letters name (a workflow's link Ft…, a workflow Wf…).
func shapedLike(id, kind string) bool {
	rest, ok := strings.CutPrefix(id, kind)
	return ok && RemoteIDOK(kind[:1]+rest)
}
