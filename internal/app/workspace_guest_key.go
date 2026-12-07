package app

import (
	"database/sql"
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// workspaceGuestKeyOf is the guest a request names, as the directory keys
// them (guest_key, guestSharesSQL): a key as the directory gives it — an
// account id, or "email:" and an address — or an address as written, which
// is the account whose address counts in the workspace, proven or trusted
// there (account_email_workspace_trust.go), as a page shared with it opens to
// that account, else the address itself, a guest who hasn't taken the
// invitation yet. The guest list names such a guest by their email alone,
// and an agent asking for their pages or removing them by it read none
// before: the address was taken for an account id.
func workspaceGuestKeyOf(app core.App, workspaceID, raw string) (string, error) {
	key := normalizedWorkspaceGuestKey(raw)
	if key == "" || strings.HasPrefix(key, "email:") || !strings.Contains(key, "@") {
		return key, nil
	}
	address := strings.ToLower(key)
	account := ""
	err := app.DB().NewQuery(`SELECT [[email]].[[user_id]] FROM {{leafen_account_emails}} [[email]]
		WHERE lower(trim([[email]].[[email]])) = {:address} AND ` + provenAccountEmailInSQL("[[email]].", "{:workspaceId}") + `
		ORDER BY [[email]].[[user_id]] LIMIT 1`).Bind(dbx.Params{"address": address, "workspaceId": workspaceID}).Row(&account)
	if errors.Is(err, sql.ErrNoRows) {
		return "email:" + address, nil
	}
	if err != nil {
		return "", err
	}
	return account, nil
}

// workspaceGuestKeysOf are the guests a removal names, each once, by
// workspaceGuestKeyOf.
func workspaceGuestKeysOf(app core.App, workspaceID string, keys []string) ([]string, error) {
	seen := map[string]bool{}
	resolved := make([]string, 0, len(keys))
	for _, raw := range keys {
		key, err := workspaceGuestKeyOf(app, workspaceID, raw)
		if err != nil {
			return nil, err
		}
		if !seen[key] {
			seen[key] = true
			resolved = append(resolved, key)
		}
	}
	return resolved, nil
}
