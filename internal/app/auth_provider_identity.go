package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"strconv"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// completeAuthProviderSignIn finds or makes the account a provider's login
// is, links it to the login, and answers the code its browser or app trades
// for a session. connection is the SSO connection whose login it is, nil for
// the server's Google login.
func completeAuthProviderSignIn(
	app core.App,
	state storedAuthProviderState,
	connection *storedOIDCProvider,
	claims authProviderClaims,
) (string, error) {
	code, err := newAuthProviderToken("lao_", 32)
	if err != nil {
		return "", err
	}
	if state.AppReturn == "" {
		code = LoginCodeFor(code, state.RedirectURI, state.ID)
	}
	exchangeHash := hashAuthProviderToken(code)
	now := time.Now().UTC()
	// A first sign-in makes an account, its password one no one knows,
	// hashed before the transaction (password_outside_transaction.go).
	newPassword := preparedPassword{}
	// Whether a service's invitation to the address waits is asked before it
	// too (service_invitations_asked.go).
	asked := serviceInvitationsAsked{}
	if _, way, err := authProviderPerson(app, state.Provider, connection, claims); err != nil {
		return "", err
	} else if way == "" && claims.Email != "" {
		asked = askNewcomerInvitations(context.Background(), app, "", claims.Email)
		if _, err := findAccountByEmail(app, claims.Email); errors.Is(err, sql.ErrNoRows) {
			prepared, err := unknownPassword(app, "lap_")
			if err != nil {
				return "", err
			}
			newPassword = prepared
		}
	}
	err = app.RunInTransaction(func(txApp core.App) error {
		user, way, err := authProviderPerson(txApp, state.Provider, connection, claims)
		if err != nil {
			return err
		}
		expiresAt := now.Add(authProviderExchangeTTLSeconds * time.Second).UnixMilli()
		var choice *authProviderChoice
		switch way {
		case oidcTrialDirectory:
			if err := createAuthProviderExternalIdentity(txApp, state.Provider, claims, user, true); err != nil {
				return err
			}
		case "":
			user, err = findOrCreateAuthProviderUser(txApp, connection, claims, newPassword, asked)
			if errors.Is(err, errAddressHeldUnproven) {
				// Its person chooses first (auth_provider_choice.go), on a
				// code that waits longer for them to log in to that account.
				expiresAt = now.Add(authProviderChoiceTTLSeconds * time.Second).UnixMilli()
				choice, err = authProviderChoiceFor(txApp, exchangeHash, state.Provider, connection, claims, user.Id, expiresAt, asked)
			} else if err == nil {
				err = createAuthProviderExternalIdentity(txApp, state.Provider, claims, user, true)
			}
			if err != nil {
				return err
			}
		}
		if connection != nil && choice == nil {
			if err := followConnectionLogin(txApp, connection, user, claims, now); err != nil {
				return err
			}
		}
		if _, err := txApp.DB().Insert(authProviderExchangesTable, dbx.Params{
			"id": "lao_" + exchangeHash[:20], "code_hash": exchangeHash, "user_id": user.Id,
			"provider":               state.Provider,
			"app_challenge":          state.AppChallenge,
			"provider_second_factor": authProviderSecondFactorFlag(claims.SecondFactor),
			"status":                 authProviderExchangePending,
			"expires_at":             expiresAt,
			"consumed_at":            0, "created_at": now.UnixMilli(),
		}).Execute(); err != nil {
			return err
		}
		if choice != nil {
			if err := offerAuthProviderChoice(txApp, *choice, now.UnixMilli()); err != nil {
				return err
			}
		}
		result, err := txApp.DB().NewQuery(`
			UPDATE {{leafen_auth_provider_states}}
			SET [[status]] = {:consumed}, [[updated_at]] = {:now}
			WHERE [[id]] = {:id} AND [[status]] = {:processing}
		`).Bind(dbx.Params{
			"consumed": authProviderStateConsumed, "now": now.UnixMilli(),
			"id": state.ID, "processing": authProviderStateProcessing,
		}).Execute()
		if err != nil {
			return err
		}
		changed, err := result.RowsAffected()
		if err != nil || changed != 1 {
			return refusedUnlessStorage(errAuthProviderStateInvalid, err)
		}
		return nil
	})
	return code, err
}

func authProviderExternalIdentityID(issuer, subject string) string {
	digest := sha256.Sum256([]byte(
		strconv.Itoa(len(issuer)) + ":" + issuer + strconv.Itoa(len(subject)) + ":" + subject,
	))
	return "leafen_" + hex.EncodeToString(digest[:])
}

func findAuthProviderUser(app core.App, provider, issuer, subject string) (*core.Record, bool, error) {
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return nil, false, err
	}
	external, err := app.FindFirstExternalAuthByExpr(dbx.HashExp{
		"collectionRef": users.Id,
		"provider":      provider,
		"providerId":    authProviderExternalIdentityID(issuer, subject),
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	user, err := app.FindRecordById("users", external.RecordRef())
	return user, true, err
}

// createAuthProviderExternalIdentity links the person to the identity the
// provider signed in. A person holds one link per provider (the server's
// Google or one connection's OIDC): one already there under another issuer or
// subject — the administrator moved the login to a new issuer address, or
// the provider made the person again — moves to this one, as the provider
// the administrator set proved the account's own address
// (findOrCreateAuthProviderUser) or the connection's directory named the
// person by this subject, so the person carries on with no step of their
// own. Only such a proof moves it (proven); a link of another provider is
// never touched.
func createAuthProviderExternalIdentity(
	app core.App,
	provider string,
	claims authProviderClaims,
	user *core.Record,
	proven bool,
) error {
	external, err := app.FindFirstExternalAuthByExpr(dbx.HashExp{
		"collectionRef": user.Collection().Id,
		"recordRef":     user.Id,
		"provider":      provider,
	})
	switch {
	case errors.Is(err, sql.ErrNoRows):
		external = core.NewExternalAuth(app)
		external.SetCollectionRef(user.Collection().Id)
		external.SetRecordRef(user.Id)
		external.SetProvider(provider)
	case err != nil:
		return err
	case !proven:
		return errors.New(errorCodeAuthProviderAccountFailed)
	}
	external.SetProviderId(authProviderExternalIdentityID(claims.Issuer, claims.Subject))
	// Unvalidated: PocketBase takes only the names of its own list as a
	// provider, which a connection's login isn't on; the rest is read above.
	return app.SaveNoValidate(external)
}

func findOrCreateAuthProviderUser(app core.App, connection *storedOIDCProvider, claims authProviderClaims, newPassword preparedPassword, asked serviceInvitationsAsked) (*core.Record, error) {
	onDomain, err := requireProvenLoginEmail(app, connection, claims)
	if err != nil {
		return nil, err
	}
	user, err := findAccountByEmail(app, claims.Email)
	if err == nil {
		// The sign-in provider proved the address: a sign-up that never
		// confirmed it becomes its owner's, and one that holds it unproven
		// answers errAddressHeldUnproven with itself, for its person to choose
		// (account_email_proof.go).
		if err := claimUnprovenAddress(app, user, claims.Email, claims.Name, connection != nil); err != nil {
			return user, err
		}
		return user, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	admission, err := authorizeProviderNewcomer(app, connection, claims, onDomain, asked)
	if err != nil {
		return nil, err
	}
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return nil, err
	}
	if newPassword.plain == "" {
		if newPassword, err = unknownPassword(app, "lap_"); err != nil {
			return nil, err
		}
	}
	user = core.NewRecord(users)
	user.SetEmail(claims.Email)
	newPassword.set(user)
	user.SetVerified(true)
	user.Set("name", claims.Name)
	if err := app.Save(user); err != nil {
		return nil, err
	}
	// Its person signs in through the provider and sets a password, if
	// ever, in settings (account_password_known.go). One a connection's login
	// made proves who it is by that login (company_made_accounts.go).
	mark := markAccountPasswordUnknown
	if connection != nil {
		mark = MarkAccountCompanyMade
	}
	if err := mark(app, user.Id); err != nil {
		return nil, err
	}
	// The sign-in provider confirmed the address (account_email_proof.go).
	if err := markAccountEmailProven(app, claims.Email); err != nil {
		return nil, err
	}
	if err := keepProviderNewcomer(app, user.Id, onDomain, admission, asked, time.Now()); err != nil {
		return nil, err
	}
	if err := admitVerifiedEmailInvitations(app, user); err != nil {
		return nil, err
	}
	// A newcomer of a connection's domains lands where their organization
	// names, as by any of its single sign-on's ways in (sso_arrivals.go).
	if onDomain {
		if err := joinSSOArrivalWorkspaces(app, user.Id, claims.Email); err != nil {
			return nil, err
		}
	}
	return user, nil
}

func consumeAuthProviderExchange(
	app core.App,
	ask authProviderExchangeAsk,
	metadata browserSessionMetadata,
) (authProviderExchangeOutcome, error) {
	outcome := authProviderExchangeOutcome{}
	if len(ask.Code) < 40 || len(ask.Code) > 128 {
		return outcome, errAuthProviderExchangeInvalid
	}
	codeHash := hashAuthProviderToken(ask.Code)
	err := app.RunInTransaction(func(txApp core.App) error {
		exchange := storedAuthProviderExchange{}
		err := txApp.DB().NewQuery(`
			SELECT [[id]], [[user_id]], [[provider]], [[app_challenge]], [[status]], [[expires_at]], [[provider_second_factor]]
			FROM {{leafen_auth_provider_exchanges}} WHERE [[code_hash]] = {:codeHash}
		`).Bind(dbx.Params{"codeHash": codeHash}).One(&exchange)
		if errors.Is(err, sql.ErrNoRows) {
			return errAuthProviderExchangeInvalid
		}
		if err != nil {
			return err
		}
		outcome.OwnerID = exchange.UserID
		if exchange.Status == authProviderExchangeConsumed {
			return errAuthProviderExchangeUsed
		}
		now := time.Now().UTC().UnixMilli()
		if exchange.Status != authProviderExchangePending || exchange.ExpiresAt <= now {
			return errAuthProviderExchangeInvalid
		}
		// A code an app's sign-in brought back is taken only from that app.
		if exchange.AppChallenge != "" && !authAppVerifierMatches(exchange.AppChallenge, ask.Verifier) {
			return errAuthProviderExchangeInvalid
		}
		// A sign-in waiting on its person's choice is settled their way first.
		if settled, err := settleAuthProviderChoice(txApp, codeHash, &exchange, ask, &outcome); err != nil || settled {
			return err
		}
		result, err := txApp.DB().NewQuery(`
			UPDATE {{leafen_auth_provider_exchanges}}
			SET [[status]] = {:consumed}, [[consumed_at]] = {:now}
			WHERE [[id]] = {:id} AND [[status]] = {:pending} AND [[expires_at]] > {:now}
		`).Bind(dbx.Params{
			"consumed": authProviderExchangeConsumed, "now": now, "id": exchange.ID,
			"pending": authProviderExchangePending,
		}).Execute()
		if err != nil {
			return err
		}
		changed, err := result.RowsAffected()
		if err != nil || changed != 1 {
			return refusedUnlessStorage(errAuthProviderExchangeUsed, err)
		}
		if outcome.Joined {
			// The browser is signed in already, as the account it chose.
			return recordAuthAttemptInTransactionSuccessWithMetadata(
				txApp, ask.SignedIn.Id, ask.SignedIn.Email(), authAuditMethodOAuthSignin, authAuditPhaseVerify, metadata,
			)
		}
		user, err := txApp.FindRecordById("users", exchange.UserID)
		if err != nil {
			return err
		}
		// The provider's sign-in is one factor, or two when it vouched so;
		// 2-step verification asks for its code before the session opens,
		// as after a password. At the account's sign-in limit it is refused
		// and the code stays unused, for its person's choice to end the
		// least recently used sign-in (auth_session_room.go).
		mfaRequired := false
		outcome.Session, outcome.Challenge, mfaRequired, err = beginMFAChallengeForSignInInTransaction(
			txApp, user, metadata, ask.ReplaceOldest, authSessionReplayIdentity{}, samlAuthenticationMethodOAuth,
			exchange.Provider, authProviderSecondFactor(exchange.ProviderSecondFactor),
		)
		if err != nil {
			return err
		}
		return recordAuthAttemptInTransactionSuccessWithMetadata(
			txApp, user.Id, user.Email(), authAuditMethodOAuthSignin,
			signInStepPhase(mfaRequired), metadata,
		)
	})
	return outcome, err
}
