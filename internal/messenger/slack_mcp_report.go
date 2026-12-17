package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"leafen.org/leafen/internal/bugreport"
)

// slackMCPInstructions are what the messenger's Slack-compatible MCP server
// tells an agent as it connects: whose server this is, and the line offering
// a report of a problem in Leafen itself, as Leafen's own endpoint says it.
const slackMCPInstructions = "Leafen Messenger answers here as Slack's MCP server does, for the person whose token this is: it is part of Leafen, " +
	"their self-hosted workspace. " + bugreport.OfferRule

// slackMCPBugReport offers the report of a problem in Leafen itself beside
// Slack's tools, drafted by the server as its own endpoint's is
// (account.Checks.BugReport), for the person the call's token acts for.
func (w *web) slackMCPBugReport(server *mcp.Server) {
	if w.checks.BugReport == nil {
		return
	}
	// It reads the server and asks GitHub's issue search, and posts nothing.
	open := true
	mcp.AddTool(server, &mcp.Tool{Name: bugreport.ToolName, Title: bugreport.ToolTitle, Description: bugreport.ToolDescription,
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &open}},
		func(ctx context.Context, _ *mcp.CallToolRequest, input bugreport.Input) (*mcp.CallToolResult, bugreport.Draft, error) {
			outer, _ := ctx.Value(slackMCPRequestKey{}).(*http.Request)
			if outer == nil {
				return nil, bugreport.Draft{}, errors.New("no request")
			}
			userID := ""
			token, _ := strings.CutPrefix(outer.Header.Get("Authorization"), "Bearer ")
			if found, err := w.tokenCaller(ctx, token); err == nil {
				if me, ok := found.As.(caller); ok {
					userID = me.account.UserID
				}
			}
			address := ""
			if w.checks.PublicOrigin != nil {
				address, _ = w.checks.PublicOrigin(outer)
			}
			// Met here, it is the messenger's, unless the agent says otherwise.
			if strings.TrimSpace(input.Service) == "" {
				input.Service = Name
			}
			asked, err := json.Marshal(input)
			if err != nil {
				return nil, bugreport.Draft{}, err
			}
			answered, err := w.checks.BugReport(ctx, userID, address, asked)
			if err != nil {
				return nil, bugreport.Draft{}, err
			}
			var draft bugreport.Draft
			return nil, draft, json.Unmarshal(answered, &draft)
		})
}
