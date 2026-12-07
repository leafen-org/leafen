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

// findOrCreateSCIMUser finds the account of an address, or makes it with a
// password no one knows — the one hashed before the transaction when given
// (password_outside_transaction.go).
func findOrCreateSCIMUser(app core.App, email string, name string, unknown *leafen.PreparedPassword) (*core.Record, error) {
	user, err := leafen.FindAccountByEmail(app, email)
	if err == nil {
		// The organization proves the address it provisions: a sign-up that
		// never confirmed it becomes its owner's under the name the directory
		// gives (account_email_proof.go); one holding it unproven, with no
		// one here to choose, keeps itself and only loses the address to the
		// account made for it below.
		err = leafen.ClaimUnprovenAddress(app, user, email, name)
		if !errors.Is(err, leafen.ErrAddressHeldUnproven) {
			if err != nil {
				return nil, err
			}
			return user, nil
		}
		if err := leafen.ReleaseUnprovenAddress(app, user.Id, email); err != nil {
			return nil, err
		}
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
