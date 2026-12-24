package smoke

import (
	"database/sql"
	"net/http"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

// TestCompanyDomainGoneBeforeItsConnection holds Leafen to letting a
// company's accounts go when its connection is deleted, whichever of the
// domain and the connection goes first: an account only its address's domain
// ties to the connection is asked for a company's login no one can go through
// any more until then, and its person sets a password of theirs after.
func TestCompanyDomainGoneBeforeItsConnection(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("the check starts the server program; skipped with -short")
	}
	s := startAccessSite(t, program(t), "LEAFEN_RATE_LIMIT_PROFILE=test")
	administrator := s.claimFirstAdministrator(t, "Company Administrator", "")
	const domain, email = "gone-first.example.test", "known.by.domain@gone-first.example.test"
	login := s.requireCompanySignOn(t, administrator, startSignInProvider(t, email))
	// Its person comes in by a code below, and none is made for someone whose
	// company requires its login of them.
	s.call(t, administrator.token, http.MethodPut, "/admin/sso/connections/"+s.connectionOf(t, login)+"/oidc", map[string]any{"enforcement": "optional"}).
		want(t, "the company's login no longer required", "", http.StatusOK)
	s.directorySends(t, administrator, login, domain, email)
	// As one its SAML login made: known by its domain, on no directory's list and linked to no login.
	s.writeKept(t, `DELETE FROM leafen_sso_people`)
	var code struct {
		Code string `json:"code"`
	}
	s.call(t, administrator.token, http.MethodPost, "/admin/accounts/"+s.accountOf(t, email)+"/device-codes", map[string]any{}).
		want(t, "a code for the company's person", "", http.StatusCreated).into(t, &code)
	person := s.joinWithCode(t, code.Code)
	setPassword := func() accessAnswer {
		return s.call(t, person.token, http.MethodPost, "/account/password",
			map[string]any{"newPassword": "synthetic first password", "newPasswordConfirm": "synthetic first password"})
	}
	setPassword().want(t, "a first password", "LEAFEN_PASSWORD_SET_CONFIRM", http.StatusForbidden)
	s.call(t, administrator.token, http.MethodDelete, "/admin/sso/domains/"+domain, nil).want(t, "the domain taken off", "", http.StatusNoContent)
	setPassword().want(t, "a first password with the domain gone", "LEAFEN_REAUTH_SSO_OFF", http.StatusConflict)
	s.call(t, administrator.token, http.MethodDelete, "/admin/sso/connections/"+s.connectionOf(t, login), nil).
		want(t, "the connection deleted", "", http.StatusNoContent)
	setPassword().want(t, "a first password with the connection gone too", "", http.StatusNoContent)
}

// writeKept writes where the server keeps what a test can't have it do.
func (s *accessSite) writeKept(t *testing.T, statement string, values ...any) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(s.dir, "data.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(t.Context(), statement, values...); err != nil {
		t.Fatal(err)
	}
}
