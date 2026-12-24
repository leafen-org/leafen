package slackapi

import "context"

// What Slack keeps for its own client and its own MCP server, not an app's
// token: drafts, a list's columns and the comments on its items. A person's
// token reaches them only by the messenger's MCP server (slack_mcp.go), whose
// draft tool saves one and whose send tool lets the one it sent go, with the
// scope Slack's server asks of that person — never by calling the method
// itself.
var serverOwn = map[string]Asks{
	"drafts.create": {UserOnly: true, User: []string{"chat:write"}},
	"drafts.delete": {UserOnly: true, User: []string{"chat:write"}},
	// A list as its tools read and change it: its columns, and what is said of
	// its items.
	"slackLists.info":         {UserOnly: true, User: []string{"lists:read", "lists:write"}},
	"slackLists.columns.edit": {UserOnly: true, User: []string{"lists:write"}},
	"files.comments.list":     {UserOnly: true, User: []string{"lists:read"}},
	"files.comments.add":      {UserOnly: true, User: []string{"lists:write"}},
	"files.comments.edit":     {UserOnly: true, User: []string{"lists:write"}},
}

// toolReads are what the MCP server's tools read to say who and where what
// they answer is of, and to find the direct message a person's ID stands for.
// A tool is offered by scopes of its own, and what it answers by these is no
// more than names: they ask for none beside.
var toolReads = map[string]bool{"users.info": true, "users.list": true, "conversations.info": true, "conversations.list": true, "conversations.open": true, "files.info": true, "files.list": true}

type serverCallKey struct{}

// ThroughServer marks the calls the messenger's own MCP server makes for a
// person's token: a request from outside can't carry it.
func ThroughServer(ctx context.Context) context.Context {
	return context.WithValue(ctx, serverCallKey{}, true)
}

// asksOf is what a method asks of an app's token, made by the messenger's
// MCP server (through) or not, and whether such a token may call it at all.
func asksOf(name string, through bool) (Asks, bool) {
	if through && toolReads[name] {
		return Asks{UserOnly: true}, true
	}
	if asked, known := asks[name]; known {
		return asked, true
	}
	asked, own := serverOwn[name]
	return asked, own && through
}

// ByServer says whether a method runs for a call of the MCP server's.
func ByServer(ctx context.Context) bool { return throughServer(ctx) }

func throughServer(ctx context.Context) bool {
	through, _ := ctx.Value(serverCallKey{}).(bool)
	return through
}
