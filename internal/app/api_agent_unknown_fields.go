package app

import (
	"bytes"
	"context"
	"io"
	"mime"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
)

// An agent's write that sends a field its operation doesn't read is refused
// before the operation runs, whatever the operation's own reading does with
// it: some operations read their body strictly and refused one, others let
// it pass and did the rest (2026-12-09: a page's duplicate with
// destinationWorkspaceIdd, a typo, made the copy in the same workspace; an
// automation made with "enabled": false ran at once; a view link, a reaction
// and a content graph change with a field none of them read went through).
// What an operation reads is what leafen_operations describes for it
// (scripts/native-operation-inputs), at every depth its records reach, and an
// operation that reads no JSON body reads none of a body's fields but the
// mutationId the server makes for one left out
// (native_api_body_mutation_id.go). The refusal is the 400 a strict reading
// gives: LEAFEN_INVALID_INPUT naming each field, with the fields the
// operation reads, and, as for every refusal, what else the body lacks or
// holds wrong (api_error_details.go). An app's request is refused only where
// the name is plainly meant for one the operation reads
// (api_misnamed_request.go). The screen's own requests aren't judged here:
// they keep their operation's answer.
//
// A body is judged up to the size its operation takes, whether it said its
// length or not: once the operation's limit is on it (request_body_limit.go),
// it is looked through as it comes and put back as it was. Until 2026-12-30
// one over 64 KB wasn't, and wrote over what it named in vain. An operation
// that reads no body takes a body of no size, and only a short one is read
// for it.

func registerAgentUnknownFieldRefusal(event *core.ServeEvent) {
	event.Router.Bind(&hook.Handler[*core.RequestEvent]{
		Id: "leafenAgentUnknownFields", Priority: apis.DefaultBodyLimitMiddlewarePriority + 1, Func: refuseAgentUnknownFields,
	})
}

func refuseAgentUnknownFields(event *core.RequestEvent) error {
	if !strings.HasPrefix(event.Request.URL.Path, apiRoot+"/") {
		return event.Next()
	}
	agent := apiErrorAgentRequest(event)
	if !agent && (!apiErrorAppRequest(event) || apiNamesLookedThrough(event)) {
		return event.Next()
	}
	input, known := apiOperationInputOf(event.Request)
	if !known {
		return event.Next()
	}
	names := newAPIUnreadNames(input, agent)
	names.query(event.Request)
	if body, short := apiShortBody(event); short {
		names.body(bytes.NewReader(body))
	} else if input.Record != "" && apiBodyHoldsNames(event.Request) {
		throughBodyAndBack(event, func(body io.Reader) { names.body(body) })
	}
	if unread := names.fields(); len(unread) > 0 {
		return refuseUnknownFields(event, unread)
	}
	return event.Next()
}

// refuseUnknownFields answers a request sent with names its operation
// doesn't read.
func refuseUnknownFields(event *core.RequestEvent, unknown []apiErrorField) error {
	apiErrorAbout(event, nil, unknown...)
	return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, apiErrorWrongSentence(unknown))
}

// apiErrorAppRequest tells a request an app makes, for its person or as its
// own account.
func apiErrorAppRequest(event *core.RequestEvent) bool {
	key, keyed := userKeyOf(event)
	return keyed && (key.AppInstallID != "" || key.AppAccount)
}

// apiBodyHoldsNames tells whether a request has a JSON body its operation
// reads by its names: one that takes bytes reads those, a JSON file's too
// (native_operation_byte_inputs.go).
func apiBodyHoldsNames(request *http.Request) bool {
	switch request.Method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
	default:
		return false
	}
	media, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if err != nil || media != "application/json" || request.ContentLength == 0 || request.Body == nil || request.Body == http.NoBody {
		return false
	}
	_, takesBytes := nativeOperationByteInputFor(request.Method, strings.TrimPrefix(request.URL.Path, apiRoot))
	return !takesBytes
}

// apiShortBody is a request's JSON body where it is short enough that it is
// kept to name an error's fields by (api_error_details.go).
func apiShortBody(event *core.RequestEvent) ([]byte, bool) {
	if length := event.Request.ContentLength; !apiBodyHoldsNames(event.Request) || length < 0 || length > apiErrorBodyBytes {
		return nil, false
	}
	return apiErrorRequestBodyKept(event)
}

// throughBodyAndBack has a request's whole body read once by look, before its
// route, and puts it back to be read as it came: cut short, or past what the
// route takes, where it was.
func throughBodyAndBack(event *core.RequestEvent, look func(io.Reader)) {
	request := event.Request
	// The router's own copy of a body not begun would be a second one.
	if kept, keeps := event.Get(apiBodyKeptKey).(*apiBodyKept); keeps && kept.bytesCome == 0 && !kept.ended {
		if copied, ok := kept.ReadCloser.(*router.RereadableReadCloser); ok {
			kept.ReadCloser = copied.ReadCloser
		}
	}
	copied := &router.RereadableReadCloser{ReadCloser: request.Body}
	body := &readToEnd{Reader: copied}
	look(body)
	_, _ = io.Copy(io.Discard, body)
	request.Body = copied
	// A long one is kept in a file, which goes with the request.
	context.AfterFunc(request.Context(), func() { _ = copied.Close() })
	if body.err != io.EOF {
		copied.Reread()
		request.Body = userKeyReadBody{Reader: io.MultiReader(copied, body), Closer: copied}
	}
}

// readToEnd reads a body to its end and no further: the router's begins
// again there.
type readToEnd struct {
	io.Reader
	err error
}

func (body *readToEnd) Read(data []byte) (int, error) {
	if body.err != nil {
		return 0, body.err
	}
	count, err := body.Reader.Read(data)
	body.err = err
	return count, err
}
