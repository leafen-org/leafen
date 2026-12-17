package slackapi

import "context"

// What Slack keeps for its own client and its own MCP server, not an app's
// token: drafts. A person's token reaches them only by the messenger's MCP
// server (slack_mcp.go), whose draft tool saves one and whose send tool lets
// the one it sent go, with the scope Slack's server asks of that person for
// writing — never by calling the method itself.
var serverOwn = map[string]Asks{
	"drafts.create": {UserOnly: true, User: []string{"chat:write"}},
	"drafts.delete": {UserOnly: true, User: []string{"chat:write"}},
}

type serverCallKey struct{}

// ThroughServer marks the calls the messenger's own MCP server makes for a
// person's token: a request from outside can't carry it.
func ThroughServer(ctx context.Context) context.Context {
	return context.WithValue(ctx, serverCallKey{}, true)
}

// asksOf is what a method asks of an app's token, made by the messenger's
// MCP server (through) or not, and whether such a token may call it at all.
func asksOf(name string, through bool) (Asks, bool) {
	if asked, known := asks[name]; known {
		return asked, true
	}
	asked, own := serverOwn[name]
	return asked, own && through
}

func throughServer(ctx context.Context) bool {
	through, _ := ctx.Value(serverCallKey{}).(bool)
	return through
}
