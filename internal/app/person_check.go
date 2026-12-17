package app

import (
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Checking again that it is the person, right before what can't be taken
// back: one boundary says what an account has to prove itself with and
// whether what was given proves it — its password, a passkey for this
// server's address, or a 2-step verification code. The server's reset asks
// it (server_reset_confirm.go), and so does every service beside the
// documents, through the proof its person gets for one action (reauth.go).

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
// address of the server takes and this one may not.
type personCheckWays struct {
	password, passkey, passkeyHeld, code bool
}

// passkeyElsewhere says its passkeys are all for other addresses and it has
// no password: it has a way to prove itself, just not here.
func (ways personCheckWays) passkeyElsewhere() bool {
	return !ways.password && ways.passkeyHeld && !ways.passkey
}

// signedInAlone says it has neither a password nor any passkey — the desktop
// app's own owner, made by a name alone.
func (ways personCheckWays) signedInAlone() bool { return !ways.password && !ways.passkeyHeld }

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
	return personCheckWays{password: known, passkey: unavailable == nil && len(identity.credentials) > 0,
		passkeyHeld: limited || len(state.Entries) > 0, code: twoStep}, nil
}

// personCheckGiven is what a person gave to prove it is them: one of these.
type personCheckGiven struct {
	Password, Code, PasskeyTicket string
	PasskeyCredential             map[string]any
}

func (given personCheckGiven) none() bool {
	return given.Password == "" && strings.TrimSpace(given.Code) == "" && given.PasskeyTicket == ""
}

// checkPerson checks what a person gave for what they are about to do
// (purpose, which their passkey's prompt was begun for). A passkey's use is
// noted on it, and a code is taken once. A wrong password or code counts by
// the account (person_check_count.go).
func checkPerson(app core.App, user *core.Record, ways personCheckWays, given personCheckGiven, purpose string) error {
	if given.PasskeyTicket != "" {
		if !ways.passkey {
			return errPersonCheckMissing
		}
		return checkPersonPasskey(app, user, given, purpose)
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
		err := consumeTOTPCode(app, user.Id, strings.TrimSpace(given.Code))
		if errors.Is(err, errMFACodeInvalid) {
			return errPersonCheckRefused
		}
		return err
	}
	return errPersonCheckRefused
}
