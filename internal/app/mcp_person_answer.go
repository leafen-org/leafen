package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// A tool's call that waits for its person's yes, or that they said no to,
// answers so in one shape, whichever kind of tool asked them through the
// asking boundary (person_ask.go): a service's tool, an outside service's,
// another agent's connection. leafen_call's answer has a number as its
// status, in the output schema its every answer is checked against by the
// agent's program, which refuses one that doesn't fit and shows the agent
// nothing of it: run by name through leafen_call, the same answer is the
// body, under the status Leafen's own operations wait for a person and are
// refused with (mcpNamedToolStatus).

// The words of such an answer's status.
const (
	mcpAnswerApprovalPending = "approval_pending"
	mcpAnswerDeclined        = "declined"
)

// mcpPersonAnswer is that answer: its status, the request waiting for the
// person, and, where none waits, what became of the call in words.
type mcpPersonAnswer struct {
	Status   string             `json:"status"`
	Approval *mcpPersonApproval `json:"approval,omitempty"`
	Message  string             `json:"message,omitempty"`
}

// mcpPersonApproval is the request waiting for the person: its id, which
// passes their yes on, when it runs out, the question in their words, and
// what the agent does with it.
type mcpPersonApproval struct {
	ApprovalID string    `json:"approvalId"`
	ExpiresAt  int64     `json:"expiresAt"`
	Ask        personAsk `json:"ask"`
	Message    string    `json:"message"`
}

// mcpWaitsForPerson is a call's answer that it waits for the person on the
// request the asking made, message what the agent does about it
// (personAskConversation).
func mcpWaitsForPerson(outcome personAskOutcome, ask personAsk, message string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: message}},
		StructuredContent: mcpPersonAnswer{Status: mcpAnswerApprovalPending,
			Approval: &mcpPersonApproval{ApprovalID: outcome.ID, ExpiresAt: outcome.ExpiresAt, Ask: ask, Message: message}}}
}

// mcpDeclinedByPerson is a call's answer that the person said no to it.
func mcpDeclinedByPerson() *mcp.CallToolResult {
	const said = "The person declined this call."
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: said}},
		StructuredContent: mcpPersonAnswer{Status: mcpAnswerDeclined, Message: said}}
}

// mcpCalledByNameKey holds the name of the tool a leafen_call runs.
type mcpCalledByNameKey struct{}

// mcpPassYesOn is how the agent passes its person's yes on to a tool's call
// that waited for them: the same call with the request's id in argument. A
// tool leafen_call ran by its name, or one off the connection's first list
// (listed false), which an agent's program calls no other way, goes through
// leafen_call again.
func mcpPassYesOn(ctx context.Context, tool, argument, id string, listed bool) string {
	if byName, _ := ctx.Value(mcpCalledByNameKey{}).(string); byName == tool || !listed {
		return "call leafen_call with tool " + tool + " and arguments the same as before plus " + argument + " set to " + id + "."
	}
	return "call " + tool + " again with the same input and " + argument + " set to " + id + "."
}

// mcpNamedToolStatus is the status of a tool's answer as leafen_call gives
// it: 428 for a call that waits for its person — one asked through the
// asking boundary, or a tool that does nothing until they confirm
// (mcpConfirmationNeeded) —, 403 for one they said no to, 429 for one past
// its limit, whose body says how long to wait (mcpRateLimitedResult), 400 for
// any other refusal or failure, 200 for the rest. Only Leafen's own answer of
// the kind is read so, never a word of what an outside service or an app
// answered.
func mcpNamedToolStatus(tool string, answer *mcp.CallToolResult) int {
	said, refused := "", mcpRefusedInJSON{}
	switch structured := answer.StructuredContent.(type) {
	case mcpPersonAnswer:
		said = structured.Status
	case json.RawMessage:
		// An app's tool answers by leafen_app_call's output, whose status is
		// Leafen's: what the app said is its output.
		if tool == "leafen_app_call" || mcpAppOwnTool(tool) {
			ran := mcpPersonAnswer{}
			// dropped read: an answer of another shape has no such status
			_ = json.Unmarshal(structured, &ran)
			said = ran.Status
		}
	}
	switch {
	case said == mcpAnswerApprovalPending || errors.Is(answer.GetError(), errMCPConfirmationRequired):
		return http.StatusPreconditionRequired
	case said == mcpAnswerDeclined:
		return http.StatusForbidden
	case errors.As(answer.GetError(), &refused):
		return refused.status
	case answer.IsError:
		return http.StatusBadRequest
	}
	return http.StatusOK
}

// operationAnswerFailed is whether an operation's status says it failed,
// which its answer through leafen_call or a service's tool then says as a
// tool's error: an agent's program going by that mark alone took a refused
// change for one made. Waiting for the person (428) is no failure, as a
// tool's own wait isn't: the call goes on with their yes.
func operationAnswerFailed(status int) bool {
	return status >= http.StatusBadRequest && status != http.StatusPreconditionRequired
}
