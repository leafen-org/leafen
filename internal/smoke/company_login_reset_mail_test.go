package smoke

import (
	"bufio"
	"database/sql"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

// TestPasswordResetOfCompanyLoginPerson holds Leafen to what a password reset
// asked at the login screen does for someone whose company requires its
// single sign-on: no link goes to them, as a password chosen by it signs in
// nowhere, but a mail that says to log in with the company account; and
// whoever asked learns nothing, the answer being the one an address without
// an account gets, with the server's mail on or off.
func TestPasswordResetOfCompanyLoginPerson(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("the check starts the server program; skipped with -short")
	}
	s := startAccessSite(t, program(t), "LEAFEN_RATE_LIMIT_PROFILE=test")
	administrator := s.claimFirstAdministrator(t, "Mail Administrator", "")
	const person, nobody = "company.person@company-login.example.test", "nobody@company-login.example.test"
	provider := startSignInProvider(t, person)
	login := s.requireCompanySignOn(t, administrator, provider)
	// The company holds no domain here, so its login makes an account for
	// someone new only while the server takes sign-ups.
	s.setServerSettings(t, "signup_policy = 'public'")
	answer, _ := s.companySignOn(t, login, nil)
	answer.want(t, "the company's login", "", http.StatusOK)
	s.setServerSettings(t, "signup_policy = 'closed'")

	ask := func(email string) accessAnswer {
		return s.call(t, "", http.MethodPost, "/auth/password-reset/request", map[string]any{"email": email})
	}
	for _, email := range []string{person, nobody} {
		ask(email).want(t, "a reset on a server that sends no mail", "LEAFEN_EMAIL_DELIVERY_FAILED", http.StatusServiceUnavailable)
	}

	mails := s.mailsKept(t)
	known, unknown := ask(person), ask(nobody)
	known.want(t, "a reset for the company's person", "", http.StatusAccepted)
	if unknown.status != known.status || string(unknown.raw) != string(known.raw) {
		t.Fatalf("an address without an account is answered %s, one with an account %s", unknown, known)
	}
	var mail string
	select {
	case mail = <-mails:
	case <-time.After(requestWait):
		t.Fatal("no mail went to the company's person")
	}
	if !strings.Contains(mail, "To: <"+person+">") || !strings.Contains(mail, "company account") {
		t.Fatalf("the mail doesn't tell its person to log in with the company account:\n%s", mail)
	}
	if strings.Contains(mail, "reset-password") || strings.Contains(mail, "token=") {
		t.Fatal("a link to choose a password went to someone who can't log in with one")
	}
	select {
	case more := <-mails:
		t.Fatalf("another mail went out:\n%s", more)
	case <-time.After(time.Second):
	}
}

// mailsKept turns the server's mail on, to a mail server of the test's own
// that keeps what it takes, and answers the mails as they come, their lines
// joined again. It is written where the server keeps its settings.
func (s *accessSite) mailsKept(t *testing.T) <-chan string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	mails := make(chan string, 8)
	go func() {
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			go keepMails(connection, mails)
		}
	}()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(s.dir, "data.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(t.Context(), `UPDATE leafen_server_settings SET smtp_enabled = 1, smtp_host = '127.0.0.1', smtp_port = ?,
		smtp_username = '', smtp_password_cipher = '', smtp_tls_mode = 'none', sender_name = 'Leafen', sender_address = 'leafen@example.test'`,
		listener.Addr().(*net.TCPAddr).Port); err != nil {
		t.Fatal(err)
	}
	return mails
}

// keepMails takes the mails of one connection.
func keepMails(connection net.Conn, mails chan<- string) {
	defer connection.Close()
	say := func(line string) { _, _ = connection.Write([]byte(line + "\r\n")) }
	say("220 test")
	var mail strings.Builder
	taking := false
	for lines := bufio.NewScanner(connection); lines.Scan(); {
		line := lines.Text()
		switch verb := strings.ToUpper(line); {
		case taking && line == ".":
			taking = false
			mails <- strings.ReplaceAll(mail.String(), "=\n", "")
			mail.Reset()
			say("250 kept")
		case taking:
			mail.WriteString(line + "\n")
		case strings.HasPrefix(verb, "DATA"):
			taking = true
			say("354 go on")
		case strings.HasPrefix(verb, "QUIT"):
			say("221 bye")
			return
		default:
			say("250 ok")
		}
	}
}
