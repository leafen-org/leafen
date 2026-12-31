package app

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What people of a workspace still wait for an answer to as it moves to
// another server goes with it: to open a page or a database of it, to have
// someone invited or added, to become a member, to join a teamspace. Left on
// the old server, where no one can answer them any more, they waited for good
// and no one was told (2026-12-30). They go last of what each person set
// (workspace_move_own_settings.go), by the person's account there, and are
// asked again here as that person, once who could open what is in: whoever
// decides them here hears of them, and what this server's rules don't take
// from them isn't asked. One not matched with an account yet asks once they
// are. Someone outside the workspace is known by an address they proved, and
// asks once an account here has proved it.

// workspaceMoveRequestTeamspace is the kind of a request to join a teamspace,
// beside the kinds of leafen_access_requests.
const workspaceMoveRequestTeamspace = "teamspace"

// workspaceMoveRequest is one that waits.
type workspaceMoveRequest struct {
	Kind        string `db:"kind" json:"kind"`
	PageID      string `db:"page_id" json:"pageId,omitempty"`
	DatabaseID  string `db:"container_id" json:"databaseId,omitempty"`
	TeamspaceID string `db:"teamspace_id" json:"teamspaceId,omitempty"`
	// Invites is the address of whom it asks to invite or add.
	Invites string `db:"invites" json:"invites,omitempty"`
	Role    string `db:"role" json:"role,omitempty"`
	Message string `db:"message" json:"message,omitempty"`
	// At is when it was asked, in Unix milliseconds.
	At int64 `db:"created_at" json:"at"`
}

// writeWorkspaceMoveRequests reads them on the old server, a person at a time,
// and then those an earlier move brought of people not matched yet.
func writeWorkspaceMoveRequests(app core.App, workspaceID string, write func(workspaceMoveAccessLine) error) error {
	waiting := []struct {
		Person  string `db:"person"`
		Address string `db:"address"`
		workspaceMoveRequest
	}{}
	if err := app.DB().NewQuery(`
		WITH [[waiting]] AS (
			SELECT [[requester_id]] AS [[person]], [[kind]], [[page_id]], [[container_id]], '' AS [[teamspace_id]], [[role]], [[message]], [[created_at]],
				CASE WHEN [[kind]] = '` + accessRequestKindMembership + `' THEN '' WHEN [[principal_type]] = 'user'
					THEN COALESCE((SELECT lower(trim([[email]])) FROM {{users}} WHERE [[id]] = [[principal_id]]), '') ELSE [[principal_id]] END AS [[invites]]
			FROM {{leafen_access_requests}} WHERE [[workspace_id]] = {:workspace} AND [[status]] = '` + accessRequestPending + `'
			UNION ALL
			SELECT [[user_id]], '` + workspaceMoveRequestTeamspace + `', '', '', [[teamspace_id]], '', [[message]], [[created_at]], ''
			FROM {{leafen_teamspace_join_requests}} WHERE [[workspace_id]] = {:workspace} AND [[status]] = '` + teamspaceRequestPending + `')
		SELECT [[waiting]].*, CASE WHEN ` + workspacePersonSQL("{:workspace}", "[[waiting]].[[person]]") + ` THEN '' ELSE COALESCE((
			SELECT [[address]].[[email]] FROM {{leafen_account_emails}} [[address]]
			WHERE [[address]].[[user_id]] = [[account]].[[id]] AND ` + provenAccountEmailInSQL("[[address]].", "{:workspace}") + `
			ORDER BY [[address]].[[email]] = lower(trim([[account]].[[email]])) DESC, [[address]].[[email]] LIMIT 1), '') END AS [[address]]
		FROM [[waiting]] JOIN {{users}} [[account]] ON [[account]].[[id]] = [[waiting]].[[person]]
		ORDER BY [[waiting]].[[person]], [[waiting]].[[created_at]], [[waiting]].[[page_id]], [[waiting]].[[teamspace_id]]`).
		Bind(dbx.Params{"workspace": workspaceID}).All(&waiting); err != nil {
		return err
	}
	for start := 0; start < len(waiting); {
		line := workspaceMoveOwnSettings{Person: waiting[start].Person, Address: waiting[start].Address, Places: []workspaceMoveOwnPlace{}}
		for ; start < len(waiting) && waiting[start].Person == line.Person && len(line.Requests) < workspaceMoveOwnALine; start++ {
			line.Requests = append(line.Requests, waiting[start].workspaceMoveRequest)
		}
		if err := write(workspaceMoveAccessLine{OwnSettings: &line}); err != nil {
			return err
		}
	}
	kept, err := keptMovedOwnSettings(app, workspaceID)
	if err != nil {
		return err
	}
	for _, record := range kept {
		if len(record.settings.Requests) > 0 {
			if err := write(workspaceMoveAccessLine{OwnSettings: &record.settings}); err != nil {
				return err
			}
		}
	}
	return nil
}

// requestsHere are a line's as this server names what they ask for: a
// teamspace made here for one that came has an ID of its own
// (startWorkspaceMoveTeamspacePlaces), found while its import is known.
func (rules *workspaceMoveRulesIn) requestsHere(requests []workspaceMoveRequest) error {
	for index := range requests {
		if requests[index].TeamspaceID == "" {
			continue
		}
		made := ""
		err := rules.app.DB().NewQuery(`
			SELECT json_extract([[response_json]], '$.teamspaceId') FROM {{leafen_teamspace_mutation_receipts}}
			WHERE [[workspace_id]] = {:workspace} AND [[request_id]] LIKE 'workspace-import:%' AND substr([[request_id]], -length({:asked})) = {:asked}
			ORDER BY [[rowid]] DESC LIMIT 1`).
			Bind(dbx.Params{"workspace": rules.workspaceID, "asked": ":" + requests[index].TeamspaceID}).Row(&made)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		requests[index].TeamspaceID = cmp.Or(made, requests[index].TeamspaceID)
	}
	return nil
}

// askMovedRequests asks a person's again here, as them. One refused here — of
// a page that didn't come, for what they have here already, or that this
// server's rules don't take — is left out.
func askMovedRequests(app core.App, workspaceID, userID string, requests []workspaceMoveRequest) error {
	for _, request := range requests {
		if err := askMovedRequest(app, workspaceID, userID, request); err != nil && storageFailure(err) {
			return err
		}
	}
	return nil
}

func askMovedRequest(app core.App, workspaceID, userID string, request workspaceMoveRequest) error {
	if request.PageID != "" {
		here := false
		err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_pages}} WHERE [[id]] = {:page} AND [[workspace]] = {:workspace})`).
			Bind(dbx.Params{"page": request.PageID, "workspace": workspaceID}).Row(&here)
		if err != nil || !here {
			return err
		}
	}
	asked, err := accessRequestResponse{}, error(nil)
	switch request.Kind {
	case accessRequestKindPage:
		if request.DatabaseID != "" {
			asked, err = requestDatabaseAccess(app, userID, request.PageID, request.DatabaseID, request.Role)
		} else {
			asked, err = requestPageAccess(app, userID, request.PageID, request.Role)
		}
	case accessRequestKindGuest:
		asked, err = requestGuestInvite(context.Background(), app, userID, request.PageID, accessRequestGuestInput{DatabaseID: request.DatabaseID,
			PrincipalType: publicMutationPrincipalEmail, PrincipalID: request.Invites, Role: request.Role, Message: request.Message})
	case accessRequestKindMember:
		asked, err = requestMemberAddInTransaction(app, userID, workspaceID, request.Invites, request.Message)
	case accessRequestKindMembership:
		message, ok := accessRequestMessage(request.Message)
		if !ok {
			return nil
		}
		asked, err = requestWorkspaceMembership(app, userID, workspaceID, message)
	case workspaceMoveRequestTeamspace:
		return askMovedTeamspaceJoin(app, workspaceID, userID, request)
	default:
		return nil
	}
	if err != nil {
		return err
	}
	// It waits since it was asked, not since it came.
	_, err = app.DB().NewQuery(`UPDATE {{leafen_access_requests}} SET [[created_at]] = MIN([[created_at]], {:at})
		WHERE [[id]] = {:id} AND [[workspace_id]] = {:workspace} AND {:at} > 0`).
		Bind(dbx.Params{"id": asked.ID, "workspace": workspaceID, "at": request.At}).Execute()
	return err
}

func askMovedTeamspaceJoin(app core.App, workspaceID, userID string, request workspaceMoveRequest) error {
	message, ok := teamspaceJoinMessage(request.Message)
	if !ok {
		return nil
	}
	authority, teamspace, decision, err := authorizeTeamspace(app, userID, workspaceID, request.TeamspaceID, false)
	if errors.Is(err, sql.ErrNoRows) || err == nil && !decision.CanRequest {
		return nil
	}
	if err != nil {
		return err
	}
	now := time.Now().UTC().UnixMilli()
	_, err = applyTeamspaceMutation(app, authority, teamspaceMutationInput{Action: teamspaceActionRequest,
		TeamspaceID: teamspace.ID, ExpectedRevision: teamspace.Revision, JoinMessage: message}, min(cmp.Or(max(request.At, 0), now), now))
	return err
}

// refuseMovedRequest refuses a request in a workspace on its way to another
// server or on it by now, where no one could answer it: as a change is to its
// people and guests, who are told where it went, and as one it doesn't take to
// anyone else, who isn't told that it moved.
func refuseMovedRequest(app core.App, workspaceID, userID string) error {
	err := workspaceMoveFence(app, workspaceID, pageAccessRoleEdit)
	if err == nil {
		return nil
	}
	if state, _ := workspaceMoveTold(app, userID, workspaceID); state == "" {
		return errAccessRequestNotAllowed
	}
	return err
}
