package app

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A password reset and an address's confirmation are asked for at the login
// screen by an address alone, by anyone. Whoever asks is answered before the
// address is looked for, so neither what the answer says nor how long it
// takes tells whether an account has it, whether that account logs in by its
// company alone, or whether it was turned off: a mail server that is slow or
// refuses is waited for only where there is a mail to send. What the address
// gets is found and sent after the answer (product_afterwork.go), through a
// stop of the server too; the screen says what to do when no mail comes and
// how many go to one address (auth_messages.go), and a mail that couldn't be
// sent is told to the administrators in their mail settings
// (auth_mail_failure.go).

// authMailAsked is a mail asked for by an address, with what of its request
// the mail is written by.
type authMailAsked struct {
	Kind  string
	Email string
	// Language is the one the request named, "" for none.
	Language string
	Origin   string
	At       time.Time
}

// askAuthMail answers a mail asked for by an address, the same for every
// address, and leaves the rest for after the answer.
func askAuthMail(event *core.RequestEvent, kind, code, refusal, unread string) error {
	input, ok := bindAuthEmail(event)
	if !ok {
		return nil
	}
	if refused, err := refuseWithoutMail(event, code, refusal, unread); refused {
		return err
	}
	asked := authMailAsked{
		Kind: kind, Email: input.Email, Language: requestLanguageCode(personRequest(event.Request)),
		Origin: mailServerOrigin(event.App, event.Request), At: time.Now(),
	}
	answered := event.JSON(http.StatusAccepted, authAcceptedResponse{Accepted: true})
	sendAuthMailSoon(event.App, asked)
	return answered
}

func sendAuthMailSoon(app core.App, asked authMailAsked) {
	input := afterworkInput(asked.Kind, asked.Email, asked.Language, asked.Origin, strconv.FormatInt(asked.At.UnixMilli(), 10))
	productAfterworkOf(app).run(afterworkAuthMail, input, func(context.Context) error {
		return asked.send(app)
	})
}

// resumeAuthMail sends a mail the server's stop kept from going, unless the
// link asked for would have ended by now.
func resumeAuthMail(app core.App, input []string) {
	at, err := strconv.ParseInt(input[4], 10, 64)
	asked := authMailAsked{Kind: input[0], Email: input[1], Language: input[2], Origin: input[3], At: time.UnixMilli(at)}
	if err != nil || time.Since(asked.At) > authMessageLifetime(asked.Kind) {
		return
	}
	sendAuthMailSoon(app, asked)
}

// send finds the account the address gets a mail for and sends it. A failure
// is kept where the administrators read it, and in the server's log.
func (asked authMailAsked) send(app core.App) error {
	user, err := asked.account(app)
	if err == nil && user != nil {
		err = sendAuthMessage(app, user, authMessageSend{
			Kind: asked.Kind, Recipient: asked.Email, Language: asked.Language, Origin: asked.Origin, Asked: asked.At, Waits: func() {},
		})
	}
	if err != nil {
		code := errorCode(errorCodeEmailDeliveryFailed)
		errors.As(err, &code)
		logAuthMailUnsent(app, asked.Kind, "auth-message-delivery", string(code), err)
	}
	return err
}

// account is whose mail goes to the address, nil for no one's.
func (asked authMailAsked) account(app core.App) (*core.Record, error) {
	user, err := findAccountByEmail(app, asked.Email)
	if err != nil {
		return nil, refusedUnlessStorage(nil, err)
	}
	if asked.Kind == authMessageVerification {
		if matchedAccountEmailVerified(user, asked.Email) {
			return nil, nil
		}
		return user, nil
	}
	// A reset link goes to an address the server proved the account's, or to
	// the one it signed up with where the server asked no confirmation
	// (passwordResetReaches). Another it holds unproven (added while no mail
	// could confirm it, given by a copied invitation link, or a sign-up still
	// waiting for its confirmation) may be someone else's, whose mailbox would
	// then choose this account's password (2026-12-06): its person proves it
	// in settings first, or logs in with a code from a signed-in device.
	if reaches, err := passwordResetReaches(app, asked.Email); err != nil || !reaches {
		return nil, err
	}
	// An app's account has no mailbox and never signs in.
	if _, integration, err := integrationAccountOf(app, user.Id); err != nil || integration {
		return nil, err
	}
	return user, nil
}

// authMessageLifetime is how long a mail's link lasts.
func authMessageLifetime(kind string) time.Duration {
	if kind == authMessagePasswordReset {
		return time.Duration(authPasswordResetTokenTTLSeconds) * time.Second
	}
	return time.Duration(authVerificationTokenTTLSeconds) * time.Second
}
