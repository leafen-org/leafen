package app

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/meant"
)

// What a setting holds now, for the question that asks to change it
// (mcp_action_approval_words.go), keyed as the change's body is: most
// routes read it at their own path, as the asking token reads it; these
// read it where it is kept — an organization's app safeguards and the
// server's app policies in the apps' list, an app's running and people in
// its install, an app's open address in its usage, a workspace's guest
// 2-step in the organization's list, and an organization's single sign-on
// in its provider (2026-11-13: the oversight's question showed the new
// value alone).

type mcpActionCurrentRead func(read func(path string) map[string]any, values map[string]string, body map[string]any) map[string]any

var mcpActionCurrentReads = map[string]mcpActionCurrentRead{
	"PUT /admin/apps/oversight": mcpActionAppTenancyNow,
	"PUT /admin/apps/strict":    mcpActionAppTenancyNow,
	// An organization's own two, as its Apps reads them.
	"PUT /organizations/{organizationId}/apps/settings": func(read func(string) map[string]any, values map[string]string, _ map[string]any) map[string]any {
		settings, _ := read("/organizations/" + values["organizationId"] + "/apps")["settings"].(map[string]any)
		return settings
	},
	"PUT /admin/apps/settings": func(read func(string) map[string]any, _ map[string]string, _ map[string]any) map[string]any {
		settings, _ := read("/admin/apps")["settings"].(map[string]any)
		return settings
	},
	"PATCH /admin/apps/installs/{installId}/status": mcpActionAppInstallNow,
	"PUT /admin/apps/installs/{installId}/grants":   mcpActionAppInstallNow,
	// An organization's choice as its Apps reads it: on by the install's default reads as everyone.
	"PUT /organizations/{organizationId}/apps/{installId}/grant": func(read func(string) map[string]any, values map[string]string, _ map[string]any) map[string]any {
		row := mcpActionListItem(read("/organizations/" + values["organizationId"] + "/apps")["apps"], "installId", values["installId"])
		if grant, chosen := row["grant"].(map[string]any); chosen {
			grant["on"] = row["on"]
			return grant
		} else if row != nil {
			return map[string]any{"on": row["on"], "everyone": row["on"], "userIds": []any{}, "groupIds": []any{}}
		}
		return nil
	},
	"PUT /admin/apps/installs/{installId}/endpoint-public": func(read func(string) map[string]any, values map[string]string, body map[string]any) map[string]any {
		endpoint := mcpActionListItem(read("/admin/apps/installs/" + values["installId"] + "/usage")["endpoints"], "key", body["key"])
		if endpoint == nil {
			return nil
		}
		return map[string]any{"open": endpoint["open"]}
	},
	"PUT /organizations/{organizationId}/guest-mfa": func(read func(string) map[string]any, values map[string]string, body map[string]any) map[string]any {
		workspace := mcpActionListItem(read("/organizations/" + values["organizationId"] + "/guest-mfa")["workspaces"], "id", body["workspaceId"])
		if workspace == nil {
			return nil
		}
		return map[string]any{"required": workspace["required"]}
	},
	// For how long the updates feed and page analytics are kept stands among the organization's settings.
	"POST /organizations/{organizationId}/settings-mutations": func(read func(string) map[string]any, values map[string]string, body map[string]any) map[string]any {
		field, sets := map[any]string{organizationSettingsActionFeedRetention: "feedRetentionDays", organizationSettingsActionAnalyticsRetention: "analyticsRetentionDays"}[body["action"]]
		if !sets {
			return nil
		}
		organization, _ := read("/organizations/" + values["organizationId"] + "/settings-snapshot")["organization"].(map[string]any)
		if days, kept := organization[field].(float64); kept {
			return map[string]any{"value": strconv.Itoa(int(days))}
		}
		return nil
	},
	// An organization's limit stands in the list of them.
	"PUT /organizations/{organizationId}/storage-policy": func(read func(string) map[string]any, values map[string]string, _ map[string]any) map[string]any {
		organization := mcpActionListItem(read("/organizations")["organizations"], "id", values["organizationId"])
		if organization == nil {
			return nil
		}
		return map[string]any{"storageLimitBytes": organization["storageLimitBytes"]}
	},
	"PUT /admin/backups/schedule": func(read func(string) map[string]any, _ map[string]string, _ map[string]any) map[string]any {
		schedule, _ := read("/admin/backups/schedule")["schedule"].(map[string]any)
		return schedule
	},
	"PUT /admin/sso/connections/{connectionId}/saml": func(read func(string) map[string]any, values map[string]string, _ map[string]any) map[string]any {
		connection := mcpActionListItem(read("/admin/sso")["connections"], "id", values["connectionId"])
		if connection == nil {
			return nil
		}
		provider, _ := connection["provider"].(map[string]any)
		return provider
	},
	"PUT /admin/sso/connections/{connectionId}/oidc": func(read func(string) map[string]any, values map[string]string, _ map[string]any) map[string]any {
		connection := mcpActionListItem(read("/admin/sso")["connections"], "id", values["connectionId"])
		if connection == nil {
			return nil
		}
		provider, _ := connection["oidc"].(map[string]any)
		return provider
	},
	"PUT /admin/sso/connections/{connectionId}/scim": func(read func(string) map[string]any, values map[string]string, _ map[string]any) map[string]any {
		connection := mcpActionListItem(read("/admin/sso")["connections"], "id", values["connectionId"])
		if connection == nil {
			return nil
		}
		scim, _ := connection["scim"].(map[string]any)
		return scim
	},
	"PUT /admin/sso/connections/{connectionId}/groups-claim": func(read func(string) map[string]any, values map[string]string, _ map[string]any) map[string]any {
		connection := mcpActionListItem(read("/admin/sso")["connections"], "id", values["connectionId"])
		if connection == nil {
			return nil
		}
		claim, _ := connection["groupsClaim"].(map[string]any)
		return claim
	},
}

// mcpActionNow is what the change's own fields hold now, or nothing when it
// can't be read; current reads a path as the asking token does.
func mcpActionNow(current func(path string) map[string]any, operation, path string, pathValues [][2]string, body map[string]any) map[string]any {
	method, _, _ := strings.Cut(operation, " ")
	read, found := mcpActionCurrentReads[operation]
	if current == nil || !found && method != "PUT" && method != "PATCH" {
		return nil
	}
	if !found {
		return current(path)
	}
	values := map[string]string{}
	for _, value := range pathValues {
		values[value[0]] = value[1]
	}
	return read(current, values, body)
}

// mcpActionAppTenancyNow is an organization's app safeguards — the oversight
// and strict connecting — in the apps' list.
func mcpActionAppTenancyNow(read func(string) map[string]any, _ map[string]string, body map[string]any) map[string]any {
	return mcpActionListItem(read("/admin/apps")["tenancies"], "key", body["tenancyKey"])
}

// mcpActionAppInstallNow is an installed app as the apps' list has it: its
// running and its people.
func mcpActionAppInstallNow(read func(string) map[string]any, values map[string]string, _ map[string]any) map[string]any {
	return mcpActionListItem(read("/admin/apps")["installs"], "installId", values["installId"])
}

// mcpActionListItem is the object of a list whose field is the value.
func mcpActionListItem(list any, field string, value any) map[string]any {
	items, _ := list.([]any)
	for _, item := range items {
		if object, isObject := item.(map[string]any); isObject && value != nil && object[field] == value {
			return object
		}
	}
	return nil
}

// mcpActionTaken is what such a request changes that its body doesn't name.
type mcpActionTaken struct{ Field, Before, After string }

// change is it as the question's own changes are (describeMCPAction).
func (taken mcpActionTaken) change() mcpActionChange {
	change := mcpActionChange{Field: meant.Plain(taken.Field), Named: true, After: meant.PlainWords(taken.After)}
	if taken.Before != "" {
		before := meant.PlainWords(taken.Before)
		change.Before = &before
	}
	return change
}

// mcpActionTakenAway are what a request loosening the person's own sign-in
// or deleting their account takes away that its body doesn't name, as it is
// now → after it: their 2-step verification, the recovery codes they saved,
// their sign-in emails, and the workspaces their account's deletion deletes
// and leaves (user_key_account_routes.go).
var mcpActionTakenAway = map[string]func(read func(string) map[string]any, body map[string]any, language string) []mcpActionTaken{
	"DELETE /account/mfa/totp": func(read func(string) map[string]any, _ map[string]any, language string) []mcpActionTaken {
		change := mcpActionTaken{Field: mcpWordsTwoStep.in(language), After: mcpWordsOff.in(language)}
		if factors, known := read("/account/mfa")["factors"].([]any); known {
			change.Before = mcpWordsOff.in(language)
			for _, factor := range factors {
				if found, _ := factor.(map[string]any); found["type"] == "totp" && found["verified"] == true {
					change.Before = mcpWordsOn.in(language)
				}
			}
		}
		return []mcpActionTaken{change}
	},
	"POST /account/mfa/recovery-codes": func(read func(string) map[string]any, _ map[string]any, language string) []mcpActionTaken {
		change := mcpActionTaken{Field: mcpWordsRecoveryCodes.in(language), After: mcpWordsNewRecoveryCodes.in(language)}
		if remaining, known := read("/account/mfa")["recoveryCodesRemaining"].(float64); known {
			change.Before = fmt.Sprintf(mcpWordsCount.in(language), int(remaining))
		}
		return []mcpActionTaken{change}
	},
	"DELETE /account/emails": func(read func(string) map[string]any, body map[string]any, language string) []mcpActionTaken {
		email, _ := body["email"].(string)
		return mcpActionOneFewer(read("/account/emails")["emails"], "email", strings.ToLower(strings.TrimSpace(email)), mcpWordsSignInEmails, language)
	},
	"POST /account/deletion": func(read func(string) map[string]any, _ map[string]any, language string) []mcpActionTaken {
		preview := read("/account/deletion")
		if preview == nil {
			return nil
		}
		return []mcpActionTaken{
			{Field: mcpWordsDeletedWorkspaces.in(language), After: mcpActionWorkspaceList(preview["deletedWorkspaces"], preview["deletedWorkspaceCount"], true, language)},
			{Field: mcpWordsLeftWorkspaces.in(language), After: mcpActionWorkspaceList(preview["leftWorkspaces"], preview["leftWorkspaceCount"], false, language)},
		}
	},
}

// mcpActionRefusedFirst refuse, before the person is asked, a request its
// handler can't carry out as things stand, for the reason their own screen
// gives, read as the asking token reads it: an account deletion the only
// administrator, a legal hold or an organization others' workspaces are in
// keeps from going ahead (account_deletion.go). Their yes couldn't make it
// happen, so they aren't asked (2026-11-13: the only administrator's agent
// asked them, and the deletion was refused after their yes).
var mcpActionRefusedFirst = map[string]func(read func(string) map[string]any) (status int, code, message string){
	"POST /account/deletion": func(read func(string) map[string]any) (int, string, string) {
		preview := read("/account/deletion")
		blocker, _ := preview["blocker"].(string)
		// What a service that keeps it says, as the preview gives it.
		var keeping *accountDeletionKeeping
		if raw, err := json.Marshal(preview["keeping"]); err == nil {
			_ = json.Unmarshal(raw, &keeping)
		}
		return accountDeletionRefusal(blocker, keeping)
	},
}

// mcpActionWorkspaceListNamed is how many workspaces a list names before it counts the rest.
const mcpActionWorkspaceListNamed = 5

// mcpActionWorkspaceList names the workspaces a list holds, with their
// members where they go with it, and counts those past the first few.
func mcpActionWorkspaceList(list any, total any, members bool, language string) string {
	items, _ := list.([]any)
	count, known := total.(float64)
	if !known {
		count = float64(len(items))
	}
	if count == 0 {
		return meant.Nothing.In(language)
	}
	names := []string{}
	for _, item := range items {
		workspace, _ := item.(map[string]any)
		if workspace == nil || len(names) == mcpActionWorkspaceListNamed {
			break
		}
		name, _ := workspace["name"].(string)
		if name = strings.TrimSpace(name); name == "" {
			name = mcpWordsUntitled.in(language)
		}
		if memberCount, _ := workspace["memberCount"].(float64); members && memberCount > 1 {
			name = fmt.Sprintf(mcpWordsMembers.in(language), name, int(memberCount))
		}
		names = append(names, name)
	}
	said := strings.Join(names, ", ")
	if rest := int(count) - len(names); rest > 0 {
		said = strings.TrimSpace(said + " " + fmt.Sprintf(mcpWordsMore.in(language), rest))
	}
	return said
}

// mcpActionOneFewer is a list one of whose items a request takes away, by
// how many it holds now and after; nothing where the item isn't in it.
func mcpActionOneFewer(list any, field string, value any, words mcpWords, language string) []mcpActionTaken {
	items, _ := list.([]any)
	if mcpActionListItem(list, field, value) == nil {
		return nil
	}
	return []mcpActionTaken{{Field: words.in(language), Before: fmt.Sprintf(mcpWordsCount.in(language), len(items)),
		After: fmt.Sprintf(mcpWordsCount.in(language), len(items)-1)}}
}
