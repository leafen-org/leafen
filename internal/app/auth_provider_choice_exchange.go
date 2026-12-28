package app

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// authProviderExchangeAsk is what the browser brings with a sign-in
// provider's completion code: its app's verifier and, for a sign-in waiting
// on its person's choice (auth_provider_choice.go), the way chosen, with the
// account the browser has just signed in to for "log in to that account" and
// the new account's password no one knows, hashed before the transaction
// (password_outside_transaction.go), for "make a new account", with what
// the services that invited its address said (service_invitations_asked.go);
// and, at the account's sign-in limit, whether its person chose to end the
// least recently used sign-in for this one (auth_session_room.go).
type authProviderExchangeAsk struct {
	Code          string
	Verifier      string
	Choice        string
	SignedIn      *core.Record
	NewPassword   preparedPassword
	Asked         serviceInvitationsAsked
	ReplaceOldest bool
}

// authProviderExchangeAskOf reads the exchange's request, or answers its
// refusal (answered): a way that isn't one, or "log in to that account"
// without the browser's sign-in to it — a connection's key never makes the
// choice.
func authProviderExchangeAskOf(event *core.RequestEvent, input authProviderSignInExchangeInput) (ask authProviderExchangeAsk, answered bool, err error) {
	ask = authProviderExchangeAsk{
		Code: strings.TrimSpace(input.Code), Verifier: strings.TrimSpace(input.Verifier), Choice: strings.TrimSpace(input.Choice),
		ReplaceOldest: input.ReplaceOldestSession,
	}
	switch ask.Choice {
	case "":
	case authProviderChoiceAccount:
		user, signedIn := authenticatedUser(event)
		if _, keyed := userKeyOf(event); !signedIn || keyed {
			return ask, true, apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
		}
		ask.SignedIn = user
	case authProviderChoiceNewAccount:
		password, err := unknownPassword(event.App, "lap_")
		if err != nil {
			return ask, true, apiErrorFrom(event, http.StatusInternalServerError, errorCodeAuthProviderAccountFailed, "Couldn't prepare the Leafen account.", err)
		}
		ask.NewPassword = password
		choice, waiting, err := waitingAuthProviderChoice(event.App, hashAuthProviderToken(ask.Code))
		if err != nil {
			return ask, true, apiErrorFrom(event, http.StatusInternalServerError, errorCodeAuthProviderAccountFailed, "Couldn't prepare the Leafen account.", err)
		}
		if waiting {
			ask.Asked = askNewcomerInvitations(event.Request.Context(), event.App, "", choice.Email)
		}
	default:
		return ask, true, recordRejectedAuthAttempt(
			event, "", "", authAuditMethodOAuthSignin, authAuditPhaseVerify,
			http.StatusBadRequest, errorCodeAuthProviderExchangeInvalid, "Check choice: account or new.",
		)
	}
	return ask, false, nil
}

// authProviderExchangeOutcome is what the code gave: a session, or a 2-step
// code to ask for; the choice its person makes first; or Joined, the
// provider joined to the account the browser signed in to, which needs
// nothing more.
type authProviderExchangeOutcome struct {
	Session   sessionResponse
	Challenge authMFAChallengeResponse
	Choice    *authProviderChoiceResponse
	Joined    bool
	OwnerID   string
}

// authProviderChoiceFor is the choice a provider's sign-in offers when the
// address it proved is held unproven by holderID: logging in to that account
// always, a new account where the server's sign-up admits one for the
// address, as on a first sign-in (findOrCreateAuthProviderUser).
func authProviderChoiceFor(
	app core.App,
	codeHash, provider string,
	connection *storedOIDCProvider,
	claims authProviderClaims,
	holderID string,
	expiresAt int64,
	asked serviceInvitationsAsked,
) (*authProviderChoice, error) {
	onDomain, err := requireProvenLoginEmail(app, connection, claims)
	if err != nil {
		return nil, err
	}
	_, err = authorizeProviderNewcomer(app, connection, claims, onDomain, asked)
	if err != nil && !errors.Is(err, errSignupRestricted) && !errors.Is(err, errInvitationServiceAway) {
		return nil, err
	}
	return &authProviderChoice{
		CodeHash: codeHash, HolderID: holderID, Email: claims.Email, Name: claims.Name,
		Provider: provider, Issuer: claims.Issuer, Subject: claims.Subject,
		Account: true, NewAccount: err == nil, Claims: keptLoginClaims(claims), ExpiresAt: expiresAt,
	}, nil
}

// settleAuthProviderChoice settles the choice the code's sign-in waits on,
// if any: none chosen yet answers it again (settled); "account" joins the
// provider to the account the browser signed in to (outcome.Joined);
// "new" makes the new account the exchange goes on as.
func settleAuthProviderChoice(app core.App, codeHash string, exchange *storedAuthProviderExchange, ask authProviderExchangeAsk, outcome *authProviderExchangeOutcome) (bool, error) {
	choice, waiting, err := waitingAuthProviderChoice(app, codeHash)
	if err != nil || !waiting {
		if err == nil && ask.Choice != "" {
			err = errAuthProviderExchangeInvalid
		}
		return false, err
	}
	if ask.Choice == "" {
		answer := choice.answer()
		outcome.Choice = &answer
		return true, nil
	}
	// The provider proved the address as it signed in, or no choice waits.
	claims := authProviderClaims{Issuer: choice.Issuer, Subject: choice.Subject, Email: choice.Email, EmailVerified: true,
		Name: choice.Name, Raw: readKeptLoginClaims(choice.Claims)}
	connection, err := connectionOfLogin(app, choice.Provider)
	if err != nil {
		return false, refusedUnlessStorage(errAuthProviderExchangeInvalid, err)
	}
	now := time.Now().UTC()
	switch ask.Choice {
	case authProviderChoiceAccount:
		if err := takeHeldAccount(app, choice, ask.SignedIn); err != nil {
			return false, err
		}
		outcome.Joined = true
		if err := createAuthProviderExternalIdentity(app, choice.Provider, claims, ask.SignedIn, true); err != nil {
			return false, err
		}
		return false, followConnectionLogin(app, connection, ask.SignedIn, claims, now)
	case authProviderChoiceNewAccount:
		if err := freeAddressForNewAccount(app, choice); err != nil {
			return false, err
		}
		// The sign-up policy refuses as on a first sign-in; an address held
		// again meanwhile refuses the choice as a stale one.
		user, err := findOrCreateAuthProviderUser(app, connection, claims, ask.NewPassword, ask.Asked)
		if errors.Is(err, errAddressHeldUnproven) {
			return false, errAuthProviderExchangeInvalid
		} else if err != nil {
			return false, err
		}
		if err := createAuthProviderExternalIdentity(app, choice.Provider, claims, user, true); err != nil {
			return false, err
		}
		if err := followConnectionLogin(app, connection, user, claims, now); err != nil {
			return false, err
		}
		if _, err := app.DB().NewQuery(`UPDATE {{leafen_auth_provider_exchanges}} SET [[user_id]] = {:userId} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"userId": user.Id, "id": exchange.ID}).Execute(); err != nil {
			return false, err
		}
		exchange.UserID, outcome.OwnerID = user.Id, user.Id
		return false, nil
	}
	return false, errAuthProviderExchangeInvalid
}
