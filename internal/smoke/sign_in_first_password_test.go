package smoke

import (
	"net/http"
	"testing"
)

// TestCompanySignOnAsksNoPassword holds Leafen to its promise that someone
// who signs in through their company's single sign-on, which their account
// must use, is never kept out by a password they can't use: an account an
// administrator made, or whose password one reset, opens at its first
// sign-on. The administrator's one-time link still asks for a password, as
// its person has no other way back in.
func TestCompanySignOnAsksNoPassword(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("the check starts the server program; skipped with -short")
	}
	s := startAccessSite(t, program(t), "LEAFEN_RATE_LIMIT_PROFILE=test")
	administrator := s.claimFirstAdministrator(t, "First Password Administrator", "")
	const email = "signs-on@first-password.example.test"
	made := s.madeAccount(t, administrator, email)
	provider := startSignInProvider(t, email)
	login := s.requireCompanySignOn(t, administrator, provider)

	answer, _ := s.companySignOn(t, login, nil)
	s.wantPasswordAsked(t, answer.want(t, "the first sign-on", "", http.StatusOK).token(t), false)

	s.call(t, administrator.token, http.MethodPut, "/admin/accounts/"+made.id+"/password", map[string]any{
		"requestId": "first-password-reset", "expectedRevision": 1,
	}).want(t, "the administrator's reset", "", http.StatusOK)
	answer, _ = s.companySignOn(t, login, nil)
	s.wantPasswordAsked(t, answer.want(t, "a sign-on after the reset", "", http.StatusOK).token(t), false)

	linked := s.madeAccount(t, administrator, "opens-link@first-password.example.test")
	s.wantPasswordAsked(t, s.call(t, "", http.MethodPost, "/auth/device", map[string]any{"code": linked.linkCode}).
		want(t, "the administrator's link", "", http.StatusCreated).token(t), true)
}

// madeAccount is an account an administrator made: its id, and the code of
// the one-time link its person comes in by.
type madeAccount struct{ id, linkCode string }

func (s *accessSite) madeAccount(t *testing.T, administrator accessPerson, email string) madeAccount {
	t.Helper()
	var made struct {
		Account struct {
			ID string `json:"id"`
		} `json:"account"`
		FirstLinkCode string `json:"firstLinkCode"`
	}
	s.call(t, administrator.token, http.MethodPost, "/admin/accounts", map[string]any{"email": email, "name": "Made Person"}).
		want(t, "the administrator's new account", "", http.StatusCreated).into(t, &made)
	if made.Account.ID == "" || made.FirstLinkCode == "" {
		t.Fatal("the new account has no id or no link")
	}
	return madeAccount{id: made.Account.ID, linkCode: made.FirstLinkCode}
}

// wantPasswordAsked fails unless the sign-in is asked to choose a password
// before anything else, or isn't, as asked says.
func (s *accessSite) wantPasswordAsked(t *testing.T, token string, asked bool) {
	t.Helper()
	var state struct {
		MustChangePassword bool `json:"mustChangePassword"`
		PasswordSet        bool `json:"passwordSet"`
	}
	s.call(t, token, http.MethodGet, "/account/state", nil).want(t, "the account's state", "", http.StatusOK).into(t, &state)
	if state.MustChangePassword != asked || state.PasswordSet {
		t.Fatalf("the sign-in is asked for a password: %v (password set: %v), want %v", state.MustChangePassword, state.PasswordSet, asked)
	}
}
