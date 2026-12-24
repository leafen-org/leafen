package messenger

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// What administrators did, for the tools that watch over it: Slack's Audit
// Logs API at /messenger/audit/v1/ — logs, to an owner's token granted
// auditlogs:read; schemas and actions, to anyone.

// mostAudited is the most records one answer holds.
const mostAudited = 9999

// auditActions are those recorded, by what they are done to.
var auditActions = map[string]string{
	"workspace": "pref.rules pref.settings domain_changed workspace_renamed workspace_icon_changed workspace_customized manual_export_started import_started discovery_export_created " +
		"workspace_deleted pref.account_permission pref.frontline_access profile_fields_changed slack_connected slack_disconnected slack_channel_connected slack_channel_disconnected",
	"user": "owner_transferred role_change_to_owner role_change_to_admin role_change_to_user role_change_to_guest guest_expiration_set user_deactivated user_reactivated " +
		"user_frontline_changed user_access_paused user_access_resumed user_added_to_team user_joined_team user_left_team user_removed_from_team",
	"channel": "channel_created channel_rename channel_archive channel_unarchive channel_deleted private_channel_converted_to_public " +
		"channel_retention_changed channel_posting_pref_changed channel_moved user_channel_join",
	"app": "app_installed app_uninstalled app_approved app_restricted app_resolution_cleared app_deployed app_manager_connected " +
		"app_added_to_workspaces app_removed_from_workspaces app_manifest_created app_manifest_updated app_collaborator_added app_collaborator_removed app_taken_over app_deleted " +
		"app_secret_renewed app_level_token_created app_level_token_revoked app_tokens_revoked",
	"workflow":   "workflow_unpublished workflow_collaborator_added workflow_collaborator_removed",
	"invite":     "invite_request_approved invite_request_denied",
	"message":    "dlp_violation_dismiss dlp_violation_restore dlp_violation_delete",
	"dlp_rule":   "dlp_rule_created dlp_rule_edited dlp_rule_deleted",
	"barrier":    "barrier_created barrier_updated barrier_deleted",
	"legal_hold": "legal_hold_policy_created legal_hold_policy_updated legal_hold_policy_released",
	"file":       "file_public_link_created file_public_link_revoked",
	"usergroup": "usergroup_workspace_connected usergroup_workspace_disconnected usergroup_workspace_required usergroup_workspace_optional " +
		"usergroup_channels_changed usergroup_mention_on usergroup_mention_off",
}

func (w *web) serveAudit(response http.ResponseWriter, request *http.Request) {
	answer := func(status int, value any) {
		response.Header().Set("Content-Type", "application/json; charset=utf-8")
		response.Header().Set("Cache-Control", "no-store")
		response.WriteHeader(status)
		_ = json.NewEncoder(response).Encode(value)
	}
	refuse := func(status int, code string) { answer(status, map[string]any{"ok": false, "error": code}) }
	switch request.PathValue("what") {
	case "schemas":
		schemas := []map[string]any{}
		for kind := range auditActions {
			schemas = append(schemas, map[string]any{"type": kind, kind: map[string]any{"id": "string", "name": "string"}})
		}
		answer(http.StatusOK, map[string]any{"schemas": schemas})
	case "actions":
		actions := map[string][]string{}
		for kind, names := range auditActions {
			actions[kind] = strings.Fields(names)
		}
		answer(http.StatusOK, map[string]any{"actions": actions})
	case "logs":
		me, code := w.auditor(request)
		if code != "" {
			status := http.StatusUnauthorized
			switch code {
			case "missing_scope", "user_not_authorized":
				status = http.StatusForbidden
			case "internal_error":
				status = http.StatusInternalServerError
			}
			refuse(status, code)
			return
		}
		found, err := w.auditedFor(request, me)
		refusal := &slackapi.Error{}
		switch {
		case errors.As(err, &refusal):
			refuse(http.StatusBadRequest, refusal.Code)
		case err != nil:
			guard.Failed("audit logs", err)
			refuse(http.StatusInternalServerError, "internal_error")
		default:
			// The advisor says whether anything watches over this log.
			if err := w.noteAuditAPIRead(request.Context(), me); err != nil {
				guard.Failed("audit logs", err)
			}
			answer(http.StatusOK, found)
		}
	default:
		refuse(http.StatusNotFound, "unknown_method")
	}
}

// auditor is the owner a request's token acts for, or why there is none.
func (w *web) auditor(request *http.Request) (caller, string) {
	token, bearer := strings.CutPrefix(request.Header.Get("Authorization"), "Bearer ")
	if !bearer {
		return caller{}, "not_authed"
	}
	ctx := request.Context()
	given, err := w.tokenCaller(ctx, strings.TrimSpace(token))
	refusal := &slackapi.Error{}
	if errors.As(err, &refusal) {
		return caller{}, refusal.Code
	} else if err != nil {
		guard.Failed("audit logs", err)
		return caller{}, "internal_error"
	}
	me, person := given.As.(caller)
	if !person || given.Bot || !given.Scopes["auditlogs:read"] {
		return caller{}, "missing_scope"
	}
	self, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err != nil {
		guard.Failed("audit logs", err)
		return caller{}, "internal_error"
	}
	if above(self.Role) < 2 {
		return caller{}, "user_not_authorized"
	}
	return me, ""
}

// auditedFor are the records a request asks for, as the Audit Logs API writes
// them.
func (w *web) auditedFor(request *http.Request, me caller) (map[string]any, error) {
	query := request.URL.Query()
	ask := store.AuditAsk{Actor: query.Get("actor"), Entity: query.Get("entity"), Limit: mostAudited}
	for name, kept := range map[string]*int64{"oldest": &ask.Oldest, "latest": &ask.Latest} {
		if text := query.Get(name); text != "" {
			seconds, err := strconv.ParseInt(text, 10, 64)
			if err != nil {
				return nil, slackapi.Refuse("invalid_arguments")
			}
			*kept = seconds
		}
	}
	if text := query.Get("limit"); text != "" {
		limit, err := strconv.Atoi(text)
		if err != nil || limit < 1 || limit > mostAudited {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		ask.Limit = limit
	}
	if names := query.Get("action"); names != "" {
		if ask.Actions = strings.Split(names, ","); len(ask.Actions) > 30 {
			return nil, slackapi.Refuse("invalid_arguments")
		}
	}
	if cursor := query.Get("cursor"); cursor != "" {
		raw, err := base64.StdEncoding.DecodeString(cursor)
		if err == nil {
			ask.Before, err = strconv.ParseInt(string(raw), 10, 64)
		}
		if err != nil {
			return nil, slackapi.Refuse("invalid_cursor")
		}
	}
	list, next, err := me.data.AuditedLike(request.Context(), me.workspace.Org, ask)
	if err != nil {
		return nil, err
	}
	place := map[string]any{"location": map[string]any{"type": "workspace", "id": me.workspace.ID, "name": me.workspace.Name, "domain": me.workspace.Domain}}
	entries := []map[string]any{}
	for _, one := range list {
		entries = append(entries, map[string]any{"id": one.ID, "date_create": one.At, "action": one.Action, "actor": json.RawMessage(one.Actor),
			"entity": json.RawMessage(one.Entity), "context": place, "details": json.RawMessage(one.Details)})
	}
	cursor := ""
	if next != 0 {
		cursor = base64.StdEncoding.EncodeToString([]byte(strconv.FormatInt(next, 10)))
	}
	return map[string]any{"entries": entries, "response_metadata": map[string]any{"next_cursor": cursor}}, nil
}
