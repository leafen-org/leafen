package organization

import (
	"errors"
	"net/http"
	"strings"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An organization's SSO that proves an address an account holds unproven
// hands no account over (account_email_proof.go): its person chooses on one
// screen, as after a sign-in provider (auth_provider_choice.go), the choice
// waiting by the hash of the completion's code.

// samlExchangeAsk is what the browser brings with a completion code: its
// app's verifier, and for a completion waiting on its person's choice the way
// chosen, with the account the browser has just signed in to for "log in to
// that account" and the new account's password no one knows, hashed before
// the transaction, for "make a new account".
type samlExchangeAsk struct {
	Code, Verifier, Choice string
	SignedIn               *core.Record
	Unknown                *leafen.PreparedPassword
}

// samlExchangeAskOf reads the exchange's request, or answers its refusal
// (answered): a way that isn't one, or "log in to that account" without the
// browser's sign-in to it — a connection's key never makes the choice.
func samlExchangeAskOf(event *core.RequestEvent, input leafen.SAMLExchangeInput) (ask samlExchangeAsk, answered bool, err error) {
	ask = samlExchangeAsk{Code: strings.TrimSpace(input.Code), Verifier: strings.TrimSpace(input.Verifier), Choice: strings.TrimSpace(input.Choice)}
	switch ask.Choice {
	case "":
	case leafen.AuthProviderChoiceAccount:
		user, signedIn := leafen.AuthenticatedUser(event)
		if _, keyed := leafen.UserKeyOf(event); !signedIn || keyed {
			return ask, true, leafen.APIError(event, http.StatusUnauthorized, leafen.ErrorCodeUnauthorized, "Login required.")
		}
		ask.SignedIn = user
	case leafen.AuthProviderChoiceNewAccount:
		password, err := leafen.UnknownPassword(event.App, "lsp_")
		if err != nil {
			return ask, true, samlAPIError(event, err, "exchange-new-account")
		}
		ask.Unknown = &password
	default:
		return ask, true, leafen.APIError(event, http.StatusBadRequest, leafen.ErrorCodeSAMLCompletionInvalid, "Check choice: account or new.")
	}
	return ask, false, nil
}

// samlAddressChoice is the choice the SSO offers when the address it proved
// is held unproven by holder: logging in to that account where the
// organization signs that account in, as authorizeSAMLIdentity asks of an
// account it finds, and a new account where the SSO makes accounts
// (provisionSAMLAccount). With neither, the sign-in is refused, as it was.
func samlAddressChoice(app core.App, provider storedSAMLProvider, email string, holder *core.Record, codeHash string, expiresAt int64) (*leafen.AuthProviderChoice, error) {
	if err := requireVerifiedOrganizationDomain(app, provider.OrganizationID, email); err != nil {
		return nil, leafen.RefusedUnlessStorage(errSAMLIdentityDenied, err)
	}
	authorization, err := leafen.AuthorizeOrganization(app, holder.Id, provider.OrganizationID, leafen.PermissionOrganizationActive)
	if err != nil && !leafen.IsPermissionDenied(err) {
		return nil, err
	}
	account := err == nil && authorization.Role != leafen.OrganizationRoleGuest
	newAccount := provider.AccountCreation != leafen.SAMLAccountCreationOff
	if !account && !newAccount {
		return nil, errSAMLIdentityDenied
	}
	return &leafen.AuthProviderChoice{
		CodeHash: codeHash, HolderID: holder.Id, Email: email, Provider: provider.ID,
		Account: account, NewAccount: newAccount, ExpiresAt: expiresAt,
	}, nil
}

// settleSAMLChoice settles the choice a completion waits on, if any: none
// chosen yet answers it again (answer); "account" proves the address on the
// account the browser signed in to, which needs nothing more (joined); "new"
// makes the account the completion goes on as.
func settleSAMLChoice(app core.App, completion *storedSAMLCompletion, codeHash string, ask samlExchangeAsk) (answer any, joined bool, err error) {
	choice, waiting, err := leafen.WaitingAuthProviderChoice(app, codeHash)
	if err != nil || !waiting {
		if err == nil && ask.Choice != "" {
			err = errSAMLCompletionInvalid
		}
		return nil, false, err
	}
	switch ask.Choice {
	case "":
		return leafen.AnswerAuthProviderChoice(choice), false, nil
	case leafen.AuthProviderChoiceAccount:
		return nil, true, samlChoiceRefusal(leafen.TakeHeldAccount(app, choice, ask.SignedIn))
	case leafen.AuthProviderChoiceNewAccount:
		if err := leafen.FreeAddressForNewAccount(app, choice); err != nil {
			return nil, false, samlChoiceRefusal(err)
		}
		provider, err := loadStoredSAMLProviderByID(app, completion.ProviderID)
		if err != nil {
			return nil, false, leafen.RefusedUnlessStorage(errSAMLCompletionInvalid, err)
		}
		user, err := provisionSAMLAccount(app, provider, choice.Email, ask.Unknown)
		if err != nil {
			return nil, false, err
		}
		if _, err := app.DB().NewQuery(`UPDATE {{leafen_saml_completions}} SET [[user_id]] = {:userId} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"userId": user.Id, "id": completion.ID}).Execute(); err != nil {
			return nil, false, err
		}
		completion.UserID = user.Id
		return nil, false, nil
	}
	return nil, false, errSAMLCompletionInvalid
}

// samlChoiceRefusal says a stale choice as the SAML completion's own refusal.
func samlChoiceRefusal(err error) error {
	if errors.Is(err, leafen.ErrAuthProviderExchangeInvalid) {
		return errSAMLCompletionInvalid
	}
	return err
}
