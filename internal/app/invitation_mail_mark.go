package app

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An email invitation's link proves its address on the whole server only
// when it came in the server's own mail to that address
// (account_email_workspace_trust.go). The mail's link carries, after the
// invitation's code and a ".", a mark only this server can make: the code
// signed with the key it keeps beside the database
// (administrator_settings_crypto.go). The link the screen copies, or an
// answer gives, is the code alone, so whoever it is handed to can't make the
// mark. Every way a code comes in reads it here first; any other code passes
// as it came.

const invitationMailMarkSeparator = "."

// mailedInvitationCode is the code an invitation's mail carries: the code
// and its mark.
func mailedInvitationCode(app core.App, code string) (string, error) {
	secret, err := administratorSettingsSecret(app)
	if err != nil {
		return "", err
	}
	return code + invitationMailMarkSeparator + invitationMailMarkOf(secret, code), nil
}

func invitationMailMarkOf(secret, code string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte("leafen-invitation-mail-v1\x00" + code))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// readInvitationLinkCode is the invitation's code a link gave, and whether
// the link came in the server's mail. A mark that doesn't fit, or a key that
// can't be read, leaves the link counted as copied, the narrower way.
func readInvitationLinkCode(app core.App, given string) (string, bool) {
	given = strings.TrimSpace(given)
	code, mark, marked := strings.Cut(given, invitationMailMarkSeparator)
	if !marked || (!strings.HasPrefix(code, signupInvitationTokenPrefix) && !strings.HasPrefix(code, serviceInvitationTokenPrefix)) {
		return given, false
	}
	secret, err := administratorSettingsSecret(app)
	// dropped read: an unread key counts the link as copied (above)
	if err != nil {
		return code, false
	}
	return code, hmac.Equal([]byte(mark), []byte(invitationMailMarkOf(secret, code)))
}
