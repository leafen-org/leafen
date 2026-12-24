package organization

import (
	"database/sql"
	"errors"
	"strings"
	"time"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/crewjam/saml"
)

const (
	samlAssertionRetentionSeconds = 86400
	samlLifecycleCleanupBatchSize = 256
)

type storedSAMLRequest struct {
	ID           string `db:"id"`
	ProviderID   string `db:"provider_id"`
	RelayState   string `db:"relay_state"`
	AppReturn    string `db:"app_return"`
	AppChallenge string `db:"app_challenge"`
	ExpiresAt    int64  `db:"expires_at"`
	ConsumedAt   int64  `db:"consumed_at"`
	CreatedAt    int64  `db:"created_at"`
}

type storedSAMLCompletion struct {
	ID           string `db:"id"`
	ProviderID   string `db:"provider_id"`
	UserID       string `db:"user_id"`
	AppChallenge string `db:"app_challenge"`
	ExpiresAt    int64  `db:"expires_at"`
	ConsumedAt   int64  `db:"consumed_at"`
	// ProviderSecondFactor: the assertion named multi-factor authentication.
	ProviderSecondFactor int `db:"provider_second_factor"`
}

// samlResponseContext is what a SAML response answers: its provider, the
// request it answers and where to go after; AppReturn and AppChallenge are
// the app's when an app started it (auth_app_return.go).
type samlResponseContext struct {
	Provider     storedSAMLProvider
	RequestID    string
	RequestIDs   []string
	RelayState   string
	AppReturn    string
	AppChallenge string
	// Back is where the response came, the address the request named.
	Back         string
	IDPInitiated bool
}

func storeSAMLAuthenticationRequest(
	app core.App,
	providerID string,
	requestID string,
	relayState string,
	appReturn leafen.AuthAppReturn,
) error {
	now := time.Now().UTC()
	_, err := app.DB().Insert(leafen.SAMLRequestsTable, dbx.Params{
		"id": requestID, "provider_id": providerID, "relay_state": relayState,
		"app_return": appReturn.Address, "app_challenge": appReturn.Challenge,
		"expires_at":  now.Add(leafen.SAMLRequestTTLSeconds * time.Second).UnixMilli(),
		"consumed_at": 0, "created_at": now.UnixMilli(),
	}).Execute()
	return err
}

func resolveSAMLResponseContext(
	app core.App,
	envelope samlEnvelope,
) (samlResponseContext, error) {
	now := time.Now().UTC().UnixMilli()
	if envelope.InResponseTo != "" {
		request := storedSAMLRequest{}
		err := app.DB().NewQuery(`
			SELECT [[id]], [[provider_id]], [[relay_state]], [[app_return]], [[app_challenge]],
				[[expires_at]], [[consumed_at]], [[created_at]]
			FROM {{leafen_saml_requests}}
			WHERE [[id]] = {:id} AND [[consumed_at]] = 0 AND [[expires_at]] > {:now}
		`).Bind(dbx.Params{"id": envelope.InResponseTo, "now": now}).One(&request)
		if errors.Is(err, sql.ErrNoRows) {
			return samlResponseContext{}, newSAMLProtocolError(leafen.ErrorCodeSAMLRequestMismatch, "SAML request is missing, expired or consumed")
		}
		if err != nil {
			return samlResponseContext{}, err
		}
		provider, err := loadStoredSAMLProviderByID(app, request.ProviderID)
		if err != nil {
			if errors.Is(err, errSAMLProviderNotFound) {
				return samlResponseContext{}, newSAMLProtocolError(leafen.ErrorCodeSAMLRequestMismatch, "SAML response provider does not match its request")
			}
			return samlResponseContext{}, err
		}
		if provider.Enabled != 1 || provider.Issuer != strings.TrimSpace(envelope.Issuer.Value) {
			return samlResponseContext{}, newSAMLProtocolError(leafen.ErrorCodeSAMLRequestMismatch, "SAML response provider does not match its request")
		}
		context := samlResponseContext{
			Provider: provider, RequestID: request.ID, RequestIDs: []string{request.ID},
			RelayState: request.RelayState, AppReturn: request.AppReturn, AppChallenge: request.AppChallenge,
		}
		if err := validateSAMLEnvelopeCorrelation(envelope, context.RequestIDs, false); err != nil {
			return samlResponseContext{}, err
		}
		return context, nil
	}
	provider, err := loadStoredSAMLProviderByIssuer(app, strings.TrimSpace(envelope.Issuer.Value))
	if err != nil {
		if errors.Is(err, errSAMLProviderNotFound) {
			return samlResponseContext{}, newSAMLProtocolError(leafen.ErrorCodeSAMLRequestMismatch, "unsolicited SAML response is not enabled")
		}
		return samlResponseContext{}, err
	}
	if provider.Enabled != 1 || provider.AllowIDPInitiated != 1 {
		return samlResponseContext{}, newSAMLProtocolError(leafen.ErrorCodeSAMLRequestMismatch, "unsolicited SAML response is not enabled")
	}
	context := samlResponseContext{Provider: provider, RelayState: "/", IDPInitiated: true}
	if err := validateSAMLEnvelopeCorrelation(envelope, nil, true); err != nil {
		return samlResponseContext{}, err
	}
	return context, nil
}

func acceptSAMLAssertion(
	app core.App,
	responseContext samlResponseContext,
	assertion *saml.Assertion,
	assertionID string,
) (string, string, error) {
	completionCode, err := leafen.NewAuthProviderToken("lsc_", 32)
	if err != nil {
		return "", "", err
	}
	// A login a browser started is for that browser (internal/app/sign_in_returned.go).
	if responseContext.RequestID != "" && responseContext.AppReturn == "" {
		completionCode = leafen.LoginCodeFor(completionCode, responseContext.Back, responseContext.RequestID)
	}
	completionHash := leafen.HashAuthProviderToken(completionCode)
	relayState, err := validateSAMLRelayState(responseContext.RelayState)
	if err != nil {
		return "", "", err
	}
	// A first sign-in makes the account: its password no one knows is
	// hashed before the transaction (password_outside_transaction.go).
	var unknown *leafen.PreparedPassword
	if config, err := loadSAMLProviderConfig(app, responseContext.Provider); err == nil {
		if email, err := samlAssertionEmail(assertion, config.EmailAttribute); err == nil {
			unknown = scimUnknownPassword(app, email)
		}
	}
	err = app.RunInTransaction(func(txApp core.App) error {
		now := time.Now().UTC()
		if err := cleanupExpiredSAMLLifecycle(txApp, now.UnixMilli()); err != nil {
			return err
		}
		config, err := loadSAMLProviderConfig(txApp, responseContext.Provider)
		if err != nil {
			return err
		}
		email, err := samlAssertionEmail(assertion, config.EmailAttribute)
		if err != nil {
			return err
		}
		expiresAt := now.Add(leafen.SAMLCompletionTTLSeconds * time.Second).UnixMilli()
		user, err := authorizeSAMLIdentity(txApp, responseContext.Provider, email, unknown)
		var choice *leafen.AuthProviderChoice
		if errors.Is(err, leafen.ErrAddressHeldUnproven) {
			// Its person chooses first (enterprise_saml_choice.go).
			choice, err = samlAddressChoice(txApp, responseContext.Provider, email, user, completionHash, expiresAt)
		}
		if err != nil {
			return err
		}
		if err := keepSAMLAssertion(txApp, responseContext.Provider.ID, assertionID, user.Id, now); err != nil {
			return err
		}
		if err := consumeSAMLRequest(txApp, responseContext, now); err != nil {
			return err
		}
		_, err = txApp.DB().Insert(leafen.SAMLCompletionsTable, dbx.Params{
			"id":        "lsc_" + completionHash[:20],
			"code_hash": completionHash, "provider_id": responseContext.Provider.ID,
			"user_id":                user.Id,
			"app_challenge":          responseContext.AppChallenge,
			"provider_second_factor": samlProviderSecondFactorFlag(assertion),
			"expires_at":             expiresAt,
			"consumed_at":            0, "created_at": now.UnixMilli(),
		}).Execute()
		if err == nil && choice != nil {
			err = leafen.OfferAuthProviderChoice(txApp, *choice, now.UnixMilli())
		}
		return err
	})
	return completionCode, relayState, err
}

// keepSAMLAssertion notes an assertion taken: it is taken once.
func keepSAMLAssertion(app core.App, providerID, assertionID, userID string, now time.Time) error {
	if _, err := app.DB().Insert(leafen.SAMLAssertionsTable, dbx.Params{
		"id": leafen.AuthProviderExternalIdentityID(providerID, assertionID), "provider_id": providerID,
		"assertion_id": assertionID, "user_id": userID,
		"accepted_at": now.UnixMilli(),
		"expires_at":  now.Add(samlAssertionRetentionSeconds * time.Second).UnixMilli(),
	}).Execute(); err != nil {
		return newSAMLProtocolError(leafen.ErrorCodeSAMLAssertionReplayed, "SAML assertion was already accepted")
	}
	return nil
}

// consumeSAMLRequest takes the request an answer is to, once; a login the
// identity provider began has none.
func consumeSAMLRequest(app core.App, responseContext samlResponseContext, now time.Time) error {
	if responseContext.RequestID == "" {
		return nil
	}
	result, err := app.DB().NewQuery(`
		UPDATE {{leafen_saml_requests}} SET [[consumed_at]] = {:now}
		WHERE [[id]] = {:id} AND [[provider_id]] = {:providerId}
			AND [[consumed_at]] = 0 AND [[expires_at]] > {:now}
	`).Bind(dbx.Params{
		"now": now.UnixMilli(), "id": responseContext.RequestID,
		"providerId": responseContext.Provider.ID,
	}).Execute()
	if err != nil {
		return err
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return newSAMLProtocolError(leafen.ErrorCodeSAMLRequestMismatch, "SAML request was already consumed")
	}
	return nil
}

func authorizeSAMLIdentity(
	app core.App,
	provider storedSAMLProvider,
	email string,
	unknown *leafen.PreparedPassword,
) (*core.Record, error) {
	user, err := leafen.FindAccountByEmail(app, email)
	if errors.Is(err, sql.ErrNoRows) {
		user, err = provisionSAMLAccount(app, provider, email, unknown)
	} else if err == nil {
		// The connection's identity provider proved the address; it gives
		// no name, as when it makes the account (provisionSAMLAccount). One
		// holding it unproven answers with itself, for its person to choose.
		if err = leafen.ClaimUnprovenAddress(app, user, email, ""); errors.Is(err, leafen.ErrAddressHeldUnproven) {
			return user, err
		}
	}
	if err != nil {
		return nil, err
	}
	// Sign-in is the server's: any account on one of the connection's
	// verified domains signs in through it, but not one its directory
	// turned off.
	if err := requireConnectionDomain(app, provider.ConnectionID, email); err != nil {
		return nil, leafen.RefusedUnlessStorage(errSAMLIdentityDenied, err)
	}
	if deactivated, err := directoryDeactivated(app, provider.ConnectionID, user.Id); err != nil || deactivated {
		return nil, leafen.RefusedUnlessStorage(errSAMLIdentityDenied, err)
	}
	return user, nil
}

// directoryDeactivated says whether the connection's directory sent the
// account and turned it off.
func directoryDeactivated(app core.App, connectionID, userID string) (bool, error) {
	var deactivated int
	err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_sso_people}}
		WHERE [[connection_id]] = {:connectionId} AND [[user_id]] = {:userId} AND [[active]] = 0`).
		Bind(dbx.Params{"connectionId": connectionID, "userId": userID}).Row(&deactivated)
	return deactivated > 0, err
}

// samlExchangeOutcome is what a completion's code gave beside a session: the
// choice its person makes first; or Joined, the address proven on the
// account the browser signed in to, which needs nothing more. OwnerID is the
// account it is for, once read, a refused one's too.
type samlExchangeOutcome struct {
	Choice  any
	Joined  bool
	OwnerID string
}

// consumeSAMLCompletion takes a completion's code for a session, or answers
// the choice it waits on, or settles that choice as "log in to that account".
func consumeSAMLCompletion(
	app core.App,
	ask samlExchangeAsk,
	metadata leafen.BrowserSessionMetadata,
) (response leafen.SessionResponse, outcome samlExchangeOutcome, err error) {
	code, verifier := ask.Code, ask.Verifier
	if len(code) < 40 || len(code) > 128 {
		return response, outcome, errSAMLCompletionInvalid
	}
	err = app.RunInTransaction(func(txApp core.App) error {
		completion := storedSAMLCompletion{}
		err := txApp.DB().NewQuery(`
			SELECT [[id]], [[provider_id]], [[user_id]], [[app_challenge]], [[expires_at]], [[consumed_at]], [[provider_second_factor]]
			FROM {{leafen_saml_completions}} WHERE [[code_hash]] = {:codeHash}
		`).Bind(dbx.Params{"codeHash": leafen.HashAuthProviderToken(code)}).One(&completion)
		if errors.Is(err, sql.ErrNoRows) {
			return errSAMLCompletionInvalid
		}
		if err != nil {
			return err
		}
		now := time.Now().UTC().UnixMilli()
		if completion.ConsumedAt != 0 {
			return errSAMLCompletionConsumed
		}
		if completion.ExpiresAt <= now {
			return errSAMLCompletionInvalid
		}
		// A completion an app's sign-in brought back is taken only from that app.
		if completion.AppChallenge != "" && !leafen.AuthAppVerifierMatches(completion.AppChallenge, verifier) {
			return errSAMLCompletionInvalid
		}
		// A completion waiting on its person's choice is settled their way first.
		if outcome.Choice, outcome.Joined, err = settleSAMLChoice(txApp, &completion, leafen.HashAuthProviderToken(code), ask); err != nil || outcome.Choice != nil {
			return err
		}
		user, err := txApp.FindRecordById("users", completion.UserID)
		if err != nil {
			return leafen.RefusedUnlessStorage(errSAMLCompletionInvalid, err)
		}
		outcome.OwnerID = user.Id
		result, err := txApp.DB().NewQuery(`
			UPDATE {{leafen_saml_completions}} SET [[consumed_at]] = {:now}
			WHERE [[id]] = {:id} AND [[consumed_at]] = 0 AND [[expires_at]] > {:now}
		`).Bind(dbx.Params{"now": now, "id": completion.ID}).Execute()
		if err != nil {
			return err
		}
		changed, err := result.RowsAffected()
		if err != nil || changed != 1 {
			return errSAMLCompletionConsumed
		}
		if outcome.Joined {
			// The browser is signed in already, as the account it chose.
			return leafen.RecordAuthAttemptInTransactionSuccessWithMetadata(
				txApp, ask.SignedIn.Id, ask.SignedIn.Email(), leafen.AuthAuditMethodSAMLSignin, leafen.AuthAuditPhaseVerify, metadata,
			)
		}
		// The identity provider's own 2-step assurance, when its assertion named
		// it. At the account's sign-in limit it is refused and the completion
		// stays unused, for its person's choice to end the oldest sign-in.
		response, err = leafen.IssueAuthenticatedBrowserSessionInTransaction(
			txApp, user, metadata, ask.ReplaceOldest,
			leafen.SAMLAuthenticationMethodSAML, completion.ProviderID, leafen.AuthProviderSecondFactor(completion.ProviderSecondFactor),
		)
		if err != nil {
			return err
		}
		return leafen.RecordAuthAttemptInTransactionSuccessWithMetadata(
			txApp, user.Id, user.Email(), leafen.AuthAuditMethodSAMLSignin, leafen.AuthAuditPhaseVerify, metadata,
		)
	})
	return response, outcome, err
}

func cleanupExpiredSAMLLifecycle(app core.App, now int64) error {
	for _, cleanup := range []struct {
		table  string
		column string
	}{
		{leafen.SAMLRequestsTable, "expires_at"},
		{leafen.SAMLAssertionsTable, "expires_at"},
		{leafen.SAMLCompletionsTable, "expires_at"},
		{leafen.AuthProviderChoicesTable, "expires_at"},
	} {
		if _, err := app.DB().NewQuery(`
			DELETE FROM {{` + cleanup.table + `}} WHERE [[rowid]] IN (
				SELECT [[rowid]] FROM {{` + cleanup.table + `}}
				WHERE [[` + cleanup.column + `]] <= {:now}
				ORDER BY [[` + cleanup.column + `]], [[rowid]] LIMIT {:limit}
			)
		`).Bind(dbx.Params{"now": now, "limit": samlLifecycleCleanupBatchSize}).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// provisionSAMLAccount makes the account of someone the connection's
// identity provider signs in for the first time, with an address in one of
// the connection's verified domains: it is made whatever the server's
// sign-up policy, as the company's own SSO (2026-10-18). Sign-in makes the
// server's account and nothing more; the documents let the newcomer into
// the workspace their organization names for the domain, as they would by
// any of their own ways in (leafen.JoinSSOArrivalWorkspaces).
func provisionSAMLAccount(app core.App, provider storedSAMLProvider, email string, unknown *leafen.PreparedPassword) (*core.Record, error) {
	// With 계정 자동 생성 off, only people who already have an
	// account sign in: someone new is asked to have an administrator invite them.
	if provider.AccountCreation == leafen.SAMLAccountCreationOff {
		return nil, errSAMLAccountCreationOff
	}
	if err := requireConnectionDomain(app, provider.ConnectionID, email); err != nil {
		return nil, leafen.RefusedUnlessStorage(errSAMLIdentityDenied, err)
	}
	user, err := findOrCreateSCIMUser(app, email, leafen.ProvenAccountName("", email), unknown)
	if err != nil {
		return nil, err
	}
	if err := leafen.JoinSSOArrivalWorkspaces(app, user.Id, email); err != nil {
		return nil, err
	}
	return user, nil
}
