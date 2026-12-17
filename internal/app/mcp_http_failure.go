package app

import (
	"errors"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What an MCP endpoint answers in JSON-RPC and what in the endpoint's own
// form. The MCP layer's own answers are JSON-RPC errors, as the MCP SDK's
// are: a key it doesn't take (401), a page of another site or a key a
// login rule holds (403), a protocol message it can't read (4xx), and its
// own failure (500). A refusal of the whole server's — busy, stopping, near
// its memory limit, past the request limit, its data elsewhere — is said as
// the same refusal is everywhere at that endpoint, in the endpoint's form
// (refusal_own_form.go): at the MCP server of the Notion-compatible tools
// the Notion-compatible API's error, at Leafen's own MCP Leafen's error. Its
// status and Retry-After are the same in either form, for the client, and the
// body says the wait too, for the agent the client gives its text to.

// admitMCPRequest is the authority an MCP request's key gives it; without
// one, it has answered the request: the key is no good, or couldn't be read —
// which, as the server stops, says nothing of the key
// (tellMCPServerStopping).
func admitMCPRequest(app core.App, response http.ResponseWriter, request *http.Request) (mcpAuthority, bool) {
	authority, ok, err := authenticateMCPRequest(app, request)
	switch {
	case ok && err == nil:
		return authority, true
	case serverStopping(app):
		tellMCPServerStopping(response, request)
	case err != nil:
		code := errorCodeMCPConnectionFailed
		if errors.Is(err, errMCPGovernanceUnavailable) || errors.Is(err, errMCPGovernanceInvalid) {
			code = errorCodeMCPGovernanceUnavailable
		}
		writeMCPHTTPDiagnosticError(app, response, request, http.StatusInternalServerError, code, "request-authentication", err)
	default:
		if metadataURL, metadataErr := mcpProtectedResourceMetadataURL(request); metadataErr == nil {
			response.Header().Set("WWW-Authenticate", `Bearer resource_metadata="`+metadataURL+`", scope="mcp"`)
		}
		writeMCPUnauthorized(app, response, request)
	}
	return mcpAuthority{}, false
}

// writeMCPHTTPDiagnosticError answers an MCP request over HTTP that failed
// before the protocol took it — signing it in, which only reads — logged
// with its cause. One whose database stayed busy is told busy as every
// failure's answer is (busyAnswer): 503 with Retry-After and the shared busy
// code, so the agent's client asks again rather than give up on a 500 — the
// server's refusal, so in the endpoint's form (leaveMCPRefusal).
func writeMCPHTTPDiagnosticError(
	app core.App,
	response http.ResponseWriter,
	request *http.Request,
	status int,
	code string,
	stage string,
	cause error,
) {
	answered, answeredCode, message := busyAnswer(response.Header(), status, code, "", cause)
	position := diagnosticSourcePosition(1)
	if answeredCode == errorCodeServerBusy && leaveMCPRefusal(request, serverRefusal{
		status: answered, code: answeredCode, message: message,
		stage: stage, causeCode: code, cause: cause, position: position,
	}) {
		return
	}
	reference := newDiagnosticReference()
	logDiagnostic(app, answered, answeredCode, reference, "mcp.http", stage, code, cause, position)
	writeMCPHTTPErrorWithReference(response, answered, answeredCode, reference)
}

// tellMCPServerStopping answers a request a stopping server takes no
// further before any of it ran — its key couldn't be read, or its session is
// ending — busy, as one that comes once the server is stopping is
// (turnMCPRequestAwayBusy): neither a failure with no reason nor a key no
// longer good, which an agent would sign in anew for.
func tellMCPServerStopping(response http.ResponseWriter, request *http.Request) {
	if turnMCPRequestAwayBusy(request) {
		return
	}
	response.Header().Set("Retry-After", requestAdmissionRetryAfter)
	writeMCPHTTPError(response, http.StatusServiceUnavailable, errorCodeServerBusy)
}

// leaveMCPRefusal leaves a refusal of the whole server's, met before
// anything of the answer was written, to serveMCPRequest, which answers it
// in the endpoint's form once the handler returns. It is false for a
// request served apart from serveMCPRequest, which then answers on its own.
func leaveMCPRefusal(request *http.Request, refusal serverRefusal) bool {
	held, ok := request.Context().Value(mcpRequestServerKey{}).(*mcpRequestServer)
	if ok {
		held.refused = &refusal
	}
	return ok
}
