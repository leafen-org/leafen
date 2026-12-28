package organization

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/elimity-com/scim"
	scimErrors "github.com/elimity-com/scim/errors"
)

// errSCIMAddressHeldUnproven: the address a directory sends is held by an
// account that never proved it, which only its person may join to the
// directory.
var errSCIMAddressHeldUnproven = errors.New("the directory's address is held unproven")

// findOrCreateSCIMUser finds the account of an address, or makes it with a
// password no one knows — the one hashed before the transaction when given
// (password_outside_transaction.go).
func findOrCreateSCIMUser(app core.App, email string, name string, unknown *leafen.PreparedPassword) (*core.Record, error) {
	user, err := leafen.FindAccountByEmail(app, email)
	if err == nil {
		// The connection proves the address it provisions: a sign-up that
		// never confirmed it becomes its owner's under the name the directory
		// gives (account_email_proof.go). One holding it unproven may be
		// another person's or the address's owner's own, and only its person
		// can say which: the directory waits for them rather than taking the
		// address, which would leave them a login with no address. Their
		// first sign-in through the connection's SSO asks them to log in to
		// that account, which joins the proof to it, or to make a new one;
		// the directory's next send finds the account it chose.
		if err = leafen.ClaimUnprovenAddress(app, user, email, name); errors.Is(err, leafen.ErrAddressHeldUnproven) {
			return nil, errSCIMAddressHeldUnproven
		}
		if err != nil {
			return nil, err
		}
		return user, nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	collection, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return nil, err
	}
	if unknown == nil {
		password, err := leafen.UnknownPassword(app, "lsp_")
		if err != nil {
			return nil, err
		}
		unknown = &password
	}
	user = core.NewRecord(collection)
	user.SetEmail(email)
	leafen.SetPreparedPassword(*unknown, user)
	user.SetVerified(true)
	user.Set("name", leafen.ProvenAccountName(name, email))
	if err := app.Save(user); err != nil {
		return nil, err
	}
	// Its person proves who they are by the company's login, not by a
	// password no one gave them (internal/app/company_made_accounts.go).
	if err := leafen.MarkAccountCompanyMade(app, user.Id); err != nil {
		return nil, err
	}
	if err := leafen.KeepAccountOfCompanyLogin(app, user.Id); err != nil {
		return nil, err
	}
	if err := leafen.AdmitVerifiedEmailInvitations(app, user); err != nil {
		return nil, err
	}
	return user, nil
}

// scimUnknownPassword hashes, before the transaction, the password no one
// knows of an address that has no account yet; nil when it has one.
func scimUnknownPassword(app core.App, email string) *leafen.PreparedPassword {
	if _, err := leafen.FindAccountByEmail(app, email); !errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	password, err := leafen.UnknownPassword(app, "lsp_")
	if err != nil {
		return nil
	}
	return &password
}

// scimDisplayName is the name a user's attributes give, in the order SCIM's
// core schema describes them for display: displayName, else name.formatted,
// else name.givenName with name.familyName; "" for none, where the account
// takes the name any proof of its address gives (leafen.ProvenAccountName).
func scimDisplayName(attributes scim.ResourceAttributes) string {
	if name, ok := scimStringAttribute(attributes, "displayName"); ok {
		return name
	}
	parts, _ := attributes["name"].(map[string]interface{})
	if formatted, ok := scimStringAttribute(parts, "formatted"); ok {
		return formatted
	}
	given, _ := scimStringAttribute(parts, "givenName")
	family, _ := scimStringAttribute(parts, "familyName")
	return strings.TrimSpace(given + " " + family)
}

func scimStringAttribute(attributes scim.ResourceAttributes, key string) (string, bool) {
	value, ok := attributes[key].(string)
	return strings.TrimSpace(value), ok && strings.TrimSpace(value) != ""
}

func scimBoolAttribute(attributes scim.ResourceAttributes, key string, fallback bool) bool {
	value, ok := attributes[key].(bool)
	if !ok {
		return fallback
	}
	return value
}

func scimMembershipStatus(active bool) string {
	if active {
		return leafen.OrganizationMemberStatusActive
	}
	return leafen.OrganizationMemberStatusDeactivated
}

func newSCIMRecordID(prefix string) (string, error) {
	random := make([]byte, 8)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	return prefix + hex.EncodeToString(random)[:15-len(prefix)], nil
}

func normalizeSCIMStorageError(app core.App, reference string, stage string, err error) error {
	var scimError scimErrors.ScimError
	if errors.As(err, &scimError) {
		return scimError
	}
	app.Logger().Error(
		"leafen SCIM storage failed", "diagnosticReference", reference,
		"code", leafen.ErrorCodeSCIMRequestFailed, "operation", "scim.resource",
		"stage", leafen.SafeDiagnosticToken(stage), "causeClass", fmt.Sprintf("%T", err),
		"sourcePosition", leafen.DiagnosticSourcePosition(1),
	)
	return scimErrors.ScimErrorInternal
}
