package delivery

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/smtp"
	"net/textproto"
	"strings"
	"time"

	"leafen.org/leafen/internal/netproxy"
)

// MailTimeout is how long a mail server has to answer each step of a send.
const MailTimeout = 5 * time.Second

// The encryption a mail server is reached with: none, STARTTLS after
// connecting, or TLS from the start.
const (
	EncryptionNone     = "none"
	EncryptionStartTLS = "starttls"
	EncryptionTLS      = "tls"
)

// MailServer is the mail server the administrator set.
type MailServer struct {
	Host string
	Port int
	// Encryption is one of EncryptionNone, EncryptionStartTLS and
	// EncryptionTLS.
	Encryption         string
	Username, Password string
	Sender             Sender
}

// Outcome is what a mail server did with a mail.
type Outcome string

const (
	// Accepted: the mail server took it.
	Accepted Outcome = "accepted"
	// NotSent: it never reached the mail server, or the server refused it, so
	// sending it again sends it once.
	NotSent Outcome = "settled_failure"
	// Uncertain: the connection broke as the mail went, so the server may
	// have taken it; sending it again might send it twice.
	Uncertain Outcome = "uncertain"
	// Stopped: a mail of a queue stopped short of its end, as the server is
	// stopping or its row couldn't be marked (SendQueuedMail): it wasn't sent,
	// through no fault of the mail server's, and goes again as it stands.
	Stopped Outcome = "stopped"
)

// Step is the step of a send that failed: what an administrator's test says,
// and what the log of a real send names.
type Step string

const (
	StepConnect    Step = "connect"
	StepEncryption Step = "encryption"
	StepSignIn     Step = "sign-in"
	StepSender     Step = "sender"
	StepRecipient  Step = "recipient"
	StepMessage    Step = "message"
)

// StepError is a send that failed at a step.
type StepError struct {
	Step Step
	Err  error
	// LoggedIn is whether the send had logged in by then: a server refuses
	// one that hasn't for things it takes from one that has.
	LoggedIn bool
}

func (failure StepError) Error() string {
	return "smtp " + string(failure.Step) + ": " + failure.Err.Error()
}

func (failure StepError) Unwrap() error { return failure.Err }

func failedAt(step Step, err error) error { return StepError{Step: step, Err: err} }

// addressRefused is a send that failed as the server was given the sender or
// the recipient.
func addressRefused(step Step, server MailServer, err error) error {
	return StepError{Step: step, Err: err, LoggedIn: server.Username != ""}
}

// SendMail sends one written mail (WriteMail) to one recipient by a mail
// server, ahead of the mail that stands behind (mail_road.go). Its
// destination passes the server's switch for its outside connections first
// (netproxy.Guard): off, a mail server outside this computer and its network
// is refused.
func SendMail(server MailServer, recipient string, message []byte) (Outcome, error) {
	passed := mailRoadTo(server).ahead()
	outcome, err := sendMail(context.Background(), server, recipient, message, mailPace{})
	passed(err)
	return outcome, err
}

// SendQueuedMail is SendMail for a mail a queue keeps a row of, which goes
// once however the server ends (mail_ending.go): ending is called right before
// the mail's end is sent, to mark its row (MailEnding); an error of its keeps
// the mail from being sent. ctx over before that stops the mail short; from
// then on it goes to its end.
func SendQueuedMail(ctx context.Context, server MailServer, recipient string, message []byte, ending func() error) (Outcome, error) {
	passed := mailRoadTo(server).ahead()
	outcome, err := sendQueued(ctx, server, recipient, message, ending)
	passed(err)
	return outcome, err
}

// sendQueued is SendQueuedMail with no place on the road.
func sendQueued(ctx context.Context, server MailServer, recipient string, message []byte, ending func() error) (Outcome, error) {
	unmarked := error(nil)
	outcome, err := sendMail(ctx, server, recipient, message, mailPace{body: MailTimeout, answer: MailTimeout, ending: func() error {
		unmarked = ending()
		return unmarked
	}})
	if outcome == NotSent && (unmarked != nil || ctx.Err() != nil) {
		return Stopped, errors.Join(err, ctx.Err())
	}
	return outcome, err
}

// mailPace is how a mail that may be large, and gives way, is sent: one with
// none has MailTimeout for the whole of it.
type mailPace struct {
	// body is how long its bytes may take to go, and answer the server to
	// take them once they went.
	body, answer time.Duration
	// ending is asked right before the mail's end is sent, after which the
	// server may have it whatever comes of the connection: an error of its
	// keeps the mail from being sent.
	ending func() error
}

// sendMail is SendMail with no place on the road: ctx over before the mail's
// end was sent closes the connection, and the server drops what it had of it.
func sendMail(ctx context.Context, server MailServer, recipient string, message []byte, pace mailPace) (Outcome, error) {
	if kept, err := keptMail(recipient, message, pace); err != nil {
		return NotSent, failedAt(StepMessage, err)
	} else if kept {
		return Accepted, nil
	}
	address := net.JoinHostPort(server.Host, fmt.Sprint(server.Port))
	if err := netproxy.Guard(ctx, server.Host); err != nil {
		return NotSent, failedAt(StepConnect, err)
	}
	dialer := &net.Dialer{Timeout: MailTimeout}
	var connection net.Conn
	var err error
	if server.Encryption == EncryptionTLS {
		// One time for reaching it and its handshake together.
		dialing, end := context.WithTimeout(ctx, MailTimeout)
		connection, err = (&tls.Dialer{NetDialer: dialer, Config: mailTLSConfig(server.Host)}).DialContext(dialing, "tcp", address)
		end()
	} else {
		connection, err = dialer.DialContext(ctx, "tcp", address)
	}
	if err != nil {
		// Reached, but no TLS the other way: the encryption's setting.
		var reaching *net.OpError
		if server.Encryption == EncryptionTLS && !(errors.As(err, &reaching) && reaching.Op == "dial") {
			return NotSent, failedAt(StepEncryption, err)
		}
		return NotSent, failedAt(StepConnect, err)
	}
	defer connection.Close()
	unheard := context.AfterFunc(ctx, func() { connection.Close() })
	defer unheard()
	if err := connection.SetDeadline(time.Now().Add(MailTimeout)); err != nil {
		return NotSent, failedAt(StepConnect, err)
	}
	client, err := smtp.NewClient(connection, server.Host)
	if err != nil {
		return NotSent, failedAt(StepConnect, err)
	}
	defer client.Close()
	if server.Encryption == EncryptionStartTLS {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return NotSent, failedAt(StepEncryption, errors.New("the server offers no STARTTLS"))
		}
		if err := client.StartTLS(mailTLSConfig(server.Host)); err != nil {
			return NotSent, failedAt(StepEncryption, err)
		}
	}
	if server.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", server.Username, server.Password, server.Host)); err != nil {
			// Go sends a password over an encrypted connection only.
			if strings.Contains(err.Error(), "unencrypted connection") {
				return NotSent, failedAt(StepEncryption, err)
			}
			return NotSent, failedAt(StepSignIn, err)
		}
	}
	if err := client.Mail(server.Sender.Address); err != nil {
		return NotSent, addressRefused(StepSender, server, err)
	}
	if err := client.Rcpt(recipient); err != nil {
		return NotSent, addressRefused(StepRecipient, server, err)
	}
	writer, err := client.Data()
	if err != nil {
		return NotSent, failedAt(StepMessage, err)
	}
	if pace.ending != nil {
		// Without its end the server drops a mail, so one that stops short of
		// it was never sent (RFC 5321, 3.8).
		_ = connection.SetDeadline(time.Now().Add(pace.body))
		if _, err := writer.Write(message); err != nil {
			return NotSent, failedAt(StepMessage, err)
		}
		// Once its row says so, it goes to its end whatever ctx says.
		if !unheard() {
			return NotSent, failedAt(StepMessage, context.Cause(ctx))
		}
		if err := pace.ending(); err != nil {
			return NotSent, failedAt(StepMessage, err)
		}
		_ = connection.SetDeadline(time.Now().Add(pace.answer))
	} else if _, err := writer.Write(message); err != nil {
		writer.Close()
		return Uncertain, failedAt(StepMessage, err)
	}
	if err := writer.Close(); err != nil {
		// A server that answers it won't have the mail doesn't.
		if refused := (*textproto.Error)(nil); pace.ending != nil && errors.As(err, &refused) {
			return NotSent, failedAt(StepMessage, err)
		}
		return Uncertain, failedAt(StepMessage, err)
	}
	// A successful DATA close includes the server's acceptance response. QUIT
	// is connection cleanup and cannot make that accepted external effect safe
	// to retry.
	_ = client.Quit()
	return Accepted, nil
}

func mailTLSConfig(host string) *tls.Config {
	return &tls.Config{MinVersion: tls.VersionTLS12, ServerName: host}
}
