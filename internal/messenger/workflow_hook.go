package messenger

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/messenger/workflowdoc"
)

// mostHook is the most a web request that starts a workflow carries.
const mostHook = 1 << 20

// serveTrigger starts a workflow by a web request from outside: whoever has
// its address may, so the address itself is the secret.
func (w *web) serveTrigger(response http.ResponseWriter, request *http.Request) {
	answer := func(status int, body map[string]any) {
		response.Header().Set("Content-Type", "application/json; charset=utf-8")
		response.Header().Set("Cache-Control", "no-store")
		response.WriteHeader(status)
		_ = json.NewEncoder(response).Encode(body)
	}
	if request.Method != http.MethodPost {
		response.Header().Set("Allow", http.MethodPost)
		answer(http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "invalid_post_type"})
		return
	}
	data := w.service.Data()
	if data == nil {
		answer(http.StatusServiceUnavailable, map[string]any{"ok": false, "error": "service_unavailable"})
		return
	}
	workflow, err := data.WorkflowByLink(request.Context(), request.PathValue("link"))
	definition := workflowdoc.Definition{}
	if err != nil || !isSecret(data, workflow.Secret, request.PathValue("secret")) || workflow.Published == "" ||
		json.Unmarshal([]byte(workflow.Published), &definition) != nil || definition.Trigger.Type != workflowdoc.Webhook {
		answer(http.StatusNotFound, map[string]any{"ok": false, "error": "trigger_not_found"})
		return
	}
	// As the workspace lets webhooks start its workflows (admin › permissions).
	if set, err := settingsOf(request.Context(), data, workflow.Workspace); err != nil || !set.Webhooks {
		answer(http.StatusForbidden, map[string]any{"ok": false, "error": "trigger_disabled"})
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(response, request.Body, mostHook))
	if err != nil {
		answer(http.StatusRequestEntityTooLarge, map[string]any{"ok": false, "error": "too_large"})
		return
	}
	given := map[string]any{}
	if len(bytes.TrimSpace(body)) > 0 && json.Unmarshal(body, &given) != nil {
		answer(http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid_json"})
		return
	}
	vars := workflowdoc.Vars{}
	for _, variable := range definition.Trigger.Variables {
		is, ok := given[variable.Key]
		if !ok {
			answer(http.StatusBadRequest, map[string]any{"ok": false, "error": "missing_variable", "detail": variable.Key})
			return
		}
		value := workflowdoc.Value{Type: workflowdoc.Text, Is: is}
		if _, text := is.(string); !text && variable.Type != "number" && variable.Type != "boolean" {
			value.Is = value.Words()
		}
		if variable.Type == "email" {
			vars[variable.Key] = hookPerson(request.Context(), data, workflow.Workspace, value.Words())
			continue
		}
		vars[variable.Key] = value.Convert(variable.Type)
	}
	if workflow.App != "" {
		passes, err := hookPasses(workflow, given)
		if err != nil {
			answer(http.StatusBadRequest, map[string]any{"ok": false, "error": "parameter_validation_failed"})
			return
		} else if !passes {
			answer(http.StatusOK, map[string]any{"ok": true})
			return
		}
	}
	if _, err := w.workflows.start(request.Context(), data, workflow, happening{how: workflowdoc.Webhook, vars: vars, data: given}); err != nil {
		guard.Failed("workflow webhook", err)
		answer(http.StatusInternalServerError, map[string]any{"ok": false, "error": "internal_error"})
		return
	}
	answer(http.StatusOK, map[string]any{"ok": true})
}

// hookPerson is the member of a workspace a web request names by their email
// ("사용자 이메일"): the person, for the steps after, or no one where none
// of its members has it.
func hookPerson(ctx context.Context, data *store.Store, workspaceID, email string) workflowdoc.Value {
	email = strings.ToLower(strings.TrimSpace(email))
	workspaces, err := data.Workspaces(ctx)
	if err != nil || email == "" {
		return workflowdoc.Value{Type: workflowdoc.User}
	}
	at := slices.IndexFunc(workspaces, func(workspace store.Workspace) bool { return workspace.ID == workspaceID })
	if at < 0 {
		return workflowdoc.Value{Type: workflowdoc.User}
	}
	people, err := data.PeopleByEmail(ctx, workspaces[at], email)
	if err == nil && len(people) > 0 {
		return workflowdoc.Value{Type: workflowdoc.User, Is: people[0].ID}
	}
	return workflowdoc.Value{Type: workflowdoc.User}
}
