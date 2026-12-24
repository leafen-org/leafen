package app

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An account its company made (company_made_accounts.go) proves it is its
// person by its company's login, gone through again (person_check.go), as one
// linked to a login does by that one, before what can't be taken back and
// before it is given a way in (person_check_way_back.go): the
// screen that asks begins one (reauth_sso.go), a window or the system's
// browser goes to the company and comes back with a code, and the screen
// sends that code with the ticket it began with, where a passkey's answer
// would go.
//
// What it proves is that the company says it is this account's person, now,
// for the one thing asked about:
//
//   - The login is begun by a sign-in of the account for one action
//     (reauthPurpose, as a passkey's prompt is), and only that sign-in takes
//     it, for that action, once, whatever comes of it, within ten minutes.
//   - The company's answer is checked as a login's is, and must answer the
//     last request begun: one that was asked for by nobody, that an earlier
//     request asked for, or that ran out proves nothing. Whoever it names
//     must be this account; it makes, links and signs in no one.
//   - Its code comes to the browser the login was begun in, or to the app
//     that began it, and is taken from there alone (sign_in_returned.go,
//     auth_app_return.go). Someone holding another person's sign-in who has
//     them open the address of a login begun there gets nothing: the code
//     stays with the one who logged in. So nothing here says whether a login
//     has finished; only its code does.
//
// The company is asked to have the person log in again rather than answer
// from a login it holds. Some companies' logins don't, and say when that
// login was made: the answer is taken all the same, as refusing it would
// leave their people no way, and the audit log says so
// (ssoReauthNotAskedAgain).
//
// They are kept in memory, as the proofs are (reauth_proofs.go): a server
// that starts again holds none, and says the login has to be begun again.

const (
	ssoReauthLifetime = 10 * time.Minute
	ssoReauthStoreKey = "leafen.ssoReauths"
	// ssoReauthsOfPerson is how many logins an account may have begun at
	// once; the oldest gives way to the next.
	ssoReauthsOfPerson = 16
	// ssoReauthClockSkew is how much earlier than its request a company may
	// say a login was made and still have just asked for it.
	ssoReauthClockSkew = 3 * time.Minute
	// ssoReauthNotAskedAgain is the audit log's line for a login taken that
	// the company answered without having the person log in again.
	ssoReauthNotAskedAgain = "sso.login.not_asked_again"
)

var (
	// errSSOReauthGone is a login that ran out, was used, or was begun before
	// the server started again.
	errSSOReauthGone = errors.New(errorCodeReauthSSOExpired)
	// errSSOReauthOtherAccount is a login the company answered for someone else.
	errSSOReauthOtherAccount = errors.New(errorCodeReauthSSOOtherAccount)
	// errSSOReauthFailed is a login that didn't finish: left, refused by the
	// company, or its answer not one to trust.
	errSSOReauthFailed = errors.New(errorCodeReauthSSOFailed)
	// errSSOReauthEarlier is the company's answer to a request begun before
	// the last one.
	errSSOReauthEarlier = errors.New("a later request for this login is under way")
	// errSSOReauthOff is an account its company made that has no way to prove
	// itself: the company has no login on here now.
	errSSOReauthOff = errors.New(errorCodeReauthSSOOff)
)

// ssoReauth is one login begun to prove it is the person.
type ssoReauth struct {
	// ID names it on addresses: it opens the login and proves nothing.
	ID, ticketHash  string
	UserID, purpose string
	Login           companyLogin
	begun, ends     time.Time
	// The last departure to the company: its request's id, when it left, the
	// scheme of the address it comes back to, and the app that began it.
	requestID string
	left      time.Time
	scheme    string
	app       authAppReturn
	// What came back: the hash of its code, why it proves nothing, and
	// whether the company answered without asking the person again.
	codeHash string
	refused  error
	notAsked bool
}

type ssoReauths struct {
	mu   sync.Mutex
	kept map[string]*ssoReauth // by ID
}

func ssoReauthsOf(app core.App) *ssoReauths {
	return app.Store().GetOrSet(ssoReauthStoreKey, func() any {
		return &ssoReauths{kept: map[string]*ssoReauth{}}
	}).(*ssoReauths)
}

// begin keeps a login begun by an account's sign-in for a purpose, in place
// of one begun for it before, and answers its ticket.
func (logins *ssoReauths) begin(userID, purpose string, login companyLogin, now time.Time) (ticket string, one ssoReauth, err error) {
	if ticket, err = newAuthProviderToken("lrs_", 32); err != nil {
		return "", one, err
	}
	id, err := newAuthProviderToken("lri_", 32)
	if err != nil {
		return "", one, err
	}
	one = ssoReauth{ID: id, ticketHash: hashAuthProviderToken(ticket), UserID: userID, purpose: purpose, Login: login,
		begun: now, ends: now.Add(ssoReauthLifetime)}
	logins.mu.Lock()
	defer logins.mu.Unlock()
	held, oldest := 0, ""
	for other, before := range logins.kept {
		if !now.Before(before.ends) || (before.UserID == userID && before.purpose == purpose) {
			delete(logins.kept, other)
			continue
		}
		if before.UserID != userID {
			continue
		}
		if held++; oldest == "" || before.begun.Before(logins.kept[oldest].begun) {
			oldest = other
		}
	}
	if held >= ssoReauthsOfPerson {
		delete(logins.kept, oldest)
	}
	kept := one
	logins.kept[id] = &kept
	return ticket, one, nil
}

// of is the login an address names, while it lasts and nothing came back.
func (logins *ssoReauths) of(id string, now time.Time) (ssoReauth, bool) {
	logins.mu.Lock()
	defer logins.mu.Unlock()
	one, found := logins.kept[id]
	if !found || !now.Before(one.ends) || one.codeHash != "" {
		return ssoReauth{}, false
	}
	return *one, true
}

// leave notes a departure to the company; an answer to an earlier one proves nothing.
func (logins *ssoReauths) leave(id, requestID, scheme string, app authAppReturn, now time.Time) bool {
	logins.mu.Lock()
	defer logins.mu.Unlock()
	one, found := logins.kept[id]
	if !found || !now.Before(one.ends) || one.codeHash != "" {
		return false
	}
	one.requestID, one.scheme, one.app, one.left = requestID, scheme, app, now
	return true
}

// ssoReauthAnswer is what a company's answer, checked, comes to.
type ssoReauthAnswer struct {
	// UserID is the account it names, "" for none here.
	UserID string
	// LoggedInAt is when the company says the person logged in, zero where it doesn't.
	LoggedInAt time.Time
	// Refused is why it proves nothing, whoever it names.
	Refused error
}

// comeBack keeps what the company answered to a request and gives the code
// that takes it, with why it proves nothing: errSSOReauthGone where the
// login isn't kept any more, errSSOReauthEarlier for an answer to a request
// that isn't the last one begun, which leaves the login as it was.
func (logins *ssoReauths) comeBack(id, requestID string, answer ssoReauthAnswer, now time.Time) (code string, refused error, err error) {
	if code, err = newAuthProviderToken("lrc_", 32); err != nil {
		return "", nil, err
	}
	logins.mu.Lock()
	defer logins.mu.Unlock()
	one, found := logins.kept[id]
	switch {
	case !found || !now.Before(one.ends) || one.codeHash != "":
		return "", errSSOReauthGone, nil
	case one.requestID != requestID:
		return "", errSSOReauthEarlier, nil
	}
	one.codeHash, one.refused = hashAuthProviderToken(code), answer.Refused
	if one.refused == nil && answer.UserID != one.UserID {
		one.refused = errSSOReauthOtherAccount
	}
	one.notAsked = !answer.LoggedInAt.IsZero() && answer.LoggedInAt.Before(one.left.Add(-ssoReauthClockSkew))
	return code, one.refused, nil
}

// take takes a login for the ticket and the code a screen sends, once: right
// or wrong, it is gone after.
func (logins *ssoReauths) take(userID, purpose string, given personCheckGiven, now time.Time) (ssoReauth, error) {
	ticket := hashAuthProviderToken(given.SSOTicket)
	logins.mu.Lock()
	defer logins.mu.Unlock()
	for id, one := range logins.kept {
		if subtle.ConstantTimeCompare([]byte(one.ticketHash), []byte(ticket)) != 1 {
			continue
		}
		delete(logins.kept, id)
		switch {
		case !now.Before(one.ends):
			return *one, errSSOReauthGone
		case one.UserID != userID || one.purpose != purpose || one.codeHash == "" ||
			subtle.ConstantTimeCompare([]byte(one.codeHash), []byte(hashAuthProviderToken(given.SSOCode))) != 1 ||
			!one.from(given):
			return *one, errPersonCheckRefused
		}
		return *one, one.refused
	}
	return ssoReauth{}, errSSOReauthGone
}

// from says whether what was given comes from where the login was begun: the
// app, by its verifier, or the browser, by its mark.
func (one *ssoReauth) from(given personCheckGiven) bool {
	if one.app.Challenge != "" {
		return authAppVerifierMatches(one.app.Challenge, given.SSOVerifier)
	}
	return given.request != nil && signInReturns.Holds(given.request, ssoReauthMarkAt(one.scheme+"://"+given.request.Host), one.ID)
}

// ssoReauthMarkAt is where the mark of the browser a login was begun in goes
// on an address of the server: the routes that ask for what it proves.
func ssoReauthMarkAt(origin string) string { return origin + apiRoot }

// checkPersonSSO checks a company's login gone through again for purpose.
func checkPersonSSO(app core.App, user *core.Record, ways personCheckWays, given personCheckGiven, purpose string) error {
	if !ways.companyMade && !ways.sso && !ways.back.linked {
		return errPersonCheckMissing
	}
	one, err := ssoReauthsOf(app).take(user.Id, purpose, given, time.Now())
	// Google chooses the account again rather than asking for its password, and is no connection an administrator reads of.
	if err != nil || !one.notAsked || one.Login.ConnectionID == "" {
		return err
	}
	// Without its line an administrator couldn't tell: it proves nothing then.
	return insertServerAuditLine(app, user.Id, ssoReauthNotAskedAgain, one.Login.ConnectionID, "user:"+user.Id)
}

// codeTakenFor is the 2-step code given where the account is given a way in
// — a passkey added, a first password — or resets the server, "" where none is
// taken: only of an account its company made or whose person goes back the way
// they came (wayBackOf), and only one that stands (twoStepStanding).
func (ways personCheckWays) codeTakenFor(app core.App, userID, sessionID, code string) (string, error) {
	if code == "" || !ways.code || !(ways.companyMade || ways.sso || ways.back.code) {
		return "", nil
	}
	standing, err := twoStepStandingOf(app, userID, sessionID)
	if err != nil || !standing.Stands {
		return "", err
	}
	return code, nil
}

// unconfirmed is why an account is given no way in where nothing was given to
// confirm its person: errSSOReauthOff where nothing would, its company's login
// being off and its 2-step code none that stands, else confirm.
func (ways personCheckWays) unconfirmed(app core.App, userID, sessionID string, confirm error) error {
	if !ways.companyMade || ways.sso || ways.passkey {
		return confirm
	}
	standing, err := twoStepStandingOf(app, userID, sessionID)
	switch {
	case err != nil:
		return err
	case standing.Stands:
		return confirm
	}
	return errSSOReauthOff
}

// ssoGiven is a company's login gone through again as a request gives it.
type ssoGiven struct {
	SSOTicket, SSOCode, SSOVerifier string
	request                         *http.Request
}
