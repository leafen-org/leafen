package organization

import (
	"fmt"
	"net/http"
	"strings"

	leafen "leafen.org/leafen/internal/app"

	"github.com/elimity-com/scim"
	scimErrors "github.com/elimity-com/scim/errors"
)

// A directory changes a person by a patch: operations on attributes, each
// with a path or an object of several. Each attribute is taken by what
// keeps it — addresses by splitEmailPatch (enterprise_scim_emails.go), the
// person's place in the company by profilePatch (enterprise_scim_profile.go)
// — and the rest, active, displayName and externalId, is read here; what
// changed is then kept as a replace's is (updatePerson, saveProfile). An
// attribute of the user schema Leafen keeps nothing of, such as a given name
// or a photo, is passed over, as a create and a replace pass it over
// (scimUserAttributeNotKept): refused, it took the rest of the patch with it,
// and the directory's other changes of that person never came.

func (handler *enterpriseSCIMUserHandler) Patch(
	_ *http.Request,
	id string,
	operations []scim.PatchOperation,
) (scim.Resource, error) {
	if len(operations) > leafen.SCIMMaxPatchOperations {
		return scim.Resource{}, scimRefusal(scimErrors.ScimErrorTooMany, fmt.Sprintf("A patch takes at most %d operations.", leafen.SCIMMaxPatchOperations))
	}
	person, err := handler.person(id)
	if err != nil {
		return scim.Resource{}, handler.storageError("user-patch-load", err)
	}
	user, err := handler.app.FindRecordById("users", person.UserID)
	if err != nil {
		return scim.Resource{}, handler.storageError("user-patch-account", err)
	}
	remaining, emailPlan, err := handler.splitEmailPatch(person, user, spreadUserPatch(operations))
	if err != nil {
		return scim.Resource{}, err
	}
	operations = remaining
	active := person.Active == 1
	name := user.GetString("name")
	externalID := person.ExternalID
	// What names a person's place in the company changes it, and the rest goes on below (enterprise_scim_profile.go).
	profile := person.scimProfile
	profile.keepEmails(person.scimSentEmails, emailPlan)
	operations, err = profilePatch(&profile, operations)
	if err != nil {
		return scim.Resource{}, err
	}
	operations = keptUserPatch(operations)
	for _, operation := range operations {
		if operation.Path == nil {
			values, ok := operation.Value.(map[string]interface{})
			if !ok || operation.Op == scim.PatchOperationRemove {
				return scim.Resource{}, scimRefusal(scimErrors.ScimErrorInvalidPath, "A patch without path adds or replaces an object of attributes.")
			}
			for key, value := range values {
				switch key {
				case "active":
					parsed, ok := value.(bool)
					if !ok {
						return scim.Resource{}, scimRefusal(scimErrors.ScimErrorInvalidValue, "active must be true or false.")
					}
					active = parsed
				case "displayName":
					parsed, ok := value.(string)
					if !ok {
						return scim.Resource{}, scimRefusal(scimErrors.ScimErrorInvalidValue, "displayName must be a string.")
					}
					name = strings.TrimSpace(parsed)
				case "externalId":
					parsed, ok := value.(string)
					if !ok {
						return scim.Resource{}, scimRefusal(scimErrors.ScimErrorInvalidValue, "externalId must be a string.")
					}
					externalID = strings.TrimSpace(parsed)
				case "userName":
					parsed, ok := value.(string)
					if !ok || !person.calledBy(parsed, user) {
						return scim.Resource{}, scimRefusal(scimErrors.ScimErrorMutability, scimUserNameStays)
					}
				default:
					return scim.Resource{}, scimRefusal(scimErrors.ScimErrorMutability, "A user's patch changes active, displayName, externalId or emails.")
				}
			}
			continue
		}
		switch operation.Path.AttributePath.AttributeName {
		case "active":
			if operation.Op == scim.PatchOperationRemove {
				active = true
				continue
			}
			value, ok := operation.Value.(bool)
			if !ok {
				return scim.Resource{}, scimRefusal(scimErrors.ScimErrorInvalidValue, "active must be true or false.")
			}
			active = value
		case "displayName":
			if operation.Op == scim.PatchOperationRemove {
				name = ""
				continue
			}
			value, ok := operation.Value.(string)
			if !ok {
				return scim.Resource{}, scimRefusal(scimErrors.ScimErrorInvalidValue, "displayName must be a string.")
			}
			name = strings.TrimSpace(value)
		case "externalId":
			if operation.Op == scim.PatchOperationRemove {
				externalID = ""
				continue
			}
			value, ok := operation.Value.(string)
			if !ok {
				return scim.Resource{}, scimRefusal(scimErrors.ScimErrorInvalidValue, "externalId must be a string.")
			}
			externalID = strings.TrimSpace(value)
		case "userName":
			if value, ok := operation.Value.(string); !ok || !person.calledBy(value, user) {
				return scim.Resource{}, scimRefusal(scimErrors.ScimErrorMutability, scimUserNameStays)
			}
		default:
			return scim.Resource{}, scimRefusal(scimErrors.ScimErrorMutability, "A user's patch changes active, displayName, externalId or emails.")
		}
	}
	changed, err := handler.updatePerson(&person, user, active, name, externalID, emailPlan)
	if err != nil {
		return scim.Resource{}, err
	}
	if placed, err := handler.saveProfile(&person, profile); err != nil {
		return scim.Resource{}, err
	} else if placed {
		changed = true
	}
	if !changed {
		return scim.Resource{}, nil
	}
	return handler.resource(person.ID)
}
