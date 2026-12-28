package app

import (
	"mime"
	"net/http"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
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
// (api_misnamed_request.go). The screen's own requests and a body too large
// to read back aren't judged here: they keep their operation's answer.

func registerAgentUnknownFieldRefusal(event *core.ServeEvent) {
	event.Router.Bind(&hook.Handler[*core.RequestEvent]{
		Id: "leafenAgentUnknownFields", Priority: apis.DefaultLoadAuthTokenMiddlewarePriority + 5, Func: refuseAgentUnknownFields,
	})
}

func refuseAgentUnknownFields(event *core.RequestEvent) error {
	if !strings.HasPrefix(event.Request.URL.Path, apiRoot+"/") || !apiErrorAgentRequest(event) {
		return event.Next()
	}
	unknown := []apiErrorField{}
	if apiErrorBodyRead(event.Request) {
		unknown = agentUnknownFields(event)
	}
	for _, field := range apiMisnamedFields(event) {
		if !slices.ContainsFunc(unknown, func(named apiErrorField) bool { return named.Name == field.Name }) {
			unknown = append(unknown, field)
		}
	}
	if len(unknown) == 0 {
		return event.Next()
	}
	return refuseUnknownFields(event, unknown)
}

// refuseUnknownFields answers a request sent with names its operation
// doesn't read.
func refuseUnknownFields(event *core.RequestEvent, unknown []apiErrorField) error {
	apiErrorAbout(event, nil, unknown...)
	return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, apiErrorWrongSentence(unknown))
}

// apiErrorBodyRead tells whether a request has a JSON body whose fields are
// read back.
func apiErrorBodyRead(request *http.Request) bool {
	switch request.Method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
	default:
		return false
	}
	media, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	return err == nil && media == "application/json" && request.ContentLength > 0 && request.ContentLength <= apiErrorBodyBytes
}

// agentUnknownFields are the body's fields a request's operation doesn't
// read; none where what it reads isn't described.
func agentUnknownFields(event *core.RequestEvent) []apiErrorField {
	input, known := apiOperationInputOf(event.Request)
	if !known {
		return nil
	}
	if input.Record != "" {
		return apiErrorFieldsOf(event, func(field apiErrorField) bool {
			return field.Problem == apiErrorFieldUnknown && !strings.HasPrefix(field.Name, "?")
		})
	}
	// One that takes bytes reads them, not JSON fields (native_operation_byte_inputs.go).
	if _, bytes := nativeOperationByteInputFor(event.Request.Method, strings.TrimPrefix(event.Request.URL.Path, apiRoot)); bytes {
		return nil
	}
	body, read := apiErrorRequestBody(event)
	if !read {
		return nil
	}
	unknown := []apiErrorField{}
	for _, name := range slices.Sorted(func(yield func(string) bool) {
		for name := range body {
			if !yield(name) {
				return
			}
		}
	}) {
		if name != "mutationId" && len(unknown) < apiErrorFieldsMax {
			unknown = append(unknown, apiErrorField{Name: name, Problem: apiErrorFieldUnknown})
		}
	}
	return unknown
}
