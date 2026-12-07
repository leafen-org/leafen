package app

import (
	"net/http"
	"regexp"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A request refused for an input it lacks whose value only another read
// gives — a revision, a view's or a property's ID — is told where that read
// is, beside the input's name and form: told "Missing what this operation
// needs: baseRevision (int)", three agents renaming a workspace looked for a
// way to read it, then gave up or sent 0 (2026-12-05), and two making a form
// found its views' and properties' IDs only in another operation's answer.
// The words are the ones leafen_operations gives beside the operation
// (native_operation_revision_reads.go), said once each, after the refusal's.

// nativeOperationInputReads are, by operation and by input, where an
// input's value is read.
var nativeOperationInputReads = map[string]map[string]string{}

func init() {
	// One note for the three, said once.
	const form = "dataSourceId, viewId and form.questions[].propertyId are the database's data source, its form view and its properties " +
		"as GET /pages/{pageId}/content-graph reads them for the database's page, or notion-fetch of the database gives them; " +
		"a form view is made first (notion-create-view with type form)."
	for _, field := range []string{"dataSourceId", "viewId", "form.questions[].propertyId"} {
		nativeOperationInputRead("POST /forms", field, form)
	}
}

// nativeOperationInputRead says where an operation's input is read.
func nativeOperationInputRead(id, field, note string) {
	shape := nativeOperationShape(id)
	if nativeOperationInputReads[shape] == nil {
		nativeOperationInputReads[shape] = map[string]string{}
	}
	nativeOperationInputReads[shape][field] = note
}

var apiErrorFieldIndex = regexp.MustCompile(`\[[0-9]+\]`)

// apiErrorMissingReads adds to an agent's refused request where each input
// it lacks is read, as the refusal names it missing.
func apiErrorMissingReads(event *core.RequestEvent, status int, message string) string {
	if status != http.StatusBadRequest || event == nil || event.Request == nil || !apiErrorAgentRequest(event) {
		return message
	}
	pattern := event.Request.Pattern
	method, path, _ := strings.Cut(pattern, " ")
	reads := nativeOperationInputReads[nativeOperationShape(method+" "+strings.TrimPrefix(path, apiRoot))]
	if len(reads) == 0 {
		return message
	}
	missing := map[string]bool{}
	for _, field := range apiErrorFields(event) {
		if field.Problem == apiErrorFieldMissing {
			missing[apiErrorFieldIndex.ReplaceAllString(field.Name, "[]")] = true
		}
	}
	said := message
	for field, note := range reads {
		named := missing[field] || strings.Contains(apiErrorFieldIndex.ReplaceAllString(message, "[]"), field+" is required")
		if named && !strings.Contains(said, note) {
			said = strings.TrimSpace(said) + " " + note
		}
	}
	return said
}
