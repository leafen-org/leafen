package app

import (
	"errors"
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
	if !settings.SMTPEnabled || settings.SMTPHost == "" || settings.SenderAddress == "" {
		return smtpDeliverySettledFailure, errAuthMessageInvalid
	}
	password, err := decryptAdministratorSetting(app, settings.SMTPPasswordCipher)
	if err != nil {
		return smtpDeliverySettledFailure, err
	}
	subject, route, body := authMessageContent(kind, language)
	if route == "" {
		return smtpDeliverySettledFailure, errAuthMessageInvalid
	}
	link := strings.TrimRight(origin, "/") + route + "#token=" + token
	message := buildAuthEmail(settings, recipient, subject, body+"\r\n\r\n"+link)
	return sendConfiguredSMTP(settings, password, recipient, message)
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

// smtpFailureCode is the error code a failed delivery's step gives: the
// server not reached or not answering, encryption, sign-in, or the sender
// or recipient refused.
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
	case delivery.StepSender:
		return errorCodeEmailSenderRefused
	case delivery.StepRecipient:
		return errorCodeEmailRecipientRefused
	}
	return errorCodeEmailDeliveryFailed
}
