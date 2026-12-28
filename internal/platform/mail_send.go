package platform

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/appengine"
	"leafen.org/leafen/internal/appfiles"
	"leafen.org/leafen/internal/delivery"
)

// Sending an app's mail (leafen_mail; what it takes is in mail.go). The call
// answers once the mail is kept: it goes by the server's mail settings behind
// the server's own mail (delivery's line behind), so a slow mail server holds
// up no run, and a login's mail waits for no app's.
//
// Its worker learns nothing of whom it wrote to but what it knew: not a
// person's address, and not whether a mail arrived. What the mail says, whom
// it is to and the files it takes along are let go of as soon as it went or
// never will; what stays is what a day's number and a run that comes again
// need (mail_counts.go).

// sending is the apps' line of mail, once the server's delivery and the
// platform's file are both there.
type sending struct {
	mu     sync.Mutex
	outbox *delivery.MailOutbox
	// key is the key addresses are digested with, once read (mail_counts.go).
	key []byte
	// keeping is held while a mail is counted and kept, so two never take the last place of a day.
	keeping sync.Mutex
	// looked is when the day's mail was last looked at for running low, and
	// unlooked that a mail was sent, or left behind, since (mail_low.go).
	looked   time.Time
	unlooked bool
}

// startMails runs the apps' line; the server's delivery and the open file are there.
func (service *Service) startMails(server *delivery.Server) {
	service.mails.mu.Lock()
	defer service.mails.mu.Unlock()
	if service.mails.outbox != nil {
		return
	}
	service.mails.outbox = server.MailOutbox(delivery.MailQueue{Store: openFile{service}, Table: mailOutbox, Operation: "platform-mail",
		Letter: service.mailLetter, Also: func(ctx context.Context, wall time.Time) (int64, error) {
			now := appNow()
			return service.lookAtMails(ctx, wall, now), service.tidyMails(ctx, now)
		},
		Behind: &delivery.MailBehind{Late: mailDay, Keep: mailDay, Held: service.mailsHeld, Settled: service.mailSettled}})
	server.Run(service.mails.outbox)
}

// keptMail is a mail as it waits to be sent: its words as they will read.
type keptMail struct {
	// Language is the one the words are in.
	Language string `json:"language"`
	Subject  string `json:"subject"`
	Text     string `json:"text"`
	// Open is where the button opens the app for one of its people, and Link
	// the whole address it opens for someone with no account.
	Open  string            `json:"open,omitempty"`
	Link  string            `json:"link,omitempty"`
	Made  *mailLink         `json:"made,omitempty"`
	ICS   *mailDate         `json:"ics,omitempty"`
	Files []appfiles.Mailed `json:"files,omitempty"`
}

// What became of a mail that isn't sent (mailSent.Left).
const (
	mailNotGiven = "not_given"
	mailNone     = "no_mail"
)

// mailer is the host function leafen_mail for a run.
func (service *Service) mailer(run performance) appengine.HostFunc {
	return func(ctx context.Context, payload []byte) ([]byte, error) {
		guest := run.kind() == runOfGuest
		asked, err := readMail(payload, run.app.manifest, guest)
		if err != nil {
			return nil, err
		}
		if err := service.goesOut(ctx, run); err != nil {
			return nil, err
		}
		sent, err := service.mail(ctx, run, asked, guest)
		if err != nil {
			return nil, err
		}
		if guest {
			sent.Left = ""
		}
		return json.Marshal(sent)
	}
}

// mail keeps a mail for the line, or says why it isn't sent.
func (service *Service) mail(ctx context.Context, run performance, asked mailAsked, guest bool) (mailSent, error) {
	service.mails.mu.Lock()
	outbox := service.mails.outbox
	service.mails.mu.Unlock()
	if outbox == nil {
		return mailSent{}, saysNo(reasonNotSet, "this server sends no mail")
	}
	key, err := service.mailKey(ctx)
	if err != nil {
		return mailSent{}, err
	}
	app := run.app
	// Of a run that comes again, the same mail to the same one goes once; name is
	// the mail's own, by which one there is no room for is counted once.
	again, once := run.comesAgain(), ""
	said, _ := json.Marshal(asked)
	name := keyed(key, "mail", app.manifest.ID, again, string(said))
	if again != "" {
		once = keyed(key, "once", app.manifest.ID, again, string(said))
		if sent, was, err := service.mailedBefore(ctx, app, once); was || err != nil {
			return sent, err
		}
	}
	address, tag := asked.To.Email, asked.To.Language
	if asked.To.Person != "" {
		reached, err := service.reaches(ctx, app, asked.To.Person)
		if err != nil {
			return mailSent{}, err
		}
		if !reached {
			return mailSent{Left: mailNotGiven}, nil
		}
		if address, err = service.mailAddress(ctx, asked.To.Person); err != nil {
			return mailSent{}, err
		}
		if address == "" {
			return mailSent{Left: mailNone}, nil
		}
		tag = service.language(ctx, asked.To.Person)
	}
	if tag == "" {
		tag = "en"
	}
	digest := addressKey(key, address)
	if stopped, err := service.mailStopped(ctx, app.manifest.ID, digest); err != nil {
		return mailSent{}, err
	} else if stopped {
		return mailSent{Left: mailNone}, nil
	}
	texts, err := service.mailTexts(ctx, app, asked)
	if err != nil {
		return mailSent{}, err
	}
	kept, err := service.mailWords(ctx, app, asked, texts, tag, guest)
	if err != nil {
		return mailSent{}, err
	}
	person := ""
	if run.kind() == runOfPerson {
		person = run.person.UserID
	}
	if err := service.mayLeave(ctx, person, account.Leaving{Texts: []string{kept.Subject, kept.Text, partOf(kept.ICS).Title, partOf(kept.ICS).Place}}); err != nil {
		return mailSent{}, err
	}
	if kept.Files, err = service.mailFilesStand(ctx, run, appfiles.MailTo{UserID: asked.To.Person, Address: asked.To.Email}, asked.Files); err != nil {
		return mailSent{}, err
	}
	service.mails.keeping.Lock()
	defer service.mails.keeping.Unlock()
	if once != "" {
		if sent, was, err := service.mailedBefore(ctx, app, once); was || err != nil {
			return sent, err
		}
	}
	// Counted before the link is made, so a mail there is no room for makes none.
	now := appNow()
	if err := service.mailRoom(ctx, app.manifest.ID, digest, guest, now); err != nil {
		service.leaveMail(ctx, app.manifest.ID, name, digest, now)
		service.mailsMoved()
		return mailSent{}, err
	}
	switch {
	case asked.Open == "":
	case asked.To.Person != "":
		kept.Open = asked.Open
	default:
		if kept.Link, kept.Made, err = service.mailGuestLink(ctx, run, asked.Open, asked.Days); err != nil {
			return mailSent{}, err
		}
	}
	id, outside, byGuest := rand.Text(), "", 0
	if asked.To.Person == "" {
		outside = address
	}
	if guest {
		byGuest = 1
	}
	whole, err := json.Marshal(kept)
	if err != nil {
		return mailSent{}, err
	}
	store := openFile{service}
	err = store.RunInTransaction(func(in delivery.Store) error {
		if _, err := in.DB().NewQuery(`INSERT INTO app_mails (id, app_id, user_id, address, address_key, guest, once, mail, at)
			VALUES ({:id}, {:app}, {:user}, {:address}, {:key}, {:guest}, {:once}, {:mail}, {:at})`).WithContext(ctx).Bind(map[string]any{
			"id": id, "app": app.manifest.ID, "user": asked.To.Person, "address": outside, "key": digest, "guest": byGuest, "once": once,
			"mail": string(whole), "at": stamp(now)}).Execute(); err != nil {
			return err
		}
		if _, err := in.DB().NewQuery(`DELETE FROM app_mails WHERE app_id = {:app} AND once = {:left}`).WithContext(ctx).
			Bind(map[string]any{"app": app.manifest.ID, "left": mailLeft + name}).Execute(); err != nil {
			return err
		}
		// The line goes by the wall's clock.
		at := time.Now().UnixMilli()
		return outbox.Queue(ctx, in, at, delivery.Queued{ID: id, Place: app.manifest.ID, UserID: asked.To.Person, Due: at})
	})
	if err != nil {
		return mailSent{}, err
	}
	service.mailsMoved()
	return mailSent{Link: kept.Made}, nil
}

// mailedBefore is the answer a mail of this name had, false for a new one.
func (service *Service) mailedBefore(ctx context.Context, app *installed, once string) (mailSent, bool, error) {
	mail := ""
	err := service.records().QueryRowContext(ctx, `SELECT mail FROM app_mails WHERE app_id = ? AND once = ?`, app.manifest.ID, once).Scan(&mail)
	if errors.Is(err, sql.ErrNoRows) {
		return mailSent{}, false, nil
	}
	kept := keptMail{}
	_ = json.Unmarshal([]byte(strings.TrimPrefix(mail, mailUnsent)), &kept)
	return mailSent{Link: kept.Made}, err == nil, err
}

// mailSettled lets go of what a mail said and whom it was to, in the write
// that settles it: the link it made stays, for a run that comes again.
func (service *Service) mailSettled(ctx context.Context, in delivery.Store, id string, went bool) error {
	defer service.mailsGone()
	unsent := mailUnsent
	if went {
		unsent = ""
	}
	_, err := in.DB().NewQuery(`UPDATE app_mails SET address = '', mail = {:unsent} || CASE WHEN json_type(mail, '$.made') = 'object'
		THEN json_object('made', json_extract(mail, '$.made')) ELSE '' END WHERE id = {:id}`).WithContext(ctx).
		Bind(map[string]any{"unsent": unsent, "id": id}).Execute()
	return err
}

// dropMails lets go of the mail that waits to go to a person who is leaving,
// and of whom what went was to.
func (service *Service) dropMails(ctx context.Context, userID string) error {
	defer service.mailsGone()
	db := service.records()
	if err := deleteInPieces(ctx, db, mailOutbox, `user_id = ?`, userID); err != nil {
		return err
	}
	_, err := db.ExecContext(ctx, `UPDATE app_mails SET user_id = '', address_key = '',
		mail = CASE WHEN json_valid(mail) AND json_type(mail, '$.subject') IS NOT NULL THEN ? ELSE mail END WHERE user_id = ?`, mailUnsent, userID)
	return err
}

// dropAppMails lets go of the mail that waits to go of an app that is removed:
// installed again, it doesn't go on sending what it asked for before.
func (service *Service) dropAppMails(ctx context.Context, appID string) error {
	defer service.mailsGone()
	db := service.records()
	if err := deleteInPieces(ctx, db, mailOutbox, `workspace_id = ? AND status IN ('pending', 'claimed')`, appID); err != nil {
		return err
	}
	if err := deleteInPieces(ctx, db, "app_mails", `app_id = ? AND substr(once, 1, 5) = '`+mailLeft+`'`, appID); err != nil {
		return err
	}
	_, err := db.ExecContext(ctx, `UPDATE app_mails SET address = '', mail = ? WHERE app_id = ? AND json_valid(mail) AND json_type(mail, '$.subject') IS NOT NULL`,
		mailUnsent, appID)
	return err
}

// mailAddress is a person's address, "" for an account without one.
func (service *Service) mailAddress(ctx context.Context, userID string) (string, error) {
	service.notices.mu.Lock()
	server := service.notices.server
	service.notices.mu.Unlock()
	if server == nil {
		return "", nil
	}
	return server.MailAddress(ctx, userID)
}
