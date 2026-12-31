package app

import (
	"context"
	"strings"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// authorizeTeamspacePeople lets a reader see who is in a teamspace and who may
// be added to it. Everyone who sees the teamspace does — its members, and
// someone outside an open or closed one, by the library's "멤버 보기" — and
// the workspace's owner sees any teamspace's, a private one they are not in
// too, by "멤버 보기" from the settings' teamspace table
// (readTeamspaceTableSnapshotState). manages tells who decides its people.
func authorizeTeamspacePeople(app core.App, principalID, workspaceID, teamspaceID string) (
	authority teamspaceAuthority, teamspace storedTeamspace, decision teamspaceAccessDecisionWire, manages bool, err error,
) {
	if authority, teamspace, decision, err = authorizeTeamspace(app, principalID, workspaceID, teamspaceID, false); err != nil {
		return
	}
	if manages, err = managesTeamspace(app, authority, teamspaceID, decision); err != nil {
		return
	}
	if !manages && !decision.Joined && !decision.Visible && authority.Workspace.Role != workspaceRoleOwner {
		err = errTeamspaceNotFound
	}
	return
}

// projectTeamspacePrincipalOptions is the workspace's people and groups as a
// teamspace's people are added from them. A restricted member is marked, a
// yellow "제한됨", and as a reader is shown no address but their own
// (readerEmails).
func projectTeamspacePrincipalOptions(
	app core.App, workspaceID, readerID string, options []storedWorkspacePrincipalOption,
) ([]teamspacePrincipalOption, error) {
	var failed error
	addressed := readerEmails(app, true, readerID, workspaceID, &failed)
	restricted, err := workspaceRestrictedMembers(app, workspaceID)
	if err != nil {
		return nil, err
	}
	projected := make([]teamspacePrincipalOption, 0, len(options))
	for _, option := range options {
		if option.Email != "" && !addressed(option.PrincipalID) {
			option.Email = ""
		}
		projected = append(projected, teamspacePrincipalOption{
			PrincipalType: option.PrincipalType, PrincipalID: option.PrincipalID, Label: option.Label,
			Email: option.Email, WorkspaceOwner: option.WorkspaceOwner,
			Restricted: option.PrincipalType == "user" && restricted[option.PrincipalID],
		})
	}
	return projected, failed
}

// nameTeamspacePeoplePastWindow names the members and the askers a management
// read lists whom its window of the workspace's people and groups doesn't hold
// (listedPrincipals): their rows are named and marked from those, and in a
// workspace of more than a window of people one past it — the reader
// themself too — was shown by their ID (2026-12-13). Only they are read from
// the directory, by their IDs (workspacePrincipalsAmong), as the reader sees
// them there: one the reader may not see stays unnamed.
func nameTeamspacePeoplePastWindow(
	ctx context.Context, app core.App, workspaceID, readerID string, response *teamspaceManagementResponse,
) error {
	key := func(principalType, principalID string) string { return principalType + ":" + principalID }
	unnamed := map[string]bool{}
	for _, member := range response.Members {
		unnamed[key(member.PrincipalType, member.PrincipalID)] = true
	}
	for _, request := range response.Requests {
		unnamed[key("user", request.UserID)] = true
	}
	for _, option := range response.PrincipalOptions {
		delete(unnamed, key(option.PrincipalType, option.PrincipalID))
	}
	if len(unnamed) == 0 {
		return nil
	}
	among := workspacePrincipalsAmong{Named: true}
	for principal := range unnamed {
		if principalType, principalID, _ := strings.Cut(principal, ":"); principalType == "group" {
			among.Groups = append(among.Groups, principalID)
		} else {
			among.Users = append(among.Users, principalID)
		}
	}
	listed, err := readWorkspacePrincipalDirectory(ctx, app, workspaceID, readerID, "", -1, false, among)
	if err != nil {
		return err
	}
	response.ListedPrincipals, err = projectTeamspacePrincipalOptions(app, workspaceID, readerID, listed)
	return err
}

// readTeamspacePrincipalsNamed is the management read of a name typed in a
// teamspace's "초대": the workspace's people and groups whose name, or address
// where the reader is shown it, holds it (searchWorkspacePrincipals), past the
// first window of them that the read of its people gives, and nothing else of
// the teamspace's.
func readTeamspacePrincipalsNamed(
	ctx context.Context, app core.App, principalID, workspaceID, teamspaceID, words string,
) (teamspaceManagementResponse, error) {
	response := teamspaceManagementResponse{
		WorkspaceID: workspaceID, Members: []teamspaceMemberWire{},
		Requests: []teamspaceJoinRequestWire{}, PrincipalOptions: []teamspacePrincipalOption{},
	}
	if utf8.RuneCountInString(words) > organizationPeopleQueryRunes {
		return response, teamspaceRefused("principalQuery is a name or an address, or a part of one")
	}
	err := runReadSnapshot(ctx, app, func(txApp core.App) error {
		_, teamspace, decision, _, err := authorizeTeamspacePeople(txApp, principalID, workspaceID, teamspaceID)
		if err != nil {
			return err
		}
		directory, err := readWorkspacePrincipalDirectoryAuthority(ctx, txApp, workspaceID)
		if err != nil {
			return err
		}
		shown, err := othersEmailsShown(txApp, principalID, workspaceID)
		if err != nil {
			return err
		}
		options, err := searchWorkspacePrincipals(
			ctx, txApp, workspaceID, principalID, strings.TrimSpace(words), teamspaceManagementWindow, false, shown,
		)
		if err != nil {
			return err
		}
		response.SnapshotRevision, response.Teamspace, response.Decision = directory.PermissionRevision, projectTeamspace(teamspace), decision
		response.PrincipalOptions, err = projectTeamspacePrincipalOptions(txApp, workspaceID, principalID, options)
		return err
	})
	return response, err
}
