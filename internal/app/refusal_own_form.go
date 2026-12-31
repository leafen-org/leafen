package app

import (
	"maps"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/nothingdone"
)

// The whole server refuses some requests before their route sees them: one
// past its request limit (request_limits.go), one that comes while the
// server stops or finds no turn (server_stopping.go, request_admission.go,
// request_write_stop.go) or whose MCP sign-in found the database busy
// (mcp_http_failure.go), one while its memory is near its limit
// (memory_pressure.go), and one this server won't take because its data is
// elsewhere, it is a standby or it can't reach its backup place
// (server_changes_elsewhere.go). It refuses others by the key or the app's
// token they carry (refuseUserKey) and by how long their body is
// (request_body_limit.go). Each is answered in the form of the place
// it came to, which its client reads there: a file program or a password
// manager's extension at an app's endpoint shows a status and a line of
// text, a service's client — the messenger's, the drive's — reads the
// service's own error, a script at the Notion-compatible API reads that
// API's, and an agent's client registering or asking for a token reads
// OAuth's. Leafen's own error there was none of those — an OAuth client
// reads its "error" as a string — and at an app's endpoint it came without
// the sandbox's headers.
//
// An agent's MCP client reads such a refusal by its status and Retry-After:
// the MCP SDK's Go client takes a 429 or a 503 for a failure that passes,
// keeps its session and leaves the body unread, and others put the body's
// text in the error the agent reads. At the MCP server whose tools are the
// Notion-compatible ones (/mcp, /sse) that text is the Notion-compatible
// API's error, as its request limit's has been, so the agent there reads
// every refusal in one form; at Leafen's own MCP, Leafen's error, as every
// refusal there, its words saying the wait too (refusalSaysWait): the header
// is the client's, and the agent reads the text alone. The status stays 429
// or 503 — a status that client doesn't take for passing, such as 529, would
// end its session.

// serverRefusal is such a refusal: its status (429 or 503; for a call its key
// is refused for, that refusal's, 401 or 403 mostly; for a body, 413 for one
// too large and 507 where there is no room for it), Leafen's code and words
// for it, and what its log line names — the stage it was made at, the code
// of its cause, its cause and where it was made. Its other headers,
// Retry-After first, are set before it is answered.
type serverRefusal struct {
	status        int
	code, message string
	// notionData is what the Notion-compatible API's error carries for a
	// script to read; without it, Leafen's code.
	notionData       map[string]any
	stage, causeCode string
	cause            error
	position         string
}

// refuseInOwnForm answers a refusal of the whole server's in the form of the
// place it came to: the Admin API's and the Notion-compatible API's in
// theirs — the Admin API's by its status (rate_limited, service_unavailable),
// the Notion-compatible API's by what it means there (rate_limited,
// service_overload, service_unavailable: notionAPIRefusalStatus), a body too
// large as it refuses one past its own bound (notionPayloadTooLarge) — in
// its envelope, request_id last (serveNotionAnswer), its wait again in
// additional_data.retry_after for a script that reads the body alone — and
// so at the Notion-compatible MCP server's, by its status; OAuth's endpoints' in
// RFC 6749's, temporarily_unavailable — invalid_request for a body too
// large — with Leafen's code beside it (writeOAuthProtocolError); a service's
// in its own (refuseServiceRequest), which has no room for that code, so one
// to come again for says beside it that nothing was done (nothingdone);
// at an app's endpoint as every refusal there, a line of text under the
// sandbox's headers (appEndpointPlain); and anywhere else — Leafen's own
// API, its own MCP — in Leafen's error. The service's and the endpoint's forms
// keep no log line of their own, so it is logged as Leafen's error logs it,
// and held to the rules every failure's answer goes by (failureAnswer), as
// Leafen's error writer holds its own.
func refuseInOwnForm(event *core.RequestEvent, refusal serverRefusal) error {
	if refusal.stage == "" {
		refusal.stage = "response"
	}
	if refusal.causeCode == "" {
		refusal.causeCode = refusal.code
	}
	path := event.Request.URL.Path
	switch {
	case path == notionAdminAPIRoot || strings.HasPrefix(path, notionAdminAPIRoot+"/"):
		return writeNotionAdminError(event, refusal.status, notionRefusalCode(refusal.status), refusal.message,
			refusal.cause, refusal.position)
	case notionAPIRequest(path) && refusal.status == http.StatusRequestEntityTooLarge:
		return serveNotionAnswer(event, func() error { return notionPayloadTooLarge(event) })
	case notionAPIRequest(path) || notionCompatibleMCPRequest(path):
		data := map[string]any{"leafen_code": refusal.code}
		if refusal.notionData != nil {
			data = maps.Clone(refusal.notionData)
		}
		if wait := event.Response.Header().Get("Retry-After"); wait != "" && data["retry_after"] == nil {
			data["retry_after"] = wait
		}
		// Its status as it is given, or the Notion-compatible API's for it
		// there — a database that stayed busy (the busy answer an MCP sign-in
		// met) is no write that met another here — and logged as the other
		// forms log it.
		status, code := refusal.status, notionRefusalCode(refusal.status)
		if notionAPIRequest(path) {
			status, code = notionAPIRefusalStatus(event, refusal)
		}
		return serveNotionAnswer(event, func() error {
			return writeNotionError(event, status, code, refusal.message, data,
				refusal.stage, refusal.causeCode, refusal.cause, refusal.position)
		})
	case oauthProtocolRequest(path):
		protocolCode := oauthBusy
		if refusal.status == http.StatusRequestEntityTooLarge {
			protocolCode = "invalid_request"
		}
		return writeOAuthProtocolError(event, refusal.status, protocolCode, refusal.code, refusal.message, refusal.cause,
			refusal.position)
	}
	service, mounted := serviceOfRoute(path)
	endpoint := strings.HasPrefix(path, appEndpointAddressPrefix)
	if !mounted && !endpoint {
		return writeAPIError(event, refusal.status, refusal.code, refusal.message, diagnosticOperation(event),
			refusal.stage, refusal.causeCode, refusal.cause, refusal.position)
	}
	status, code, message := failureAnswer(event, refusal.status, refusal.code, refusal.message, refusal.cause)
	logAPIDiagnostic(event, status, code, newDiagnosticReference(), diagnosticOperation(event),
		refusal.stage, refusal.causeCode, refusal.cause, refusal.position)
	if mounted {
		if refusedForNow(code, event.Response.Header().Get("Retry-After")) {
			nothingdone.Say(event.Response.Header())
		}
		refuseServiceRequest(event.Response, service, status, code, message)
		return nil
	}
	return appEndpointPlain(event, status, message)
}

// refusedForNow is whether a code says the server couldn't take a request then
// and did nothing of it: it was busy, near its memory's limit, or couldn't
// read its memory — or a route said so of its database in its own words, told
// with a wait, the answer's Retry-After (api_error_busy.go). The app's screens
// ask such a request again (shared-web/src/serverBusy.ts).
func refusedForNow(code, wait string) bool {
	return code == errorCodeServerBusy || code == errorCodeMemoryPressure || code == errorCodeMemorySensorUnavailable ||
		saysDatabaseBusy(code) && wait != ""
}

// notionRefusalCode is the code the Notion-compatible Admin API and MCP
// server give a refusal of the whole server's by its status: too many
// requests, a body too large, or the server can't take it now.
func notionRefusalCode(status int) string {
	switch status {
	case http.StatusTooManyRequests:
		return "rate_limited"
	case http.StatusRequestEntityTooLarge:
		return "validation_error"
	}
	return "service_unavailable"
}

// notionServiceOverload is the status of service_overload.
const notionServiceOverload = 529

// notionAPIRefusalStatus is the status and code the Notion-compatible API
// gives a refusal of the whole server's, by what the script that sent it
// does next. Past its request limit: rate_limited (429), with the limit's
// reason. Turned away before any of it ran, to be sent again once the wait
// in Retry-After is over — the server had no turn for it, was stopping, or
// is near its memory limit or can't read it: service_overload (529), which
// a client of that API sends again as it does a 429, whatever its method,
// since none of it was done. One this server won't take at all — its data
// moved, a standby, its backup place out of reach: service_unavailable
// (503), which tells a client a write may have been kept, so it reads
// before sending a write again.
func notionAPIRefusalStatus(event *core.RequestEvent, refusal serverRefusal) (int, string) {
	switch {
	case refusal.code == errorCodeRateLimited:
		return http.StatusTooManyRequests, "rate_limited"
	case event.Response.Header().Get("Retry-After") != "":
		return notionServiceOverload, "service_overload"
	}
	return http.StatusServiceUnavailable, "service_unavailable"
}

// notionCompatibleMCPRequest is whether a path is the MCP server whose tools
// are the Notion-compatible ones, over HTTP or server-sent events
// (mcp_transport.go).
func notionCompatibleMCPRequest(path string) bool {
	for _, root := range []string{mcpRoutePath, mcpSSERoutePath} {
		if path == root || strings.HasPrefix(path, root+"/") {
			return true
		}
	}
	return false
}

// leafenMCPRequest is whether a request is for one of Leafen's own MCP
// servers: its endpoint, also at the server's root (mcp_server_root.go), or a
// new server's restore tools (setup_restore_agent_mcp.go).
func leafenMCPRequest(request *http.Request) bool {
	if request == nil || request.URL == nil {
		return false
	}
	path, method := request.URL.Path, request.Method
	return path == nativeMCPPath || path == setupRestoreAgentMCPPath ||
		mcpServerRootPath(path) && (method == http.MethodPost || method == http.MethodDelete)
}

// refusalSaysWait ends a refusal's words with the seconds Retry-After gives,
// "Too many requests. Try again shortly. Retry after 37 seconds."; as they
// are where it gives none.
func refusalSaysWait(message, retryAfter string) string {
	switch retryAfter {
	case "":
		return message
	case "1":
		return message + " Retry after 1 second."
	}
	return message + " Retry after " + retryAfter + " seconds."
}

// oauthProtocolRequest is whether a path is one of the OAuth endpoints an
// agent's client calls itself — registering, asking for a token, revoking
// one (mcp_transport.go) — whose answers are JSON in RFC 6749's error form.
func oauthProtocolRequest(path string) bool {
	switch path {
	case "/oauth/register", "/oauth/token", "/oauth/revoke":
		return true
	}
	return false
}
