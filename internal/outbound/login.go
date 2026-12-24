package outbound

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Logging a socket in (docs/platform-apps.md "leafen_socket"): for a mail
// server's socket the manifest says how it logs in, and Leafen does it before
// the app has the socket — IMAP or SMTP, over TLS from the first byte or once
// STARTTLS turned it on, in the clear on the private network alone. The app
// names the credential and gets a socket that is logged in; the password goes
// nowhere but into the login. What the server says meanwhile stays here: the
// app is told whether it went, and why not in Leafen's words, as a server may
// say back what it was given.

// SocketLogin is how long a server has for its greeting and the login.
const SocketLogin = 30 * time.Second

const (
	// loginLine and loginLines bound what a server says while it logs one in.
	loginLine  = 8 << 10
	loginLines = 500
	// loginHello is how the server names itself to a mail server: as no
	// address of its own, which is no app's to learn.
	loginHello = "localhost"
)

// Why a login didn't go, each as the app is told it.
var (
	errLoginNo       = errors.New("the server refused the login: the user name or the password isn't right, or it wants one made for apps")
	errLoginPlain    = errors.New("the server takes no login with a password")
	errLoginClear    = errors.New("the server offers no encryption (STARTTLS), and a password isn't sent without it")
	errLoginPublic   = errors.New("the address isn't on the private network, and a password isn't sent there without encryption")
	errLoginBusy     = errors.New("the server takes no login now; try later")
	errLoginStranger = errors.New("the server didn't answer as a mail server of this kind does")
	errLoginTLS      = errors.New("the server's encryption isn't one to trust: its certificate isn't for this address, ran out, or no one known signed it")
	errLoginGone     = errors.New("the connection broke, or the server took too long, as Leafen logged in")

	// loginTroubles are those that aren't the server's no to who logs in.
	loginTroubles = []error{errLoginPlain, errLoginClear, errLoginPublic, errLoginBusy, errLoginStranger, errLoginTLS, errLoginGone}
)

// startsClear are the ports where a mail server speaks in the clear first and turns encryption on when asked.
var startsClear = []int{25, 143, 587}

// logIn connects to an entry's address and logs in there; rest is what the
// server said after the login, which is the app's to read.
func logIn(ctx context.Context, entry *SocketEntry, address, user, password string) (conn net.Conn, rest []byte, err error) {
	ctx, cancel := context.WithTimeout(ctx, SocketLogin)
	defer cancel()
	addresses, port, err := leadsTo(ctx, address, entry.PrivateNetwork)
	if err != nil {
		return nil, nil, err
	}
	if !entry.TLS && slices.ContainsFunc(addresses, Public) {
		return nil, nil, errLoginPublic
	}
	trust := &tls.Config{ServerName: entry.Host, MinVersion: tls.VersionTLS12, RootCAs: socketRoots}
	clearFirst := !entry.TLS || slices.Contains(startsClear, entry.Port)
	for {
		if conn, err = dialFirst(ctx, "tcp", addresses, port); err != nil {
			return nil, nil, err
		}
		if clearFirst {
			break
		}
		secured := tls.Client(conn, trust)
		if err = secured.HandshakeContext(ctx); err == nil {
			conn = secured
			break
		}
		_ = conn.Close()
		// A server that speaks in the clear first, at a port that doesn't say so.
		if stranger := (tls.RecordHeaderError{}); !errors.As(err, &stranger) {
			return nil, nil, untrusted(err)
		}
		clearFirst = true
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Now()) })
	defer stop()
	talk := &loginTalk{ctx: ctx, conn: conn, reader: bufio.NewReaderSize(conn, loginLine), trust: trust, turnOn: entry.TLS && clearFirst}
	switch entry.Login {
	case "imap":
		err = talk.imap(user, password)
	case "smtp":
		err = talk.smtp(user, password)
	default:
		err = errLoginStranger
	}
	if err == nil && !stop() {
		err = errLoginGone
	}
	if err != nil {
		_ = talk.conn.Close()
		return nil, nil, err
	}
	rest, _ = talk.reader.Peek(talk.reader.Buffered())
	return talk.conn, slices.Clone(rest), nil
}

func untrusted(err error) error {
	if wrong := new(tls.CertificateVerificationError); errors.As(err, &wrong) {
		return errLoginTLS
	}
	return errLoginGone
}

// loginTalk is what is said with a server until it has logged in.
type loginTalk struct {
	ctx    context.Context
	conn   net.Conn
	reader *bufio.Reader
	trust  *tls.Config
	// turnOn says encryption is still to be turned on, before anything else.
	turnOn bool
	lines  int
	tag    int
}

func (talk *loginTalk) say(line string) error {
	if _, err := talk.conn.Write([]byte(line + "\r\n")); err != nil {
		return errLoginGone
	}
	return nil
}

func (talk *loginTalk) hear() (string, error) {
	line, err := talk.reader.ReadSlice('\n')
	talk.lines++
	switch {
	case errors.Is(err, bufio.ErrBufferFull) || talk.lines > loginLines:
		return "", errLoginStranger
	case err != nil:
		return "", errLoginGone
	}
	return strings.TrimRight(string(line), "\r\n"), nil
}

// encrypt turns encryption on. What the server said before it, past its yes,
// anyone on the way may have said: a server that did is no longer listened to.
func (talk *loginTalk) encrypt() error {
	if talk.reader.Buffered() > 0 {
		return errLoginStranger
	}
	secured := tls.Client(talk.conn, talk.trust)
	if err := secured.HandshakeContext(talk.ctx); err != nil {
		return untrusted(err)
	}
	talk.conn, talk.reader, talk.turnOn = secured, bufio.NewReaderSize(secured, loginLine), false
	return nil
}

// plainToken is a user name and a password as SASL's PLAIN has them.
func plainToken(user, password string) string {
	return base64.StdEncoding.EncodeToString([]byte("\x00" + user + "\x00" + password))
}

func quotedIMAP(text string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(text) + `"`
}

// loginForms are a password in every form a login here sends it, for what
// comes back to be masked by.
func loginForms(user, password string) []string {
	return []string{password, quotedIMAP(password), base64.StdEncoding.EncodeToString([]byte(password)), plainToken(user, password)}
}

// imap logs in as IMAP does (RFC 3501, 4616, 4959).
func (talk *loginTalk) imap(user, password string) error {
	greeting, err := talk.hear()
	switch greeting = strings.ToUpper(greeting); {
	case err != nil:
		return err
	case strings.HasPrefix(greeting, "* BYE"):
		return errLoginBusy
	case !strings.HasPrefix(greeting, "* OK"):
		// One logged in already (PREAUTH) is no one's login, and can't be encrypted any more.
		return errLoginStranger
	}
	can, err := talk.imapCan()
	if err != nil {
		return err
	}
	if talk.turnOn {
		if !can["STARTTLS"] {
			return errLoginClear
		}
		if said, _, err := talk.imapAsk("STARTTLS", nil); err != nil || said != "OK" {
			return either(err, errLoginClear)
		}
		if err := talk.encrypt(); err != nil {
			return err
		}
		if can, err = talk.imapCan(); err != nil {
			return err
		}
	}
	said, code := "", ""
	switch {
	case can["AUTH=PLAIN"] && can["SASL-IR"]:
		said, code, err = talk.imapAsk("AUTHENTICATE PLAIN "+plainToken(user, password), nil)
	case can["AUTH=PLAIN"]:
		said, code, err = talk.imapAsk("AUTHENTICATE PLAIN", []string{plainToken(user, password)})
	case can["LOGINDISABLED"]:
		return errLoginPlain
	default:
		parts := imapWords("LOGIN", user, password)
		said, code, err = talk.imapAsk(parts[0], parts[1:])
	}
	switch {
	case err != nil:
		return err
	case said == "OK":
		return nil
	case said == "BAD":
		return errLoginPlain
	case slices.Contains([]string{"UNAVAILABLE", "INUSE", "LIMIT", "SERVERBUG", "CONTACTADMIN"}, code):
		return errLoginBusy
	}
	return errLoginNo
}

// imapWords is a command with its values as IMAP writes them: in quotes, or
// where one has letters quotes don't take, its length and then itself, once
// the server asks on.
func imapWords(command string, values ...string) []string {
	parts := []string{command}
	for _, value := range values {
		last := &parts[len(parts)-1]
		if !strings.ContainsFunc(value, func(letter rune) bool { return letter < ' ' || letter > '~' }) {
			*last += " " + quotedIMAP(value)
			continue
		}
		*last += fmt.Sprintf(" {%d}", len(value))
		parts = append(parts, value)
	}
	return parts
}

// imapCan is what the server says it can do.
func (talk *loginTalk) imapCan() (map[string]bool, error) {
	tag, err := talk.imapSay("CAPABILITY")
	if err != nil {
		return nil, err
	}
	for can := map[string]bool{}; ; {
		line, err := talk.hear()
		if err != nil {
			return nil, err
		}
		line = strings.ToUpper(line)
		if said, rest, _ := strings.Cut(line, " "); said == tag {
			if !strings.HasPrefix(rest, "OK") {
				return nil, errLoginStranger
			}
			return can, nil
		}
		if named, listed := strings.CutPrefix(line, "* CAPABILITY "); listed {
			for _, each := range strings.Fields(named) {
				can[each] = true
			}
		}
	}
}

func (talk *loginTalk) imapSay(command string) (tag string, err error) {
	talk.tag++
	tag = "LF" + strconv.Itoa(talk.tag)
	return tag, talk.say(tag + " " + command)
}

// imapAsk sends a command, and each of more as the server asks on; said is
// its answer (OK, NO or BAD) and code the answer's code, a word IMAP names.
func (talk *loginTalk) imapAsk(command string, more []string) (said, code string, err error) {
	tag, err := talk.imapSay(command)
	if err != nil {
		return "", "", err
	}
	for {
		line, err := talk.hear()
		if err != nil {
			return "", "", err
		}
		if strings.HasPrefix(line, "+") {
			next := "*" // Leaves off a command that asks for more than it takes.
			if len(more) > 0 {
				next, more = more[0], more[1:]
			}
			if err := talk.say(next); err != nil {
				return "", "", err
			}
			continue
		}
		words := strings.Fields(strings.ToUpper(line))
		switch {
		case len(words) < 2:
		case words[0] == tag:
			if len(words) > 2 && strings.HasPrefix(words[2], "[") {
				code = strings.Trim(words[2], "[]")
			}
			return words[1], code, nil
		case words[0] == "*" && words[1] == "BYE":
			return "", "", errLoginBusy
		}
	}
}

// smtp logs in as a mail client does to hand its mail in (RFC 5321, 3207, 4954).
func (talk *loginTalk) smtp(user, password string) error {
	if code, _, err := talk.smtpHear(); err != nil || code != 220 {
		return either(err, smtpNo(code))
	}
	can, err := talk.smtpHello()
	if err != nil {
		return err
	}
	if talk.turnOn {
		if _, offered := can["STARTTLS"]; !offered {
			return errLoginClear
		}
		if code, _, err := talk.smtpAsk("STARTTLS"); err != nil || code != 220 {
			return either(err, errLoginClear)
		}
		if err := talk.encrypt(); err != nil {
			return err
		}
		if can, err = talk.smtpHello(); err != nil {
			return err
		}
	}
	ways, code := strings.Fields(can["AUTH"]), 0
	switch {
	case slices.Contains(ways, "PLAIN"):
		code, _, err = talk.smtpAsk("AUTH PLAIN " + plainToken(user, password))
		if err == nil && code == 334 {
			code, _, err = talk.smtpAsk(plainToken(user, password))
		}
	case slices.Contains(ways, "LOGIN"):
		code, _, err = talk.smtpAsk("AUTH LOGIN")
		for _, value := range []string{user, password} {
			if err == nil && code == 334 {
				code, _, err = talk.smtpAsk(base64.StdEncoding.EncodeToString([]byte(value)))
			}
		}
	default:
		return errLoginPlain
	}
	if err != nil || code != 235 {
		return either(err, smtpNo(code))
	}
	return nil
}

// smtpHello greets the server and is what it says it can do, by name.
func (talk *loginTalk) smtpHello() (map[string]string, error) {
	code, lines, err := talk.smtpAsk("EHLO " + loginHello)
	if err != nil || code != 250 {
		return nil, either(err, smtpNo(code))
	}
	can := map[string]string{}
	for _, line := range lines[1:] {
		// "AUTH=PLAIN LOGIN" is how some write it beside, or for, "AUTH PLAIN LOGIN".
		name, rest, _ := strings.Cut(strings.Replace(strings.ToUpper(line), "AUTH=", "AUTH ", 1), " ")
		can[name] = strings.TrimSpace(can[name] + " " + rest)
	}
	return can, nil
}

func (talk *loginTalk) smtpAsk(command string) (int, []string, error) {
	if err := talk.say(command); err != nil {
		return 0, nil, err
	}
	return talk.smtpHear()
}

// smtpHear is an answer: its number, and its lines without it.
func (talk *loginTalk) smtpHear() (int, []string, error) {
	for lines := []string{}; ; {
		line, err := talk.hear()
		if err != nil {
			return 0, nil, err
		}
		if len(line) < 3 {
			return 0, nil, errLoginStranger
		}
		code, err := strconv.Atoi(line[:3])
		if err != nil || code < 200 || code > 599 || len(line) > 3 && line[3] != ' ' && line[3] != '-' {
			return 0, nil, errLoginStranger
		}
		lines = append(lines, strings.TrimSpace(line[min(len(line), 4):]))
		if len(line) == 3 || line[3] == ' ' {
			return code, lines, nil
		}
	}
}

// smtpNo is what a server's no means, by its number.
func smtpNo(code int) error {
	switch {
	case code >= 400 && code < 500 || code == 554:
		return errLoginBusy
	case code == 502 || code == 503 || code == 504:
		return errLoginPlain
	case code == 530 || code == 534 || code == 535 || code == 538 || code == 550:
		return errLoginNo
	}
	return errLoginStranger
}

// either is the error met, else what was made of the answer.
func either(err, meant error) error {
	if err != nil {
		return err
	}
	return meant
}
