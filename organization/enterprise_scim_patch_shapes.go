package organization

import (
	"slices"
	"strings"

	leafen "leafen.org/leafen/internal/app"

	"github.com/elimity-com/scim"
	scimErrors "github.com/elimity-com/scim/errors"
	"github.com/elimity-com/scim/schema"
	filter "github.com/scim2/filter-parser/v2"
)

// The shapes identity providers send a person's changes in beside the
// protocol's own examples. Microsoft Entra ID writes true and false as text
// ("False") unless its tenant URL asks otherwise — refused, the person it
// turned off stayed signed in —, names the address it keeps by its type
// (emails[type eq "work"].value), and sends in the same patch attributes
// Leafen keeps nothing of.

// takeSCIMTextValues has the protocol's checks read "True" and "False" sent
// as text, as the routes are made (registerEnterpriseSCIMRoutes).
func takeSCIMTextValues() { schema.SetAllowStringValues(true) }

// scimUserAttributeNotKept says whether a patch names an attribute of the
// user schema that Leafen keeps nothing of: a name's parts (the person is
// called by displayName), a phone, an address, a language.
func scimUserAttributeNotKept(name string) bool {
	name, _, _ = strings.Cut(name, ".")
	name, _, _ = strings.Cut(name, "[")
	return slices.ContainsFunc([]string{"name", "nickName", "profileUrl", "userType", "preferredLanguage", "locale", "timezone",
		"password", "phoneNumbers", "ims", "photos", "addresses", "groups", "entitlements", "roles", "x509Certificates"},
		func(each string) bool { return strings.EqualFold(each, name) })
}

// keptUserPatch is a user's patch without the attributes Leafen keeps
// nothing of.
func keptUserPatch(operations []scim.PatchOperation) []scim.PatchOperation {
	kept := []scim.PatchOperation{}
	for _, operation := range operations {
		if operation.Path != nil {
			if operation.Path.AttributePath.URIPrefix != nil || !scimUserAttributeNotKept(operation.Path.AttributePath.AttributeName) {
				kept = append(kept, operation)
			}
			continue
		}
		values, ok := operation.Value.(map[string]interface{})
		if !ok {
			kept = append(kept, operation)
			continue
		}
		left := map[string]interface{}{}
		for key, value := range values {
			if !scimUserAttributeNotKept(key) {
				left[key] = value
			}
		}
		if len(left) > 0 {
			operation.Value = left
			kept = append(kept, operation)
		}
	}
	return kept
}

// scimPrimaryEmailPath says whether a patch names the address a directory
// keeps for a person by its type or by being primary rather than by the
// address itself, to set it: emails[type eq "work"].value.
func scimPrimaryEmailPath(operation scim.PatchOperation, match *filter.AttributeExpression) bool {
	by := match.AttributePath.AttributeName
	return operation.Op != scim.PatchOperationRemove && match.Operator == filter.EQ &&
		(strings.EqualFold(by, "type") || strings.EqualFold(by, "primary")) &&
		strings.EqualFold(operation.Path.SubAttributeName(), "value")
}

// withPrimaryEmail is a person's addresses with the one given as primary: in
// the primary's place when they don't hold it yet, for a directory that keeps
// one address sends the new one over the old.
func withPrimaryEmail(addresses []leafen.AccountEmailAddress, value any) ([]leafen.AccountEmailAddress, error) {
	text, ok := value.(string)
	email, valid := leafen.NormalizeEmailIdentity(text)
	if !ok || !valid {
		return nil, scimRefusal(scimErrors.ScimErrorInvalidValue, "The value of an email must be an email address.")
	}
	held := slices.ContainsFunc(addresses, func(address leafen.AccountEmailAddress) bool { return strings.EqualFold(address.Email, email) })
	next := []leafen.AccountEmailAddress{}
	for _, address := range addresses {
		switch {
		case strings.EqualFold(address.Email, email):
			address.Primary = true
		case address.Primary && !held:
			continue
		default:
			address.Primary = false
		}
		next = append(next, address)
	}
	if !held {
		next = append([]leafen.AccountEmailAddress{{Email: email, Primary: true, Verified: true}}, next...)
	}
	return next, nil
}
