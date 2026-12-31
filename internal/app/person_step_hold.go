package app

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
)

// An agent that may not handle secrets leaves them to its person (only for
// such an agent — one that may puts a
// secret in itself with `leafen mcp secret`, never seeing it,
// mcp_secret_command.go). Its call to an operation a person step holds
// (person_step_operations.go), sent with its key or through leafen_call and
// saying "secretsFromPerson",
// doesn't run: Leafen keeps it as a step for the key's person, who types
// what the call left out on their own screen. true leaves them the secret
// fields the body doesn't give (and a recovery code to keep where the
// backups have no way to open yet) — one Leafen makes when it is left out, a
// new password, it makes as they open the step and shows them alone; a list
// names the fields. The key's own
// checks — its scope, its workspaces — have passed by then, so a step holds
// only what the key could have done itself.

const personStepMarker = "secretsFromPerson"

func registerPersonStepRoutes(event *core.ServeEvent) {
	event.Router.Bind(&hook.Handler[*core.RequestEvent]{
		Id: "leafenPersonStepHold", Priority: apis.DefaultLoadAuthTokenMiddlewarePriority + 3, Func: holdPersonStep,
	})
	event.Router.GET(personStepsPath, listPersonSteps)
	event.Router.GET(personStepsPath+"/{stepId}", readPersonStep)
	event.Router.DELETE(personStepsPath+"/{stepId}", cancelPersonStep)
	event.Router.POST(personStepsPath+"/{stepId}/reveal", revealPersonStep)
	event.Router.POST(personStepsPath+"/{stepId}/enter", enterPersonStep)
}

func holdPersonStep(event *core.RequestEvent) error {
	path := event.Request.URL.Path
	if event.Request.Method == http.MethodGet || !strings.HasPrefix(path, apiRoot+"/") {
		return event.Next()
	}
	key, keyed := userKeyOf(event)
	if !keyed || key.AppInstallID != "" {
		return event.Next()
	}
	id, operation := personStepOperationOf(event.Request.Method, strings.TrimPrefix(path, apiRoot))
	if id == "" {
		return event.Next()
	}
	raw, err := readUserKeyBody(event.Request)
	if err != nil {
		return apiError(event, http.StatusBadRequest, errorCodePersonStepInvalid, "Couldn’t read the request.")
	}
	body := map[string]any{}
	if trimmed := bytes.TrimSpace(raw); len(trimmed) > 0 && json.Unmarshal(trimmed, &body) != nil {
		// The operation refuses it in its own words.
		return event.Next()
	}
	marker, asked := body[personStepMarker]
	if !asked {
		return event.Next()
	}
	delete(body, personStepMarker)
	if marker == false || marker == nil {
		encoded, _ := json.Marshal(body)
		event.Request.Body = userKeyReadBody{Reader: bytes.NewReader(encoded), Closer: event.Request.Body}
		event.Request.ContentLength = int64(len(encoded))
		return event.Next()
	}
	fields, refusal := personStepFieldsAsked(event.App, operation, body, marker)
	if refusal != "" {
		return apiError(event, http.StatusBadRequest, errorCodePersonStepInvalid, refusal)
	}
	keep := ""
	if operation.keepFor != nil {
		keep = operation.keepFor(event.App, body, fields)
	}
	if len(fields) == 0 && keep == "" && len(operation.shows) == 0 {
		return apiError(event, http.StatusBadRequest, errorCodePersonStepInvalid,
			"This call leaves nothing to the person: send it without secretsFromPerson, or name the fields they type.")
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodePersonStepInvalid, "Couldn’t keep the step.", err)
	}
	now := time.Now()
	step := storedPersonStep{ID: newPersonStepID(), OwnerID: key.OwnerID, ConnectionID: key.ConnectionID,
		ConnectionName: appOneLine(key.Name, 80), Operation: id, Path: strings.TrimPrefix(path, apiRoot), Body: string(encoded),
		Fields: personStepFieldsJSON(fields), Keep: keep, State: personStepWaiting,
		CreatedAt: now.UnixMilli(), ExpiresAt: now.Add(personStepLifetime).UnixMilli()}
	if len(encoded) > maxPersonStepBody {
		return apiError(event, http.StatusBadRequest, errorCodePersonStepInvalid, "The request is too long to keep as a step.")
	}
	replaced, err := savePersonStep(event.App, step, operation)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodePersonStepInvalid, "Couldn’t keep the step.", err)
	}
	// The person's own press on their screen is the yes an action asked
	// where it acts waits for: nothing acted unasked here.
	if pending, held := event.Request.Context().Value(userKeyPendingAskKey{}).(*userKeyPendingAsk); held && pending != nil {
		pending.asked = true
	}
	notifyPersonStep(event.App, step, operation, len(replaced) > 0 && operation.asksAgain(replaced[0], step))
	view := personStepViewOf(event.App, step, operation, mcpScreenLanguage(event.App, key.OwnerID), now, true)
	view.Next += personStepReplacedNext(replaced)
	return event.JSON(http.StatusAccepted, personStepAnswer{PersonStep: view})
}

// The body a step keeps is the agent's request less what the person types.
const maxPersonStepBody = 64 << 10

// personStepFieldsAsked is the fields a call leaves to the person: true for
// those its operation picks, or a list of its secret fields, none of them
// given in the body; else why not.
func personStepFieldsAsked(app core.App, operation personStepOperation, body map[string]any, marker any) ([]string, string) {
	fields := []string{}
	switch value := marker.(type) {
	case bool:
		switch {
		case operation.fieldsFor != nil:
			fields = operation.fieldsFor(app, body)
		default:
			for _, field := range operation.secrets {
				if personStepGiven(body, field) {
					continue
				}
				fields = append(fields, field)
			}
		}
		// What Leafen makes when it is left out isn't typed: the person
		// sees what it made.
		fields = slices.DeleteFunc(fields, func(field string) bool { return slices.Contains(operation.made, field) })
	case []any:
		for _, item := range value {
			field, ok := item.(string)
			if !ok || !slices.Contains(operation.secrets, field) {
				return nil, "secretsFromPerson takes true or a list of the fields the person types: " + strings.Join(operation.secrets, ", ") + "."
			}
			fields = append(fields, field)
		}
	default:
		return nil, "secretsFromPerson takes true or a list of the fields the person types."
	}
	for _, field := range fields {
		if personStepGiven(body, field) {
			return nil, "Leave " + field + " out of the body: the person types it."
		}
	}
	return fields, ""
}

// personStepGiven says a body gives a field: a value that isn't empty.
func personStepGiven(body map[string]any, field string) bool {
	switch value := personStepValue(body, field).(type) {
	case nil:
		return false
	case string:
		return strings.TrimSpace(value) != ""
	}
	return true
}

type personStepAnswer struct {
	PersonStep personStepView `json:"personStep"`
}

// asksAgain says a step asks the person for just what the one it took the
// place of was still asking: the same fields to type and code to keep, for
// the same thing, none of them tried yet.
func (operation personStepOperation) asksAgain(before, step storedPersonStep) bool {
	return before.Fields == step.Fields && before.Keep == step.Keep && before.FailureCode == "" &&
		operation.placeOfBody(before) == operation.placeOfBody(step)
}

// notifyPersonStep puts the step in its person's inbox — and so in their
// mail and push as their settings say —, opening the settings place where
// they type or keep what it asks: one notice for each thing asked, naming it,
// which a newer step for it takes over as it takes the older step's place. An agent
// asking again for what still waits (again) leaves the notice as its person
// left it, read or not; any other step is something new to do, so its notice
// comes unread and is told of as a new one.
func notifyPersonStep(app core.App, step storedPersonStep, operation personStepOperation, again bool) {
	workspaceID, err := personNoticeInbox(app, step.OwnerID, "")
	// dropped read: a notice only; unread, the step stands without it
	if err != nil || workspaceID == "" {
		return
	}
	language, err := serverTextLanguage(app, step.OwnerID, nil)
	// dropped read: words' language only; unread, they are in English
	if err != nil {
		language = accountLanguageEn
	}
	title, line, unnamed := saysStepEnter, saysStepEnterLine, saysStepEnterAgentLine
	if len(step.fields()) == 0 {
		title = saysStepKeep
		if len(operation.shows) > 0 {
			title, line, unnamed = saysStepShow, saysStepShowLine, saysStepShowAgentLine
		}
	}
	by := unnamed
	if step.ConnectionName != "" {
		by = line(saidText(step.ConnectionName))
	}
	fields := step.fields()
	activity := "person-step:" + step.Operation + " " + step.Path
	if things := operation.thingsOf(step); len(things) > 0 {
		activity += " " + appNoticeID(things...)
		// Several may wait at once, each in the same words.
		by = saidBeside(saidText(operation.placeOfBody(step)), by)
	}
	if _, err := upsertProductNotifications(context.Background(), app, []productNotificationProjection{productNotificationProjection{
		ID: appNoticeID("person-step", step.ID, workspaceID), EventID: appNoticeID("person-step-event", step.ID), Anew: !again,
		WorkspaceID: workspaceID, UserID: step.OwnerID, ActivityKey: activity, Kind: "system",
		PageID: agentNoticePagePrefix + "person-step",
		Target: personStepTarget(operation, fields), OccurredAt: step.CreatedAt, Personal: true,
	}.saying(language, title(operation.titleOf(fields)), by, moveSource{})}, step.CreatedAt); err != nil {
		app.Logger().Warn("leafen person step notice failed", "step", step.ID, "error", err)
	}
}

// personStepTarget is the settings place a step's notice opens: the person's
// own settings, or a section of the server management page (/server/<section>).
func personStepTarget(operation personStepOperation, fields []string) string {
	if operation.personal {
		return "/settings?section=" + operation.section(fields)
	}
	return "/server/" + operation.section(fields)
}
