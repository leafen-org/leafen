package app

import (
	"errors"
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/delivery"
)

// authMessageSend is an account's mail with a link to sign in by or prove an
// address with, as it goes: to which of its addresses, and what of the
// request that asked for it the mail is written by.
type authMessageSend struct {
	Kind      string
	Recipient string
	// Language is the one the request named, "" for none: the account's own
	// choice goes first.
	Language string
	Origin   string
	// Asked is when it was asked for.
	Asked time.Time
	// Waits is told as the mail server is about to be asked, which answers in
	// its own time; kept after it is whether it took this one mail.
	Waits func()
}

// sendSignupVerification mails a new account's person the link that proves
// the address they signed up with, while they wait for the answer.
func sendSignupVerification(event *core.RequestEvent, user *core.Record) error {
	return sendAuthMessage(event.App, user, authMessageSend{
		Kind: authMessageVerification, Recipient: normalizePageShareEmail(user.Email()),
		Language: requestLanguageCode(personRequest(event.Request)), Origin: mailServerOrigin(event.App, event.Request), Asked: time.Now(),
		Waits: func() { giveTurnsBack(event.Request) },
	})
}

// sendAuthMessage sends an account's mail unless its address has enough of
// them (authMessageDue), and answers the failure of one that surely didn't
// go, for the caller to tell.
func sendAuthMessage(app core.App, user *core.Record, message authMessageSend) error {
	settings, err := loadAdministratorSettings(app)
	if err != nil {
		return err
	}
	if !notificationEmailConfigured(settings) {
		return errorCode(errorCodeEmailDeliveryFailed)
	}
	byCompany := false
	if message.Kind == authMessagePasswordReset {
		signsIn, err := passwordSignsIn(app, user.Id)
		if err != nil {
			return err
		}
		byCompany = !signsIn
	}
	claim, err := claimAuthMessageDelivery(app, user.Id, message.Kind, message.Recipient, message.Asked)
	if err != nil {
		return err
	}
	if claim.ReconciledUncertain {
		logAuthMailUnsent(app, message.Kind, "auth-message-stale-sending", errorCodeEmailDeliveryUncertain, nil)
	}
	if !claim.Dispatch {
		return nil
	}
	if message.Origin == "" {
		// With no address to link to, the mail waits for an administrator to
		// open the server.
		logAuthMailUnsent(app, message.Kind, "auth-message-address", errorCodeEmailDeliveryFailed, errServerAddressUnknown)
		return recordAuthMailFailure(app, claim, authMessageFailed, errorCodeEmailDeliveryFailed)
	}
	language, languageErr := serverTextLanguageNamed(app, user.Id, message.Language)
	// dropped read: words' language only; unread, the request's language is used
	if languageErr != nil {
		language = textLanguageOfCode(message.Language)
	}
	message.Waits()
	outcome := smtpDeliverySettledFailure
	if byCompany {
		// The link is made as any reset's and goes to no one (auth_company_login_mail.go).
		subject, body := companyLoginMailWords(language)
		outcome, err = sendAuthMail(app, settings, message.Recipient, subject, body, message.Origin)
	} else {
		outcome, err = deliverAuthMessage(app, settings, message.Origin, message.Recipient, message.Kind, language, claim.Token)
	}
	return settleAuthMessage(app, message.Kind, claim, outcome, err)
}

// settleAuthMessage keeps what the mail server did with a mail, and answers
// the failure of one it surely didn't take.
func settleAuthMessage(app core.App, kind string, claim authMessageDeliveryClaim, outcome delivery.Outcome, sent error) error {
	switch outcome {
	case smtpDeliveryAccepted:
		if err := recordAuthMessageDelivery(app, claim.ID, authMessageDelivered); err != nil {
			fallback := recordAuthMailFailure(app, claim, authMessageUncertain, errorCodeEmailDeliveryUncertain)
			logAuthMailUnsent(app, kind, "auth-message-receipt", errorCodeEmailDeliveryUncertain, errors.Join(err, fallback))
		} else if err := endAuthMailFailures(app); err != nil {
			app.Logger().Warn("leafen: a mail server's earlier failures stay told after a mail it took", "error", err)
		}
		return nil
	case smtpDeliveryUncertain:
		err := recordAuthMailFailure(app, claim, authMessageUncertain, errorCodeEmailDeliveryUncertain)
		logAuthMailUnsent(app, kind, "auth-message-receipt", errorCodeEmailDeliveryUncertain, err)
		return nil
	}
	// The step that failed, by Leafen's own code: what the mail server said
	// stays out of the log and the settings.
	reason := smtpFailureCode(sent)
	if err := recordAuthMailFailure(app, claim, authMessageFailed, reason); err != nil {
		logAuthMailUnsent(app, kind, "auth-message-receipt", reason, err)
	}
	return errorCode(reason)
}

// recordAuthMailFailure records a mail as not gone, or not known to have
// gone, and tells the administrators why.
func recordAuthMailFailure(app core.App, claim authMessageDeliveryClaim, status, reason string) error {
	if err := recordAuthMessageDelivery(app, claim.ID, status); err != nil {
		return err
	}
	return tellAuthMailFailure(app, claim, reason)
}

// logAuthMailUnsent keeps in the server's log why a mail didn't go, or isn't
// known to have gone. cause is Leafen's own failure, nil where the mail
// server's is what the code says.
func logAuthMailUnsent(app core.App, kind, stage, code string, cause error) {
	if cause == nil {
		cause = errorCode(code)
	}
	operation := "auth.email_verification"
	if kind == authMessagePasswordReset {
		operation = "auth.password_reset"
	}
	status := http.StatusServiceUnavailable
	if code == errorCodeEmailDeliveryUncertain {
		status = http.StatusInternalServerError
	}
	logDiagnostic(app, status, code, newDiagnosticReference(), operation, stage, code, cause, diagnosticSourcePosition(1))
}
