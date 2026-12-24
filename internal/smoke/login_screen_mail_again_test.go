package smoke

import (
	"database/sql"
	"net/http"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

var mailedLinkToken = regexp.MustCompile(`#token=(?:3D)?(lat_[A-Za-z0-9_-]+)`)

// TestLoginScreenMailsAgain holds Leafen to what someone gets who asks for a
// login screen's mail again: another one, a minute at the soonest, and no
// more than three whose links still open, whoever asks and however often —
// none of those pushed out by more asking. Any of the links does what it is
// for, once: it ends the others, as a password changed in settings and the
// account turned off do. And someone who signed up and lost the confirmation
// gets it again.
func TestLoginScreenMailsAgain(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("the check starts the server program; skipped with -short")
	}
	s := startAccessSite(t, program(t), "LEAFEN_RATE_LIMIT_PROFILE=test")
	administrator := s.claimFirstAdministrator(t, "Mails Administrator", "")
	mails := s.mailsKept(t)
	s.setServerSettings(t, "signup_policy = 'public', require_email_verification = 0")
	const password = "a synthetic password 1"
	signUp := func(email string, status int) {
		s.call(t, "", http.MethodPost, "/auth/register", map[string]any{"email": email, "name": "Mails Person", "password": password}).
			want(t, "signing up "+email, "", status)
	}
	const reset, confirmation = "/auth/password-reset/request", "/auth/verification/request"
	ask := func(path, email string) {
		s.call(t, "", http.MethodPost, path, map[string]any{"email": email}).want(t, "asking for a mail to "+email, "", http.StatusAccepted)
	}
	opens := func(token string) bool {
		return s.call(t, "", http.MethodPost, "/auth/password-reset/check", map[string]any{"token": token}).ok()
	}

	const person = "person@mails.example.test"
	signUp(person, http.StatusCreated)
	ask(reset, person)
	links := []string{nextLink(t, mails)}
	ask(reset, person)
	noMail(t, mails, "asked again at once")
	for range 2 {
		s.minutePasses(t)
		ask(reset, person)
		links = append(links, nextLink(t, mails))
	}
	for range 3 {
		s.minutePasses(t)
		ask(reset, person)
	}
	noMail(t, mails, "asked again with three links open")
	for index, link := range links {
		if !opens(link) {
			t.Fatalf("link %d of three is closed by the asking after it", index+1)
		}
	}
	s.call(t, "", http.MethodPost, "/auth/password-reset/confirm", map[string]any{"token": links[0], "password": password + "a", "passwordConfirm": password + "a"}).
		want(t, "the first mail's link", "", http.StatusOK)
	for index, link := range links {
		if opens(link) {
			t.Fatalf("link %d still opens once one of them was used", index+1)
		}
	}

	var session struct {
		Token string `json:"token"`
	}
	s.call(t, "", http.MethodPost, "/auth/login", map[string]any{"email": person, "password": password + "a", "requestId": "mails-again-login"}).
		want(t, "the login with the new password", "", http.StatusOK).into(t, &session)
	for _, ending := range []struct {
		what string
		do   func()
	}{
		{"the password was changed in settings", func() {
			s.call(t, session.Token, http.MethodPut, "/account/password", map[string]any{
				"currentPassword": password + "a", "newPassword": password + "b", "newPasswordConfirm": password + "b",
			}).want(t, "changing the password", "", http.StatusOK)
		}},
		{"the account was turned off", func() { s.turnOffAccount(t, administrator, person) }},
	} {
		s.minutePasses(t)
		ask(reset, person)
		link := nextLink(t, mails)
		if !opens(link) {
			t.Fatalf("a new link is closed before %s", ending.what)
		}
		ending.do()
		if opens(link) {
			t.Fatalf("a reset link still opens after %s", ending.what)
		}
	}

	s.setServerSettings(t, "require_email_verification = 1")
	const newcomer = "newcomer@mails.example.test"
	signUp(newcomer, http.StatusAccepted)
	first := nextLink(t, mails)
	s.call(t, "", http.MethodPost, "/auth/login", map[string]any{"email": newcomer, "password": password, "requestId": "mails-again-early"}).
		want(t, "a login before the confirmation", "LEAFEN_EMAIL_VERIFICATION_REQUIRED", http.StatusForbidden)
	s.minutePasses(t)
	ask(confirmation, newcomer)
	second := nextLink(t, mails)
	if first == second {
		t.Fatal("the second mail carries the first one's link")
	}
	s.call(t, "", http.MethodPost, "/auth/verification/confirm", map[string]any{"token": first}).
		want(t, "the first mail's confirmation, with a second one sent", "", http.StatusOK)
	s.call(t, "", http.MethodPost, "/auth/verification/confirm", map[string]any{"token": second}).
		want(t, "the second mail's once the first confirmed", "LEAFEN_AUTH_TOKEN_CONSUMED", http.StatusConflict)
	s.call(t, "", http.MethodPost, "/auth/login", map[string]any{"email": newcomer, "password": password, "requestId": "mails-again-confirmed"}).
		want(t, "a login once confirmed", "", http.StatusOK)
}

// minutePasses has the mails asked for so far be a minute older.
func (s *accessSite) minutePasses(t *testing.T) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(s.dir, "data.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(t.Context(), "UPDATE leafen_auth_messages SET created_at = created_at - 60000"); err != nil {
		t.Fatal(err)
	}
}

// nextLink is the token of the link the next mail carries. A mail with none —
// an account's security notice — is passed over.
func nextLink(t *testing.T, mails <-chan string) string {
	t.Helper()
	for timeout := time.After(requestWait); ; {
		select {
		case mail := <-mails:
			if link := mailedLinkToken.FindStringSubmatch(mail); link != nil {
				return link[1]
			}
		case <-timeout:
			t.Fatal("no mail with a link came")
		}
	}
}

// noMail fails when a mail with a link comes that shouldn't.
func noMail(t *testing.T, mails <-chan string, when string) {
	t.Helper()
	for timeout := time.After(time.Second); ; {
		select {
		case mail := <-mails:
			if mailedLinkToken.MatchString(mail) {
				t.Fatalf("a mail with a link went out %s", when)
			}
		case <-timeout:
			return
		}
	}
}
