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

func completeAuthProviderSignIn(
	app core.App,
	state storedAuthProviderState,
	claims authProviderClaims,
) (string, error) {
	code, err := newAuthProviderToken("lao_", 32)
	if err != nil {
		return "", err
	}
	exchangeHash := hashAuthProviderToken(code)
	now := time.Now().UTC()
	// A first sign-in makes an account, its password one no one knows,
	// hashed before the transaction (password_outside_transaction.go).
	newPassword := preparedPassword{}
	// Whether a service's invitation to the address waits is asked before it
	// too (service_invitations_asked.go).
	asked := serviceInvitationsAsked{}
	if _, identityExists, err := findAuthProviderUser(app, state.Provider, claims.Issuer, claims.Subject); err != nil {
		return "", err
	} else if !identityExists {
		asked = askServiceInvitations(context.Background(), app, "", claims.Email)
		if _, err := findAccountByEmail(app, claims.Email); errors.Is(err, sql.ErrNoRows) {
			prepared, err := unknownPassword(app, "lap_")
			if err != nil {
				return "", err
			}
			newPassword = prepared
		}
	}
	err = app.RunInTransaction(func(txApp core.App) error {
		user, identityExists, err := findAuthProviderUser(
			txApp, state.Provider, claims.Issuer, claims.Subject,
		)
		if err != nil {
			return err
		}
		expiresAt := now.Add(authProviderExchangeTTLSeconds * time.Second).UnixMilli()
		var choice *authProviderChoice
		if !identityExists {
			user, err = findOrCreateAuthProviderUser(txApp, claims, newPassword, asked)
			if errors.Is(err, errAddressHeldUnproven) {
				// Its person chooses first (auth_provider_choice.go), on a
				// code that waits longer for them to log in to that account.
				expiresAt = now.Add(authProviderChoiceTTLSeconds * time.Second).UnixMilli()
				choice, err = authProviderChoiceFor(txApp, exchangeHash, state.Provider, claims, user.Id, expiresAt, asked)
			} else if err == nil {
				err = createAuthProviderExternalIdentity(txApp, state.Provider, claims, user)
			}
			if err != nil {
				return err
			}
		}
		if _, err := txApp.DB().Insert(authProviderExchangesTable, dbx.Params{
			"id": "lao_" + exchangeHash[:20], "code_hash": exchangeHash, "user_id": user.Id,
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
// provider signed in. A person holds one link per provider kind (the
// server's Google or its OIDC): one already there under another issuer or
// subject — the administrator moved the OIDC sign-in to a new issuer
// address, or the provider made the person again — moves to this one, as
// the provider the administrator set proved the account's own address
// (findOrCreateAuthProviderUser), so the person carries on with no step of
// their own. Only an address the provider vouched for moves it; a link of
// another provider kind is never touched.
func createAuthProviderExternalIdentity(
	app core.App,
	provider string,
	claims authProviderClaims,
	user *core.Record,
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
	case !claims.EmailVerified:
		return errors.New(errorCodeAuthProviderAccountFailed)
	}
	external.SetProviderId(authProviderExternalIdentityID(claims.Issuer, claims.Subject))
	return app.Save(external)
}

func findOrCreateAuthProviderUser(app core.App, claims authProviderClaims, newPassword preparedPassword, asked serviceInvitationsAsked) (*core.Record, error) {
	user, err := findAccountByEmail(app, claims.Email)
	if err == nil {
		// The sign-in provider proved the address: a sign-up that never
		// confirmed it becomes its owner's, and one that holds it unproven
		// answers errAddressHeldUnproven with itself, for its person to choose
		// (account_email_proof.go).
		if err := claimUnprovenAddress(app, user, claims.Email, claims.Name); err != nil {
			return user, err
		}
		return user, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	// Where sign-up is closed the provider makes an account only for an
	// address it proved that an invitation or a workspace's allowed domain
	// admits (signup_invitations.go).
	admitted, err := signupAddressAdmitted(app, claims.Email, asked)
	if err != nil {
		return nil, err
	}
	if _, err := authorizeSelfServiceAccountCreation(app, providerSignupAdmission(claims, admitted, asked)); err != nil {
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
	// ever, in settings (account_password_known.go).
	if err := markAccountPasswordUnknown(app, user.Id); err != nil {
		return nil, err
	}
	// The sign-in provider confirmed the address (account_email_proof.go).
	if err := markAccountEmailProven(app, claims.Email); err != nil {
		return nil, err
	}
	if err := admitVerifiedEmailInvitations(app, user); err != nil {
		return nil, err
	}
	return user, nil
}

// providerSignupAdmission is what lets a sign-in provider's person make an
// account where sign-up is closed: an address it proved, admitted — or, for
// now, held back by a service that doesn't say whether its invitation waits.
func providerSignupAdmission(claims authProviderClaims, admitted bool, asked serviceInvitationsAsked) signupAdmission {
	if !claims.EmailVerified {
		return signupAdmission{}
	}
	return signupAdmission{Invited: admitted, Away: asked.err}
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
			SELECT [[id]], [[user_id]], [[app_challenge]], [[status]], [[expires_at]], [[provider_second_factor]]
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
		// as after a password.
		mfaRequired := false
		outcome.Session, outcome.Challenge, mfaRequired, err = beginMFAChallengeForSignInInTransaction(
			txApp, user, metadata, false, authSessionReplayIdentity{}, samlAuthenticationMethodOAuth,
			authProviderSecondFactor(exchange.ProviderSecondFactor),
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
