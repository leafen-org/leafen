package smoke

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

// TestLoginScreenAnswersEveryAddressAlike holds Leafen to what someone who
// isn't logged in learns of an address by asking with it: nothing of whether
// an account has it, or was turned off. A password reset and an address's
// confirmation are answered the same, at once, while the mail server keeps
// them waiting, and the failure is told to the administrator; a wrong
// password is refused the same, the sixth in a row told to wait at an address
// with no account too; and a server closed to sign-up says so of every
// address.
func TestLoginScreenAnswersEveryAddressAlike(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("the check starts the server program; skipped with -short")
	}
	s := startAccessSite(t, program(t), "LEAFEN_RATE_LIMIT_PROFILE=test")
	administrator := s.claimFirstAdministrator(t, "Alike Administrator", "")
	const known, off, nobody = "known@alike.example.test", "off@alike.example.test", "nobody@alike.example.test"
	addresses := []string{known, off, nobody}
	const password = "a synthetic password 1"

	s.setServerSettings(t, "signup_policy = 'public'")
	for _, email := range []string{known, off} {
		s.call(t, "", http.MethodPost, "/auth/register", map[string]any{"email": email, "name": "Alike Person", "password": password}).
			want(t, "signing up "+email, "", http.StatusCreated)
	}
	s.turnOffAccount(t, administrator, off)

	s.setServerSettings(t, "signup_policy = 'closed'")
	s.alike(t, "a sign-up on a closed server", addresses, http.StatusForbidden, func(email string) accessAnswer {
		return s.call(t, "", http.MethodPost, "/auth/register", map[string]any{"email": email, "name": "Someone", "password": "another password 2"})
	})

	silent := silentMailServer(t)
	s.setServerSettings(t, "smtp_enabled = 1, smtp_host = '127.0.0.1', smtp_port = ?, smtp_username = '', smtp_password_cipher = '', "+
		"smtp_tls_mode = 'none', sender_name = 'Leafen', sender_address = 'leafen@example.test'", silent)
	for _, path := range []string{"/auth/password-reset/request", "/auth/verification/request"} {
		s.alike(t, path, addresses, http.StatusAccepted, func(email string) accessAnswer {
			asked := time.Now()
			answer := s.call(t, "", http.MethodPost, path, map[string]any{"email": email})
			// The mail server keeps a mail waiting for five seconds.
			if took := time.Since(asked); took > 4*time.Second {
				t.Fatalf("%s of %s was answered after %s, as the mail server kept its mail waiting", path, email, took)
			}
			return answer
		})
	}
	var settings struct {
		MailFailure *struct {
			Kind string `json:"kind"`
			Code string `json:"code"`
		} `json:"mailFailure"`
	}
	for until := time.Now().Add(requestWait); settings.MailFailure == nil; time.Sleep(200 * time.Millisecond) {
		if time.Now().After(until) {
			t.Fatal("the administrator wasn't told that a mail asked for at the login screen couldn't be sent")
		}
		s.call(t, administrator.token, http.MethodGet, "/admin/settings", nil).want(t, "the settings", "", http.StatusOK).into(t, &settings)
	}
	if settings.MailFailure.Kind != "password_reset" || settings.MailFailure.Code != "LEAFEN_EMAIL_SERVER_TIMEOUT" {
		t.Fatalf("the administrator is told of %+v, not of a password reset the mail server never answered", *settings.MailFailure)
	}

	for try := 1; try <= 6; try++ {
		status := http.StatusUnauthorized
		if try == 6 {
			status = http.StatusTooManyRequests
		}
		s.alike(t, fmt.Sprintf("wrong password %d", try), addresses, status, func(email string) accessAnswer {
			return s.call(t, "", http.MethodPost, "/auth/login",
				map[string]any{"email": email, "password": "not the password 3", "requestId": fmt.Sprintf("alike-%d-%s", try, email[:3])})
		})
	}
}

// alike asks with each address and fails unless the answers say the same.
func (s *accessSite) alike(t *testing.T, what string, addresses []string, status int, ask func(email string) accessAnswer) {
	t.Helper()
	first := ""
	for _, email := range addresses {
		answer := ask(email).want(t, what+" of "+email, "", status)
		var said map[string]any
		answer.into(t, &said)
		if refusal, refused := said["error"].(map[string]any); refused {
			delete(refusal, "reference")
		}
		words, err := json.Marshal(said)
		if err != nil {
			t.Fatal(err)
		}
		if first == "" {
			first = string(words)
		} else if string(words) != first {
			t.Fatalf("%s is answered %s of %s, and %s of %s", what, first, addresses[0], words, email)
		}
	}
}

// turnOffAccount has the administrator turn an account off.
func (s *accessSite) turnOffAccount(t *testing.T, administrator accessPerson, email string) {
	t.Helper()
	var directory struct {
		Items []struct {
			ID       string `json:"id"`
			Email    string `json:"email"`
			Revision int    `json:"revision"`
		} `json:"items"`
	}
	s.call(t, administrator.token, http.MethodGet, "/admin/accounts", nil).want(t, "the accounts", "", http.StatusOK).into(t, &directory)
	for _, account := range directory.Items {
		if account.Email == email {
			s.call(t, administrator.token, http.MethodPatch, "/admin/accounts/"+account.ID+"/state",
				map[string]any{"requestId": "alike-turned-off", "expectedRevision": account.Revision, "status": "disabled"}).
				want(t, "turning "+email+" off", "", http.StatusOK)
			return
		}
	}
	t.Fatalf("the accounts don't list %s", email)
}

// setServerSettings writes the server's settings where it keeps them.
func (s *accessSite) setServerSettings(t *testing.T, assignments string, values ...any) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(s.dir, "data.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(t.Context(), "UPDATE leafen_server_settings SET "+assignments, values...); err != nil {
		t.Fatal(err)
	}
}

// silentMailServer takes connections and never says a word, and answers its port.
func silentMailServer(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer connection.Close()
				_, _ = io.Copy(io.Discard, connection)
			}()
		}
	}()
	return listener.Addr().(*net.TCPAddr).Port
}
