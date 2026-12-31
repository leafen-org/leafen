package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"leafen.org/leafen/internal/account"
)

// A request a connection's key makes on a service's route that the service
// says waits for the key's person (Service.AgentAsks) is asked about here,
// once the key's own checks let it and before the handler (serveService):
// one place, so the question is the same whether the request came of the
// service's tool or straight to the route. The service words it, as it words
// an installed app's (Service.AppQuestion). The person's yes holds for that
// request with that question, once: another amount, or another name for whom
// it goes to, asks anew. A connection handed everything without asking isn't
// asked, nor one its person allowed what the question names for an hour
// (account.AppQuestion.Hour), as with Leafen's own actions
// (requireMCPActionApproval) — save what the service asks about always
// (account.AppQuestion.Always), each time on any connection. An app password and a service's own bot token
// are no connection's key, and pass as they did.

// agentServiceAsks says yes where the person said yes to this very request,
// and answered where it was answered instead of going on: it waits for them,
// they said no, or the service refuses it before anyone is asked.
func agentServiceAsks(event *core.RequestEvent, service Service, identity account.Identity) (yes, answered bool, err error) {
	if service.AgentAsks == nil || !identity.Key() || !service.AgentAsks(event.Request) {
		return false, false, nil
	}
	key, keyed := userKeyOf(event)
	if !keyed {
		return false, false, nil
	}
	body, err := readUserKeyBody(event.Request)
	if err != nil {
		return false, true, refuseUserKeyUnchecked(event, err)
	}
	authority, operation := mcpActionAuthority(event, key), event.Request.Method+" "+event.Request.URL.Path
	asks, err := mcpTokenAsksAction(event.App, key.ConnectionID)
	if err != nil {
		return false, true, refuseUserKeyUnchecked(event, err)
	}
	_, outside, err := outsideReadOf(event.App, key.ConnectionID)
	if err != nil {
		return false, true, refuseUserKeyUnchecked(event, err)
	}
	// A connection that doesn't ask isn't asked, but about what the service asks always (account.AppQuestion.Always).
	if !asks && !outside && !serviceAsksAlways(event, service, identity, body) {
		return false, false, nil
	}
	question, answered, err := serviceQuestion(event, service, identity, body)
	if answered || err != nil {
		return false, answered, err
	}
	if question == nil {
		return false, false, nil
	}
	// What can be undone and is asked about opens something to people: after
	// reading what came from outside it is asked on any connection, each time.
	outside = outside && !question.Final
	if !asks && !outside && !question.Always {
		return false, false, nil
	}
	// A yes for an hour is to what the question names, on this connection, as
	// an action's is.
	if question.Kind != "" && !question.Always {
		operation = service.Name + ":" + question.Kind
	}
	asked := operation
	named, err := namedInQuestion(event, authority, body)
	if err != nil {
		return false, true, refusePlacesNamed(event, err)
	}
	if hour := question.Hour(); hour != "" && !outside && len(named) == 0 {
		asked = service.Name + ":" + hour
		if allowed, err := mcpServiceAllowedForHour(event.App, authority, "", asked); err != nil {
			return false, true, refuseUserKeyUnchecked(event, err)
		} else if allowed {
			return false, false, nil
		}
	}
	ask := agentServiceAsk(*question, authority.Agent)
	if outside {
		if ask, err = askedAfterOutside(event.App, authority, ask); err != nil {
			status, code, message := refusalAnswer(event, http.StatusInternalServerError, errorCodeUserKeyFailed, "Couldn’t check the key.", err)
			return false, true, refuseUserKey(event, status, code, message)
		}
	}
	ask = sayPlacesNamed(ask, named)
	request := event.Request.Method + " " + event.Request.URL.RequestURI()
	if len(body) > 0 {
		ask.Input = request + "\n" + serviceAskBody(event.Request, body)
	} else {
		ask.Input = request
	}
	digest := sha256.Sum256([]byte(request + "\x00" + string(body) + "\x00" + question.Key()))
	call := personAskCall{PassedOn: strings.TrimSpace(event.Request.Header.Get(userKeyConfirmationHeader))}
	outcome, err := askPerson(mcpApprovalRequests{app: event.App, authority: authority, tool: asked,
		inputHash: hex.EncodeToString(digest[:]), preview: ask.Input}, call, ask)
	switch {
	case errors.Is(err, errMCPToolInvalid):
		return false, true, refuseUserKey(event, http.StatusForbidden, errorCodeUserKeyApprovalRefused,
			strings.TrimPrefix(err.Error(), errorCodeMCPToolInvalid+": "))
	case err != nil:
		return false, true, refuseUserKeyUnchecked(event, err)
	case outcome.Proceed:
		return true, false, nil
	case outcome.Declined:
		return false, true, mcpActionDeclined(event, call, ask, operation, request, body)
	}
	message := personAskConversation(ask, "send the same request again with the "+userKeyConfirmationHeader+" header set to "+outcome.ID+".")
	if !isServerInnerRequest(event.Request) {
		message += agentServiceAskProgram(event.App, identity.UserID)
	}
	return false, true, event.JSON(http.StatusPreconditionRequired, mcpActionApprovalAnswer{
		Error: errorBody{Code: errorCodeUserKeyApprovalRequired, Message: message, Reference: newDiagnosticReference()},
		Approval: mcpActionApprovalPending{ApprovalID: outcome.ID, ExpiresAt: outcome.ExpiresAt, Operation: operation, Request: request,
			Final: question.Final, Ask: ask, Message: message},
	})
}

// serviceAsksAlways says whether the service asks the key's person about this
// request on any connection (account.AppQuestion.Always): what it would ask,
// read without answering anything, as only a question says so. A request the
// service refuses whatever its person says (account.AppRefusal) goes the
// asking way too, where serviceQuestion answers with that refusal.
func serviceAsksAlways(event *core.RequestEvent, service Service, identity account.Identity, body []byte) bool {
	if service.AppQuestion == nil {
		return false
	}
	request := event.Request.Clone(account.NewContext(event.Request.Context(), identity))
	request.Body = io.NopCloser(bytes.NewReader(body))
	worded, err := service.AppQuestion(request, personAppLanguage(event.App, identity.UserID))
	return err == nil && worded.Always || errors.As(err, &account.AppRefusal{})
}

// agentServiceAskProgram tells whoever runs a program on a connection's key
// — one made for the API the service speaks, which knows no such answer —
// where its person lets the connection go on without asking.
func agentServiceAskProgram(app core.App, personID string) string {
	language := mcpScreenLanguage(app, personID)
	return " A program that can’t ask its person stops here: they can let this connection go on without asking, by turning on “" +
		mcpHandsAllOverName.in(language) + "” on its page at " + mcpScreen(language, agentConnectConnectedScreen...) + "."
}

var mcpHandsAllOverName = mcpWords{"모두 맡기기(묻지 않음)", "Hand it all over (don’t ask)"}

// serviceQuestion is the question for a request its service says is asked
// about, in its person's language: in the service's own words, or the request
// itself where it gives none; nil for one that needs none this time. A
// request the service refuses whatever its person says (account.AppRefusal)
// is answered so, and no one is asked.
func serviceQuestion(event *core.RequestEvent, service Service, identity account.Identity, body []byte) (*account.AppQuestion, bool, error) {
	language := personAppLanguage(event.App, identity.UserID)
	question := account.AppQuestion{}
	if service.AppQuestion != nil {
		request := event.Request.Clone(account.NewContext(event.Request.Context(), identity))
		request.Body = io.NopCloser(bytes.NewReader(body))
		worded, err := service.AppQuestion(request, language)
		refusal := account.AppRefusal{}
		switch {
		case errors.Is(err, account.ErrAppUnasked):
			return nil, false, nil
		case errors.As(err, &refusal):
			return nil, true, event.JSON(refusal.Status, refusal.Body)
		case err != nil:
			return nil, true, refuseUserKeyUnchecked(event, err)
		}
		question = worded
	}
	if question.Does == "" {
		question = personAppPlainQuestion(service, event.Request, body, language)
	}
	question.Language = language
	return &question, false, nil
}

var agentServiceAskDoes = mcpWords{"에이전트가 이 일을 하려고 합니다: %s", "An agent wants to do this: %s"}

// agentServiceAsksAlways is why a question the service asks always
// (account.AppQuestion.Always) is asked, on a connection handed everything too.
var agentServiceAsksAlways = mcpWords{"이런 일은 에이전트가 할 때마다 ‘모두 맡기기(묻지 않음)’를 켜 두었어도 언제나 사람에게 묻습니다.",
	"An agent doing this always asks its person first, even with “Hand it all over (don’t ask)” on."}

// agentServiceAsk is a service's question as an agent asks its person in
// their conversation: what it does and to what, a line for each thing more,
// then what a yes lets happen and why the connection asks.
func agentServiceAsk(question account.AppQuestion, agent bool) personAsk {
	language := question.Language
	// Whole, as its service made each: those it opens something to are in them.
	lines := []string{fmt.Sprintf(agentServiceAskDoes.in(language), saidWhole(question.Does))}
	for _, detail := range question.Details {
		lines = append(lines, saidWhole(detail))
	}
	kind := ""
	if question.Final && question.Effect == "" {
		kind = "delete"
	}
	effect := mcpActionAskEffect("", kind, nil, question.Final, agent, language)
	if question.Always {
		// Not for how the connection is set: it asks on every one.
		effect = strings.TrimSpace(mcpActionDoesSaid("", kind, nil, question.Final, language) + " " + agentServiceAsksAlways.in(language))
	}
	ask := personAsk{Question: strings.Join(lines, "\n"), Language: language, Effect: strings.TrimSpace(question.Effect + " " + effect), counted: question.Means.Counts()}
	if question.Hour() != "" {
		ask.ForHour = mcpActionAskForHour.in(language)
	}
	return ask
}

// callServiceAgentRouteAsks calls a tool whose route asks its person
// (agenttools.Tool.RouteAsks): the yes the agent passes on goes with the
// request, and the route's answer that it waits, or that the person said no,
// is told as any tool's that asks.
func callServiceAgentRouteAsks(answer *mcp.CallToolResult, passYesOn func(id string) string) *mcp.CallToolResult {
	result, ran := answer.StructuredContent.(nativeOperationResult)
	if !ran || result.Status != http.StatusPreconditionRequired && result.Status != http.StatusForbidden {
		return answer
	}
	told := mcpActionApprovalAnswer{}
	said, err := json.Marshal(result.Body)
	if err != nil || json.Unmarshal(said, &told) != nil || told.Approval.ApprovalID == "" {
		return answer
	}
	if told.Error.Code == errorCodeUserKeyApprovalRefused {
		return mcpDeclinedByPerson()
	}
	outcome := personAskOutcome{ID: told.Approval.ApprovalID, ExpiresAt: told.Approval.ExpiresAt}
	return mcpWaitsForPerson(outcome, told.Approval.Ask, personAskConversation(told.Approval.Ask, passYesOn(outcome.ID)))
}

// serviceAskBody is a request's body as its question and its answer show it:
// as it is where it is words — JSON, a form, text —, and by its size and
// type where it is bytes, such as an app's package (2026-12-14: an install's
// 1.2 MB zip came back in a 3 MB answer the agent couldn't read). The yes
// holds for those very bytes all the same.
func serviceAskBody(request *http.Request, body []byte) string {
	kind, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if err != nil {
		kind = ""
	}
	words := kind == "" || kind == "application/json" || strings.HasSuffix(kind, "+json") || strings.HasPrefix(kind, "text/") ||
		kind == "application/x-www-form-urlencoded" || kind == "multipart/form-data"
	if words && utf8.Valid(body) {
		return mcpActionHideSecrets(string(body))
	}
	if kind == "" {
		kind = "application/octet-stream"
	}
	return fmt.Sprintf("(%d bytes of %s)", len(body), kind)
}
