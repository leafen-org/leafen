package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/meant"
)

// What an agent's action waiting for its person reads as — the question
// their agent's program shows, or the agent puts to them in the conversation
// (person_ask.go) — in their words (mcp_action_approval_names.go): what it
// does, what it does it to by name, each value it sets beside what it is now
// where the same path reads it — only those it changes, the rest counted
// (an object's fields one by one, a secret hidden: mcp_action_body_fields.go)
// — and whether it can't be undone. A name is
// told only of what the person reaches themselves (a server's
// administrator, on its administration, everything); anything else stays in
// the request as sent, which follows the words (2026-11-13: a request line
// and JSON alone told the person nothing of what they allowed).

type mcpActionWords struct {
	Action meant.Line
	Final  bool
	// Targets are the names of what it is done to, the outermost first.
	Targets []meant.Value
	// Database says it changes the sharing of one database of the page, not
	// the page's (mcpActionSharedDatabase).
	Database bool
	Changes  []mcpActionChange
	// How many fields the request sends as they already are: not listed, so
	// the question shows only what changes (2026-11-13).
	Unchanged int
}

// mcpActionChange is a field the action sets, by the name it is sent by
// (Key) and by its own where it has one (Named); Sent is its value as sent.
type mcpActionChange struct {
	Key    string
	Named  bool
	Sent   any
	Field  meant.Line
	Before *meant.Value
	After  meant.Value
}

// Routes whose effect stays once done, beside deleting for good: a session
// ended, a token, an internal connection, a group, an app's secret or the
// credentials given it deleted, the server's data replaced or sent away, an account's cleanup
// finished or the person's own account deleted, a workspace moved out, a
// private page opened to its workspace's owner, a password reset or taken
// away, 2-step verification turned off or its recovery codes made again, a
// way backups are protected taken away, a key, connection, webhook or guest
// link ended or made again.
// Sharing, permissions, members and settings (a public page closed, which opens
// again at its address) are set back as they were set: the words don't call them final.
var mcpActionsFinal = map[string]bool{
	"POST /admin/accounts/{accountId}/sessions/revoke": true, "POST /admin/accounts/{accountId}/sessions/{sessionId}/revoke": true,
	"DELETE /admin/accounts/{accountId}/two-step":             true,
	"PUT /admin/accounts/{accountId}/owner":                   true,
	"POST /admin/accounts/{accountId}/cleanup/{jobId}/commit": true, "POST /admin/backups/replica/restore": true,
	"PUT /admin/backups/standby/join": true, "POST /admin/backups/standby/takeover": true, "POST /admin/server-move/out": true,
	"POST /workspaces/{workspaceId}/content/pages/{pageId}/take-over": true, "POST /workspaces/{workspaceId}/move-out": true,
	"POST /admin/sso/managed-users/logout": true, "POST /admin/sso/managed-users/{userId}/logout": true,
	"POST /account/deletion":                              true,
	"DELETE /admin/apps/installs/{installId}/credentials": true, "DELETE /admin/apps/installs/{installId}/secrets/{name}": true,
	"POST /workspaces/{workspaceId}/personal-access-tokens/{tokenId}/revoke": true, "POST /organizations/{organizationId}/notion-admin-tokens/{tokenId}/revoke": true,
	"DELETE /workspaces/{workspaceId}/groups/{groupId}": true, "DELETE /workspaces/{workspaceId}/internal-connections/{connectionId}": true,
	"PUT /admin/accounts/{accountId}/password": true, "DELETE /account/password": true, "DELETE /account/app-passwords/{passwordId}": true,
	"DELETE /mcp/connections/{id}": true, "POST /mcp/connections/{id}/token": true, "DELETE /mcp-services/{serviceId}": true,
	"POST /admin/apps/installs/{installId}/guests/links/{linkId}/revoke": true, "POST /admin/apps/installs/{installId}/hooks/{hook}/secret": true,
	"DELETE /admin/apps/installs/{installId}/hooks/{hook}/orgs/{organizationId}": true, "DELETE /apps/{appId}": true,
	"POST /workspaces/{workspaceId}/connections/{grantId}/disconnect": true, "DELETE /admin/sso/connections/{connectionId}/scim/tokens/{tokenId}": true,
	"POST /workspaces/{workspaceId}/internal-connections/{connectionId}/token": true, "DELETE /workspaces/{workspaceId}/apps/{appId}": true,
	"DELETE /workspaces/{workspaceId}/webhooks/{webhookId}": true, "DELETE /workspaces/{workspaceId}/internal-connections/{connectionId}/webhooks/{webhookId}": true,
	"DELETE /workspaces/{workspaceId}/internal-connections/{connectionId}/signing-keys/{keyId}": true,
	"DELETE /admin/backups/protection/{way}":                                                    true, "POST /admin/server-move/in": true, "DELETE /account/mfa/totp": true, "POST /account/mfa/recovery-codes": true,
	"POST /admin/sso/managed-users/password-reset": true, "POST /admin/sso/managed-users/{userId}/password-reset": true,
	"DELETE /admin/sso/connections/{connectionId}": true, "DELETE /admin/sso/company-groups/{groupId}": true,
}

// mcpActionFinalBodyActions are the body actions of a route that can't be
// undone: an organization's group deleted.
var mcpActionFinalBodyActions = map[string][]string{
	"POST /organizations/{organizationId}/settings-mutations": {"group_delete"},
}

var mcpActionFamilyNames = map[string]mcpWords{
	"delete": {"영구 삭제", "Delete for good"}, "sharing": {"공유·공개·권한 바꾸기", "Change sharing, publishing or permissions"},
	"members": {"멤버·게스트 바꾸기", "Change members or guests"}, "account": {"계정·백업 관리", "Manage accounts or backups"},
	"organization": {"조직 관리", "Manage the organization"},
}

// Fields a body carries for the request itself, not for what it changes.
var mcpActionQuietFields = map[string]bool{"action": true, "expectedRevision": true, "requestId": true, "revision": true,
	"baseRevision": true, "version": true, "expectedPolicyVersion": true, "policyVersion": true, "baseCursor": true, "mutationId": true,
	"expectedAuthorityRevision": true, "basePermissionCursor": true}

const mcpActionChangesMax = 12

// mcpActionBodyAction is the action a body picks, or "".
func mcpActionBodyAction(body []byte) string {
	action, _ := userKeyBodyAction(body)
	return action
}

// mcpActionFinal says the action can't be undone once done.
func mcpActionFinal(operation string, body []byte) bool {
	if mcpActionFamily(operation) == "delete" || mcpActionsFinal[operation] {
		return true
	}
	actions, picks := mcpActionFinalBodyActions[operation]
	return picks && slices.Contains(actions, mcpActionBodyAction(body))
}

// mcpActionRequestParts splits a kept request ("METHOD /path?query" and its
// body on the lines after) into its path and body.
func mcpActionRequestParts(preview string) (string, []byte) {
	line, body, _ := strings.Cut(preview, "\n")
	_, target, _ := strings.Cut(line, " ")
	path, _, _ := strings.Cut(target, "?")
	return path, []byte(body)
}

// describeMCPAction words a request waiting for the person in the
// language; current, when there is one, reads a path as the asking token
// does, for what a change replaces (mcp_action_current_values.go).
func describeMCPAction(app core.App, current func(path string) map[string]any, authority mcpAuthority, operation, preview, language string) mcpActionWords {
	personID := authority.owner()
	path, body := mcpActionRequestParts(preview)
	words := mcpActionWords{Action: mcpActionCalled(operation, body, language), Final: mcpActionFinal(operation, body)}
	namer := newMCPActionNamer(app, personID, operation, language)
	namer.connectionID = authority.ConnectionID
	values := mcpActionPathValues(operation, path)
	if databaseID := mcpActionSharedDatabase(operation, preview); databaseID != "" {
		values, words.Database = append(values, [2]string{"sharedDatabaseId", databaseID}), true
		if mcpActionBodyAction(body) == publicMutationActionGrantPermission {
			words.Action = meant.PagesSharesDatabase
		}
	}
	// Done to the person themself, the action is what that does.
	if self, named := mcpActionSelfNames[operation]; named && slices.Contains(values, [2]string{"userId", personID}) {
		words.Action = self.line(language)
	}
	words.Targets, words.Changes = namer.targets(values), mcpAccessRequestGives(namer, body, values)
	fields := map[string]any{}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	if decoder.Decode(&fields) != nil {
		return words
	}
	if takenAway, found := mcpActionTakenAway[operation]; found && current != nil {
		for _, taken := range takenAway(current, fields, language) {
			words.Changes = append(words.Changes, taken.change())
		}
	}
	now := mcpActionFlatten("", mcpActionNow(current, operation, path, values, fields), map[string]any{})
	for _, field := range mcpActionBodyFields(body) {
		key := field.Key
		if mcpActionQuietFields[key] {
			continue
		}
		if name, found := namer.bodyTarget(key, field.Value, values); found {
			words.Targets = append(words.Targets, meant.Name(name))
			continue
		}
		if mcpActionAsksNothing(key, field.Value) {
			words.Unchanged++
			continue
		}
		named := key
		if alias, found := mcpActionFieldAliases[operation][key]; found {
			named = alias
		}
		change := mcpActionChange{Key: key, Named: true, Sent: field.Value, After: namer.value(named, field.Value, fields, values, language)}
		if line, found := mcpActionFieldLines[named]; found {
			change.Field = line
		} else if label, found := mcpActionFieldNames[named]; found {
			change.Field = label.line(language)
		} else {
			change.Field, change.Named = meant.Plain(key), false
		}
		if mcpActionSecret(key) {
			change.After = meant.Said(meant.Hidden)
		} else if before, found := now[key]; found {
			was := namer.value(named, before, now, values, language)
			if was.In(language) == change.After.In(language) {
				words.Unchanged++
				continue
			}
			change.Before = &was
		}
		if words.Changes = append(words.Changes, change); len(words.Changes) == mcpActionChangesMax {
			break
		}
	}
	words.Changes = withWhatComesToBe(operation, body, words.Changes)
	return words
}

// mcpActionNamer names what the person reaches, once each.
type mcpActionNamer struct {
	app                 core.App
	personID            string
	language, operation string
	admin               bool
	names               map[string]string
	// The key that asks, by which what it was given in an ID's place reads.
	connectionID string
}

// Its reads only word an approval and fail closed: a read that failed leaves
// the id unnamed, as one the person doesn't reach — it names nothing more.
func newMCPActionNamer(app core.App, personID, operation, language string) *mcpActionNamer {
	namer := &mcpActionNamer{app: app, personID: personID, language: language, operation: operation, names: map[string]string{}}
	if _, path, _ := strings.Cut(operation, " "); strings.HasPrefix(path, "/admin/") {
		namer.admin, _ = isAdministrator(app, personID) // dropped read: fails closed, as the namer's reads do
	}
	return namer
}

func (namer *mcpActionNamer) remembered(kind, id string, name func() (string, bool)) (string, bool) {
	key := kind + "\x00" + id
	if said, found := namer.names[key]; found {
		return said, said != ""
	}
	said, found := name()
	if !found {
		said = ""
	}
	namer.names[key] = said
	return said, said != ""
}

// mcpActionPathNamed are the path values a question names what they are of,
// beside those people hold (mcp_action_held_names.go).
var mcpActionPathNamed = map[string]bool{"workspaceId": true, "pageId": true, "rowId": true, "dataSourceId": true, "blockId": true, "propertyId": true,
	"userId": true, "accountId": true, "organizationId": true, "invitationId": true, "fileId": true, "legalHoldId": true, "installId": true, "service": true}

// named is the name of what a path value or a body field names, when the
// person reaches it.
func (namer *mcpActionNamer) named(field, id string, values [][2]string) (string, bool) {
	app, person := namer.app, namer.personID
	id = strings.TrimSpace(id)
	if held := mcpHeldNames[field]; held != nil && id != "" {
		return namer.remembered(field, id, func() (string, bool) { return held(namer, id, values) })
	}
	if id == "" || len(id) > 64 {
		return "", false
	}
	switch field {
	case "service":
		return namer.serviceKnown(id)
	case "serviceWorkspaceId", "newOwnerId":
		return namer.remembered(field, id, func() (string, bool) { return namer.serviceNamed(field, id, values) })
	case "workspaceId", "workspaceIds":
		return namer.remembered("workspace", id, func() (string, bool) {
			if role, _ := workspaceRoleOf(app, person, id); role == "" && !namer.admin { // dropped read: fails closed
				return "", false
			}
			return namer.column(`SELECT [[name]] FROM {{leafen_workspaces}} WHERE [[id]] = {:id}`, id)
		})
	case "pageId", "pageIds", "navigationPageIds":
		return namer.remembered("page", id, func() (string, bool) {
			page, err := app.FindRecordById(pagesCollection, id)
			// dropped read: names in the approval's words only; unread, the id goes unnamed
			if err != nil || !namer.admin && !namer.opens(id) {
				return "", false
			}
			// One without a title as fetch calls it, in the person's language (mcp_untitled_names.go).
			title := closedMentionsInTitle(pageTitleAsRead(app, namer.personID, page), namer.language)
			return mcpNamedOrCalled(title, func() string {
				return mcpUntitledPageNameIn(app, readerCloser(app, namer.personID), namer.language, page)
			}), true
		})
	case "rowId":
		return namer.remembered("row", id, func() (string, bool) {
			pageID, found := namer.column(`SELECT [[source]].[[page_id]] FROM {{leafen_database_rows}} [[row]]
				JOIN {{leafen_data_sources}} [[source]] ON [[source]].[[id]] = [[row]].[[data_source_id]] WHERE [[row]].[[id]] = {:id}`, id)
			if !found || !namer.opens(pageID) {
				return "", false
			}
			return mcpNamedOrCalled(closedMentionsInTitle(rowTitleAsRead(app, namer.personID, id, databaseRowPageTitle(app, id)), namer.language), func() string {
				row, _ := app.FindRecordById(pagesCollection, id) // dropped read: unread, it is called untitled
				return mcpUntitledPageNameIn(app, readerCloser(app, namer.personID), namer.language, row)
			}), true
		})
	case "dataSourceId", "blockId":
		return namer.remembered("database", id, func() (string, bool) {
			pageID, found := namer.column(`SELECT [[page_id]] FROM {{leafen_data_sources}} WHERE [[id]] = {:id}`, id)
			if !found || !namer.opens(pageID) {
				return "", false
			}
			title, _ := namer.column(`SELECT [[title]] FROM {{leafen_data_sources}} WHERE [[id]] = {:id}`, id)
			named := newListedNames()
			named.source(id, &title)
			named.asRead(app, namer.personID)
			title = closedMentionsInTitle(title, namer.language)
			return mcpNamedOrCalled(title, func() string {
				location, _ := loadMCPDataSourceLocationToRead(app, id) // dropped read: unread, it is called untitled
				return mcpUntitledDataSourceNameIn(app, namer.language, location)
			}), true
		})
	case "propertyId":
		// A page rule's built-in property, of no database's own.
		if id == databasePageRuleCreator {
			return mcpWordsCreatedBy.in(namer.language), true
		}
		return namer.remembered("property", id, func() (string, bool) {
			sourceID, found := namer.column(`SELECT [[data_source_id]] FROM {{leafen_database_properties}} WHERE [[id]] = {:id}`, id)
			if !found {
				return "", false
			}
			if _, reaches := namer.named("dataSourceId", sourceID, values); !reaches {
				return "", false
			}
			return namer.column(`SELECT [[name]] FROM {{leafen_database_properties}} WHERE [[id]] = {:id}`, id)
		})
	case "userId", "userIds", "accountId", "principalId":
		return namer.remembered("person", id, func() (string, bool) {
			shared := 0
			// dropped read: fails closed, as the namer's reads do.
			_, _ = queryRow(app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_workspace_memberships}} [[them]]
				JOIN {{leafen_workspace_memberships}} [[me]] ON [[me]].[[workspace_id]] = [[them]].[[workspace_id]]
				WHERE [[them]].[[user_id]] = {:id} AND [[me]].[[user_id]] = {:person}`).
				Bind(dbx.Params{"id": id, "person": person}), &shared)
			if shared == 0 && !namer.admin && !namer.sharesOrganization(id) && !namer.addsMember(values) {
				// Someone of the server a page is shared with, as the person finds
				// them; an installed app's call to share with one is refused unasked.
				if field == "principalId" {
					said := serverPersonNamed(context.Background(), person, id)
					return said, said != ""
				}
				return "", false
			}
			var name, email string
			// dropped read: names in the approval's words only; unread, the person goes unnamed
			if err := app.DB().NewQuery(`SELECT [[name]], [[email]] FROM {{users}} WHERE [[id]] = {:id}`).
				Bind(dbx.Params{"id": id}).Row(&name, &email); err != nil {
				return "", false
			}
			return firstNonempty(strings.TrimSpace(name), email), true
		})
	case "groupId":
		return namer.remembered("group", id, func() (string, bool) {
			name := ""
			// dropped read: fails closed, as the namer's reads do.
			_ = app.DB().NewQuery(`SELECT COALESCE((SELECT ` + workspaceGroupNameSQL("[[place]].[[id]]", "{:id}") + ` AS [[called]]
				FROM (SELECT [[workspace_id]] AS [[id]] FROM {{leafen_workspace_memberships}} WHERE [[user_id]] = {:person}
					UNION SELECT [[id]] FROM {{leafen_workspaces}} WHERE [[workspace_owner]] = {:person}) [[place]]
				WHERE [[called]] IS NOT NULL LIMIT 1), '')`).Bind(dbx.Params{"id": id, "person": person}).Row(&name)
			return name, name != ""
		})
	case "ssoConnectionId", "companyGroupId", "domain":
		return namer.signInNamed(field, id)
	case "organizationId":
		return namer.remembered("organization", id, func() (string, bool) {
			if !namer.memberOfOrganization(id) {
				return "", false
			}
			return namer.column(`SELECT [[name]] FROM {{leafen_organizations}} WHERE [[id]] = {:id}`, id)
		})
	case "tenancyKey":
		// Where an app's data and people live apart: an organization, or the
		// workspaces outside any (app_platform_store.go).
		if id == appTenancyServer {
			return mcpWordsOutsideOrganizations.in(namer.language), true
		}
		if organizationID, isOrganization := strings.CutPrefix(id, "org:"); isOrganization {
			return namer.named("organizationId", organizationID, values)
		}
	case "legalHoldId":
		return namer.remembered("legalHold", id, func() (string, bool) {
			organizationID, found := namer.column(`SELECT [[organization_id]] FROM {{leafen_organization_legal_holds}} WHERE [[id]] = {:id}`, id)
			if !found || !namer.memberOfOrganization(organizationID) {
				return "", false
			}
			return namer.column(`SELECT [[name]] FROM {{leafen_organization_legal_holds}} WHERE [[id]] = {:id}`, id)
		})
	case "invitationId":
		return namer.remembered("invitation", id, func() (string, bool) {
			workspaceID, found := namer.column(`SELECT [[workspace_id]] FROM {{leafen_workspace_invitations}} WHERE [[id]] = {:id}`, id)
			if !found {
				return "", false
			}
			if role, _ := workspaceRoleOf(app, person, workspaceID); role == "" { // dropped read: fails closed
				return "", false
			}
			return namer.column(`SELECT [[email]] FROM {{leafen_workspace_invitations}} WHERE [[id]] = {:id}`, id)
		})
	case "installId":
		// An app installed on the server, by its address name, for its administrator or user.
		if !namer.admin && !appUsedBy(namer.app, namer.personID, id) {
			return "", false
		}
		return namer.remembered("app", id, func() (string, bool) {
			return namer.column(`SELECT [[slug]] FROM {{leafen_app_installs}} WHERE [[id]] = {:id}`, id)
		})
	case "fileId":
		if !namer.admin {
			return "", false
		}
		return namer.remembered("file", id, func() (string, bool) {
			return namer.column(`SELECT [[original_name]] FROM {{leafen_files}} WHERE [[id]] = {:id}`, id)
		})
	}
	return "", false
}

func (namer *mcpActionNamer) column(query, id string) (string, bool) {
	value := ""
	// dropped read: names in the approval's words only; unread, the id goes unnamed
	if err := namer.app.DB().NewQuery(query).Bind(dbx.Params{"id": id}).Row(&value); err != nil {
		return "", false
	}
	return strings.TrimSpace(value), true
}

// opens says the person reads the page.
func (namer *mcpActionNamer) opens(pageID string) bool {
	_, err := authorizePageAccessRole(namer.app, namer.personID, pageID, pageAccessRoleView)
	// dropped read: names in the approval's words only; unread, the page is taken as one the person can't open
	return err == nil
}

func (namer *mcpActionNamer) memberOfOrganization(organizationID string) bool {
	count := 0
	// dropped read: fails closed, as the namer's reads do.
	_, _ = queryRow(namer.app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_organization_memberships}} WHERE [[organization]] = {:organization}
		AND [[user]] = {:person}`).Bind(dbx.Params{"organization": organizationID, "person": namer.personID}), &count)
	return count > 0 || namer.admin
}

func (namer *mcpActionNamer) sharesOrganization(userID string) bool {
	count := 0
	// dropped read: fails closed, as the namer's reads do.
	_, _ = queryRow(namer.app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_organization_memberships}} [[them]]
		JOIN {{leafen_organization_memberships}} [[me]] ON [[me]].[[organization]] = [[them]].[[organization]]
		WHERE [[them]].[[user]] = {:id} AND [[me]].[[user]] = {:person}`).Bind(dbx.Params{"id": userID, "person": namer.personID}), &count)
	return count > 0
}

// value words one value a body sets, or the route reads now: a word for
// what the field takes, the name of what an ID names, or the value as sent.
func (namer *mcpActionNamer) value(field string, value any, fields map[string]any, values [][2]string, language string) meant.Value {
	switch typed := value.(type) {
	case nil:
		return meant.Said(meant.Nothing)
	case bool:
		if typed {
			return meant.Said(meant.Yes)
		}
		return meant.Said(meant.No)
	case json.Number:
		return meant.Name(typed.String())
	case string:
		if strings.TrimSpace(typed) == "" {
			return meant.Said(meant.Nothing)
		}
		if line, found := mcpActionValueLines[field][typed]; found {
			return meant.Said(line)
		}
		if words, found := mcpActionValueNames[field][typed]; found {
			return meant.Said(words.line(language))
		}
		// A backup by when it was made, on the person's clock.
		if at, named := scheduledBackupSnapshotAt(typed); field == "snapshot" && named {
			return meant.Name(personClockText(at, personLocation(namer.app, namer.personID)))
		}
		lookup := field
		if alias, found := mcpActionIDFields[field]; found {
			lookup = alias
		}
		if field == "principalId" {
			// A share's principal is named as its kind says; an email or a
			// connection reads as sent.
			kind, _ := fields["principalType"].(string)
			lookup = map[string]string{"": field, publicMutationPrincipalUser: field, publicMutationPrincipalGroup: "groupId",
				publicMutationPrincipalWorkspace: "workspaceId"}[kind]
		}
		if name, found := namer.named(lookup, typed, values); found {
			return meant.Name(name)
		}
		return meant.Name(typed)
	case []any:
		if len(typed) == 0 {
			return meant.Said(meant.Nothing)
		}
		said := []meant.Value{}
		for _, item := range typed {
			if _, object := item.(map[string]any); object {
				return meant.PlainWords(fmt.Sprintf(mcpWordsCount.in(language), len(typed)))
			}
			if len(said) == 5 {
				return meant.Said(meant.AndMore(len(typed)-len(said), meant.List(said)))
			}
			said = append(said, namer.value(field, item, fields, values, language))
		}
		return meant.List(said)
	}
	encoded, _ := json.Marshal(value)
	return meant.Name(string(encoded))
}
