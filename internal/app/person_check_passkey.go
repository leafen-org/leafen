package app

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
)

const (
	personCheckPasskeyKind = "passkey-person-check:v1"
	personCheckTicketID    = 48
)

// personCheckTicket is the passkey prompt a person answers to prove it is
// them, sealed for the five minutes the prompt lasts, and for what they are
// about to do alone.
type personCheckTicket struct {
	Kind    string          `json:"kind"`
	ID      string          `json:"id"`
	UserID  string          `json:"userId"`
	Purpose string          `json:"purpose"`
	Session json.RawMessage `json:"session"`
}

// beginPersonCheckPasskey starts the passkey prompt that proves it is them:
// the account's own passkeys for this address are the ones it takes. It is
// errPersonCheckMissing where the account has none here.
func beginPersonCheckPasskey(app core.App, user *core.Record, purpose string) (string, map[string]any, error) {
	rp, _, err := configuredPasskeyRP()
	if err != nil {
		return "", nil, errPersonCheckMissing
	}
	_, identity, err := accountPasskeysSnapshot(app, user)
	if err != nil {
		return "", nil, err
	}
	if len(identity.credentials) == 0 {
		return "", nil, errPersonCheckMissing
	}
	options, session, err := rp.BeginLogin(identity, webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		return "", nil, err
	}
	rawSession, err := json.Marshal(session)
	if err != nil {
		return "", nil, err
	}
	sealed, err := sealPasskeyValue(app, personCheckTicket{
		Kind: personCheckPasskeyKind, ID: security.RandomString(personCheckTicketID), UserID: user.Id, Purpose: purpose, Session: rawSession,
	})
	if err != nil {
		return "", nil, err
	}
	public, err := passkeyOptions(options.Response)
	return sealed, public, err
}

// openPersonCheckTicket reads a prompt's ticket back, if it was this
// person's for this purpose and still lasts.
func openPersonCheckTicket(app core.App, user *core.Record, sealed, purpose string) (personCheckTicket, webauthn.SessionData, error) {
	ticket, session := personCheckTicket{}, webauthn.SessionData{}
	if err := openPasskeyValue(app, sealed, &ticket); err != nil || ticket.Kind != personCheckPasskeyKind ||
		len(ticket.ID) != personCheckTicketID || ticket.UserID != user.Id || ticket.Purpose != purpose {
		return ticket, session, errPersonCheckRefused
	}
	if err := json.Unmarshal(ticket.Session, &session); err != nil || session.Expires.IsZero() || !session.Expires.After(time.Now()) {
		return ticket, session, errPersonCheckRefused
	}
	return ticket, session, nil
}

func checkPersonPasskey(app core.App, user *core.Record, given personCheckGiven, purpose string) error {
	rp, capability, err := configuredPasskeyRP()
	if err != nil {
		return errPersonCheckMissing
	}
	_, session, err := openPersonCheckTicket(app, user, given.PasskeyTicket, purpose)
	if err != nil {
		return err
	}
	if session.RelyingPartyID != capability.RPID {
		return errPersonCheckRefused
	}
	proof, err := json.Marshal(given.PasskeyCredential)
	if err != nil {
		return errPersonCheckRefused
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(proof)
	if err != nil {
		return errPersonCheckRefused
	}
	_, identity, err := accountPasskeysSnapshot(app, user)
	if err != nil {
		return err
	}
	if len(parsed.Response.UserHandle) > 0 && !bytes.Equal(parsed.Response.UserHandle, []byte(user.Id)) {
		return errPersonCheckRefused
	}
	credential, err := rp.ValidateLogin(identity, session, parsed)
	if err != nil || (credential.Authenticator.CloneWarning && !credential.Flags.BackupEligible) {
		return errPersonCheckRefused
	}
	encoded, err := json.Marshal(credential)
	if err != nil {
		return err
	}
	id := base64.RawURLEncoding.EncodeToString(credential.ID)
	result, err := app.DB().NewQuery(`UPDATE {{leafen_passkeys}} SET [[credential_json]] = {:json}, [[last_used_at]] = {:now}
		WHERE [[id]] = {:id} AND [[user_id]] = {:user}`).
		Bind(dbx.Params{"json": string(encoded), "now": time.Now().UTC().UnixMilli(), "id": id, "user": user.Id}).Execute()
	if err != nil {
		return err
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return refusedUnlessStorage(errPersonCheckRefused, err)
	}
	return nil
}
