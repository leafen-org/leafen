package organization

import (
	"slices"
	"strings"

	"github.com/elimity-com/scim"
	"github.com/elimity-com/scim/schema"
)

// The shapes identity providers send a person's changes in beside the
// protocol's own examples. Microsoft Entra ID writes true and false as text
// ("False") unless its tenant URL asks otherwise — refused, the person it
// turned off stayed signed in —, names an address or a phone by its type
// (emails[type eq "work"].value; enterprise_scim_emails_sent.go and
// enterprise_scim_contact.go), and sends in the same patch attributes Leafen
// keeps nothing of.

// takeSCIMTextValues has the protocol's checks read "True" and "False" sent
// as text, as the routes are made (registerEnterpriseSCIMRoutes).
func takeSCIMTextValues() { schema.SetAllowStringValues(true) }

// scimUserAttributeNotKept says whether a patch names an attribute of the
// user schema that Leafen keeps nothing of: a name's parts (the person is
// called by displayName), a photo, where they live, a language.
func scimUserAttributeNotKept(name string) bool {
	name, _, _ = strings.Cut(name, ".")
	name, _, _ = strings.Cut(name, "[")
	return slices.ContainsFunc([]string{"name", "nickName", "profileUrl", "preferredLanguage", "locale", "timezone",
		"password", "ims", "photos", "addresses", "groups", "entitlements", "roles", "x509Certificates"},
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
