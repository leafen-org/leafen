package app

import (
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
)

// An internal connection's token, as Notion's "내부 통합 시크릿": made with the
// connection, shown to its owners any time ("보기") and made again ("새로
// 만들기"), when the old one stops at once or in seven days. It is checked
// by its hash and kept sealed with a key file of its own beside the
// database, so a copy of the database alone doesn't give it away (judgement
// principles 3 and 5).

const (
	internalConnectionTokenKeyDirectory     = ".secrets"
	internalConnectionTokenKeyFilename      = "notion-internal-connection.key"
	internalConnectionTokenKeyRecoveryFile  = "notion-internal-connection.key.v0-recovery"
	internalConnectionTokenKeyFormatVersion = 1
)

var internalConnectionTokenKeyMutex sync.Mutex

func internalConnectionTokenKey(app core.App) (string, error) {
	return loadOrCreateVersionedSecretFile(versionedSecretFileConfig{
		Directory: filepath.Join(app.DataDir(), internalConnectionTokenKeyDirectory),
		Filename:  internalConnectionTokenKeyFilename, RecoveryFilename: internalConnectionTokenKeyRecoveryFile,
		FormatVersion: internalConnectionTokenKeyFormatVersion, Mutex: &internalConnectionTokenKeyMutex,
		Failure: func() error {
			return errors.New(errorCodeInternalConnectionFailed)
		},
	})
}

// renewInternalConnectionToken makes the token again. The old one stops at
// once, or works seven more days (notion_internal_connection_token_grace.go),
// as the person chose; a request that names neither stops it at once.
func renewInternalConnectionToken(event *core.RequestEvent) error {
	stored, err := managedInternalConnection(event)
	if err != nil {
		return internalConnectionError(event, err, "token")
	}
	input := struct {
		RevokeOld string `json:"revokeOld"`
	}{}
	if err := event.BindBody(&input); err != nil {
		return internalConnectionError(event, bodyRefusal(errInternalConnectionInvalid, "token refresh", err), "token-bind")
	}
	if input.RevokeOld != "" && input.RevokeOld != "now" && input.RevokeOld != "later" {
		return internalConnectionError(event, refuse(errInternalConnectionInvalid, "revokeOld is now or later, not %q", input.RevokeOld), "token-bind")
	}
	// An agent that read what came from outside asks before it has a new one (outside_made_ways.go).
	if held, answer := heldBeforeKey(event, keySaysInternal, stored.ID, stored.Name); held {
		return answer
	}
	// The token it had stops, now or after a while, as the screen's
	// confirmation says: a key's call asks its person once the request reads
	// (user_key_acting_ask.go).
	if asked, askErr := askBeforeActing(event); asked {
		return askErr
	}
	now := time.Now().UTC().UnixMilli()
	// The new token lives as the connection's "새 토큰 만료일" says, from now,
	// within what the organization holds keys to now
	// (notion_internal_connection_token_lifetime.go).
	expiresAt, err := internalConnectionExpiry(event.App, stored.WorkspaceID, now, stored.TokenLifetime)
	if err != nil {
		return internalConnectionError(event, err, "token-expiry")
	}
	secret, err := newInternalConnectionSecret()
	if err != nil {
		return internalConnectionError(event, err, "token-secret")
	}
	sealed, err := sealInternalConnectionSecret(event.App, secret)
	if err != nil {
		return internalConnectionError(event, err, "token-seal")
	}
	until := int64(0)
	if input.RevokeOld == "later" {
		// Within the days its organization holds keys to from its own making, none where it refuses it (key_refresh_left.go).
		left := refreshLeftKey{MadeAt: max(stored.CreatedAt, stored.TokenMadeAt), ExpiresAt: stored.ExpiresAt}
		until, err = refreshLeftUntil(event.App, []string{stored.WorkspaceID}, left, now, internalConnectionRevokeLaterMillis)
		if err != nil {
			return internalConnectionError(event, err, "token-expiry")
		}
		// No later than its own end, as Notion's refresh leaves it.
		if until = internalConnectionRefreshLeftUntil(until, stored.ExpiresAt); until <= now {
			until = 0
		}
	}
	// The token it had becomes the one that works until then, kept with its
	// life; one kept from an earlier refresh stops now.
	if _, err := event.App.DB().NewQuery(`UPDATE {{leafen_notion_internal_connections}}
		SET [[previous_token_hash]] = CASE WHEN {:until} > 0 THEN [[token_hash]] ELSE '' END, [[previous_token_until]] = {:until},
			[[previous_token_made_at]] = CASE WHEN {:until} > 0 THEN [[token_made_at]] ELSE 0 END,
			[[previous_token_expires_at]] = CASE WHEN {:until} > 0 THEN [[expires_at]] ELSE 0 END,
			[[token_hash]] = {:hash}, [[token_hint]] = {:hint}, [[token_sealed]] = {:sealed}, [[token_made_at]] = {:now},
			[[expires_at]] = {:expires}, [[token_used_at]] = 0, [[previous_token_exchanged]] = 0, [[updated_at]] = {:now}
		WHERE [[id]] = {:id}`).Bind(dbx.Params{
		"hash": notionPersonalAccessTokenHash(secret), "hint": internalConnectionTokenHint(secret), "sealed": sealed,
		"now": now, "until": until, "expires": expiresAt, "id": stored.ID,
	}).Execute(); err != nil {
		return internalConnectionError(event, err, "token")
	}
	// Whoever had the one before has it no more once that ends.
	if err := noteInternalConnectionKeyWith(event, stored, until == 0); err != nil {
		return internalConnectionError(event, err, "token")
	}
	// Its page shows whether the policy still refuses the new token.
	stored.TokenHint, stored.TokenMadeAt, stored.PreviousUntil, stored.ExpiresAt = internalConnectionTokenHint(secret), now, until, expiresAt
	stored.PreviousSwapped = false
	response, err := internalConnectionAnswerOf(event.App, stored)
	if err != nil {
		return internalConnectionError(event, err, "token-read")
	}
	response.Secret = secret
	return event.JSON(http.StatusOK, response)
}

// noteInternalConnectionKeyWith keeps the agent this call gives the token to,
// if it is one's, and lets those go that had one that ended (alone).
func noteInternalConnectionKeyWith(event *core.RequestEvent, stored storedInternalConnection, alone bool) error {
	by, err := letInByOf(event)
	if err != nil {
		return err
	}
	return event.App.RunInTransaction(func(txApp core.App) error {
		if alone {
			if err := forgetKeyWith(txApp, stored.GrantID); err != nil {
				return err
			}
		}
		return by.noteKeyWith(txApp, stored.GrantID, stored.CreatorID)
	})
}

// internalConnectionExpiry is when a new connection's token made at made
// ends: the lifetime asked for ("": none), within what the workspace's
// organization holds keys to (organization_key_policy_tokens.go).
func internalConnectionExpiry(app core.App, workspaceID string, made int64, lifetime string) (int64, error) {
	expiresAt := int64(0)
	if lifetime != "" {
		grow, known := personalAccessTokenLifetimes[lifetime]
		if !known {
			return 0, refuse(errInternalConnectionInvalid, "a token lifetime (expiresIn, or tokenLifetime on a change) is 7d, 30d, 90d, 180d or 1y, or \"\" for none, not %q", lifetime)
		}
		expiresAt = grow(time.UnixMilli(made)).UnixMilli()
	}
	return notionTokenHeldExpiry(app, workspaceID, made, expiresAt)
}

// revealInternalConnectionToken shows the token to one of its owners, as
// Notion's "보기".
func revealInternalConnectionToken(event *core.RequestEvent) error {
	stored, err := managedInternalConnection(event)
	if err != nil {
		return internalConnectionError(event, err, "reveal")
	}
	sealed := ""
	if err := event.App.DB().NewQuery(`SELECT [[token_sealed]] FROM {{leafen_notion_internal_connections}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": stored.ID}).Row(&sealed); err != nil {
		return internalConnectionError(event, err, "reveal")
	}
	secret, err := openInternalConnectionSecret(event.App, sealed)
	if err != nil {
		return internalConnectionError(event, err, "reveal-open")
	}
	if held, answer := heldBeforeKey(event, keySaysInternal, stored.ID, stored.Name); held {
		return answer
	}
	if err := noteInternalConnectionKeyWith(event, stored, false); err != nil {
		return internalConnectionError(event, err, "reveal")
	}
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusOK, map[string]string{"secret": secret})
}

func sealInternalConnectionSecret(app core.App, secret string) (string, error) {
	key, err := internalConnectionTokenKey(app)
	if err != nil {
		return "", err
	}
	return security.Encrypt([]byte(secret), key)
}

func openInternalConnectionSecret(app core.App, sealed string) (string, error) {
	if sealed == "" {
		return "", errInternalConnectionNotFound
	}
	key, err := internalConnectionTokenKey(app)
	if err != nil {
		return "", err
	}
	// A token sealed with a key this server no longer has (a database moved
	// without its key file) can't be shown; making it again shows one.
	secret, err := security.Decrypt(sealed, key)
	if err != nil {
		return "", errInternalConnectionNotFound
	}
	return string(secret), nil
}

func newInternalConnectionSecret() (string, error) {
	random := make([]byte, internalConnectionSecretSize)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	return internalConnectionSecretPrefix + base64.RawURLEncoding.EncodeToString(random), nil
}

// internalConnectionTokenHint is what the page shows of a token after it
// is made: its start and last four.
func internalConnectionTokenHint(secret string) string {
	if len(secret) < 12 {
		return internalConnectionSecretPrefix
	}
	return secret[:len(internalConnectionSecretPrefix)+4] + "…" + secret[len(secret)-4:]
}

// resolveNotionInternalConnectionBearer reads an internal connection's
// token as its grant: its bot, scopes and page list, while its maker can
// act in the workspace.
func resolveNotionInternalConnectionBearer(event *core.RequestEvent, rawToken string) (notionOAuthBearerIdentity, bool, error) {
	if !strings.HasPrefix(rawToken, internalConnectionSecretPrefix) || strings.HasPrefix(rawToken, personalAccessTokenSecretPrefix) ||
		len(rawToken) > 128 {
		return notionOAuthBearerIdentity{}, false, nil
	}
	stored := internalConnectionTokenRow{}
	now := time.Now().UTC().UnixMilli()
	hash := notionPersonalAccessTokenHash(rawToken)
	// The token it had before a refresh works until its date; one an exchange
	// left, until the new one is first used.
	err := event.App.DB().NewQuery(`SELECT ` + internalConnectionTokenRowColumns + `
		FROM {{leafen_notion_internal_connections}}
		WHERE [[token_hash]] = {:hash} OR ` + partialIndexKey(`[[previous_token_hash]]`, ` = {:hash}`) + ` AND [[previous_token_until]] > {:now}
		LIMIT 1`).Bind(dbx.Params{"hash": hash, "now": now}).One(&stored)
	if errors.Is(err, sql.ErrNoRows) || err == nil && !stored.works(hash, now) {
		return notionOAuthBearerIdentity{}, false, nil
	}
	if err != nil {
		return notionOAuthBearerIdentity{}, false, err
	}
	// Its organization's key policy holds it as every key there: the token
	// presented, one a refresh left working by its own life (key_refresh_left.go).
	madeAt, endsAt := refreshLeftKey{stored.PreviousHash, stored.PreviousMadeAt, stored.PreviousEnds, stored.PreviousUntil}.
		lifeOf(hash, stored.TokenHash, stored.CreatedAt, stored.TokenMadeAt, stored.ExpiresAt)
	if refused, err := notionTokenPolicyRefuses(event, stored.WorkspaceID, madeAt, endsAt); err != nil || refused {
		return notionOAuthBearerIdentity{}, false, err
	}
	grant, found, err := findNotionOAuthGrantByID(event.App, stored.GrantID)
	if err != nil || !found || grant.Status != "active" {
		return notionOAuthBearerIdentity{}, false, err
	}
	if active, err := accountMayAct(event.App, stored.CreatorID); err != nil || !active {
		return notionOAuthBearerIdentity{}, false, err
	}
	if _, err := authorizeWorkspace(event.App, stored.CreatorID, stored.WorkspaceID, permissionWorkspaceRead); err != nil {
		if isPermissionDenied(err) {
			return notionOAuthBearerIdentity{}, false, nil
		}
		return notionOAuthBearerIdentity{}, false, err
	}
	resources, err := loadNotionOAuthGrantResources(event.App, grant.ID)
	if err != nil {
		return notionOAuthBearerIdentity{}, false, err
	}
	if err := markInternalConnectionTokenUsed(event.App, stored, hash, now); err != nil {
		return notionOAuthBearerIdentity{}, false, err
	}
	return notionOAuthBearerIdentity{
		PrincipalID: grant.OwnerID, ClientID: grant.ClientID, GrantID: grant.ID, GrantGeneration: grant.CredentialGeneration,
		WorkspaceID: grant.WorkspaceID, Scopes: strings.Fields(grant.Scope), ResourceIDs: resources, PageScoped: true,
	}, true, nil
}

// internalConnectionTokenHeld says whether an API token connection's token,
// for the grant, still stands: not ended, nor refused by its organization's
// key policy — its webhooks are sent while it does, as its token is taken.
// A grant that is no internal connection's stands.
func internalConnectionTokenHeld(app core.App, grant storedNotionOAuthGrant) bool {
	if !strings.HasPrefix(grant.ClientID, internalConnectionClientPrefix) {
		return true
	}
	stored := storedInternalConnection{}
	// dropped read: unread, the connection isn't sent this event — never one it may not see
	if err := app.DB().NewQuery(`SELECT [[workspace_id]], [[token_made_at]], [[expires_at]] FROM {{leafen_notion_internal_connections}}
		WHERE [[id]] = {:id}`).Bind(dbx.Params{"id": strings.TrimPrefix(grant.ClientID, internalConnectionClientPrefix)}).One(&stored); err != nil {
		return false
	}
	if stored.ExpiresAt > 0 && stored.ExpiresAt <= time.Now().UTC().UnixMilli() {
		return false
	}
	denial, err := organizationKeyDenialOf(app, []string{stored.WorkspaceID}, stored.TokenMadeAt, stored.ExpiresAt)
	return err == nil && denial == "" // dropped read: as above
}

// resolveNotionStaticTokenBearer reads a personal access token, or else an
// internal connection's token.
func resolveNotionStaticTokenBearer(event *core.RequestEvent, rawToken string) (notionOAuthBearerIdentity, bool, error) {
	identity, ok, err := resolveNotionPersonalAccessTokenBearer(event, rawToken)
	if err != nil || ok {
		return identity, ok, err
	}
	return resolveNotionInternalConnectionBearer(event, rawToken)
}
