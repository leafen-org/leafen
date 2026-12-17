package app

import (
	"errors"
	"fmt"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Notion's OAuth endpoints — POST /v1/oauth/token, /v1/oauth/revoke and
// /v1/oauth/introspect — answer a failure in OAuth's own shape (RFC 6749
// 5.2), not the API's error object: {"error": its name, "request_id"}, with
// Cache-Control: no-store, and a client not authenticated is told
// invalid_client with WWW-Authenticate and nothing more, before anything of
// the body is read (seen 2026-12-09 against api.notion.com with a made-up
// client: no body, an empty body, {} or a body of any grant, to each of the
// three — only a body that isn't JSON is the API's invalid_json, which the
// request boundary answers first). Leafen's endpoints answer so: a failure
// after the client is known adds error_description, which OAuth's shape
// carries, saying what to do; a server's failure is internal_server_error,
// one that waited out the database conflict_error, as the API's are. An
// OAuth library reads the error by its name where the API's object left it
// unnamed (2026-12-09: a wrong secret or an expired code read as an unknown
// failure).

// writeNotionOAuthError answers a failure of the token, revoke or introspect
// endpoint.
func writeNotionOAuthError(event *core.RequestEvent, err error) error {
	failure := &notionOAuthProtocolError{}
	if !errors.As(err, &failure) {
		failure = &notionOAuthProtocolError{status: http.StatusInternalServerError, code: "internal_server_error", message: "OAuth request could not be completed."}
	}
	answer := &tokenExchangeFailure{status: failure.status, code: failure.code, description: failure.message}
	// A refusal for its reason says itself, as the API's writer says one.
	if words, refused := refusalWords(err); refused && answer.status >= http.StatusInternalServerError {
		answer = &tokenExchangeFailure{status: http.StatusBadRequest, code: "invalid_request", description: words}
	}
	if isSQLiteBusyError(err) {
		answer = &tokenExchangeFailure{status: http.StatusConflict, code: "conflict_error", description: notionConflictWhileSaving}
	}
	if answer.code == "invalid_client" {
		event.Response.Header().Set("WWW-Authenticate", notionOAuthInvalidClientRealm)
		answer.description = ""
	}
	return writeNotionOAuthEndpointFailure(event, answer, err, diagnosticSourcePosition(1))
}

// writeNotionOAuthEndpointFailure writes an OAuth endpoint's failure in
// OAuth's shape, logged with its cause.
func writeNotionOAuthEndpointFailure(event *core.RequestEvent, failure *tokenExchangeFailure, cause error, sourcePosition string) error {
	// One the server's stop ended is told so, not that its client or code is no good (notion_stop_answer.go).
	if status, code, words, _ := notionStopAnswer(event, failure.status, failure.code, failure.description, nil); status != failure.status {
		event.Response.Header().Del("WWW-Authenticate")
		failure = &tokenExchangeFailure{status: status, code: code, description: words}
	}
	requestID := notionRequestID(event)
	logAPIDiagnostic(event, failure.status, failure.code, requestID, diagnosticOperation(event), "response",
		failure.code, cause, sourcePosition)
	event.Response.Header().Set("Content-Type", notionJSONAnswerContentType)
	event.Response.Header().Set("Cache-Control", "no-store")
	event.Response.Header().Set("Pragma", "no-cache")
	event.Response.Header().Set("X-Content-Type-Options", "nosniff")
	answer := notionOrderedObject{{key: "error", value: failure.code}}
	if failure.description != "" {
		answer = append(answer, notionOrderedMember{key: "error_description", value: failure.description})
	}
	if failure.retryAfter > 0 {
		event.Response.Header().Set("Retry-After", fmt.Sprint(retryAfterSeconds(failure.retryAfter)))
	}
	answer = append(answer, notionOrderedMember{key: "request_id", value: requestID})
	return event.JSON(failure.status, answer)
}
