package app

import (
	"encoding/json"
	"errors"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A guest's agent connects as the guest: it reaches the workspaces where
// pages are shared with them (loadBootstrapGuestWorkspaces), and in each it
// reads and writes only what the guest can on the screen — every call runs
// as its person, so a page shared with them opens and one that isn't stays
// out, and a workspace's own lists (its people, groups, teamspaces,
// settings) stay as closed to it as to the guest (authorizeWorkspace takes
// its members only). Each company runs its own Leafen, so work with outside
// partners goes through guest accounts, and an agent of theirs blocked
// outright blocked that work. The host organization's agent policy holds a
// guest's connection as it holds a member's — its approved programs, the
// connection limit, its key policy and the person asked before risky work — and
// its administrator may turn guests' agents off
// (organizationUserKeyPolicy.GuestAgents, on unless turned off): its workspaces
// then leave what a guest's agent reaches, and the ways to connect one say why
// (agentConnectNothingToReach).

// errAgentConnectGuest is a person who is only a guest here, in
// organizations that have turned guests' agents off.
var errAgentConnectGuest = errors.New("the account is a guest here, and the organizations that shared pages with it have turned guests' agents off: " +
	"an administrator there may turn them back on")

// agentGuestWorkspaces are the workspaces a person is a guest in that an
// agent connection of theirs reaches: one of an organization that allows
// guests' agents, not an app's own workspace or one an import is staging
// in, in the order the guest's list has them.
func agentGuestWorkspaces(app core.App, personID string) ([]storedBootstrapWorkspace, error) {
	guest, err := loadBootstrapGuestWorkspaces(app, personID)
	if err != nil || len(guest) == 0 {
		return nil, err
	}
	allowed := map[string]bool{}
	ids := make([]string, 0, len(guest))
	for _, row := range guest {
		on, read := allowed[row.OrganizationID]
		if !read {
			policy, err := loadOrganizationUserKeyPolicy(app, row.OrganizationID)
			if err != nil {
				return nil, err
			}
			on = policy.GuestAgents
			allowed[row.OrganizationID] = on
		}
		if on {
			ids = append(ids, row.ID)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	kept := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[workspace]].[[id]] FROM {{leafen_workspaces}} [[workspace]]
		WHERE [[workspace]].[[id]] IN (SELECT [[value]] FROM json_each({:ids}))
			AND [[workspace]].[[app_install_id]] = ''
			AND NOT EXISTS (SELECT 1 FROM {{leafen_app_workspaces}} [[app_own]] WHERE [[app_own]].[[workspace_id]] = [[workspace]].[[id]])
			AND [[workspace]].[[id]] NOT IN (` + userKeyStagingWorkspacesSQL + `)
	`).Bind(dbx.Params{"ids": string(encoded)}).Column(&kept); err != nil {
		return nil, err
	}
	reached := make([]storedBootstrapWorkspace, 0, len(kept))
	for _, row := range guest {
		for _, id := range kept {
			if row.ID == id {
				reached = append(reached, row)
				break
			}
		}
	}
	return reached, nil
}

// agentConnectGuestOnly is whether a person is a guest in every workspace a
// connection of theirs would reach: what allowing it gives is then said as a
// guest's — the pages shared with them, as far as they may there — not as
// everything in all their workspaces, on every way it is asked (the screen's
// confirm of a code, the agent's question, `leafen connect`) and in the text
// an agent connects by. One a member somewhere reaches that workspace whole.
func agentConnectGuestOnly(app core.App, ownerID string, workspaceIDs []string) (bool, error) {
	if len(workspaceIDs) == 0 {
		return false, nil
	}
	guest, err := agentGuestWorkspaceIDs(app, ownerID)
	if err != nil {
		return false, err
	}
	for _, workspaceID := range workspaceIDs {
		if !slices.Contains(guest, workspaceID) {
			return false, nil
		}
	}
	return true, nil
}

// agentGuestWorkspaceIDs are agentGuestWorkspaces' identifiers.
func agentGuestWorkspaceIDs(app core.App, personID string) ([]string, error) {
	rows, err := agentGuestWorkspaces(app, personID)
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	return ids, err
}

// authorizeGuestConnectionWorkspaces checks a connection's workspaces where
// its person is no member: each must be one a guest's agent of theirs
// reaches (agentGuestWorkspaces); the rest are checked as a member's
// (authorizeWorkspaceSet).
func authorizeGuestConnectionWorkspaces(app core.App, ownerID string, workspaceIDs []string) error {
	err := authorizeWorkspaceSet(app, ownerID, workspaceIDs, permissionWorkspaceRead)
	if !isPermissionDenied(err) {
		return err
	}
	guest, guestErr := agentGuestWorkspaceIDs(app, ownerID)
	if guestErr != nil {
		return guestErr
	}
	if len(guest) == 0 {
		return err
	}
	rest := make([]string, 0, len(workspaceIDs))
	for _, workspaceID := range workspaceIDs {
		found := false
		for _, id := range guest {
			if id == workspaceID {
				found = true
				break
			}
		}
		if !found {
			rest = append(rest, workspaceID)
		}
	}
	if len(rest) == 0 {
		return nil
	}
	if len(rest) == len(workspaceIDs) {
		return err
	}
	return authorizeWorkspaceSet(app, ownerID, rest, permissionWorkspaceRead)
}

// mcpGuestUploadRefusal is what the file tools that make an upload placed in
// no page (notion-create-file-upload, notion-create-attachment) say to an
// agent working only as a guest: the guest's screen puts a file in a page
// shared with them, and so does their agent, by the upload that names that
// page. Any other refusal is as it was.
func mcpGuestUploadRefusal(app core.App, authority mcpAuthority, err error) error {
	if !errors.Is(err, errMCPScopeDenied) || len(authority.WorkspaceIDs) == 0 {
		return err
	}
	for _, workspaceID := range authority.WorkspaceIDs {
		if _, member := authorizeWorkspace(app, authority.PrincipalID, workspaceID, permissionWorkspaceRead); !isPermissionDenied(member) {
			return err
		}
	}
	return mcpDenied("an agent working as a guest puts a file only in a page shared with them, as their screen does: by the upload " +
		"that names that page — with leafen_call, POST " + fileTransferPreparePath + " with workspaceId, pageId, purpose \"page\" " +
		"(\"comment\" for a comment's file), name, size, contentType and requestId, then each part as body_base64 with its SHA-256 in the " +
		"X-Leafen-Part-SHA256 header (PUT " + fileTransferPartPath + "), then POST " + fileTransferCompletePath + "; or POST " +
		apiRoot + fileTransferDirectUploadPath + " (multipart: file, requestId, workspaceId, and pageId with purpose); leafen_operations " +
		"gives each one's form")
}

// mcpPersonAsReader is a person of a workspace as the connection's person
// reads them, wherever a tool names someone their agent has the ID of — one
// user of notion-get-users, a person a comment it writes mentions, the
// agent's own account: a member reads the workspace's directory, their name,
// picture and email — a restricted member and a guest whom their screen names
// by an ID or as who wrote a comment they read (readerNamed), by name and
// picture alone, as it shows no one else's address (readerEmails). A guest
// isn't let into that directory, and a refusal of it stood for the guest's
// agent's whole call before — a page whose comments the guest's screen lists
// answered "this account can't change it" to notion-get-comments. found is
// false for one who isn't in the workspace, and for one they aren't named.
func mcpPersonAsReader(app core.App, authority mcpAuthority, workspaceID, userID string) (storedNotionDirectoryUser, bool, error) {
	person, found, err := mcpCommentAuthorAsReader(app, authority, workspaceID, userID)
	if err != nil || !found {
		return person, false, err
	}
	if found, err = readerNamed(app, authority.PrincipalID, workspaceID, userID); err != nil || !found {
		return storedNotionDirectoryUser{}, false, err
	}
	return person, true, nil
}

// readerNamed is whether a reader is named someone whose ID they give: as
// their screen names people (workspacePeopleNamed), or as who wrote a comment
// they read.
func readerNamed(app core.App, readerID, workspaceID, userID string) (bool, error) {
	named, err := workspacePeopleNamed(app, readerID, workspaceID)
	if err != nil {
		return false, err
	}
	if told, err := named.person(userID); err != nil || told {
		return told, err
	}
	return commentedWhereRead(app, readerID, workspaceID, userID)
}

// commentedWhereRead is whether someone wrote a comment on a page the reader
// reads, which names them to its readers though they share no page now.
func commentedWhereRead(app core.App, readerID, workspaceID, userID string) (bool, error) {
	pages := []string{}
	if err := app.DB().NewQuery(`SELECT DISTINCT [[page_id]] FROM {{leafen_comments}}
		WHERE [[workspace_id]] = {:workspaceId} AND [[author_id]] = {:userId}`).
		Bind(dbx.Params{"workspaceId": workspaceID, "userId": userID}).Column(&pages); err != nil {
		return false, err
	}
	for _, pageID := range pages {
		if _, err := authorizePage(app, readerID, pageID, permissionWorkspaceRead); err == nil {
			return true, nil
		} else if refusedUnlessStorage(nil, err) != nil {
			return false, err
		}
	}
	return false, nil
}

// mcpCommentAuthorAsReader is that person where they wrote a comment the
// reader reads, which names whoever wrote it on their screen too.
func mcpCommentAuthorAsReader(app core.App, authority mcpAuthority, workspaceID, userID string) (storedNotionDirectoryUser, bool, error) {
	person, found, err := loadNotionUserDirectoryUser(app, authority.PrincipalID, workspaceID, userID)
	if !isPermissionDenied(err) {
		if err == nil && found {
			var failed error
			if !readerEmails(app, true, authority.PrincipalID, workspaceID, &failed)(userID) {
				person.Email, person.EmailVerified = "", false
			}
			err = failed
		}
		return person, found, err
	}
	if _, guestErr := authorizePageSetGrantWorkspace(app, authority.PrincipalID, workspaceID); guestErr != nil {
		if isPermissionDenied(guestErr) {
			return storedNotionDirectoryUser{}, false, err
		}
		return storedNotionDirectoryUser{}, false, guestErr
	}
	people, err := notionPeopleInWorkspace(app, workspaceID, []string{userID})
	if err != nil {
		return storedNotionDirectoryUser{}, false, err
	}
	person, found = people[userID]
	if found && userID != authority.PrincipalID {
		person.Email, person.EmailVerified = "", false
	}
	return person, found, nil
}

// mcpGuestPeopleListRefusal is what notion-get-users — and notion-search's
// user search, which reads it — says, asked for the workspace's list (list),
// to an agent working only as a guest: the guest's screen lists no one, so
// neither does their agent, which reads a person one at a time by user_id
// (mcpPersonAsReader). Any other refusal is as it was.
func mcpGuestPeopleListRefusal(app core.App, authority mcpAuthority, err error, list bool) error {
	if !list || !errors.Is(err, errMCPScopeDenied) || len(authority.WorkspaceIDs) == 0 {
		return err
	}
	for _, workspaceID := range authority.WorkspaceIDs {
		if _, member := authorizeWorkspace(app, authority.PrincipalID, workspaceID, permissionWorkspaceRead); !isPermissionDenied(member) {
			return err
		}
	}
	return mcpDenied("an agent working as a guest reads no workspace's list of people, as the guest's screen shows none: " +
		"it reads one person by notion-get-users' user_id — the ID notion-get-comments, notion-fetch and people values name them by — by name and picture, " +
		"or, with page_id and a name in query, the people the guest's own @ on that page finds by it")
}
