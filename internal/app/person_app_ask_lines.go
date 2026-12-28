package app

import (
	"cmp"
	"encoding/json"
	"slices"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/meant"
)

// What an installed app's person is asked of the pages is said on a screen
// of Leafen's, in every language the screens speak: so what such an app may
// ask for is named here by its meaning (internal/meant) — the action, the
// fields it sets and the values they take — and an agent's question says the
// same lines as sentences (mcp_action_approval_words.go). What only an
// agent's person is asked, in their conversation, has its words in
// mcp_action_approval_names.go. A development server stops where a route an
// app may ask for has no meaning here (checkAskedActionNames).

var mcpActionLines = map[string]meant.Line{
	"POST /database-rows/{rowId}/page/delete-permanently":                      meant.PagesDeletesPage,
	"POST /database-rows/{rowId}/page/permissions":                             meant.PagesChangesPageShares,
	"POST /pages/{pageId}/database-properties/{propertyId}/delete-permanently": meant.PagesDeletesProperty,
	"POST /pages/{pageId}/permanent-delete":                                    meant.PagesDeletesPage,
	"POST /pages/{pageId}/public-mutations":                                    meant.PagesChangesSharing,
	// Asked only where a move opens the page to more people (agent_page_opening.go).
	"PATCH /pages/{id}/metadata":                            meant.PagesMovesPage,
	"POST /database-rows/{rowId}/page/move":                 meant.PagesMovesItem,
	"POST /pages/{sourcePageId}/blocks/{blockId}/move":      meant.PagesMovesBlocks,
	"POST /pages/{pageId}/data-sources/{dataSourceId}/move": meant.PagesMovesDatabase,
	"POST /workspaces/{workspaceId}/page-guest-links":       meant.PagesMakesGuestLink,
	"POST /pages/{pageId}/share-inheritance":                meant.PagesChangesInheritedShares,
	"POST /pages/{pageId}/leave":                            meant.PagesLeavesPage,
	// What opens something to more people with no question to an agent's
	// person, and one to an installed app's (opensToMore).
	"POST /pages/{pageId}/guest-requests":                                meant.PagesAsksForGuest,
	"POST /pages/{pageId}/teamspace-conversion":                          meant.PagesMakesTeamspaceOfPage,
	"POST /pages/{pageId}/workspace-move":                                meant.PagesMovesToWorkspace,
	"POST /workspaces/{workspaceId}/membership-requests":                 meant.PagesAsksForMember,
	"PUT /workspaces/{workspaceId}/teamspaces/{teamspaceId}/invite-link": meant.PagesChangesTeamspaceLink,
	"POST /workspaces/{workspaceId}/teamspace-mutations":                 meant.PagesChangesTeamspace,
	"POST /pages/{pageId}/page-rules":                                    meant.PagesChangesPageRules,
	"POST /workspaces/{workspaceId}/file-cleanup":                        meant.PagesCleansUpFiles,
	"POST /workspaces/{workspaceId}/trash/empty":                         meant.PagesEmptiesTrash,
	"POST /workspaces/{workspaceId}/deleted-pages/{pageId}/purge":        meant.PagesDeletesDeletedPage,
}

// mcpActionBodyLines are the actions such a route's body picks with its
// "action" field, by route.
var mcpActionBodyLines = map[string]map[string]meant.Line{
	"POST /pages/{pageId}/public-mutations": {
		"set_web_sharing": meant.PagesChangesWebSharing, "rotate_share_token": meant.PagesMakesShareLink,
		"publish_site": meant.PagesPublishesSite, "unpublish_site": meant.PagesUnpublishesSite,
		"grant_permission": meant.PagesSharesPage, "update_permission": meant.PagesChangesAccess, "remove_permission": meant.PagesRemovesAccess,
	},
	"POST /workspaces/{workspaceId}/teamspace-mutations": {
		"create": meant.PagesTeamspaceCreate, "delete": meant.PagesTeamspaceDelete, "archive": meant.PagesTeamspaceArchive, "restore": meant.PagesTeamspaceRestore,
		"add_member": meant.PagesTeamspaceAddMember, "update_member": meant.PagesTeamspaceUpdateMember, "remove_member": meant.PagesTeamspaceRemoveMember,
		"join": meant.PagesTeamspaceJoin, "leave": meant.PagesTeamspaceLeave, "request": meant.PagesTeamspaceRequest, "respond": meant.PagesTeamspaceRespond,
		"update_settings": meant.PagesTeamspaceUpdateSettings, "set_default": meant.PagesTeamspaceSetDefault, "set_defaults": meant.PagesTeamspaceSetDefaults,
	},
}

var mcpActionFieldLines = map[string]meant.Line{
	"role": meant.PagesFieldAccess, "principalType": meant.PagesFieldKind, "principalId": meant.PagesFieldWho, "userId": meant.PagesFieldPerson,
	"userIds": meant.PagesFieldPeople, "email": meant.PagesFieldEmail, "emails": meant.PagesFieldEmails, "enabled": meant.PagesFieldOn,
	"expiresAt": meant.PagesFieldEnds, "dataSourceId": meant.PagesFieldDatabase, "propertyId": meant.PagesFieldProperty,
	"pageId": meant.PagesFieldPage, "pageIds": meant.PagesFieldPages, "navigationPageIds": meant.PagesFieldNavigationPages,
	"parentId": meant.PagesFieldMoveUnder, "targetPageId": meant.PagesFieldMoveUnder, "targetDataSourceId": meant.PagesFieldMoveInto,
	"destinationPageId": meant.PagesFieldMoveTo, "destinationTeamspaceId": meant.PagesFieldMoveTo, "targetTeamspaceId": meant.PagesFieldMoveTo,
	"teamspaceName": meant.PagesFieldName, "teamspaceAccess": meant.PagesFieldWhoCanJoin, "defaultTeamspaceIds": meant.PagesFieldDefaultTeamspaces,
	"defaultTeamspaceId": meant.PagesFieldNewDefaultTeamspace, "replacementDefaultTeamspaceId": meant.PagesFieldNewDefaultTeamspace,
	"groupId": meant.PagesFieldGroup, "slug": meant.PagesFieldAddress, "title": meant.PagesFieldTitle, "inviteMessage": meant.PagesFieldInviteMessage,
	"workspaceId": meant.PagesFieldWorkspace, "workspaceIds": meant.PagesFieldWorkspaces,
}

var mcpActionValueLines = map[string]map[string]meant.Line{
	"role": {
		publicMutationRoleFullAccess: meant.PagesRoleFullAccess, publicMutationRoleEdit: meant.PagesRoleEdit, publicMutationRoleComment: meant.PagesRoleComment,
		publicMutationRoleView: meant.PagesRoleView, publicMutationRoleContentEdit: meant.PagesRoleContentEdit,
		workspaceRoleOwner: meant.PagesRoleOwner, workspaceRoleMember: meant.PagesRoleMember, workspaceRoleGuest: meant.PagesRoleGuest,
	},
	"teamspaceAccess": {teamspaceAccessOpen: meant.PagesJoinOpen, teamspaceAccessClosed: meant.PagesJoinClosed, teamspaceAccessPrivate: meant.PagesJoinPrivate},
	"principalType": {
		publicMutationPrincipalUser: meant.PagesKindPerson, publicMutationPrincipalEmail: meant.PagesKindEmail, publicMutationPrincipalGroup: meant.PagesKindGroup,
		publicMutationPrincipalIntegration: meant.PagesKindConnection, publicMutationPrincipalWorkspace: meant.PagesKindWorkspace,
	},
}

// mcpActionComesToBe are what a request makes so whether its body says it or
// not, in place of the field that would (Key): how long an invite link lets
// guests in, which has a length of its own where none is sent, and who joins
// a teamspace made of a page, which the body doesn't choose.
var mcpActionComesToBe = map[string]func(body []byte) (mcpActionChange, bool){
	"POST /workspaces/{workspaceId}/page-guest-links": func(body []byte) (mcpActionChange, bool) {
		sent := pageGuestLinkInput{}
		if json.Unmarshal(body, &sent) != nil {
			return mcpActionChange{}, false
		}
		days := cmp.Or(sent.ExpiresInDays, pageGuestLinkDefaultDays)
		return mcpActionChange{Key: "expiresInDays", Named: true, Sent: days, Field: meant.PagesFieldEnds, After: meant.Said(meant.PagesDaysAfter(days))}, true
	},
	"POST /pages/{pageId}/teamspace-conversion": func([]byte) (mcpActionChange, bool) {
		return mcpActionChange{Named: true, Sent: teamspacePageConversionAccess, Field: meant.PagesFieldWhoCanJoin,
			After: meant.Said(mcpActionValueLines["teamspaceAccess"][teamspacePageConversionAccess])}, true
	},
}

// withWhatComesToBe adds that to what a request changes.
func withWhatComesToBe(operation string, body []byte, changes []mcpActionChange) []mcpActionChange {
	says, found := mcpActionComesToBe[operation]
	if !found {
		return changes
	}
	made, known := says(body)
	if !known {
		return changes
	}
	return append(slices.DeleteFunc(changes, func(change mcpActionChange) bool { return made.Key != "" && change.Key == made.Key }), made)
}

// mcpAskedKindLines are what a yes lets happen, by the kind of action, where
// an installed app may ask for one of the kind (mcpAskedKindDoes for the
// others).
var mcpAskedKindLines = map[string]meant.Line{
	"delete": meant.PagesEffectDelete, "sharing": meant.PagesEffectSharing, "members": meant.PagesEffectMembers,
}

// line is the words as a line no screen has in another language.
func (words mcpWords) line(language string) meant.Line { return meant.Plain(words.in(language)) }

// mcpActionCalled is what the action does.
func mcpActionCalled(operation string, body []byte, language string) meant.Line {
	action := mcpActionBodyAction(body)
	if line, found := mcpActionBodyLines[operation][action]; found {
		return line
	}
	if words, found := mcpActionBodyNames[operation][action]; found {
		return words.line(language)
	}
	if line, found := mcpActionLines[operation]; found {
		return line
	}
	if words, found := mcpActionNames[operation]; found {
		return words.line(language)
	}
	if words, found := mcpActionFamilyNames[mcpActionFamily(operation)]; found {
		return words.line(language)
	}
	return meant.Plain(operation)
}

// mcpActionName is what the action does, in the language.
func mcpActionName(operation string, body []byte, language string) string {
	return mcpActionCalled(operation, body, language).In(language)
}

// mcpActionLine is the action in one line: what it does, to what.
func mcpActionLine(words mcpActionWords) meant.Line {
	if len(words.Targets) == 0 {
		return words.Action
	}
	place := meant.Quoted(words.Targets[0])
	for _, target := range words.Targets[1:] {
		place = meant.Within(place, meant.Quoted(target))
	}
	return meant.On(words.Action, place)
}

// line is a value the action sets, with what it is now where that is known.
func (change mcpActionChange) line() meant.Line {
	if change.Before == nil {
		return meant.Field(change.Field, change.After)
	}
	return meant.Change(change.Field, *change.Before, change.After)
}

// asSent is a field with no name of its own, as code: the same whatever
// language it is read in.
func (change mcpActionChange) asSent() string {
	value, text := change.Sent.(string)
	if !text {
		encoded, _ := json.Marshal(change.Sent)
		value = string(encoded)
	}
	if mcpActionSecret(change.Key) {
		value = "••••"
	}
	return change.Key + ": " + meant.OneLine(value, 120)
}

// personAppPageQuestion is the question for a change in the pages, in the
// words an agent's is asked in (describeMCPAction), and what more it opens.
func personAppPageQuestion(described mcpActionWords, operation, kind string, body []byte, more []meant.Line, language string) account.AppQuestion {
	question := account.AppQuestion{Final: described.Final, Language: language}
	web, changesWeb := personAppWebSharing[operation+" "+mcpActionBodyAction(body)]
	details := []meant.Line{}
	for _, change := range described.Changes {
		named := slices.ContainsFunc(described.Targets, func(target meant.Value) bool { return target.In(language) == change.After.In(language) })
		switch {
		// A title sent as it is says nothing the name above didn't; whether
		// it is on, the action says.
		case change.Before == nil && named || changesWeb && change.Key == "enabled":
		// A field with no name of its own reads as code.
		case !change.Named:
			question.Sent = append(question.Sent, change.asSent())
		default:
			details = append(details, change.line())
		}
	}
	if changesWeb {
		says := web(body)
		if described.Database && mcpActionBodyAction(body) == publicMutationActionPublishSite {
			says.seen = meant.PagesSharesDatabaseToWebMore
		}
		described.Action, details = says.does, append(details, says.seen)
	}
	if kind == "" {
		kind = personAppAskedKind[operation]
	}
	question.Say(language, mcpActionLine(described), append(details, more...), mcpActionDoesLines(operation, kind, body, described.Final, language))
	return question
}
