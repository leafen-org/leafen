package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/directions"
	"leafen.org/leafen/internal/meant"
)

// What an agent's action waiting for its person reads as — the question
// their agent's program shows, or the agent puts to them in the conversation
// (person_ask.go) — in their words (mcp_action_approval_names.go): what it
// does, what it does it to by name, each value it sets beside what it is now
// where the same path reads it — only those it changes, the rest counted
// (an object's fields one by one, a secret hidden: mcp_action_body_fields.go)
// — and whether it can't be undone, by what it does or as things are now (a
// period made shorter: mcp_action_shorter_period.go). A name is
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
	// Said are the lines of a list or a text it changes, told by what changes
	// in it (mcpActionChanged); none where Before and After say it.
	Said []meant.Line
}

// Routes whose effect stays once done, beside deleting for good: a session
// ended, a token, an internal connection, a group, an app's secret or the
// credentials given it deleted, the server's data replaced or sent away, an account
// deleted, the person's own too, a workspace moved out, a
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
	"POST /admin/accounts/{accountId}/cleanup":                true,
	"POST /admin/accounts/{accountId}/cleanup/{jobId}/commit": true, "POST /admin/backups/replica/restore": true,
	"PUT /admin/backups/standby/join": true, "POST /admin/backups/standby/takeover": true, "POST /admin/backups/replication/apart": true,
	"POST /admin/server-move/out":                                     true,
	"POST /workspaces/{workspaceId}/content/pages/{pageId}/take-over": true, "POST /workspaces/{workspaceId}/move-out": true,
	"POST /admin/sso/managed-users/logout": true, "POST /admin/sso/managed-users/{userId}/logout": true,
	"POST /account/deletion":                              true,
	"DELETE /admin/apps/installs/{installId}/credentials": true, "DELETE /admin/apps/installs/{installId}/secrets/{name}": true,
	"POST /workspaces/{workspaceId}/personal-access-tokens/{tokenId}/revoke": true, "POST /organizations/{organizationId}/notion-admin-tokens/{tokenId}/revoke": true,
	"DELETE /workspaces/{workspaceId}/groups/{groupId}": true, "DELETE /workspaces/{workspaceId}/internal-connections/{connectionId}": true,
	"PUT /admin/accounts/{accountId}/password": true, "DELETE /account/password": true, "DELETE /account/app-passwords/{passwordId}": true,
	"DELETE /mcp/connections/{id}": true, "DELETE /mcp/connections/current": true, "POST /mcp/connections/{id}/token": true, "DELETE /mcp-services/{serviceId}": true,
	"POST /admin/apps/installs/{installId}/guests/links/{linkId}/revoke": true, "POST /admin/apps/installs/{installId}/hooks/{hook}/secret": true,
	"DELETE /admin/apps/installs/{installId}/hooks/{hook}/orgs/{organizationId}": true, "DELETE /apps/{appId}": true,
	"POST /workspaces/{workspaceId}/connections/{grantId}/disconnect": true, "DELETE /admin/sso/connections/{connectionId}/scim/tokens/{tokenId}": true,
	"POST /workspaces/{workspaceId}/internal-connections/{connectionId}/token": true, "DELETE /workspaces/{workspaceId}/apps/{appId}": true,
	"DELETE /workspaces/{workspaceId}/webhooks/{webhookId}": true, "DELETE /workspaces/{workspaceId}/internal-connections/{connectionId}/webhooks/{webhookId}": true,
	"DELETE /workspaces/{workspaceId}/internal-connections/{connectionId}/signing-keys/{keyId}": true,
	"PUT /admin/backups/protection/password":                                                    true, "PUT /admin/backups/schedule": true,
	"POST /admin/backups/protection/code/keep": true, "DELETE /admin/backups/protection/{way}": true, "POST /admin/server-move/in": true, "DELETE /account/mfa/totp": true, "POST /account/mfa/recovery-codes": true,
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
	"expectedAuthorityRevision": true, "basePermissionCursor": true, "codeReceipt": true}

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
func describeMCPAction(app core.App, current func(path string) map[string]any, authority mcpAuthority, operation, preview string, opened pageOpening,
	language string) mcpActionWords {
	personID := authority.owner()
	path, body := mcpActionRequestParts(preview)
	words := mcpActionWords{Final: mcpActionFinalNow(app, operation, preview)}
	words.Action, _ = mcpRequestCalled(app, personID, operation, preview, opened, language)
	namer := newMCPActionNamer(app, personID, operation, language)
	namer.connectionID = authority.ConnectionID
	values := mcpActionTargetValues(operation, path, authority)
	if databaseID := mcpActionSharedDatabase(operation, preview); databaseID != "" {
		values, words.Database = append(values, [2]string{"sharedDatabaseId", databaseID}), true
	}
	words.Targets, words.Changes = namer.targets(values), append(mcpAccessRequestGives(namer, body, values), mcpAccountHandsOn(namer, values)...)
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
	words = namer.changes(words, current, path, body, fields, values)
	words.Changes = withWhatComesToBe(operation, body, words.Changes)
	return appPeopleWords(namer, operation, body, values, words)
}

// changes adds what each field of the body changes, beside what it holds now
// where that reads, to the words.
func (namer *mcpActionNamer) changes(words mcpActionWords, current func(path string) map[string]any, path string, body []byte, fields map[string]any,
	values [][2]string) mcpActionWords {
	operation, language := namer.operation, namer.language
	now := mcpActionFlatten("", mcpActionNow(current, operation, path, values, fields), map[string]any{})
	for _, field := range mcpActionBodyFields(body) {
		key := field.Key
		if mcpActionQuietFields[key] || shareByLinkSaid[operation][strings.SplitN(key, ".", 2)[0]] {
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
			if !namer.changed(&change, named, before, now, fields, values) {
				words.Unchanged++
				continue
			}
		}
		words.Changes = append(words.Changes, change)
	}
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
			if role, _ := workspaceRoleOf(app, person, id); role == "" && !namer.admin && !namer.overHolds(id, values) { // dropped read: fails closed
				return "", false
			}
			return namer.column(`SELECT [[name]] FROM {{leafen_workspaces}} WHERE [[id]] = {:id}`, id)
		})
	case "pageId", "pageIds", "navigationPageIds":
		return namer.remembered("page", id, func() (string, bool) {
			page, err := app.FindRecordById(pagesCollection, id)
			// dropped read: names in the approval's words only; unread, the id goes unnamed
			if err != nil || !namer.admin && !namer.overHolds(page.GetString("workspace"), values) && !namer.opens(id) {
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
			pageID, found := namer.column(`SELECT `+databaseReadPageSQL("[[source]].[[id]]", "[[source]].[[page_id]]")+` FROM {{leafen_database_rows}} [[row]]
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
			pageID, found := namer.column(`SELECT `+dataSourceReadPageSQL+` FROM {{leafen_data_sources}} WHERE [[id]] = {:id}`, id)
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
			name := ""
			// One without a name goes by their address to a person shown it (readerEmails): the server's
			// administrator, themself, or an owner or full member of a workspace the two are in.
			// dropped read: names in the approval's words only; unread, the person goes unnamed
			if err := app.DB().NewQuery(`SELECT ` + accountNameShownSQL("users", `({:admin} OR [[users]].[[id]] = {:person} OR EXISTS (
				SELECT 1 FROM {{leafen_workspaces}} [[place]]
				WHERE ([[place]].[[workspace_owner]] = {:id} OR EXISTS (SELECT 1 FROM {{leafen_workspace_memberships}} [[them]]
						WHERE [[them]].[[workspace_id]] = [[place]].[[id]] AND [[them]].[[user_id]] = {:id}))
					AND ([[place]].[[workspace_owner]] = {:person} OR EXISTS (SELECT 1 FROM {{leafen_workspace_memberships}} [[me]]
						WHERE [[me]].[[workspace_id]] = [[place]].[[id]] AND [[me]].[[user_id]] = {:person}
							AND NOT `+workspaceRestrictedMemberSQL("[[place]].[[id]]", "{:person}")+`))))`) + ` FROM {{users}} WHERE [[id]] = {:id}`).
				Bind(dbx.Params{"id": id, "person": person, "admin": namer.admin}).Row(&name); err != nil {
				return "", false
			}
			return name, name != ""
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
		// An app installed on the server, by its address name, for its administrator or user, or who chooses its people.
		if !namer.admin && !namer.toldOfApp(id) {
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

// overHolds says the question is about what a legal hold covers, asked only
// once the call was found to be theirs to make, and the workspace is of the
// hold's organization: whoever is over the holds reads its workspaces and
// pages by name in the hold, those they can't open too. What a change takes
// out is let through unchecked where the hold hasn't it, so one of another
// organization's stays the ID it was sent as.
func (namer *mcpActionNamer) overHolds(workspaceID string, values [][2]string) bool {
	if namer.operation != "POST "+LegalHoldScopeChangePath {
		return false
	}
	organizationID, found := namer.column(`SELECT [[organization]] FROM {{leafen_workspaces}} WHERE [[id]] = {:id}`, workspaceID)
	return found && organizationID != "" && organizationID == mcpPathValue(values, "organizationId")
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
		if words, found := mcpActionValueNames[field][strconv.FormatBool(typed)]; found {
			return meant.Said(words.line(language))
		}
		if typed {
			return meant.Said(meant.Yes)
		}
		return meant.Said(meant.No)
	case json.Number:
		if words, found := mcpActionValueNames[field][typed.String()]; found {
			return meant.Said(words.line(language))
		}
		if measured, found := mcpActionMeasured[field]; found {
			if number, err := typed.Int64(); err == nil {
				return meant.PlainWords(measured(number, language))
			}
		}
		return meant.Name(typed.String())
	// As what the route reads now has its numbers.
	case float64:
		if typed == math.Trunc(typed) {
			return namer.value(field, json.Number(strconv.FormatFloat(typed, 'f', -1, 64)), fields, values, language)
		}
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
			// A share's principal is named as its kind says; an email reads as
			// sent.
			kind, _ := fields["principalType"].(string)
			lookup = map[string]string{"": field, publicMutationPrincipalUser: field, publicMutationPrincipalGroup: "groupId",
				publicMutationPrincipalWorkspace: "workspaceId", publicMutationPrincipalIntegration: "pageConnectionId"}[kind]
		}
		if name, found := namer.named(lookup, typed, values); found {
			return meant.Name(name)
		}
		return meantAsSent(typed)
	case []any:
		if len(typed) == 0 {
			return meant.Said(meant.Nothing)
		}
		said := []meant.Value{}
		for _, item := range typed {
			if _, object := item.(map[string]any); object {
				count := fmt.Sprintf(mcpWordsCount.in(language), len(typed))
				// Whom they are for, where they say.
				encoded, _ := json.Marshal(typed)
				if places := directions.Written(string(encoded)); len(places) > 0 {
					count += " (" + strings.Join(places, ", ") + ")"
				}
				return meant.PlainWords(count)
			}
			said = append(said, namer.value(field, item, fields, values, language))
		}
		return meant.List(said)
	}
	encoded, _ := json.Marshal(value)
	return meantAsSent(string(encoded))
}

// meantAsSent is a value as it was sent, a long one's beginning with every
// place it leads to (saidButPlaces).
func meantAsSent(text string) meant.Value { return meant.Whole(saidButPlaces(text, mcpSentMost)) }

// mcpSentMost is how much of a value sent a question says, in letters.
const mcpSentMost = 120
