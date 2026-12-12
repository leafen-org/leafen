package app

import (
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The public API takes back every person ID it gives out: one a move kept
// by name (notionPublicPersonID) where it takes a person — a query's or a
// view's filter by a people, "Created by" or "Last edited by" property, read
// back as written, and GET /v1/users/{id}, which answers with the name the
// workspace keeps for them, as notion-get-users does; the MCP tools' search
// by maker or editor takes it too. They are no one's account, so the
// directory's list leaves them out and a filter that names one finds what
// they made or are in. (2026-12-03: a query filtering by the ID a page's
// created_by gave, and GET /v1/users with it, were refused as no UUID, and a
// view's filter that named one read back empty.)

// notionFilterPersonInternalID is the person a filter's value names: one a
// move kept by that ID, a bot (notion_people_value_bots.go) or an invitee
// (people_value_invitees.go) by their own, as a people value keeps them, and
// anyone else by their Notion-compatible ID, with or without its dashes, as
// Notion's filter takes them.
func notionFilterPersonInternalID(publicID string) (string, bool) {
	if validImportedPeopleSourceID(publicID) {
		return publicID, true
	}
	publicID, _ = normalizeNotionUUIDRequest(publicID)
	if notionBotUserIDShape(publicID) || peopleValueInviteeIDShape(publicID) {
		return publicID, true
	}
	id, err := resolveNotionCompatibleUserID(publicID)
	return id, err == nil
}

// notionFilterPersonPublicID is the ID a filter's person reads back by, as
// the API gives them elsewhere; "" for none it can name.
func notionFilterPersonPublicID(nativeID string) string {
	if notionBotUserIDShape(nativeID) || peopleValueInviteeIDShape(nativeID) {
		return nativeID
	}
	id, _ := notionPublicPersonID(nativeID)
	return id
}

// notionFilterPersonWord is whether a filter's person, not shaped as a
// UUID, is one it takes: "me", or someone a move kept.
func notionFilterPersonWord(text string) bool {
	return text == "me" || validImportedPeopleSourceID(text)
}

// keptPersonUserObject is a person a move kept, as the API and the MCP
// tools give a user: a person, or an integration as a bot, with no email —
// they are outside the workspace, and only a migration reading a staged
// bundle on the server is given the email kept for them
// (notion_bundle_kept_emails.go).
func keptPersonUserObject(person workspacePerson) map[string]any {
	user := map[string]any{"object": "user", "id": person.UserID, "type": "person", "name": person.DisplayName, "avatar_url": nil, "person": map[string]any{}}
	if person.Bot {
		user["type"], user["bot"] = "bot", map[string]any{}
		delete(user, "person")
	}
	return user
}

// serveNotionKeptUserRetrieve answers GET /v1/users/{id} for an ID a move
// keeps someone by: them, or none where the workspace keeps no one by it.
func serveNotionKeptUserRetrieve(event *core.RequestEvent, identity notionOAuthBearerIdentity, id string) error {
	if _, err := authorizeWorkspace(event.App, identity.PrincipalID, identity.WorkspaceID, permissionWorkspaceRead); err != nil {
		if isPermissionDenied(err) {
			return notionUnauthorized(event)
		}
		return notionRequestNotCompleted(event, err)
	}
	people, err := lookupNotionImportedPeople(event.App, identity.WorkspaceID, []string{id})
	if err != nil {
		return notionRequestNotCompleted(event, err)
	}
	for _, person := range people {
		if person.UserID == id {
			event.Response.Header().Set("Cache-Control", "no-store")
			return event.JSON(http.StatusOK, keptPersonUserObject(person))
		}
	}
	return notionUserNotFound(event)
}
