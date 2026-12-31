package app

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/internal/tryapps"
)

// The documents reach people the way every service beside them does, by the
// server's delivery (internal/delivery): their activity mail and their
// desktop pushes are two outboxes of theirs in data.db — the queue tables
// leafen_notification_emails and leafen_web_push_deliveries — and what to
// tell whom, and when, stays theirs (notification_email.go,
// web_push_delivery.go). The server's delivery is handed to each service as
// the server is made (service_routes.go). The desktop apps read the
// documents' notices from their inbox (desktop_notices.go) and every other
// service's from its push outboxes, through the delivery
// (desktop_notice_services.go).

const deliveryStoreKey = "leafenDelivery"

// documentsPushService is the documents' name for their pushes, which the
// documents' phone app names when it subscribes; a service beside them names
// its pushes by the name it registers (RegisterService).
const documentsPushService = "docs"

// documentsDelivery is the server's delivery and the documents' outboxes.
type documentsDelivery struct {
	server *delivery.Server
	// mail is sent by the notification email runner, with the documents'
	// mail to addresses (notification_email_runner.go).
	mail *delivery.MailOutbox
	// push the server runs.
	push *delivery.PushOutbox
}

// documentsDeliveryOf is the server's delivery as New made it; for an app
// New didn't make, one made for it at once, whose outboxes no runner takes.
func documentsDeliveryOf(app core.App) *documentsDelivery {
	if kept, ok := app.Store().Get(deliveryStoreKey).(*documentsDelivery); ok {
		return kept
	}
	return newDocumentsDelivery(app)
}

// newDocumentsDelivery is the server's delivery for app, with its documents'
// outboxes; adjust, when given, changes its config first — where pushes may
// go and by what client, for a check of its own.
func newDocumentsDelivery(app core.App, adjust ...func(*delivery.Config)) *documentsDelivery {
	config := delivery.Config{
		People:     documentsPeople{app: app},
		MailServer: func(context.Context) (delivery.MailServer, error) { return configuredMailServer(app) },
		Devices:    appStore{app: app},
		SignedIn: func(_ context.Context, userID, sessionID string) (bool, error) {
			return webPushSignInOpen(app, userID, sessionID)
		},
		KeyDir:     delivery.PushKeyDir(app.DataDir()),
		Origin:     configuredPublicOrigin,
		LinkOrigin: othersLinkOrigin,
		Push:       newWebPushClient(),
		PushRelayOff: func(ctx context.Context) (bool, error) {
			return pushRelayTurnedOff(ctx, app)
		},
		Restored: func(_ context.Context, service string) (time.Time, error) {
			return dataRestoredAt(app, service, time.Now())
		},
		Invite: func(ctx context.Context, mail delivery.AddressMail, now time.Time) (delivery.AddressMailSettled, error) {
			return settleServiceInvitationMail(ctx, app, mail, now)
		},
		// The services' pushes reach the desktop apps by their asks
		// (desktop_notice_services.go).
		Desktop: desktopApps{app: app},
		// None goes while the server holds its work (server_work_held.go).
		Held: func() bool { return serverWorkHeld(app) },
		Log: delivery.Log{
			Busy:   storePassing,
			Waited: func(operation string, err error) bool { return logRunnerTurnWait(app, operation, err) },
			Failed: func(operation, stage string, err error) {
				logDurableJobDiagnostic(app, errorCodeEmailDeliveryFailed, newDiagnosticReference(), "", operation, stage, err)
			},
			BusyWait: runnerTurnBusyDelay,
			// A defect in an outbox's turn is that turn's failure (panic_guard.go).
			Guard: func(where string, turn func() error) error { return guardedError(app, where, turn) },
		},
	}
	for _, change := range adjust {
		change(&config)
	}
	server := delivery.New(config)
	return &documentsDelivery{
		server: server,
		mail: server.MailOutbox(delivery.MailQueue{
			Store: appStore{app: app}, Table: "leafen_notification_emails", Operation: "notification.email.send", Placeless: true,
			Letter: func(ctx context.Context, userID string, due []delivery.Queued, now time.Time) (delivery.Letter, error) {
				return notificationEmailLetter(ctx, app, userID, due, now)
			},
			Also: func(ctx context.Context, now time.Time) (int64, error) { return sendDueAddressEmails(ctx, app, now) },
		}),
		push: server.PushOutbox(delivery.PushQueue{
			Store: appStore{app: app}, Table: "leafen_web_push_deliveries", Operation: "notification.web-push.send", Placeless: true,
			Service: documentsPushService,
			Push: func(ctx context.Context, item delivery.Queued, _ time.Time) (delivery.Push, bool, error) {
				return webPushOf(ctx, app, item)
			},
			// A browser whose computer's desktop app shows the workspace's
			// notices now is left to it (desktop_notice_watches.go).
			ShownOn: func(item delivery.Queued, computer string, now time.Time) bool {
				return desktopNoticeWatchesOf(app).showsHere(item.UserID, computer, item.Place, now)
			},
		}),
	}
}

// appStore is the documents' database as delivery's store.
type appStore struct{ app core.App }

func (store appStore) DB() dbx.Builder { return store.app.DB() }

func (store appStore) RunInTransaction(fn func(delivery.Store) error) error {
	return store.app.RunInTransaction(func(txApp core.App) error { return fn(appStore{app: txApp}) })
}

// documentsPeople are the server's accounts as delivery asks of them.
type documentsPeople struct{ app core.App }

// MailAddress is an account's address as it is kept; "" for an account no
// longer there.
func (people documentsPeople) MailAddress(_ context.Context, userID string) (string, error) {
	user, err := people.app.FindRecordById("users", userID)
	if err != nil {
		return "", refusalUnlessStorage(err, func() error { return nil })
	}
	return user.Email(), nil
}

// MayAct is false for an account being deleted, deleted or suspended.
func (people documentsPeople) MayAct(_ context.Context, userID string) (bool, error) {
	return accountMayAct(people.app, userID)
}

// configuredMailServer is the mail server the administrator set, as delivery
// reads it.
func configuredMailServer(app core.App) (delivery.MailServer, error) {
	settings, err := loadAdministratorSettings(app)
	if err != nil {
		return delivery.MailServer{}, err
	}
	if !notificationEmailConfigured(settings) && tryapps.Here() != nil {
		// No mail leaves a server apps are tried on, so it needs none to send by.
		return delivery.MailServer{Host: "mail.invalid", Port: 25, Encryption: delivery.EncryptionNone,
			Sender: delivery.Sender{Name: "Leafen", Address: "leafen@mail.invalid"}}, nil
	}
	if !notificationEmailConfigured(settings) {
		return delivery.MailServer{}, delivery.ErrNoMailServer
	}
	password, err := decryptAdministratorSetting(app, settings.SMTPPasswordCipher)
	if err != nil {
		return delivery.MailServer{}, fmt.Errorf("%w: %w", delivery.ErrMailServerUnreadable, err)
	}
	return mailServerOf(settings, password), nil
}

// mailServerOf is the administrator's mail server settings as delivery takes
// them.
func mailServerOf(settings storedAdministratorSettings, password string) delivery.MailServer {
	return delivery.MailServer{
		Host: settings.SMTPHost, Port: settings.SMTPPort, Encryption: settings.SMTPTLSMode,
		Username: settings.SMTPUsername, Password: password, Sender: mailSenderOf(settings),
	}
}

// mailSenderOf is who the server's mail comes from.
func mailSenderOf(settings storedAdministratorSettings) delivery.Sender {
	return delivery.Sender{Name: settings.SenderName, Address: settings.SenderAddress}
}

// newWebPushClient is the client pushes go out by: to public addresses
// alone, through the server's proxy rule and its outside connections switch,
// not following redirects.
func newWebPushClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = outboundPublicProxy
	dialer := &net.Dialer{}
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		return outboundPublicDialContext(ctx, network, address, "", net.DefaultResolver.LookupNetIP, dialer.DialContext)
	}
	return &http.Client{
		Transport: transport, Timeout: webPushRequestTimeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
	}
}
