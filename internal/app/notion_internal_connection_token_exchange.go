package app

import (
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/golang-jwt/jwt/v5"

	"leafen.org/leafen/internal/countwords"
)

// Token exchange for an API token connection, as Notion's (its token
// rotation guides, read 2026-12-09): a scheduled job sends the connection's
// current token to POST /v1/oauth/token with RFC 8693's token exchange grant
// and a client assertion — a JWT signed with the private key of one of the
// connection's signing keys (notion_internal_connection_signing_keys.go),
// RFC 7523's private_key_jwt — and gets a new token, living as the
// connection's "새 토큰 만료일" says. The old token keeps working until the
// new one is first used, so the job can store it first; exchanged again
// before then, it replaces the unused new one; a token never used counts as
// used once exchanged, and the one it replaced stops. A token a refresh on
// the page left working for a while isn't exchanged. Every failure of the
// assertion is invalid_client, saying nothing of which check failed; each
// connection makes 10 exchanges an hour, failed ones too, one at a time, and
// an address a few dozen assertions a minute.

const (
	tokenExchangeGrantType                 = "urn:ietf:params:oauth:grant-type:token-exchange"
	tokenExchangeAccessTokenType           = "urn:ietf:params:oauth:token-type:access_token"
	clientAssertionJWTBearerType           = "urn:ietf:params:oauth:client-assertion-type:jwt-bearer"
	internalConnectionExchangesPerHour     = 10
	internalConnectionAssertionsPerMinute  = 30
	internalConnectionAssertionSkew        = int64(30)
	internalConnectionAssertionLongestLife = int64(5 * 60)
	internalConnectionExchangeStoreKey     = "leafenInternalConnectionExchanges"
)

type internalConnectionExchanges struct {
	perConnection *requestWindowLimiter
	perAddress    *requestWindowLimiter
	busy          sync.Map
}

func internalConnectionExchangesOf(app core.App) *internalConnectionExchanges {
	return app.Store().GetOrSet(internalConnectionExchangeStoreKey, func() any {
		return &internalConnectionExchanges{
			perConnection: newRequestWindowLimiter(internalConnectionExchangesPerHour, time.Hour),
			perAddress:    newRequestWindowLimiter(internalConnectionAssertionsPerMinute, time.Minute),
		}
	}).(*internalConnectionExchanges)
}

// internalConnectionTokenRow is what a token's check reads of its connection.
type internalConnectionTokenRow struct {
	storedInternalConnection
	TokenHash      string `db:"token_hash"`
	TokenUsedAt    int64  `db:"token_used_at"`
	PreviousHash   string `db:"previous_token_hash"`
	PreviousMadeAt int64  `db:"previous_token_made_at"`
	PreviousEnds   int64  `db:"previous_token_expires_at"`
}

const internalConnectionTokenRowColumns = `[[id]], [[workspace_id]], [[creator_id]], [[grant_id]], [[name]], [[token_made_at]],
	[[expires_at]], [[created_at]], [[client_id]], [[token_lifetime]], [[token_hash]], [[token_used_at]], [[previous_token_hash]],
	[[previous_token_made_at]], [[previous_token_expires_at]], [[previous_token_until]], [[previous_token_exchanged]]`

// works says whether the token of this hash works now: the current one
// until its end; one a refresh left until its date; one an exchange left
// while the new one hasn't been used, until its own end.
func (row internalConnectionTokenRow) works(hash string, now int64) bool {
	switch {
	case hash == row.TokenHash:
		return row.ExpiresAt == 0 || row.ExpiresAt > now
	case hash != row.PreviousHash || row.PreviousUntil <= now:
		return false
	case row.PreviousSwapped:
		return row.TokenUsedAt == 0 && (row.PreviousEnds == 0 || row.PreviousEnds > now)
	}
	return true
}

// markInternalConnectionTokenUsed notes a token's first use: a new token's
// first call stops the one an exchange left working beside it.
func markInternalConnectionTokenUsed(app core.App, row internalConnectionTokenRow, hash string, now int64) error {
	if hash != row.TokenHash || row.TokenUsedAt != 0 {
		return nil
	}
	_, err := app.DB().NewQuery(`UPDATE {{leafen_notion_internal_connections}} SET [[token_used_at]] = {:now},
			[[previous_token_hash]] = CASE WHEN [[previous_token_exchanged]] = 1 THEN '' ELSE [[previous_token_hash]] END,
			[[previous_token_until]] = CASE WHEN [[previous_token_exchanged]] = 1 THEN 0 ELSE [[previous_token_until]] END,
			[[previous_token_made_at]] = CASE WHEN [[previous_token_exchanged]] = 1 THEN 0 ELSE [[previous_token_made_at]] END,
			[[previous_token_expires_at]] = CASE WHEN [[previous_token_exchanged]] = 1 THEN 0 ELSE [[previous_token_expires_at]] END,
			[[previous_token_exchanged]] = 0
		WHERE [[id]] = {:id} AND [[token_hash]] = {:hash} AND [[token_used_at]] = 0`).
		Bind(dbx.Params{"now": max(now, 1), "id": row.ID, "hash": hash}).Execute()
	return err
}

// tokenExchangeFailure is a token exchange's answer as Notion's token
// endpoint gives one: its error, what to do for most, and the request's ID.
type tokenExchangeFailure struct {
	status      int
	code        string
	description string
	retryAfter  time.Duration
}

func (failure *tokenExchangeFailure) Error() string { return failure.code }

var errTokenExchangeClient = &tokenExchangeFailure{status: http.StatusUnauthorized, code: "invalid_client"}

func tokenExchangeInvalid(description string) error {
	return &tokenExchangeFailure{status: http.StatusBadRequest, code: "invalid_request", description: description}
}

func writeTokenExchangeFailure(event *core.RequestEvent, err error) error {
	failure := &tokenExchangeFailure{}
	if !errors.As(err, &failure) {
		failure = &tokenExchangeFailure{status: http.StatusInternalServerError, code: "server_error",
			description: "The token couldn't be exchanged. Retry shortly."}
	}
	return writeNotionOAuthEndpointFailure(event, failure, err, diagnosticSourcePosition(1))
}

func retryAfterSeconds(wait time.Duration) int {
	return max(int(math.Ceil(wait.Seconds())), 1)
}

// exchangeInternalConnectionToken answers a token exchange: the assertion
// first, then the request, then the token.
func exchangeInternalConnectionToken(event *core.RequestEvent, body map[string]any) error {
	exchanges := internalConnectionExchangesOf(event.App)
	now := time.Now().UTC()
	if admitted, wait := exchanges.perAddress.admit(requestLimitAddress(event.RealIP()), now); !admitted {
		return writeTokenExchangeFailure(event, &tokenExchangeFailure{status: http.StatusTooManyRequests, code: "rate_limited",
			description: countwords.Sprintf("Too many client assertion attempts. Retry in %d seconds.", retryAfterSeconds(wait)), retryAfter: wait})
	}
	row, err := internalConnectionOfAssertion(event, body, now)
	if err != nil {
		if errors.Is(err, errTokenExchangeClient) {
			return writeTokenExchangeFailure(event, errTokenExchangeClient)
		}
		return writeTokenExchangeFailure(event, err)
	}
	if admitted, wait := exchanges.perConnection.admit(row.ID, now); !admitted {
		return writeTokenExchangeFailure(event, &tokenExchangeFailure{status: http.StatusTooManyRequests, code: "rate_limited",
			description: countwords.Sprintf("Too many token exchange requests for this connection. Retry in %d seconds.", retryAfterSeconds(wait)),
			retryAfter:  wait})
	}
	if _, running := exchanges.busy.LoadOrStore(row.ID, true); running {
		return writeTokenExchangeFailure(event, tokenExchangeInvalid("Another token exchange for this connection is in progress. Retry shortly."))
	}
	defer exchanges.busy.Delete(row.ID)
	for _, field := range []string{"subject_token", "subject_token_type"} {
		if notionOAuthString(body, field) == "" {
			return writeTokenExchangeFailure(event, tokenExchangeInvalid(fmt.Sprintf("body failed validation: body.%s should be defined, instead was `undefined`.", field)))
		}
	}
	if given := notionOAuthString(body, "subject_token_type"); given != tokenExchangeAccessTokenType {
		return writeTokenExchangeFailure(event, tokenExchangeInvalid(fmt.Sprintf(
			"body failed validation: body.subject_token_type should be `%s`, instead was `%s`.", tokenExchangeAccessTokenType, given)))
	}
	return swapInternalConnectionToken(event, row, notionOAuthString(body, "subject_token"), now.UnixMilli())
}

// internalConnectionOfAssertion checks the client assertion and gives the
// connection it names, or errTokenExchangeClient for any failure.
func internalConnectionOfAssertion(event *core.RequestEvent, body map[string]any, now time.Time) (internalConnectionTokenRow, error) {
	row := internalConnectionTokenRow{}
	assertion := notionOAuthString(body, "client_assertion")
	if strings.TrimSpace(event.Request.Header.Get("Authorization")) != "" || assertion == "" ||
		notionOAuthString(body, "client_assertion_type") != clientAssertionJWTBearerType {
		return row, errTokenExchangeClient
	}
	unverified := jwt.MapClaims{}
	token, _, err := jwt.NewParser().ParseUnverified(assertion, unverified)
	if err != nil {
		return row, errTokenExchangeClient
	}
	issuer, _ := unverified["iss"].(string)
	subject, _ := unverified["sub"].(string)
	if issuer == "" || subject != issuer || len(issuer) > 64 {
		return row, errTokenExchangeClient
	}
	if given := notionOAuthString(body, "client_id"); given != "" && given != issuer {
		return row, errTokenExchangeClient
	}
	err = event.App.DB().NewQuery(`SELECT ` + internalConnectionTokenRowColumns + ` FROM {{leafen_notion_internal_connections}}
		WHERE ` + partialIndexKey(`[[client_id]]`, ` = {:client}`) + ` LIMIT 1`).Bind(dbx.Params{"client": issuer}).One(&row)
	if errors.Is(err, sql.ErrNoRows) {
		return row, errTokenExchangeClient
	}
	if err != nil {
		return row, err
	}
	keys, err := loadInternalConnectionSigningKeys(event.App, row.ID, true)
	if err != nil {
		return row, err
	}
	kid, _ := token.Header["kid"].(string)
	verified := ""
	for _, key := range keys {
		if kid != "" && kid != key.KeyID {
			continue
		}
		public, err := signingKeyPublic(key)
		if err != nil {
			continue
		}
		claims := jwt.MapClaims{}
		_, err = jwt.NewParser(jwt.WithValidMethods([]string{key.Algorithm}), jwt.WithoutClaimsValidation()).
			ParseWithClaims(assertion, claims, func(*jwt.Token) (any, error) { return public, nil })
		if err == nil {
			verified = key.ID
			break
		}
	}
	if verified == "" {
		return row, errTokenExchangeClient
	}
	if err := checkInternalConnectionAssertionClaims(event, unverified, now); err != nil {
		return row, err
	}
	// Each assertion is taken once: its ID is kept until it can't be valid.
	jti, _ := unverified["jti"].(string)
	expires, _ := unverified["exp"].(float64)
	err = event.App.RunInTransaction(func(txApp core.App) error {
		if _, err := txApp.DB().NewQuery(`DELETE FROM {{` + internalConnectionAssertionsTable + `}} WHERE [[ends_at]] < {:now}`).
			Bind(dbx.Params{"now": now.Unix()}).Execute(); err != nil {
			return err
		}
		result, err := txApp.DB().NewQuery(`INSERT OR IGNORE INTO {{` + internalConnectionAssertionsTable + `}}
			([[connection_id]], [[assertion_id]], [[ends_at]]) VALUES ({:id}, {:jti}, {:ends})`).
			Bind(dbx.Params{"id": row.ID, "jti": jti, "ends": int64(expires) + internalConnectionAssertionSkew}).Execute()
		if err != nil {
			return err
		}
		if taken, _ := result.RowsAffected(); taken == 0 {
			return errTokenExchangeClient
		}
		_, err = txApp.DB().NewQuery(`UPDATE {{` + internalConnectionSigningKeysTable + `}} SET [[last_used_at]] = {:now} WHERE [[id]] = {:key}`).
			Bind(dbx.Params{"now": now.UnixMilli(), "key": verified}).Execute()
		return err
	})
	return row, err
}

// checkInternalConnectionAssertionClaims checks the assertion is for this
// server's token endpoint, made now, short-lived and named: aud, iat, exp
// (at most five minutes after iat, thirty seconds of clocks allowed) and jti.
func checkInternalConnectionAssertionClaims(event *core.RequestEvent, claims jwt.MapClaims, now time.Time) error {
	origin, err := answeredAtOrigin(event.Request)
	if err != nil {
		return err
	}
	audiences, err := claims.GetAudience()
	if err != nil {
		return errTokenExchangeClient
	}
	aimed := false
	for _, audience := range audiences {
		if sameServerResource(audience, origin+notionAPIOAuthTokenPath) {
			aimed = true
		}
	}
	issued, issuedOK := claims["iat"].(float64)
	expires, expiresOK := claims["exp"].(float64)
	jti, _ := claims["jti"].(string)
	seconds := now.Unix()
	if !aimed || !issuedOK || !expiresOK || int64(issued) > seconds+internalConnectionAssertionSkew ||
		int64(expires) < seconds-internalConnectionAssertionSkew || int64(expires)-int64(issued) > internalConnectionAssertionLongestLife ||
		jti == "" || len(jti) > internalConnectionKeyIDMaxLength {
		return errTokenExchangeClient
	}
	return nil
}

// swapInternalConnectionToken gives the new token for the subject token:
// the current one — which counts as used, the one it replaced stopping — or
// one an exchange left working while its new token is unused, which replaces
// that unused one. Any other is "Invalid subject token".
func swapInternalConnectionToken(event *core.RequestEvent, row internalConnectionTokenRow, subject string, now int64) error {
	hash := notionPersonalAccessTokenHash(subject)
	current := subtle.ConstantTimeCompare([]byte(hash), []byte(row.TokenHash)) == 1
	again := !current && row.PreviousSwapped && row.TokenUsedAt == 0 && hash == row.PreviousHash
	if !current && !again || !row.works(hash, now) {
		return writeTokenExchangeFailure(event, tokenExchangeInvalid("Invalid subject token"))
	}
	madeAt, endsAt := row.TokenMadeAt, row.ExpiresAt
	if again {
		madeAt, endsAt = row.PreviousMadeAt, row.PreviousEnds
	}
	// The subject token must stand as a call with it would: its
	// organization's key policy, its grant and its maker.
	if refused, err := notionTokenPolicyRefuses(event, row.WorkspaceID, madeAt, endsAt); err != nil || refused {
		return writeTokenExchangeFailure(event, errors.Join(err, tokenExchangeInvalid("Invalid subject token")))
	}
	grant, found, err := findNotionOAuthGrantByID(event.App, row.GrantID)
	if err != nil {
		return writeTokenExchangeFailure(event, err)
	}
	if active, err := accountMayAct(event.App, row.CreatorID); err != nil || !found || grant.Status != "active" || !active {
		return writeTokenExchangeFailure(event, errors.Join(err, tokenExchangeInvalid("Invalid subject token")))
	}
	expiresAt, err := internalConnectionExpiry(event.App, row.WorkspaceID, now, row.TokenLifetime)
	if err != nil {
		return writeTokenExchangeFailure(event, errors.Join(err, tokenExchangeInvalid("Invalid subject token")))
	}
	secret, err := newInternalConnectionSecret()
	if err != nil {
		return writeTokenExchangeFailure(event, err)
	}
	sealed, err := sealInternalConnectionSecret(event.App, secret)
	if err != nil {
		return writeTokenExchangeFailure(event, err)
	}
	// The current token becomes the one left working; exchanged again, the
	// one left stays and only the unused new one is replaced.
	query := `UPDATE {{leafen_notion_internal_connections}} SET `
	if current {
		query += `[[previous_token_hash]] = [[token_hash]], [[previous_token_made_at]] = [[token_made_at]],
			[[previous_token_expires_at]] = [[expires_at]],
			[[previous_token_until]] = CASE WHEN [[expires_at]] > 0 THEN [[expires_at]] ELSE {:noEnd} END, [[previous_token_exchanged]] = 1, `
	}
	result, err := event.App.DB().NewQuery(query + `[[token_hash]] = {:hash}, [[token_hint]] = {:hint}, [[token_sealed]] = {:sealed},
			[[token_made_at]] = {:now}, [[expires_at]] = {:expires}, [[token_used_at]] = 0, [[updated_at]] = {:now}
		WHERE [[id]] = {:id} AND [[token_hash]] = {:was}`).Bind(dbx.Params{
		"noEnd": internalConnectionNoEnd, "hash": notionPersonalAccessTokenHash(secret), "hint": internalConnectionTokenHint(secret),
		"sealed": sealed, "now": now, "expires": expiresAt, "id": row.ID, "was": row.TokenHash,
	}).Execute()
	if err != nil {
		return writeTokenExchangeFailure(event, err)
	}
	if changed, _ := result.RowsAffected(); changed == 0 {
		return writeTokenExchangeFailure(event, tokenExchangeInvalid("Invalid subject token"))
	}
	return writeTokenExchangeAnswer(event, grant, secret, expiresAt, now)
}

func writeTokenExchangeAnswer(event *core.RequestEvent, grant storedNotionOAuthGrant, secret string, expiresAt, now int64) error {
	workspace, err := event.App.FindRecordById(workspacesCollection, grant.WorkspaceID)
	if err != nil {
		return writeTokenExchangeFailure(event, err)
	}
	workspaceID, err := notionCompatibleWorkspaceID(grant.WorkspaceID)
	if err != nil {
		return writeTokenExchangeFailure(event, err)
	}
	answer := notionOrderedObject{
		{key: "access_token", value: secret}, {key: "token_type", value: "bearer"},
		{key: "issued_token_type", value: tokenExchangeAccessTokenType},
	}
	// None where the token doesn't end, as Notion's leaves it out.
	if expiresAt > 0 {
		answer = append(answer, notionOrderedMember{key: "expires_in", value: oauthExpiresIn(expiresAt, now)})
	}
	answer = append(answer,
		notionOrderedMember{key: "bot_id", value: notionOAuthBotID(grant.ID)},
		notionOrderedMember{key: "workspace_id", value: workspaceID},
		notionOrderedMember{key: "workspace_name", value: workspace.GetString("name")},
		notionOrderedMember{key: "workspace_icon", value: nil},
		notionOrderedMember{key: "owner", value: notionOrderedObject{{key: "type", value: "workspace"}, {key: "workspace", value: true}}},
		notionOrderedMember{key: "duplicated_template_id", value: nil},
		notionOrderedMember{key: "request_id", value: notionRequestID(event)},
	)
	event.Response.Header().Set("Cache-Control", "no-store")
	event.Response.Header().Set("Pragma", "no-cache")
	return event.JSON(http.StatusOK, answer)
}
