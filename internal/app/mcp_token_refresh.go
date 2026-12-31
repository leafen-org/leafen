package app

import (
	"errors"
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// refreshMCPToken makes its key again. The old key stops at once, or works
// seven more days for the agents to be given the new one: "7일 후에 철회" ·
// "즉시 철회".
func refreshMCPToken(event *core.RequestEvent, stored storedMCPToken) (string, error) {
	input := struct {
		RevokeOld string `json:"revokeOld"`
	}{}
	if err := event.BindBody(&input); err != nil || input.RevokeOld != "now" && input.RevokeOld != "later" {
		return "", refuse(errMCPTokenInvalid, "%s", firstNonempty(requestBodyProblem("token refresh", err), fmt.Sprintf("revokeOld is now or later, not %.80q", input.RevokeOld)))
	}
	// An OAuth connection's agent renews its own access.
	if stored.OAuthClientID != "" || stored.OAuthResource != "" {
		return "", refuse(errMCPTokenInvalid, "this connection's agent renews its own access")
	}
	// A key making it again asks, as its old key's end can't be undone.
	if asked, err := askBeforeActing(event); asked {
		return "", errors.Join(errUserKeyAsked, err)
	}
	key, hash, err := newHashedMCPToken("lmc_")
	if err != nil {
		return "", err
	}
	sealed, err := encryptAdministratorSetting(event.App, cipherMCPToken, key)
	if err != nil {
		return "", err
	}
	now := time.Now().UnixMilli()
	// The new key lives as long as the life last chosen for the one it
	// replaces, from now (mcp_token_lifetime.go).
	workspaceIDs, err := loadMCPConnectionWorkspaces(event.App, stored.ID)
	if err != nil {
		return "", err
	}
	expiresAt, err := mcpTokenRenewedExpiry(event.App, workspaceIDs, mcpKeyLifeFrom(stored.Created, stored.TokenMadeAt, stored.KeyLifeFrom),
		stored.ExpiresAt, now)
	if err != nil {
		return "", err
	}
	// Where no organization of its workspaces takes a key now — keys turned
	// off — it isn't made again, as an API token connection's isn't
	// (notionTokenHeldExpiry): its page hears why at the press, rather than
	// getting a key that wouldn't work.
	if taking, refusal, err := organizationKeyTaking(event.App, workspaceIDs, now, expiresAt); err != nil {
		return "", err
	} else if len(taking) == 0 && refusal != "" {
		return "", userKeyPolicyError{refusal}
	}
	// The key it replaces works seven more days, within the days its
	// organizations hold keys to from its own making (key_refresh_left.go).
	left := refreshLeftKey{MadeAt: max(stored.Created, stored.TokenMadeAt), ExpiresAt: stored.ExpiresAt}
	if input.RevokeOld == "later" {
		if left.Until, err = refreshLeftUntil(event.App, workspaceIDs, left, now, mcpTokenRevokeLaterMillis); err != nil {
			return "", err
		}
	}
	if left.Until == 0 {
		left = refreshLeftKey{}
	}
	err = event.App.RunInTransaction(func(tx core.App) error {
		if left.Until > 0 {
			if err := tx.DB().NewQuery(`SELECT [[token_hash]] FROM {{leafen_mcp_connections}} WHERE [[id]] = {:id}`).
				Bind(dbx.Params{"id": stored.ID}).Row(&left.Hash); err != nil {
				return err
			}
		}
		if _, err := tx.DB().Update(mcpConnectionsTable, dbx.Params{
			"token_hash": hash, "token_sealed": sealed, "token_made_at": now, "token_expires_at": expiresAt, "previous_token_hash": left.Hash,
			"previous_token_made_at": left.MadeAt, "previous_token_expires_at": left.ExpiresAt, "previous_token_until": left.Until,
		}, dbx.HashExp{"id": stored.ID}).Execute(); err != nil {
			return err
		}
		// Another agent's key made again by this one is with it now (outside_made_ways.go).
		if err := noteKeyMade(event, tx, stored.ID); err != nil {
			return err
		}
		// Sessions held open with the old key end now.
		notifyMCPCredentialRegistryAfterCommit(tx)
		return nil
	})
	return key, err
}
