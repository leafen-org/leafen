package app

import (
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/countwords"
)

// An account asks for codes to addresses it types, which may be anyone's: how
// many it has them sent to in an hour is bounded, so that no account fills
// strangers' inboxes. An address mistyped and canceled leaves plenty more, and
// one its code proved isn't counted. A code that confirms its person
// (person_check_mail.go) counts with them.
const (
	accountEmailCodesMax  = 10
	accountEmailCodesSpan = time.Hour
)

// accountEmailCodesWait refuses an account past its bound, for as long as it is.
type accountEmailCodesWait time.Duration

func (wait accountEmailCodesWait) Error() string {
	return countwords.Sprintf("Too many codes were mailed for this account. Try again in %d minutes.", int(time.Duration(wait).Minutes())+1)
}

// admitAccountEmailCodes counts one more address an account has codes sent to.
func admitAccountEmailCodes(app core.App, userID string, now time.Time) error {
	windows := requestWindowsFor(app)
	if windows == nil {
		return nil
	}
	if admitted, wait := windows.emailCodes.admit(userID, now); !admitted {
		return accountEmailCodesWait(wait)
	}
	return nil
}

// refundAccountEmailCodes takes an address its code proved out of the count.
func refundAccountEmailCodes(app core.App, userID string) {
	if windows := requestWindowsFor(app); windows != nil {
		windows.emailCodes.refund(userID)
	}
}
