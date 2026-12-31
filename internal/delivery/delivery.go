// Package delivery is how the server reaches a person away from its screens,
// for the documents and every service beside them: mail, through the mail
// server the administrator set, and push, to the browsers the person turned
// it on in — and to their phones once the phone apps' relay plugs in (Relay),
// and to their desktop apps, which ask for it (desktop.go).
//
// A service keeps its own inbox and decides what to tell whom, and when; to
// tell someone it says "this, to this person, from this time" by queueing it
// in an outbox of its own (MailOutbox, PushOutbox), and this package sends
// it. Every outbox goes by the same rules: a person's mails due together go
// as one, a few people at a time; a send the other end refused is tried again
// later, a few times, and one whose fate is unknown never twice; a browser
// its push service no longer knows is forgotten; and what was settled is
// forgotten after a while. As each queued item falls due the service is asked
// once more whether it still goes and how it reads, so what someone saw or
// lost access to meanwhile isn't sent.
//
// The package reaches nothing of the documents' code or their framework but
// dbx, the query builder that works on any SQL connection: the server hands
// it the accounts, the mail server, the place its push key is kept and its
// logs (Config), and a service hands it its own file (FileStore).
package delivery

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
)

// Store is a database an outbox, or the people's push subscriptions, are
// kept in.
type Store interface {
	DB() dbx.Builder
	// RunInTransaction runs fn in one transaction, fn's store writing in it.
	RunInTransaction(fn func(Store) error) error
}

// FileStore is a service's own SQLite file as a store.
func FileStore(db *dbx.DB) Store {
	return fileStore{db: db}
}

type fileStore struct{ db *dbx.DB }

func (store fileStore) DB() dbx.Builder { return store.db }

func (store fileStore) RunInTransaction(fn func(Store) error) error {
	return store.db.Transactional(func(tx *dbx.Tx) error { return fn(txStore{tx: tx}) })
}

type txStore struct{ tx *dbx.Tx }

func (store txStore) DB() dbx.Builder { return store.tx }

// RunInTransaction within a transaction runs in it.
func (store txStore) RunInTransaction(fn func(Store) error) error { return fn(store) }

// People are the server's accounts, as delivery asks of them.
type People interface {
	// MailAddress is a person's mail address, "" for an account without one
	// or none at all; an error is a read that failed.
	MailAddress(ctx context.Context, userID string) (string, error)
	// MayAct is false for an account turned off, suspended or being
	// deleted: nothing goes to it.
	MayAct(ctx context.Context, userID string) (bool, error)
}

// ErrNoMailServer says the administrator set no mail server: mail waiting to
// go is dropped, as no one could send it.
var ErrNoMailServer = errors.New("no mail server is set")

// ErrMailServerUnreadable says the mail server's settings could not be read
// (its password not decrypted): mail waiting to go is tried again later.
var ErrMailServerUnreadable = errors.New("the mail server's settings can't be read")

// Log is how the server records what delivery meets.
type Log struct {
	// Busy says whether err is the store busy or not open to writes for a
	// moment — another program, a backup or a long write holding it — which
	// the write of what a mail server or a push service answered waits out.
	Busy func(err error) bool
	// Waited records a turn, or such a write, that found the store busy and
	// waited; it reports false, recording nothing, for anything else.
	Waited func(operation string, err error) bool
	// Failed records what stopped a turn or a send, by the operation and the
	// stage it stopped at.
	Failed func(operation, stage string, err error)
	// BusyWait is how soon a turn or a write that found the store busy comes
	// back.
	BusyWait time.Duration
	// Guard runs a turn, a panic in it — a defect — logged with its stack
	// and given as the turn's error, so the runner goes on. nil: the turn
	// runs as it is.
	Guard func(where string, turn func() error) error
}

// Config is what the server hands delivery.
type Config struct {
	People People
	// MailServer is the mail server as set now: ErrNoMailServer when none
	// is, ErrMailServerUnreadable (wrapped) when its settings can't be read.
	MailServer func(ctx context.Context) (MailServer, error)
	// Devices is where the people's push subscriptions are kept: the
	// accounts' own database.
	Devices Store
	// SignedIn says whether the sign-in a subscription was given in still
	// signs the person in: one that ended — signed out, expired, cut off —
	// takes no more pushes, and its subscription is forgotten. nil: every
	// sign-in holds.
	SignedIn func(ctx context.Context, userID, sessionID string) (bool, error)
	// KeyDir is the folder the server's push key is kept in, beside its
	// other secrets.
	KeyDir string
	// Origin is the server's public address, which a push names as its
	// sender; "" for none.
	Origin func() string
	// LinkOrigin is the address the links in a mail or a push lead to the
	// server at (Server.LinkOrigin): its public address where people
	// elsewhere open it, "" where that is only this computer's or none is
	// set.
	LinkOrigin func() string
	// Push is the client pushes go out by; it reaches only public addresses
	// and passes the server's switch for its outside connections.
	Push *http.Client
	// PushEndpoints says which addresses a browser's subscription may name;
	// nil for the browsers' own push services and the official apps' push
	// relay alone (PushEndpointAllowed).
	PushEndpoints func(endpoint string) bool
	// PushRelayOff says whether the server's administrator turned the
	// official apps' push relay off now (push_relay.go); nil: never.
	PushRelayOff func(ctx context.Context) (bool, error)
	// Restored is when the data a service of that name keeps ("" for the
	// documents') last came back from a backup, zero for never and for a
	// server that goes on where its data stood (restored.go); nil: never.
	Restored func(ctx context.Context, service string) (time.Time, error)
	// Invite settles a mail to an address as it goes (mail_address.go): the
	// link the mail carries in place of the service's, or the reason it is
	// held back and until when. nil: no mail goes to an address.
	Invite func(ctx context.Context, mail AddressMail, now time.Time) (AddressMailSettled, error)
	// Relay carries pushes to the phone apps; nil while there is none.
	Relay Relay
	// Desktop is the person's desktop apps, which ask for the services'
	// pushes themselves (desktop.go); nil while there are none.
	Desktop Desktop
	// Held says whether the server holds its own work now — its data is
	// another server's to go on with, or may be — when no outbox takes a
	// turn: what is due waits for it. nil: never.
	Held func() bool
	Log  Log
}

// Server is delivery for one server: the documents' outboxes and those of
// every service beside them go by it.
type Server struct {
	config Config

	mu      sync.Mutex
	runners []*runner
	started bool
	// pushes are the push outboxes made, which the desktop apps read
	// (DesktopPushes).
	pushes []*PushOutbox
	// desktopWaits are the desktop apps' asks waiting for something to say.
	desktopWaits desktopWaits
}

// New is delivery for a server.
func New(config Config) *Server {
	if config.PushEndpoints == nil {
		config.PushEndpoints = PushEndpointAllowed
	}
	if config.Push == nil {
		panic("delivery: a server's config names the client its pushes go out by")
	}
	if config.Log.Busy == nil {
		config.Log.Busy = func(error) bool { return false }
	}
	if config.Log.Waited == nil {
		config.Log.Waited = func(string, error) bool { return false }
	}
	if config.Log.Failed == nil {
		config.Log.Failed = func(string, string, error) {}
	}
	return &Server{config: config}
}

// Mails says whether mail goes out at all: whether a mail server is set now.
// One whose settings can't be read for a moment is set, its mail waiting for
// it. A service that invites people asks it, to hand the link over itself
// where no mail will.
func (server *Server) Mails(ctx context.Context) (bool, error) {
	if server.config.MailServer == nil {
		return false, nil
	}
	switch _, err := server.config.MailServer(ctx); {
	case err == nil, errors.Is(err, ErrMailServerUnreadable):
		return true, nil
	case errors.Is(err, ErrNoMailServer):
		return false, nil
	default:
		return false, err
	}
}

// MailAddress is the address a person's mail goes to, "" for an account
// without one: for a service that counts or stops its mails by it, and never
// shows it.
func (server *Server) MailAddress(ctx context.Context, userID string) (string, error) {
	address, err := server.config.People.MailAddress(ctx, userID)
	return strings.TrimSpace(address), err
}

// LinkOrigin is the address the links in the server's mails and pushes lead
// to it at, with no slash at its end — the documents' and every service's
// alike, read as each is written, so a service never builds one from a
// request someone else made. "" when people elsewhere have no address to open
// it at — one only this computer opens, or none set — and a mail then carries
// no links (Mail.Origin), its words saying where instead.
func (server *Server) LinkOrigin() string {
	if server.config.LinkOrigin == nil {
		return ""
	}
	return server.config.LinkOrigin()
}

// Turn is what one turn of an outbox left: whether more was due than it
// took, and when its next item falls due (Unix milliseconds, -1 for none).
type Turn struct {
	More bool
	Next int64
}

// Outbox is an outbox a runner can take turns of: a MailOutbox or a
// PushOutbox.
type Outbox interface {
	Turn(ctx context.Context, now time.Time) (Turn, error)
	// operation names its sending, and turnStage a turn of it, in what the
	// server records.
	operation() string
	turnStage() string
	setWake(func())
	// goOnBack has what it holds go on by a clock put back (clock_back.go).
	goOnBack(ctx context.Context, now time.Time) error
}

// Life is how long an outbox sends, where that is less than the server's
// life: the opening of the file its service keeps it in
// (datafiles.Opening). It sends nothing before Begun is closed, and takes no
// more turns once Stopping is.
type Life interface {
	Begun() <-chan struct{}
	Stopping() <-chan struct{}
}

// Run keeps an outbox sending: the server starts it with itself and stops it
// before its database closes, and it takes a turn as items fall due and when
// the outbox is woken.
func (server *Server) Run(outbox Outbox) { server.RunWhile(nil, outbox) }

// RunWhile is Run for as long as life lasts, all the server's where it is nil.
func (server *Server) RunWhile(life Life, outbox Outbox) {
	runner := &runner{
		operation: outbox.operation(), stage: outbox.turnStage(), turn: outbox.Turn, back: outbox.goOnBack, log: server.config.Log,
		held: server.config.Held, wake: make(chan struct{}, 1), life: life,
	}
	outbox.setWake(runner.Wake)
	server.mu.Lock()
	defer server.mu.Unlock()
	// Those whose life is over are done with.
	server.runners = append(slices.DeleteFunc(server.runners, ended), runner)
	if server.started {
		runner.Start()
	}
}

// Start starts every outbox the server runs.
func (server *Server) Start() {
	server.mu.Lock()
	defer server.mu.Unlock()
	server.started = true
	for _, runner := range server.runners {
		runner.Start()
	}
}

// Shutdown stops every outbox the server runs, all at once — a mail server
// slow to answer one holds up no other's stop —, waiting for their turns
// under way until ctx ends.
func (server *Server) Shutdown(ctx context.Context) error {
	server.mu.Lock()
	runners := append([]*runner(nil), server.runners...)
	server.started = false
	server.mu.Unlock()
	failures := make([]error, len(runners))
	var stopping sync.WaitGroup
	for index, runner := range runners {
		stopping.Go(func() { failures[index] = runner.Shutdown(ctx) })
	}
	stopping.Wait()
	return errors.Join(failures...)
}

// Queued is one item an outbox holds for a person.
type Queued struct {
	// ID names the item in the service's own records: a notification's, an
	// invitation's.
	ID string
	// Place is the workspace, or the service's own place, it belongs to;
	// "" for none.
	Place  string
	UserID string
	// Address, in place of UserID, is the mail address an invitation goes
	// to, whoever it belongs to (mail_address.go). Mail outboxes alone take
	// one.
	Address string
	// Due is when it may go, in Unix milliseconds.
	Due int64
	// Attempts are the times it was tried already.
	Attempts int
}

var tableName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

// checkTable refuses an outbox table's name that isn't a plain one.
func checkTable(table string) {
	if !tableName.MatchString(table) {
		panic("delivery: an outbox's table is a plain lowercase name, not " + table)
	}
}

// holdAfterSend is HoldAfterSend by the server's log.
func (server *Server) holdAfterSend(ctx context.Context, operation string, until time.Time, settle func() error) error {
	log := server.config.Log
	return HoldAfterSend(ctx, until, log.BusyWait, log.Busy, func(err error) { log.Waited(operation, err) }, settle)
}

// HoldAfterSend makes settle — the write of what a mail server or a push
// service answered — and makes it again while the store is busy (busy),
// recording each wait (waited), till `until`. Given up at once, the item
// still read as unsent and went again: with another program taking the write
// lock as the mail server answered, each person got the same mail twice.
func HoldAfterSend(
	ctx context.Context, until time.Time, wait time.Duration, busy func(error) bool, waited func(error), settle func() error,
) error {
	for {
		err := settle()
		if err == nil || !busy(err) || ctx.Err() != nil || !time.Now().Add(wait).Before(until) {
			return err
		}
		waited(err)
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}
