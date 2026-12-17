package v3

import (
	"context"
	"encoding/json"

	"leafen.org/leafen/internal/account"
)

// keptSignIn is which of a person's sign-ins something kept for them was made
// in — a channel, an editor's token —, of an account.Identity: the server is
// asked whether it still signs its person in (Checks.SessionAlive).
type keptSignIn struct {
	Session    string `json:"session,omitempty"`
	Connection string `json:"connection,omitempty"`
	Password   string `json:"password,omitempty"`
}

// signInOf is the sign-in a person's request came with, as it is kept.
func signInOf(person member) string {
	written, _ := json.Marshal(keptSignIn{Session: person.SessionID, Connection: person.ConnectionID, Password: person.PasswordID})
	return string(written)
}

// signInAlive says whether a sign-in kept still signs its person in.
func (api *API) signInAlive(ctx context.Context, userID, kept string) (bool, error) {
	if api.checks.SessionAlive == nil {
		return true, nil
	}
	var one keptSignIn
	if err := json.Unmarshal([]byte(kept), &one); err != nil || one == (keptSignIn{}) {
		return false, nil
	}
	return api.checks.SessionAlive(ctx, account.Identity{UserID: userID, SessionID: one.Session, ConnectionID: one.Connection, PasswordID: one.Password})
}
