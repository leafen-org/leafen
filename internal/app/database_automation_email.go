package app

import (
	"context"
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/delivery"
)

// An automation's "send email" goes out through the server's own mail, the
// one an administrator sets up in Server admin → Email delivery for the
// inbox's emails and invitations (notificationEmailConfigured). A server whose
// mail isn't set up sends none: an automation holding an email step isn't
// turned on there, said with what to do (refuseDatabaseAutomationEmailWithoutMail),
// and one turned on before the mail went off stops with that reason
// ("email_off") instead of failing on as a delivery that can't succeed — and
// tells whoever turned it on (database_automation_paused_notice.go).

var (
	// errDatabaseAutomationEmailOff is a send on a server whose mail isn't set up.
	errDatabaseAutomationEmailOff = errors.New("the server's mail isn't set up")
	// errDatabaseAutomationEmailUncertain is a send the mail server may have
	// taken: sending it again could send it twice, so it isn't.
	errDatabaseAutomationEmailUncertain = errors.New("the mail server may have taken the email")
	// errDatabaseAutomationEmailStopped is a send that stopped short of its end.
	errDatabaseAutomationEmailStopped = errors.New("the email stopped short of its end")
)

const (
	// databaseAutomationEmailEnding marks a delivery whose email's end is
	// being sent, and databaseAutomationEmailUncertain one whose fate no one knows.
	databaseAutomationEmailEnding    = delivery.MailEnding
	databaseAutomationEmailUncertain = "email_uncertain"
	// databaseAutomationEmailStopped is one that stopped short of its end, as
	// the server is stopping: it goes again as it stood, no try spent.
	databaseAutomationEmailStopped = "email_stopped"
)

// serverDatabaseAutomationEmail sends an automation's email with the
// server's mail settings as they are at the send.
type serverDatabaseAutomationEmail struct{ app core.App }

// SupportsIdempotency: each email carries its delivery's own Message-ID, and
// one the mail server may have taken is never sent again, though the server
// went down as it did (sendQueuedSMTP).
func (e serverDatabaseAutomationEmail) SupportsIdempotency() bool { return true }

func (e serverDatabaseAutomationEmail) Send(ctx context.Context, payload databaseAutomationEmailPayload, deliveryID string) (string, error) {
	settings, err := loadAdministratorSettings(e.app)
	if err != nil {
		return "", err
	}
	if !notificationEmailConfigured(settings) {
		return "", errDatabaseAutomationEmailOff
	}
	password, err := decryptAdministratorSetting(e.app, settings.SMTPPasswordCipher)
	if err != nil {
		return "", err
	}
	outcome, err := sendQueuedSMTP(ctx, settings, password, payload.RecipientEmail,
		databaseAutomationEmailMessage(settings, payload, deliveryID, time.Now().UTC()), func() error {
			_, err := e.app.DB().NewQuery(`UPDATE {{leafen_database_automation_deliveries}} SET [[last_error]] = {:ending} WHERE [[id]] = {:id}`).
				WithContext(ctx).Bind(dbx.Params{"ending": databaseAutomationEmailEnding, "id": deliveryID}).Execute()
			return err
		})
	switch outcome {
	case smtpDeliveryAccepted:
		return "smtp:" + deliveryID, nil
	case smtpDeliveryUncertain:
		logNotificationEmailFailure(e.app, "automation-email-uncertain", err)
		return "", errors.Join(errDatabaseAutomationEmailUncertain, err)
	case smtpDeliveryStopped:
		return "", errors.Join(errDatabaseAutomationEmailStopped, err)
	}
	logNotificationEmailFailure(e.app, "automation-email-failed", err)
	return "", err
}

// databaseAutomationEmailMessage is an automation's email as plain text from
// the server's sender, its subject on one line.
func databaseAutomationEmailMessage(settings storedAdministratorSettings, payload databaseAutomationEmailPayload, deliveryID string, now time.Time) []byte {
	subject := strings.Join(strings.Fields(payload.Subject), " ")
	body := strings.ReplaceAll(strings.ReplaceAll(payload.Message, "\r\n", "\n"), "\r", "\n")
	headers := []string{
		"From: " + (&mail.Address{Name: settings.SenderName, Address: settings.SenderAddress}).String(),
		"To: " + (&mail.Address{Address: payload.RecipientEmail}).String(),
		"Subject: " + mime.QEncoding.Encode("UTF-8", subject),
		"Date: " + now.Format(time.RFC1123Z),
		"Message-ID: <automation-" + deliveryID + "@" + databaseAutomationEmailDomain(settings.SenderAddress) + ">",
		"Auto-Submitted: auto-generated",
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8",
		"Content-Transfer-Encoding: 8bit",
	}
	return []byte(strings.Join(headers, "\r\n") + "\r\n\r\n" + strings.ReplaceAll(body, "\n", "\r\n") + "\r\n")
}

func databaseAutomationEmailDomain(sender string) string {
	if _, domain, found := strings.Cut(sender, "@"); found && domain != "" {
		return domain
	}
	return "leafen.invalid"
}

// databaseAutomationServerSendsEmail is whether the server's mail is set up.
func databaseAutomationServerSendsEmail(app core.App) (bool, error) {
	settings, err := loadAdministratorSettings(app)
	if err != nil {
		return false, err
	}
	return notificationEmailConfigured(settings), nil
}

// databaseAutomationDocumentSendsEmail is whether an automation's steps
// hold a "send email".
func databaseAutomationDocumentSendsEmail(actionJSON string) bool {
	document := struct {
		Actions []struct {
			Type string `json:"type"`
		} `json:"actions"`
	}{}
	if json.Unmarshal([]byte(actionJSON), &document) != nil {
		return false
	}
	for _, action := range document.Actions {
		if action.Type == interactiveAutomationActionSendEmail {
			return true
		}
	}
	return false
}

// refuseDatabaseAutomationEmailWithoutMail refuses turning on an automation
// that sends email while the server's mail isn't set up, saying what to do;
// nil otherwise.
func refuseDatabaseAutomationEmailWithoutMail(app core.App, actionJSON string) error {
	if !databaseAutomationDocumentSendsEmail(actionJSON) {
		return nil
	}
	sends, err := databaseAutomationServerSendsEmail(app)
	if err != nil || sends {
		return err
	}
	return refusedFor(http.StatusConflict, errorCodeDatabaseAutomationEmailOff,
		"This server doesn't send email yet, so the automation's email step can't run. "+
			"An administrator sets up the server's mail in Server admin → Email delivery; "+
			"or take out the email step. Then turn the automation on.")
}
