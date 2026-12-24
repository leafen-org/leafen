package app

import (
	"errors"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Checking again that it is the person, right before what can't be taken
// back: one boundary says what an account has to prove itself with and
// whether what was given proves it — its password, a passkey for this
// server's address, a 2-step verification code or, of an account its company
// made or whose person comes in by a login it is linked to, that login gone
// through again (person_check_sso.go). The
// server's reset asks it (server_reset_confirm.go), and so does every
// service beside the documents, through the proof its person gets for one
// action (reauth.go).

var (
	// errPersonCheckRefused is a password, a code or a passkey's answer that
	// doesn't prove it is them.
	errPersonCheckRefused = errors.New("what was given doesn't prove it is them")
	// errPersonCheckMissing is a way the account doesn't have.
	errPersonCheckMissing = errors.New("the account has no such way to prove itself")
)

// personCheckWays are the ways an account can prove itself here: a password
// its person knows, a passkey for this server's address, a 2-step
// verification code. passkeyHeld is a passkey for any address, which another
// address of the server takes and this one may not. companyMade is an
// account its company's login or directory made and whose password no one
// knows (company_made_accounts.go). sso is the login its person goes through
// again, on now: that company's or, of an account no company made with
// neither a password nor a passkey here, the one it is linked to
// (linkedLoginOf). One that is off is no way of theirs, and the server's name
// typed is what is left, as before they had one.
type personCheckWays struct {
	password, passkey, passkeyHeld, code bool
	companyMade, sso                     bool
	login                                companyLogin
	// codeLate says its 2-step verification was turned on where only being
	// signed in was needed, and it has another way: its code is none of
	// them there (personCheckWaysFrom).
	codeLate bool
	// back is what its person goes back by where the account is given a way
	// in, read there alone (asksBeforeWayIn): no other check takes it.
	back wayBack
}

// passkeyElsewhere says its passkeys are all for other addresses and it has
// no password: it has a way to prove itself, just not here.
func (ways personCheckWays) passkeyElsewhere() bool {
	return !ways.password && ways.passkeyHeld && !ways.passkey && !ways.sso
}

// signedInAlone says it has neither a password nor any passkey nor a login
// to go through again — the desktop app's own owner, made by a name alone.
// One its company made is never that: with that login off here it has a way,
// not to be had now (companyOff).
func (ways personCheckWays) signedInAlone() bool {
	return ways.nothingOfItsOwn() && !ways.sso
}

// nothingOfItsOwn says it has neither a password nor any passkey, and no
// company made it.
func (ways personCheckWays) nothingOfItsOwn() bool {
	return !ways.password && !ways.passkeyHeld && !ways.companyMade
}

// linked says the login it goes through again is one it is linked to, no
// company's having made it.
func (ways personCheckWays) linked() bool { return ways.sso && !ways.companyMade }

// companyOff says its company made the account and nothing it could prove
// itself with is to be had here now, the company's login being off.
func (ways personCheckWays) companyOff() bool {
	return ways.companyMade && !ways.sso && !ways.passkey && !ways.code
}

// nothingHere says the account has ways to prove itself, none of them to be
// had here: its passkeys are all for other addresses, or its company's login
// is off.
func (ways personCheckWays) nothingHere() bool {
	return !ways.password && !ways.passkey && !ways.code && !ways.sso && !ways.signedInAlone()
}

func personCheckWaysOf(app core.App, user *core.Record) (personCheckWays, error) {
	known, err := accountPasswordKnown(app, user.Id)
	if err != nil {
		return personCheckWays{}, err
	}
	state, identity, err := accountPasskeysSnapshot(app, user)
	limited := errors.Is(err, errPasskeyLimit)
	if err != nil && !limited {
		return personCheckWays{}, err
	}
	_, _, unavailable := configuredPasskeyRP()
	twoStep, err := accountHasTwoStepVerification(app, user.Id)
	if err != nil {
		return personCheckWays{}, err
	}
	// Passkeys for this address are the ones it can use here; a passkey for
	// any address — past the account's limit too — is a way it proves itself.
	ways := personCheckWays{password: known, passkey: unavailable == nil && len(identity.credentials) > 0,
		passkeyHeld: limited || len(state.Entries) > 0, code: twoStep}
	if known {
		return ways, nil
	}
	if ways.companyMade, err = accountCompanyMade(app, user.Id); err != nil {
		return ways, err
	}
	switch {
	case ways.companyMade:
		ways.login, ways.sso, err = companyLoginOf(app, user)
	case !ways.passkey:
		ways.login, ways.sso, err = linkedLoginOf(app, user)
	}
	return ways, err
}

// personCheckWaysFrom are the ways an account can prove itself to a service
// from one of its sign-ins. A 2-step code turned on since the person last
// proved it is them there is none, as whoever sat down at that open screen
// could have turned it on with an authenticator of their own
// (sign_in_proved.go): the account is asked for its password, a passkey of
// this address or the login it goes through again. So is one whose passkeys
// were all made at another address: it sets a password, which asks it no more
// than its person can answer (wayBackOf). Where it has none of them the code stays, being all it
// could be asked for: an account made by a name alone, and one whose
// login is off here.
func personCheckWaysFrom(app core.App, user *core.Record, sessionID string) (personCheckWays, error) {
	ways, err := personCheckWaysOf(app, user)
	elsewhere := ways.passkeyElsewhere() && !ways.companyMade
	if err != nil || !ways.code || !(ways.password || ways.passkey || ways.sso || elsewhere) {
		return ways, err
	}
	standing, err := twoStepStandingOf(app, user.Id, sessionID)
	ways.code, ways.codeLate = standing.Confirms, !standing.Confirms
	return ways, err
}

// asksBeforeWayIn says whether giving an account a way in from one of its
// sign-ins — a passkey, a first password — asks first that it is the person:
// where it has its password or a passkey this address takes; where its
// company made it; and where its person can go back the way they came
// (wayBackOf) — the last two unless they logged in within the minutes a proof
// lasts, which doing so again would only repeat. Nothing is asked for as long
// of the sign-in that gave the account its first way in (firstWays), nor
// where nothing can be. The ways it answers are those what is given is
// checked by.
func (ways personCheckWays) asksBeforeWayIn(app core.App, user *core.Record, sessionID string, now time.Time) (personCheckWays, bool, error) {
	if firstWaysOf(app).hold(user.Id, sessionID, now) {
		return ways, false, nil
	}
	if !ways.companyMade {
		var err error
		if ways.back, err = wayBackOf(app, user, ways, sessionID); err != nil {
			return ways, false, err
		}
	}
	if ways.password || ways.passkey {
		return ways, true, nil
	}
	if !ways.companyMade {
		if !ways.back.asked(ways) {
			return ways, false, nil
		}
		// The step that has them choose a password asks no more than that.
		if held, err := passwordStepAsked(app, user.Id, sessionID); err != nil || held {
			return ways, false, err
		}
	}
	proof, err := signInProofOf(app, user.Id, sessionID)
	return ways, now.Sub(time.UnixMilli(proof.At)) >= reauthProofLifetime, err
}

// personCheckGiven is what a person gave to prove it is them: one of these.
type personCheckGiven struct {
	Password, Code, PasskeyTicket string
	PasskeyCredential             map[string]any
	ssoGiven
	// A code mailed to the account's address (person_check_mail.go).
	MailTicket, MailCode string
}

func (given personCheckGiven) none() bool {
	return given.Password == "" && strings.TrimSpace(given.Code) == "" && given.PasskeyTicket == "" && given.SSOTicket == "" && given.MailTicket == ""
}

// checkPerson checks what a person gave for what they are about to do
// (purpose, which their passkey's prompt, their company's login or the mail
// of a code was begun for). A passkey's use is noted on it, and a code and a
// login are taken once. A wrong password or code counts by the account
// (person_check_count.go).
func checkPerson(app core.App, user *core.Record, ways personCheckWays, given personCheckGiven, purpose string) error {
	if given.SSOTicket != "" {
		return checkPersonSSO(app, user, ways, given, purpose)
	}
	if given.PasskeyTicket != "" {
		if !ways.passkey {
			return errPersonCheckMissing
		}
		return checkPersonPasskey(app, user, given, purpose)
	}
	if given.MailTicket != "" {
		if ways.back.mail == "" {
			return errPersonCheckMissing
		}
		return countedPersonCheck(app, user.Id, func() error { return takeMailedCode(app, user.Id, given, purpose) })
	}
	return countedPersonCheck(app, user.Id, func() error { return checkPersonTyped(app, user, ways, given) })
}

// checkPersonTyped checks the password or the code a person typed.
func checkPersonTyped(app core.App, user *core.Record, ways personCheckWays, given personCheckGiven) error {
	switch {
	case given.Password != "":
		// A password the account doesn't know is refused as any wrong one.
		if !ways.password || !user.ValidatePassword(given.Password) {
			return errPersonCheckRefused
		}
		return nil
	case strings.TrimSpace(given.Code) != "":
		if ways.codeLate {
			return errPersonCheckMissing
		}
		err := consumeTOTPCode(app, user.Id, strings.TrimSpace(given.Code))
		if errors.Is(err, errMFACodeInvalid) {
			return errPersonCheckRefused
		}
		return err
	}
	return errPersonCheckRefused
}
