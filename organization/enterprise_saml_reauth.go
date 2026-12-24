package organization

import (
	"database/sql"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"strings"
	"time"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/crewjam/saml"
)

// A SAML login gone through again to prove it is the person
// (internal/app/person_check_sso.go): a request of its own, which asks the
// identity provider to have the person log in again, and whose answer is
// checked as a login's is but signs no one in and makes, claims and changes
// no account.

// samlLoginAgain makes the request for the identity provider's login page
// and keeps it with the place that says what it is for.
func samlLoginAgain(event *core.RequestEvent, providerID, place string, appReturn leafen.AuthAppReturn) (requestID, back, destination string, err error) {
	provider, err := enabledSAMLProvider(event.App, providerID)
	if err != nil {
		return "", "", "", err
	}
	config, err := loadSAMLProviderConfig(event.App, provider)
	if err != nil {
		return "", "", "", err
	}
	serviceProvider, err := newSAMLServiceProvider(event.App, event.Request, config, true)
	if err != nil {
		return "", "", "", err
	}
	request, err := serviceProvider.MakeAuthenticationRequest(config.LoginURL, saml.HTTPRedirectBinding, saml.HTTPPostBinding)
	if err != nil {
		return "", "", "", err
	}
	again := true
	request.ForceAuthn = &again
	address, err := request.Redirect("/", serviceProvider)
	if err != nil {
		return "", "", "", err
	}
	if err := storeSAMLAuthenticationRequest(event.App, provider.ID, request.ID, place, appReturn); err != nil {
		return "", "", "", err
	}
	return request.ID, serviceProvider.AcsURL.String(), address.String(), nil
}

// samlReauth is the login gone through again that an answer names, by the
// request it answers.
type samlReauth struct {
	ID        string
	RequestID string
	AppReturn leafen.AuthAppReturn
}

// samlReauthAnswered says whether what an identity provider posted answers a
// login gone through again. It is asked of a refused answer as well — the
// provider's own refusal has no assertion to check —, and only for whom to
// tell: nothing it reads here proves anything.
func samlReauthAnswered(event *core.RequestEvent) (samlReauth, bool, error) {
	encoded := strings.TrimSpace(event.Request.Form.Get("SAMLResponse"))
	if encoded == "" || len(encoded) > leafen.SAMLMaxEncodedResponseBytes {
		return samlReauth{}, false, nil
	}
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(decoded) > leafen.SAMLMaxXMLResponseBytes {
		return samlReauth{}, false, nil
	}
	answered := struct {
		InResponseTo string `xml:"InResponseTo,attr"`
	}{}
	if xml.Unmarshal(decoded, &answered) != nil || answered.InResponseTo == "" {
		return samlReauth{}, false, nil
	}
	request := storedSAMLRequest{}
	err = event.App.DB().NewQuery(`SELECT [[id]], [[relay_state]], [[app_return]], [[app_challenge]]
		FROM {{leafen_saml_requests}} WHERE [[id]] = {:id}`).Bind(dbx.Params{"id": answered.InResponseTo}).One(&request)
	if errors.Is(err, sql.ErrNoRows) {
		return samlReauth{}, false, nil
	}
	if err != nil {
		return samlReauth{}, false, err
	}
	again := samlReauth{ID: leafen.SSOReauthOf(request.RelayState), RequestID: request.ID,
		AppReturn: leafen.AuthAppReturn{Address: request.AppReturn, Challenge: request.AppChallenge}}
	return again, again.ID != "", nil
}

// completeSAMLReauth takes the answer to a login gone through again: whose
// account it is, where it passed every check, and nothing more.
func completeSAMLReauth(event *core.RequestEvent, again samlReauth, verified verifiedSAMLResponse, refused error) error {
	answer := leafen.SSOReauthAnswer{Refused: leafen.ErrSSOReauthFailed}
	if refused == nil && verified.Context.RequestID != again.RequestID {
		refused = newSAMLProtocolError(leafen.ErrorCodeSAMLRequestMismatch, "SAML response answers another request")
	}
	if refused == nil {
		answer, refused = samlReauthAnswer(event.App, verified)
	}
	if refused != nil {
		event.App.Logger().Warn("leafen: a company's login to confirm a person wasn't verified", "provider", verified.Context.Provider.ID, "error", refused)
		answer = leafen.SSOReauthAnswer{Refused: leafen.ErrSSOReauthFailed}
	}
	return leafen.SSOReauthCameBack(event, again.ID, again.RequestID, again.AppReturn, answer)
}

// samlReauthAnswer is the account an answer names, by the rules a login
// takes it by (authorizeSAMLIdentity): the holder of its address, proven, on
// a domain of the connection and not turned off by its directory. The
// request and the assertion are taken as a login's are, once.
func samlReauthAnswer(app core.App, verified verifiedSAMLResponse) (leafen.SSOReauthAnswer, error) {
	answer := leafen.SSOReauthAnswer{}
	for _, statement := range verified.Assertion.AuthnStatements {
		if statement.AuthnInstant.After(answer.LoggedInAt) {
			answer.LoggedInAt = statement.AuthnInstant
		}
	}
	provider := verified.Context.Provider
	email, err := samlAssertionEmail(verified.Assertion, verified.Config.EmailAttribute)
	if err != nil {
		return answer, err
	}
	err = app.RunInTransaction(func(txApp core.App) error {
		now := time.Now().UTC()
		if err := cleanupExpiredSAMLLifecycle(txApp, now.UnixMilli()); err != nil {
			return err
		}
		if err := consumeSAMLRequest(txApp, verified.Context, now); err != nil {
			return err
		}
		userID, err := leafen.SSOReauthAccount(txApp, email)
		if err != nil || userID == "" {
			return err
		}
		if err := keepSAMLAssertion(txApp, provider.ID, verified.AssertionID, userID, now); err != nil {
			return err
		}
		if err := requireConnectionDomain(txApp, provider.ConnectionID, email); err != nil {
			return leafen.RefusedUnlessStorage(errSAMLIdentityDenied, err)
		}
		if deactivated, err := directoryDeactivated(txApp, provider.ConnectionID, userID); err != nil || deactivated {
			return leafen.RefusedUnlessStorage(errSAMLIdentityDenied, err)
		}
		answer.UserID = userID
		return nil
	})
	return answer, err
}
