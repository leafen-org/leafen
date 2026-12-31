package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A workspace's owner takes guests out of it, from 설정 → 사람 → 게스트
// "워크스페이스에서 제거", and a guest
// themselves (authorizeWorkspaceGuestRemoval): every page of the
// workspace shared with them stops being shared, and every database shared
// on its own — by their account, by an address of theirs, an invitation
// waiting at it among them (share_person_taken_off.go), or by the address
// itself, pages in the trash too, so a restored page doesn't bring them back
// — and the visits of theirs waiting to be announced go with them. They stay in the organization as a guest and
// open a page again only once it is shared with them afresh. The shares go
// at once, as a share removed from a page's share window does: the access
// revision the deletes raise closes what they have open.

var errWorkspaceGuestRemoveInvalid = errors.New(errorCodeWorkspaceGuestRemoveInvalid)

// pageShareNamesAccountSQL says a share (an unaliased row of
// leafen_page_permissions) names an account given by a parameter: by its id,
// or by an address of theirs that counts in the share's workspace — proven
// (account_email_identity.go), or trusted there
// (account_email_workspace_trust.go) — as a page shared with such an address
// opens to it. The shares are found by the account's keys, its id and its
// addresses' index, so a statement narrowing them to a workspace writes that
// condition unindexed (+[[workspace_id]]): read through the workspace, the
// two together read every share the workspace held.
func pageShareNamesAccountSQL(accountParam string) string {
	account := `{:` + accountParam + `}`
	return `[[id]] IN (SELECT [[id]] FROM {{leafen_page_permissions}} WHERE [[principal_type]] = 'user' AND [[principal_id]] = ` + account + `
		UNION ALL SELECT [[named_share]].[[id]] FROM {{leafen_page_permissions}} [[named_share]]
		WHERE [[named_share]].[[principal_type]] = 'email' AND ` + accountShareEmailSQL("[[named_share]]", accountParam) + `)`
}

func removeWorkspaceGuests(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
	input := workspaceGuestRemoveInput{}
	if err := event.BindBody(&input); err != nil || workspaceID == "" || len(workspaceID) > maxWorkspacePermissionIdentifierLength {
		return apiError(event, http.StatusBadRequest, errorCodeWorkspaceGuestRemoveInvalid, refusalMessage("Check the guests to remove.",
			firstNonempty(requestBodyProblem("list of guests", err), queryPathProblem)))
	}
	keys, valid := normalizedWorkspaceGuestKeys(input.Guests)
	if !valid {
		return apiError(event, http.StatusBadRequest, errorCodeWorkspaceGuestRemoveInvalid, refusalMessage("Check the guests to remove.", workspaceGuestsProblem(input.Guests)))
	}
	named := keys
	keys, err := workspaceGuestKeysOf(event.App, workspaceID, keys)
	if err != nil {
		return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeWorkspaceGuestRemoveFailed,
			"Couldn't remove the guests.", "workspace_guest_removal", "guests", errorCodeWorkspaceGuestRemoveFailed, err)
	}
	response := workspaceGuestRemoveResponse{WorkspaceID: workspaceID}
	change := func(txApp core.App) error {
		authorization, err := authorizeWorkspaceGuestRemoval(txApp, user.Id, workspaceID, keys)
		if err != nil {
			return err
		}
		removed, err := withdrawWorkspaceGuests(txApp, authorization, user.Id, keys)
		if err != nil {
			return err
		}
		if userKeyAsksWhereItActs(event) {
			if err := refuseNotWorkspaceGuests(txApp, workspaceID, named, removed); err != nil {
				return err
			}
		}
		response.Removed = len(removed)
		return nil
	}
	// A key's call asks its person only for a removal that would be made
	// (user_key_acting_ask.go), never about someone who isn't a guest.
	err = rehearseBeforeAsking(event, change)
	if err == nil {
		if asked, askErr := askBeforeActing(event); asked {
			return askErr
		}
		err = event.App.RunInTransaction(change)
	}
	if errors.Is(err, errWorkspaceGuestRemoveInvalid) {
		return apiError(event, http.StatusBadRequest, errorCodeWorkspaceGuestRemoveInvalid, refusalMessage("Check the guests to remove.", refusalReason(err)))
	}
	if isPermissionDenied(err) {
		return workspaceOwnersOnly(event, user.Id, workspaceID, "Only the workspace's owners remove its guests.", workspaceNotFound(event))
	}
	if err != nil {
		if storageError, ok := persistentWriteStorageAPIError(event, err, persistentWriteWorkspaceMemberRevoke, "guest-removal"); ok {
			return storageError
		}
		return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeWorkspaceGuestRemoveFailed,
			"Couldn't remove the guests.", "workspace_guest_removal", "withdraw", errorCodeWorkspaceGuestRemoveFailed, err)
	}
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusOK, response)
}

// authorizeWorkspaceGuestRemoval admits the workspace's owners to take any
// of its guests out, and a guest to take themselves out: their 설정 › 일반 ›
// "워크스페이스 나가기", which a guest has as a member does. A member
// asking for
// themselves takes nothing (withdrawWorkspaceGuests): they leave as members do.
func authorizeWorkspaceGuestRemoval(app core.App, actorID, workspaceID string, keys []string) (workspaceAuthorization, error) {
	authorization, err := authorizeWorkspace(app, actorID, workspaceID, permissionWorkspaceOwner)
	if !isPermissionDenied(err) || len(keys) != 1 || keys[0] != actorID {
		return authorization, err
	}
	return authorizeWorkspaceReader(app, actorID, workspaceID)
}

// normalizedWorkspaceGuestKeys are the guests asked for, each once, as the
// directory names them; there is at least one and at most a directory window.
func normalizedWorkspaceGuestKeys(raw []string) ([]string, bool) {
	if len(raw) == 0 || len(raw) > maxWorkspaceGuestRemovals {
		return nil, false
	}
	seen := map[string]bool{}
	keys := make([]string, 0, len(raw))
	for _, value := range raw {
		key := normalizedWorkspaceGuestKey(value)
		if key == "" || len(key) > 512 {
			return nil, false
		}
		if !seen[key] {
			seen[key] = true
			keys = append(keys, key)
		}
	}
	return keys, true
}

// withdrawWorkspaceGuests takes the workspace's page shares from those of the
// keys who are its guests now, as the directory finds them
// (workspaceGuestSharesSQL), and says which there were: a key that names
// a member, the owner or no one takes nothing.
func withdrawWorkspaceGuests(txApp core.App, authorization workspaceAuthorization, actorID string, keys []string) ([]string, error) {
	encoded, err := json.Marshal(keys)
	if err != nil {
		return nil, err
	}
	guests := []struct {
		Key       string  `db:"guest_key"`
		AccountID *string `db:"account_id"`
	}{}
	if err := txApp.DB().NewQuery(workspaceGuestSharesSQL + `
		SELECT [[guest_key]], MAX([[account_id]]) AS [[account_id]] FROM [[guest_share]]
		WHERE [[guest_key]] IN (SELECT [[value]] FROM json_each({:keys}))
		GROUP BY [[guest_key]] ORDER BY [[guest_key]]
	`).Bind(dbx.Params{"workspaceId": authorization.WorkspaceID, "keys": string(encoded)}).All(&guests); err != nil {
		return nil, err
	}
	now, removed := time.Now().UTC().UnixMilli(), make([]string, 0, len(guests))
	for _, guest := range guests {
		removed = append(removed, guest.Key)
		params := dbx.Params{"workspaceId": authorization.WorkspaceID}
		statements := []string{}
		targetType, targetID := "user", ""
		if guest.AccountID != nil {
			params["account"], targetID = *guest.AccountID, *guest.AccountID
			// They leave as a member does: kept as taken out, which the links made before go by
			// (workspace_taken_out.go), with what the page rules gave them and the membership waiting for them.
			way := workspaceLeftRemoved
			if targetID == actorID {
				way = workspaceLeftBySelf
			}
			if err := clearWorkspacePlacesAfterLeaving(txApp, authorization.WorkspaceID, way, targetID); err != nil {
				return nil, err
			}
			if err := takeSharesFromAccount(txApp, `+[[workspace_id]] = {:workspaceId}`, params, targetID == actorID); err != nil {
				return nil, err
			}
			statements = append(statements,
				`DELETE FROM {{leafen_page_share_access_pending}} WHERE [[workspace_id]] = {:workspaceId} AND [[principal_id]] = {:account}`)
		} else {
			address, isEmail := strings.CutPrefix(guest.Key, "email:")
			if !isEmail || address == "" {
				return nil, errWorkspaceGuestRemoveInvalid
			}
			params["address"], targetType, targetID = address, "email", address
			for _, holder := range []shareHolder{pageShareHolder, databaseShareHolder} {
				statements = append(statements, `DELETE FROM {{`+holder.table+`}} WHERE [[workspace_id]] = {:workspaceId}
				AND [[principal_type]] = 'email' AND lower(trim([[principal_id]])) = {:address}`)
			}
		}
		for _, statement := range statements {
			if _, err := txApp.DB().NewQuery(statement).Bind(params).Execute(); err != nil {
				return nil, err
			}
		}
		if err := recordOrganizationAuditEvent(txApp, organizationAuditEvent{
			OrganizationID: authorization.Organization.OrganizationID, WorkspaceID: authorization.WorkspaceID,
			ActorID: actorID, Action: "workspace_guest.remove", TargetType: targetType, TargetID: targetID, OccurredAt: now,
		}); err != nil {
			return nil, err
		}
	}
	return removed, nil
}
