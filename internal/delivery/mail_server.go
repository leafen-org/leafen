package delivery

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/smtp"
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
}

func (failure StepError) Error() string {
	return "smtp " + string(failure.Step) + ": " + failure.Err.Error()
}

func (failure StepError) Unwrap() error { return failure.Err }

func failedAt(step Step, err error) error { return StepError{Step: step, Err: err} }

// SendMail sends one written mail (WriteMail) to one recipient by a mail
// server. Its destination passes the server's switch for its outside
// connections first (netproxy.Guard): off, a mail server outside this
// computer and its network is refused.
func SendMail(server MailServer, recipient string, message []byte) (Outcome, error) {
	address := net.JoinHostPort(server.Host, fmt.Sprint(server.Port))
	if err := netproxy.Guard(context.Background(), server.Host); err != nil {
		return NotSent, failedAt(StepConnect, err)
	}
	dialer := &net.Dialer{Timeout: MailTimeout}
	var connection net.Conn
	var err error
	if server.Encryption == EncryptionTLS {
		connection, err = tls.DialWithDialer(dialer, "tcp", address, mailTLSConfig(server.Host))
	} else {
		connection, err = dialer.Dial("tcp", address)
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
		return NotSent, failedAt(StepSender, err)
	}
	if err := client.Rcpt(recipient); err != nil {
		return NotSent, failedAt(StepRecipient, err)
	}
	writer, err := client.Data()
	if err != nil {
		return NotSent, failedAt(StepMessage, err)
	}
	if _, err := writer.Write(message); err != nil {
		writer.Close()
		return Uncertain, failedAt(StepMessage, err)
	}
	if err := writer.Close(); err != nil {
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
