package smoke

import (
	"net/http"
	"testing"
)

// TestLinkedLoginConfirmsWhatIsFinal holds Leafen to what it says of an
// account with neither a password nor a passkey whose person comes in by a
// login it is linked to: before what can't be undone it asks for that login,
// gone through again, and takes no server's name typed at an open screen —
// but where the login is off, when the name is all there is, and they aren't
// kept from what is theirs to do.
func TestLinkedLoginConfirmsWhatIsFinal(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("the check starts the server program; skipped with -short")
	}
	s := startAccessSite(t, program(t), "LEAFEN_RATE_LIMIT_PROFILE=test")
	administrator := s.claimFirstAdministrator(t, "Final Step Administrator", "")
	const email = "linked@final-step.example.test"
	provider := startSignInProvider(t, email)
	login := s.requireCompanySignOn(t, administrator, provider)
	s.call(t, administrator.token, http.MethodPost, "/admin/accounts", map[string]any{"email": email, "name": "Linked"}).
		want(t, "the account an administrator made", "", http.StatusCreated)
	provider.subject = "linked"
	answer, _ := s.companySignOn(t, login, nil)
	token := answer.want(t, "its login", "", http.StatusOK).token(t)

	const action = "smoke.service.final"
	type ways struct {
		SSO        bool   `json:"sso"`
		Login      string `json:"login"`
		ServerName string `json:"serverName"`
	}
	read := func() (has ways) {
		s.call(t, token, http.MethodGet, "/account/reauth", nil).want(t, "the ways to confirm", "", http.StatusOK).into(t, &has)
		return has
	}
	has := read()
	if !has.SSO || has.Login != "company" || has.ServerName == "" {
		t.Fatalf("the account confirms by %+v; want the login it is linked to, and the server's name for opening a place unasked", has)
	}
	name := func() accessAnswer {
		return s.call(t, token, http.MethodPost, "/account/reauth", map[string]any{"action": action, "serverName": has.ServerName})
	}
	name().want(t, "the server's name typed", "LEAFEN_REAUTH_FAILED", http.StatusConflict)

	browser := newBrowser(t)
	again := s.confirmByCompany(t, browser, token, action)
	s.callFrom(t, browser, token, "/account/reauth", map[string]any{"action": "smoke.service.other", "ssoTicket": again.ticket, "ssoCode": again.code}).
		want(t, "the login gone through for another step", "LEAFEN_REAUTH_REFUSED", http.StatusForbidden)
	again = s.confirmByCompany(t, browser, token, action)
	s.callFrom(t, browser, token, "/account/reauth", map[string]any{"action": action, "ssoTicket": again.ticket, "ssoCode": again.code}).
		want(t, "the login gone through again", "", http.StatusOK)

	s.call(t, administrator.token, http.MethodPut, "/admin/sso/connections/"+s.connectionOf(t, login)+"/oidc", map[string]any{"enabled": false}).
		want(t, "the login turned off", "", http.StatusOK)
	if off := read(); off.SSO || off.ServerName == "" {
		t.Fatalf("with its login off the account confirms by %+v; want the server's name", off)
	}
	name().want(t, "the server's name, all there is", "", http.StatusOK)
}
