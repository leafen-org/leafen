package app

import (
	"context"
	"errors"
	"net/textproto"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/delivery"
)

const authSMTPTimeout = delivery.MailTimeout

// What a mail server did with a mail (delivery.Outcome), as the documents'
// mails name it.
const (
	smtpDeliveryAccepted       = delivery.Accepted
	smtpDeliverySettledFailure = delivery.NotSent
	smtpDeliveryUncertain      = delivery.Uncertain
	smtpDeliveryStopped        = delivery.Stopped
)

func deliverAuthMessage(
	app core.App,
	settings storedAdministratorSettings,
	origin string,
	recipient string,
	kind string,
	language string,
	token string,
) (delivery.Outcome, error) {
	subject, route, body := authMessageContent(kind, language)
	if route == "" {
		return smtpDeliverySettledFailure, errAuthMessageInvalid
	}
	return sendAuthMail(app, settings, recipient, subject, body, strings.TrimRight(origin, "/")+route+"#token="+token)
}

// sendAuthMail sends an account's mail asked for at the login screen: its
// words, with the address they end in below them.
func sendAuthMail(app core.App, settings storedAdministratorSettings, recipient, subject, body, link string) (delivery.Outcome, error) {
	if !settings.SMTPEnabled || settings.SMTPHost == "" || settings.SenderAddress == "" {
		return smtpDeliverySettledFailure, errAuthMessageInvalid
	}
	password, err := decryptAdministratorSetting(app, settings.SMTPPasswordCipher)
	if err != nil {
		return smtpDeliverySettledFailure, err
	}
	return sendConfiguredSMTP(settings, password, recipient, buildAuthEmail(settings, recipient, subject, body+"\r\n\r\n"+link))
}

// authMessageContent is an account email's subject, the page its link
// opens, and the line above the link, in the account's language.
func authMessageContent(kind, language string) (string, string, string) {
	korean := language == accountLanguageKo
	switch {
	case kind == authMessageVerification && korean:
		return "리펜 이메일 확인", "/verify-email", "아래 링크를 열어 이메일 주소를 확인해 주세요."
	case kind == authMessageVerification:
		return "Verify your Leafen email", "/verify-email", "Open the link below to verify your email address."
	case kind == authMessagePasswordReset && korean:
		return "리펜 비밀번호 재설정", "/reset-password", "아래 링크를 열어 비밀번호를 재설정해 주세요."
	case kind == authMessagePasswordReset:
		return "Reset your Leafen password", "/reset-password", "Open the link below to reset your password."
	default:
		return "", "", ""
	}
}

// buildAuthEmail writes an account's mail — a link or code to sign in or
// prove an address, a security notice, a form's copy, a test — as plain text
// and as Leafen's mail page (delivery.WriteMail).
func buildAuthEmail(settings storedAdministratorSettings, recipient, subject, body string) []byte {
	return writeLeafenMail(settings, recipient, delivery.Mail{
		Subject: subject, Language: delivery.MailLanguageOf(subject), Plain: body, Origin: othersLinkOrigin(),
	})
}

// writeLeafenMail writes a mail from the administrator's sender.
func writeLeafenMail(settings storedAdministratorSettings, recipient string, message delivery.Mail) []byte {
	return delivery.WriteMail(mailSenderOf(settings), recipient, message)
}

// sendConfiguredSMTP sends a written mail by the administrator's mail server
// (delivery.SendMail).
func sendConfiguredSMTP(settings storedAdministratorSettings, password, recipient string, message []byte) (delivery.Outcome, error) {
	return delivery.SendMail(mailServerOf(settings, password), recipient, message)
}

// sendQueuedSMTP sends a mail that waits in a row of the server's, which goes
// once however the server ends: ending marks the row (delivery.MailEnding)
// right before the mail's end is sent, and whoever finds a row so marked, with
// none under way, settles it as one whose fate is unknown
// (delivery.SendQueuedMail). Of a mail that stopped short
// (smtpDeliveryStopped) nothing is written: its row goes again.
func sendQueuedSMTP(
	ctx context.Context, settings storedAdministratorSettings, password, recipient string, message []byte, ending func() error,
) (delivery.Outcome, error) {
	return delivery.SendQueuedMail(ctx, mailServerOf(settings, password), recipient, message, ending)
}

// smtpFailureCode is the error code a failed delivery's step gives: the
// server not reached or not answering, encryption, sign-in, or the sender
// or recipient refused. An address refused for something the server wants
// first, or for what the login may send, is said as that (smtpWantedFirst).
func smtpFailureCode(err error) string {
	var timeout interface{ Timeout() bool }
	if errors.As(err, &timeout) && timeout.Timeout() {
		return errorCodeEmailServerTimeout
	}
	var failure delivery.StepError
	if !errors.As(err, &failure) {
		return errorCodeEmailDeliveryFailed
	}
	switch failure.Step {
	case delivery.StepConnect:
		return errorCodeEmailServerUnreachable
	case delivery.StepEncryption:
		return errorCodeEmailEncryptionFailed
	case delivery.StepSignIn:
		return errorCodeEmailSignInRefused
	case delivery.StepSender, delivery.StepRecipient:
		if code := smtpWantedFirst(failure); code != "" {
			return code
		}
		if failure.Step == delivery.StepSender {
			return errorCodeEmailSenderRefused
		}
		return errorCodeEmailRecipientRefused
	}
	return errorCodeEmailDeliveryFailed
}

// smtpWantedFirst is what a server that refuses an address wants before it
// takes any: an encrypted connection ("Must issue a STARTTLS command first")
// or a login. It isn't the address, so the sender's and recipient's fields
// are the wrong ones to check. A 530 always asks for one of the two. A send
// that didn't log in is refused for that too where the server only sends on
// for those who did, whatever the address: it says so in words
// (smtpLoginWords), or answers the recipient 5.7.1, not authorized ("Relay
// access denied", "Client host rejected: Access denied"). A send that did
// log in and is answered so may not send there with that login: logging in
// again, or another recipient, isn't what it lacks. "" for any other refusal.
func smtpWantedFirst(failure delivery.StepError) string {
	var reply *textproto.Error
	if !errors.As(failure.Err, &reply) {
		return ""
	}
	said := smtpSaid(reply.Msg)
	if reply.Code == smtpWantsMoreFirst {
		if strings.Contains(said, "STARTTLS") {
			return errorCodeEmailEncryptionFailed
		}
		if failure.LoggedIn {
			return errorCodeEmailRelayRefused
		}
		return errorCodeEmailSignInRequired
	}
	notAuthorized := failure.Step == delivery.StepRecipient && reply.Code >= 500 && strings.Contains(said, " 5.7.1 ")
	if failure.LoggedIn {
		if notAuthorized || strings.Contains(said, smtpRelayWord) {
			return errorCodeEmailRelayRefused
		}
		return ""
	}
	for _, words := range smtpLoginWords {
		if strings.Contains(said, words) {
			return errorCodeEmailSignInRequired
		}
	}
	if notAuthorized {
		return errorCodeEmailSignInRequired
	}
	return ""
}

// smtpWantsMoreFirst is the reply of a server that wants encryption or a
// login before it takes an address.
const smtpWantsMoreFirst = 530

// smtpLoginWords are what mail servers say, in upper case, to a send they
// would take from someone logged in: "Relay access denied", "relay not
// permitted", "Unable to relay recipient in non-accepted domain",
// "This mail server requires authentication", "Sender address rejected: not
// logged in".
var smtpLoginWords = []string{smtpRelayWord, "AUTHENTICATION", "AUTHENTICATED", "LOGGED IN"}

// smtpRelayWord is the one of them a server says to a login that may not
// send there, too.
const smtpRelayWord = "RELAY"

// smtpSaid is a mail server's reply in upper case, its words a space apart
// with no address among them (one can hold any word) and the status apart
// from its marks ("(#5.7.1)").
func smtpSaid(message string) string {
	said := " "
	for _, word := range strings.Fields(strings.ToUpper(message)) {
		if !strings.Contains(word, "@") {
			said += strings.Trim(word, "()[]<>#:;,.") + " "
		}
	}
	return said
}
