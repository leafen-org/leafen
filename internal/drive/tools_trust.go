package drive

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"

	"leafen.org/leafen/internal/agenttools"
)

// trustTools are the trust rules of the admin console: who shares files with
// whom, in place of the settings for sharing outside while they are on.
func trustTools() []agenttools.Tool {
	return []agenttools.Tool{
		{
			Name: "drive-list-trust-rules", Title: "List the trust rules", Reads: true,
			Description: "Lists the trust rules of Leafen Drive's admin console and whether they are on (enabled): whose files each is for, as they share them or receive others', whom " +
				"it is about and whether it lets that. For the server's administrators.",
			Request: func(ctx context.Context, _ json.RawMessage) (*http.Request, error) {
				return toolRequest(ctx, trustRulesListHTTPMethod, trustRulesListPath, url.Values{}, nil, "")
			},
		},
		{
			Name: "drive-turn-trust-rules", Title: "Turn the trust rules on or off", RouteAsks: true,
			Description: "Turns the trust rules on, made of the external sharing settings as they are, or off, which deletes every rule for good and has those settings hold again. For " +
				"the server's administrators.",
			Input: schema(map[string]any{"enabled": boolean("On or off.")}, "enabled"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var body trustTurnWire
				if err := decodeRecord(arguments, &body); err != nil {
					return nil, err
				}
				return toolRequest(ctx, trustStateUpdateHTTPMethod, trustStateUpdatePath, url.Values{}, asGiven{body, arguments}, "")
			},
		},
		{
			Name: "drive-save-trust-rule", Title: "Make or change a trust rule", RouteAsks: true,
			Description: "Makes a trust rule while they are on, or, with id, writes the whole of one. Of the rules that are met BLOCK stands first, then ALLOW, then WARN; what none is met " +
				"for is blocked, files shared before too. Two teams that work together need a rule for sharing and one for receiving. For the server's administrators.",
			Input: schema(map[string]any{"id": text("The rule to change; leave out to make one."), "displayName": text("Its name."), "description": text("What it is for."),
				"state": oneOf("ACTIVE by default.", "ACTIVE", "INACTIVE"),
				"scope": object("Whose files or who receives: everyone true, or units and groups, with those left out.", map[string]any{"everyone": boolean("The whole organization."),
					"orgUnitIds": texts("Org units' ids."), "groupIds": texts("Company groups' ids."), "exceptOrgUnitIds": texts("Units left out."), "exceptGroupIds": texts("Groups left out.")}),
				"sharingFiles": boolean("As files owned in the scope are shared."), "receivingFiles": boolean("As people in the scope receive others' files."),
				"conditions": map[string]any{"type": "array", "description": "Whom it is about; one that is met is enough.", "items": object("A condition.", map[string]any{
					"type":            oneOf("Whom.", "USER", "ORG_UNIT", "GROUP", "ORGANIZATION", "DOMAIN", "ALLOWLIST", "ANYONE_WITH_ACCOUNT"),
					"value":           text("The person's, unit's or group's id, or the mail domain."),
					"includeVisitors": boolean("Those with no account here, too.")})},
				"action": oneOf("What it does.", "ALLOW", "WARN", "BLOCK")}, "displayName", "scope", "conditions", "action"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				return sentAs[trustRule](ctx, trustRulesCreatePath, trustRulesUpdatePath, arguments)
			},
		},
		{
			Name: "drive-delete-trust-rule", Title: "Delete a trust rule", RouteAsks: true,
			Description: "Deletes a trust rule; a standard one is only turned off. For the server's administrators.",
			Input:       schema(map[string]any{"id": text("The rule's id.")}, "id"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				return deleteFrom(ctx, trustRulesDeletePath, arguments)
			},
		},
	}
}
