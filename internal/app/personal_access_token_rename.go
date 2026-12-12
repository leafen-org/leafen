package app

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A personal access token takes a new name from its row's menu ("이름
// 바꾸기") — by whoever may revoke it: the person who made it, or the
// workspace's owner — and its lists and the API answer by that name at once.
// Its key, its status and its dates stay as they are.

const personalAccessTokenItemPath = personalAccessTokenCollectionPath + "/{tokenId}"

type personalAccessTokenRenameInput struct {
	Name string `json:"name"`
}

func registerPersonalAccessTokenRename(event *core.ServeEvent) {
	event.Router.PATCH(apiRoot+personalAccessTokenItemPath, renamePersonalAccessToken).
		Bind(apis.BodyLimit(personalAccessTokenBodyBytes))
}

func renamePersonalAccessToken(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	workspaceID, ok := personalAccessTokenWorkspaceID(event)
	tokenID := strings.TrimSpace(event.Request.PathValue("tokenId"))
	input := personalAccessTokenRenameInput{}
	if err := event.BindBody(&input); err != nil {
		return personalAccessTokenError(event, bodyRefusal(errPersonalAccessTokenInvalid, "personal access token", err), "rename-bind")
	}
	if !ok || !validNotionCompatibleInternalID(tokenID) {
		return personalAccessTokenError(event, errPersonalAccessTokenNotFound, "rename-validate")
	}
	name := strings.TrimSpace(input.Name)
	if name == "" || utf8.RuneCountInString(name) > personalAccessTokenMaxNameRunes {
		return personalAccessTokenError(event, refuse(errPersonalAccessTokenInvalid, "name is 1–%d characters", personalAccessTokenMaxNameRunes), "rename-validate")
	}
	release := acquireNotionPersonalAccessTokenLifecycleLock(tokenID)
	defer release()
	stored := storedNotionPersonalAccessToken{}
	err := event.App.RunInTransaction(func(txApp core.App) error {
		authorization, err := authorizeWorkspace(txApp, user.Id, workspaceID, permissionWorkspaceRead)
		if err != nil {
			return err
		}
		mine := dbx.Params{
			"tokenId": tokenID, "workspaceId": workspaceID, "userId": user.Id,
			"owner": authorization.Role == workspaceRoleOwner, "name": name, "now": time.Now().UTC().UnixMilli(),
		}
		renamed, err := txApp.DB().NewQuery(`
			UPDATE {{leafen_notion_personal_access_tokens}}
			SET [[name]] = {:name}, [[updated_at]] = {:now}
			WHERE [[id]] = {:tokenId} AND [[workspace_id]] = {:workspaceId}
				AND ({:owner} OR [[creator_id]] = {:userId})
		`).Bind(mine).Execute()
		if err != nil {
			return err
		}
		if count, err := renamed.RowsAffected(); err != nil || count == 0 {
			if err != nil {
				return err
			}
			return errPersonalAccessTokenNotFound
		}
		err = txApp.DB().NewQuery(`
			SELECT [[id]], [[workspace_id]], [[creator_id]], [[token_hash]], [[token_prefix]],
				[[name]], [[status]], [[capabilities_json]], [[credential_generation]],
				[[created_at]], [[expires_at]], [[last_used_at]], [[revoked_at]], [[updated_at]],
				[[status]] AS [[projected_status]]
			FROM {{leafen_notion_personal_access_tokens}}
			WHERE [[id]] = {:tokenId} AND [[workspace_id]] = {:workspaceId}
		`).Bind(mine).One(&stored)
		if errors.Is(err, sql.ErrNoRows) {
			return errPersonalAccessTokenNotFound
		}
		return err
	})
	if err != nil {
		return personalAccessTokenError(event, err, "rename")
	}
	return event.JSON(http.StatusOK, personalAccessTokenView(stored, time.Now().UTC().UnixMilli()))
}
