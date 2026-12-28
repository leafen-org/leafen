package app

import (
	"cmp"
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The people with an account on this server whom a workspace's owner can add
// by name, as "멤버 추가하기" finds people by name: the people of the
// workspace's organization, and the people the owner already shares another
// workspace with on this server — whom they see in that workspace's People
// anyway (accountColleaguesSQL; 2026-12-02: a new workspace, its own
// organization, found none of the owner's colleagues, and an account with no
// address, made by a name invitation, could reach it only by a new link). Beside
// them come those the owner finds among the server's people, by their name or
// the address the server's directory shows of them (server_people.go), which
// comes with them. An address proven or not, the person is added by their
// account. Only the owner, who adds members, reads it, and only while the
// server lets existing accounts be added; an app's account, a member already
// here, and anyone else on the server aren't offered. Two of the same name are told apart by
// when they joined. They come by name in the order the reader's language
// reads names (?locale=, peopleNameOrder), as the people search's do.

type storedWorkspaceMemberCandidate struct {
	UserID      string  `db:"id"`
	DisplayName string  `db:"display_name"`
	Avatar      *string `db:"avatar"`
	Joined      string  `db:"joined"`
}

func readWorkspaceMemberCandidates(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
	query := event.Request.URL.Query()
	name := strings.TrimSpace(query.Get("q"))
	locale := strings.TrimSpace(query.Get("locale"))
	asked := 1
	if query.Has("locale") {
		asked++
	}
	if workspaceID == "" || len(workspaceID) > maxWorkspacePermissionIdentifierLength || name == "" ||
		utf8.RuneCountInString(name) > maxWorkspaceMemberCandidateQueryRunes || len(query) != asked ||
		len(locale) > organizationSettingsLocaleBytes {
		return apiError(event, http.StatusBadRequest, errorCodeWorkspaceMemberListInvalid, refusalMessage("Check the member query.",
			firstNonempty(textFieldProblem("q", name, maxWorkspaceMemberCandidateQueryRunes, true), textFieldProblem("locale", locale, organizationSettingsLocaleBytes, false),
				"it takes q, the name or address to look people up by, and locale, and nothing else")))
	}
	authorization, err := authorizeWorkspace(event.App, user.Id, workspaceID, permissionWorkspaceOwner)
	if isPermissionDenied(err) {
		return workspaceOwnersOnly(event, user.Id, workspaceID, "Only the workspace's owners look for people to add.", workspaceNotFound(event))
	}
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeWorkspaceMemberListFailed, "Couldn't read the people.", err)
	}
	response := workspaceMemberCandidatesResponse{WorkspaceID: workspaceID, Candidates: []workspaceMemberCandidate{}}
	policy, err := loadWorkspaceMemberAddPolicy(event.App)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeWorkspaceMemberListFailed, "Couldn't read the people.", err)
	}
	if policy != administratorMemberAddPolicyEnabled {
		return event.JSON(http.StatusOK, response)
	}
	found, err := serverPeopleFound(event, name)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeWorkspaceMemberListFailed, "Couldn't read the people.", err)
	}
	addresses := make(map[string]ServerPerson, len(found))
	for _, person := range found {
		addresses[person.ID] = person
	}
	foundIDs, err := json.Marshal(slices.Collect(maps.Keys(addresses)))
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeWorkspaceMemberListFailed, "Couldn't read the people.", err)
	}
	// A deactivated or suspended account can't be added; it isn't offered.
	// It is left out in the read, by the state that lets an account sign in
	// (administratorAccountCanAuthenticate): twice as many read and then
	// those left out, the names past them weren't offered while such
	// accounts filled the read (2026-11-23).
	pattern := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(sqliteLower(name)) + "%"
	stored := []storedWorkspaceMemberCandidate{}
	err = event.App.DB().NewQuery(`
		SELECT [[user]].[[id]], trim([[user]].[[name]]) AS [[display_name]],
			NULLIF([[user]].[[profile_avatar]],'') AS [[avatar]], [[user]].[[created]] AS [[joined]]
		FROM {{users}} [[user]]
		WHERE [[user]].[[id]] != {:owner} AND [[user]].[[id]] != {:actor}
			AND ([[user]].[[id]] IN (SELECT [[value]] FROM json_each({:found}))
				OR trim([[user]].[[name]]) != '' AND lower(trim([[user]].[[name]])) LIKE {:pattern} ESCAPE '\'
			AND (EXISTS (SELECT 1 FROM {{leafen_organization_memberships}} [[organization_member]]
					WHERE [[organization_member]].[[organization]] = {:organization} AND [[organization_member]].[[user]] = [[user]].[[id]]
						AND [[organization_member]].[[status]] = 'active')
				OR [[user]].[[id]] IN (` + accountColleaguesSQL(event.App, "{:actor}") + `)))
			AND NOT EXISTS (SELECT 1 FROM {{leafen_workspace_memberships}} [[member]]
				WHERE [[member]].[[workspace_id]] = {:workspaceId} AND [[member]].[[user_id]] = [[user]].[[id]])
			AND NOT EXISTS (SELECT 1 FROM {{leafen_integration_accounts}} [[app_account]] WHERE [[app_account]].[[user_id]] = [[user]].[[id]])
			AND EXISTS (SELECT 1 FROM {{leafen_administrator_account_states}} [[account]]
				WHERE [[account]].[[user_id]] = [[user]].[[id]] AND [[account]].[[status]] = {:active})
	`).Bind(dbx.Params{
		"organization": authorization.Organization.OrganizationID,
		"owner":        authorization.WorkspaceOwnerID,
		"actor":        user.Id,
		"workspaceId":  workspaceID,
		"pattern":      pattern,
		"found":        string(foundIDs),
		"active":       administratorAccountStatusActive,
	}).All(&stored)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeWorkspaceMemberListFailed, "Couldn't read the people.", err)
	}
	names := newPeopleNameOrder(locale)
	keys := make(map[string]peopleNameKey, len(stored))
	for at, candidate := range stored {
		// Someone without a name goes by the address they were found by.
		candidate.DisplayName = firstNonempty(candidate.DisplayName, addresses[candidate.UserID].Email)
		stored[at] = candidate
		keys[candidate.UserID] = names.key(candidate.DisplayName)
	}
	slices.SortFunc(stored, func(left, right storedWorkspaceMemberCandidate) int {
		return cmp.Or(comparePeopleNameKeys(keys[left.UserID], keys[right.UserID]),
			strings.Compare(left.Joined, right.Joined), strings.Compare(left.UserID, right.UserID))
	})
	stored = stored[:min(len(stored), maxWorkspaceMemberCandidates)]
	for _, candidate := range stored {
		response.Candidates = append(response.Candidates, workspaceMemberCandidate{
			UserID: candidate.UserID, DisplayName: candidate.DisplayName, Email: addresses[candidate.UserID].Email, Avatar: candidate.Avatar,
			JoinedAt: memberCandidateJoinedAt(candidate.Joined),
		})
	}
	return event.JSON(http.StatusOK, response)
}

// memberCandidateJoinedAt gives when an account was made, as RFC 3339.
func memberCandidateJoinedAt(stored string) string {
	for _, layout := range []string{"2006-01-02 15:04:05.000Z", "2006-01-02 15:04:05Z", time.RFC3339Nano} {
		if at, err := time.Parse(layout, stored); err == nil {
			return at.UTC().Format(time.RFC3339)
		}
	}
	return ""
}
