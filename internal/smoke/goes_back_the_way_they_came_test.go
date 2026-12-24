package smoke

import (
	"net/http"
	"regexp"
	"strings"
	"testing"
)

// mailedCode is the code on a line of its own in a mail.
var mailedCode = regexp.MustCompile(`(?m)^([A-Za-z]{6})\r?$`)

// TestFirstPasswordGoesBackTheWayTheyCame holds Leafen to what it says of an
// account with neither a password nor a passkey that no company made: a while
// after its person logged in, a first password asks them to go back the way
// they came. An address the server's mail proved gets a code, good for that
// one thing, from the login that asked, once — and for no service. Where the
// server sends no mail there is nothing to ask for, and nothing is.
func TestFirstPasswordGoesBackTheWayTheyCame(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("the check starts the server program; skipped with -short")
	}
	s := startAccessSite(t, program(t), "LEAFEN_RATE_LIMIT_PROFILE=test")
	administrator := s.claimFirstAdministrator(t, "Way Back Administrator", "")
	provider := startSignInProvider(t, "nobody@way-back.example.test")
	login := s.requireCompanySignOn(t, administrator, provider)
	setPassword := func(token string, given map[string]any) accessAnswer {
		body := map[string]any{"newPassword": "synthetic first password", "newPasswordConfirm": "synthetic first password"}
		for name, value := range given {
			body[name] = value
		}
		return s.call(t, token, http.MethodPost, "/account/password", body)
	}
	const setting, confirm = "account.password.set", "LEAFEN_PASSWORD_SET_CONFIRM"

	// comesIn makes an account as an administrator does, whose person came in
	// an hour ago by the login it is linked to from then on.
	comesIn := func(subject string) string {
		email := subject + "@way-back.example.test"
		provider.subject, provider.email = subject, email
		s.call(t, administrator.token, http.MethodPost, "/admin/accounts", map[string]any{"email": email, "name": subject}).
			want(t, "the account an administrator made", "", http.StatusCreated)
		answer, _ := s.companySignOn(t, login, nil)
		token := answer.want(t, "its login", "", http.StatusOK).token(t)
		s.signedInHoursAgo(t, s.accountOf(t, email), 1)
		return token
	}
	mailed, bare := comesIn("mailed"), comesIn("bare")

	linked := comesIn("linked")
	setPassword(linked, nil).want(t, "a first password from an old login", confirm, http.StatusForbidden)
	browser := newBrowser(t)
	again := s.confirmByCompany(t, browser, linked, setting)
	s.callFrom(t, browser, linked, "/account/password", map[string]any{"newPassword": "synthetic first password",
		"newPasswordConfirm": "synthetic first password", "ssoTicket": again.ticket, "ssoCode": again.code}).
		want(t, "with that login gone through again", "", http.StatusNoContent)

	// With that login off and no mail there is nothing to go back by.
	s.call(t, administrator.token, http.MethodPut, "/admin/sso/connections/"+s.connectionOf(t, login)+"/oidc", map[string]any{"enabled": false}).
		want(t, "the login turned off", "", http.StatusOK)
	setPassword(bare, nil).want(t, "a first password with nothing to go back by", "", http.StatusNoContent)

	mails := s.mailsKept(t)
	setPassword(mailed, nil).want(t, "a first password where the server sends mail", confirm, http.StatusForbidden)
	send := func(action string) (ticket, code string) {
		var sent struct {
			Ticket string `json:"ticket"`
			Mail   string `json:"mail"`
		}
		s.call(t, mailed, http.MethodPost, "/account/reauth/mail", map[string]any{"action": action}).
			want(t, "a code mailed for "+action, "", http.StatusOK).into(t, &sent)
		if strings.Contains(sent.Mail, "mailed@") {
			t.Fatalf("the screen is told the whole address: %q", sent.Mail)
		}
		found := mailedCode.FindStringSubmatch(<-mails)
		if found == nil {
			t.Fatal("the mail has no code")
		}
		return sent.Ticket, found[1]
	}
	const gone, refused = "LEAFEN_REAUTH_MAIL_EXPIRED", "LEAFEN_REAUTH_REFUSED"
	ticket, code := send("account.passkey.add")
	setPassword(mailed, map[string]any{"mailTicket": ticket, "mailCode": code}).want(t, "a code sent for a passkey", gone, http.StatusConflict)
	earlier, earlierCode := send(setting)
	ticket, code = send(setting)
	setPassword(mailed, map[string]any{"mailTicket": earlier, "mailCode": earlierCode}).want(t, "a code another gave way to", gone, http.StatusConflict)
	setPassword(mailed, map[string]any{"mailTicket": ticket, "mailCode": "zzzzzz"}).want(t, "a wrong code", refused, http.StatusForbidden)
	s.call(t, mailed, http.MethodPost, "/account/reauth/mail", map[string]any{"action": "smoke.service.step"}).
		want(t, "a code for a service's step", "LEAFEN_INVALID_INPUT", http.StatusBadRequest)
	setPassword(mailed, map[string]any{"mailTicket": ticket, "mailCode": code}).want(t, "the code", "", http.StatusNoContent)
}
