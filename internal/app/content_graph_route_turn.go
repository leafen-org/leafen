package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What only a route of its own takes of a page's changes — rows going to the
// trash or out of it, a row's icon, cover or style, its archive or lock, a task's status, a date
// taken back, a row's copy, its move, a form its builder saves — can take its
// turn among them (content_graph_in_turn.go, byRoute): the turn holds the
// requests the change goes by alone, and each is answered by its own route as
// if it had come alone (serveCallAlone), with the sign-in or the key the whole
// came with and through all that route asks of it, its scope and its person's
// word included. Each carries the change's own ID, so one sent by itself too
// is taken once. Left out of the turns, such a change went only by itself as
// the page went, and one behind it had to wait on the device: a row sent to
// the trash and taken back with ⌘Z, the tab closed at once, stayed in the
// trash until the page was opened again in that browser.

// graphRouteTurnCalls are the requests a change may take its turn by.
var graphRouteTurnCalls = []struct {
	method string
	path   *regexp.Regexp
}{
	{http.MethodPost, regexp.MustCompile(`^/database-rows/[^/?#]+/page/(trash|restore|duplicate|move|values)$`)},
	{http.MethodPut, regexp.MustCompile(`^/database-rows/[^/?#]+/page/(presentation|archive|lock)$`)},
	{http.MethodPut, regexp.MustCompile(`^/workspaces/[^/?#]+/my-tasks/[^/?#]+/done$`)},
	{http.MethodPost, regexp.MustCompile(`^/forms$`)},
}

// graphRouteTurnRefusal is what keeps a change of inTurn from going by its
// own route's requests, or "": at names its place.
func graphRouteTurnRefusal(change graphMutationTurn, at string) string {
	if len(change.ByRoute) == 0 {
		return ""
	}
	if len(change.Operations) > 0 || change.Words != "" || change.Typing != "" || len(change.RowTemplates) > 0 || change.RowValues != nil {
		return at + ".byRoute goes alone: what a route of its own takes is a change of its own, with no operations, text or rowValues"
	}
	// As many as the rows a selection sends to the trash at once that a page going has room for.
	if len(change.ByRoute) > maxGraphRouteCallsInTurn {
		return fmt.Sprintf("%s.byRoute holds %d requests, over %d: send them as more than one change", at, len(change.ByRoute), maxGraphRouteCallsInTurn)
	}
	for index, call := range change.ByRoute {
		if !graphRouteTurnTakes(call) {
			return fmt.Sprintf("%s.byRoute[%d] is no request a change in turn goes by: POST /database-rows/{rowId}/page/trash, restore, "+
				"duplicate, move or values, PUT /database-rows/{rowId}/page/presentation, archive or lock, PUT /workspaces/{workspaceId}/my-tasks/{rowId}/done, or POST /forms",
				at, index)
		}
	}
	return ""
}

func graphRouteTurnTakes(call graphMutationRouteCall) bool {
	for _, taken := range graphRouteTurnCalls {
		if call.Method == taken.method && taken.path.MatchString(call.Path) {
			return true
		}
	}
	return false
}

// takeRouteTurn takes inTurn[turn], which goes by its own route's requests,
// one after another; refused, the request is answered already as that route
// answered, its place named. Each takes the server's turns itself, as one
// come alone, so the whole gives its own back while it runs (whileWaiting):
// held meanwhile, as many pages going at once as the server lets write at a
// time each waited for a turn another of them held, until all were told it is
// busy, and no other write of the server's went in those ten seconds. With no
// turn to be had again for what is left, the whole is told so; sent again,
// what its routes took already is answered as taken.
func takeRouteTurn(event *core.RequestEvent, change graphMutationTurn, turn int) (receipt graphMutationReceipt, refused bool, answer error) {
	receipt = graphMutationReceipt{MutationID: strings.TrimSpace(change.MutationID), Duplicate: true}
	routes, _, err := nativeOperationRuntime()
	if err != nil {
		return receipt, true, apiErrorWithCause(event, http.StatusServiceUnavailable, errorCodeServerBusy, serverBusyMessage,
			"content_graph", "route-turn", errorCodeServerBusy, err)
	}
	for index, call := range change.ByRoute {
		request, err := newInnerRequest(event.Request.Context(), call.Method, apiRoot+call.Path, call.Body)
		if err != nil {
			return receipt, true, writeGraphChangeError(event, err, "mutation", errorCodeGraphMutationFailed, "Couldn't save the content.")
		}
		request.Header.Set("Content-Type", "application/json")
		// The word its person gave to what the route asked (answerRouteTurnRefused).
		if given := event.Request.Header.Get(userKeyConfirmationHeader); given != "" {
			request.Header.Set(userKeyConfirmationHeader, given)
		}
		answered := httptest.NewRecorder()
		had := whileWaiting(event.Request, func() { serveCallAlone(routes, event.Request, request, answered) })
		if answered.Code >= http.StatusMultipleChoices {
			return receipt, true, answerRouteTurnRefused(event, answered, fmt.Sprintf("inTurn[%d].byRoute[%d]", turn, index))
		}
		if !had {
			return receipt, true, serverBusy(event)
		}
		// What an app's was written without (app_outside_left_out.go).
		carryLeftOut(event.Response.Header(), answered.Header())
		taken := struct {
			Duplicate bool `json:"duplicate"`
			Replayed  bool `json:"replayed"`
		}{}
		// dropped read: whether it was taken before only, for the answer's status
		_ = json.Unmarshal(answered.Body.Bytes(), &taken)
		receipt.Duplicate = receipt.Duplicate && (taken.Duplicate || taken.Replayed)
	}
	return receipt, false, nil
}

// answerRouteTurnRefused answers the whole as the route answered the change
// it refused, the change's place after its words, with what the route says
// beside them of when or how to send it again.
func answerRouteTurnRefused(event *core.RequestEvent, answered *httptest.ResponseRecorder, at string) error {
	for _, name := range []string{"Retry-After", userKeyConfirmationHeader} {
		if value := answered.Header().Get(name); value != "" {
			event.Response.Header().Set(name, value)
		}
	}
	body := answered.Body.Bytes()
	refusal := map[string]any{}
	if json.Unmarshal(body, &refusal) == nil {
		if said, ok := refusal["error"].(map[string]any); ok {
			if message, ok := said["message"].(string); ok {
				said["message"] = message + " (" + at + ")"
				if placed, err := json.Marshal(refusal); err == nil {
					body = placed
				}
			}
		}
	}
	return event.Blob(answered.Code, "application/json", body)
}
