package app

import (
	"context"
	"net/http"
)

// serveInnerOperation runs one request through the server's own router as
// the key's person — a native operation's (callNativeOperationWith), or a
// service's route a tool of the service calls (service_agent_tools.go) —
// target its path and query as a request line carries them, path and query
// as the answer is read by, its body sent with these headers and the
// confirmation an earlier call returned.
func serveInnerOperation(ctx context.Context, key userKeyAuthority, method, target, path, query string, body innerRequestBody, header http.Header,
	confirmation string) (nativeOperationResult, error) {
	mux, _, err := nativeOperationRuntime()
	if err != nil {
		return nativeOperationResult{}, err
	}
	// The request carries the key's authority, the app's run it is made for,
	// the person whose program asked for it, whether it is Leafen's own work
	// as an app's account (app_platform_leafen_work.go) and the caller's
	// cancellation, not the MCP call's other values; what it keeps is the
	// caller's request's too (carryRequestWriteNote).
	own := carryRequestWriteNote(ctx, carryAppLeafenWork(ctx, context.Background()))
	base, cancel := context.WithCancel(withInnerRequestFrom(withRequestLimitProgram(
		withInnerRequestArrival(withAppRunID(own, appRunIDOf(ctx)), innerRequestArrivalOf(ctx)), requestLimitProgramOf(ctx)), innerRequestFromOf(ctx)))
	defer cancel()
	defer context.AfterFunc(ctx, cancel)()
	// What a tool's request would send outside is asked about as the tool's call (mcp_outside_words.go).
	if outside := outsideTurnOf(ctx); outside != nil {
		base = context.WithValue(base, outsideTurnKey{}, outside)
	}
	// Whatever the path holds, the call answers (inner_request_target.go).
	request, err := newInnerRequestReading(withServerInnerRequest(context.WithValue(base, userKeyInternalContextKey{}, key)), method, target, body)
	if err != nil {
		return nativeOperationResult{}, err
	}
	request.RemoteAddr = "127.0.0.1:0"
	for name, values := range header {
		request.Header[name] = values
	}
	if confirmation != "" {
		request.Header.Set(userKeyConfirmationHeader, confirmation)
	}
	recorder := newNativeOperationRecorder()
	recorder.downloads = operationAnswerDownloadsOf(ctx)
	mux.ServeHTTP(recorder, request)
	result := nativeOperationResult{Status: recorder.Code, Confirmation: recorder.Header().Get(userKeyConfirmationHeader),
		RetryAfter: recorder.Header().Get("Retry-After"), UnreadQuery: recorder.Header().Get(apiUnreadQueryHeader),
		// The mux names the route it served the request by.
		reads: requestReads(request), leftOut: leftOutOf(recorder.Header())}
	// JSON as its body, words as they came and bytes in base64
	// (native_operation_byte_answers.go).
	result.readAnswer(recorder, method, path, query)
	if recorder.spool != nil {
		recorder.spool.offer(&result, key, recorder.total)
	}
	return result, nil
}
