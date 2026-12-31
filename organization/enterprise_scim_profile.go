package organization

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"github.com/elimity-com/scim"
	scimErrors "github.com/elimity-com/scim/errors"
)

// A person's place in the company as the directory sends it: the core
// User's title and userType and RFC 7643's enterprise extension (4.3) — employee number,
// cost center, organization, division, department and manager, the manager
// by the SCIM id of their own user here. Each is kept with the person of the
// connection (leafen_sso_people) and given back as the directory sent it;
// the company's org chart and the drive's directory read them. How a
// create, a replace and a patch read them, and how they are kept, is here,
// with how the person is reached (enterprise_scim_contact.go); the person
// beside them is enterprise_scim_users.go's.

const scimEnterpriseUserSchema = "urn:ietf:params:scim:schemas:extension:enterprise:2.0:User"

// scimProfileMostRunes bounds each attribute.
const scimProfileMostRunes = 256

// scimProfile is a person's place in the company.
type scimProfile struct {
	Title          string `db:"title"`
	Department     string `db:"department"`
	Division       string `db:"division"`
	Organization   string `db:"organization"`
	CostCenter     string `db:"cost_center"`
	EmployeeNumber string `db:"employee_number"`
	ManagerID      string `db:"manager_id"`
	// UserType is what kind of employee they are.
	UserType string `db:"user_type"`
	scimContact
}

// field is the attribute an extension's name names, nil for none.
func (profile *scimProfile) field(name string) *string {
	switch name {
	case "employeeNumber":
		return &profile.EmployeeNumber
	case "costCenter":
		return &profile.CostCenter
	case "organization":
		return &profile.Organization
	case "division":
		return &profile.Division
	case "department":
		return &profile.Department
	case "manager":
		return &profile.ManagerID
	}
	return nil
}

// put sets one attribute from a value the directory sent: a string, or for
// the manager a string or {"value": id}; nil clears it.
func (profile *scimProfile) put(target *string, name string, value interface{}) error {
	if value == nil {
		*target = ""
		return nil
	}
	if object, ok := value.(map[string]interface{}); ok && name == "manager" {
		value = object["value"]
		if value == nil {
			*target = ""
			return nil
		}
	}
	return putSCIMText(target, name, value)
}

// putSCIMText sets what is kept of an attribute that is text; nil clears it.
func putSCIMText(target *string, name string, value interface{}) error {
	if value == nil {
		*target = ""
		return nil
	}
	text, ok := value.(string)
	if !ok {
		return scimRefusal(scimErrors.ScimErrorInvalidValue, name+" must be a string.")
	}
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) > scimProfileMostRunes {
		return scimRefusal(scimErrors.ScimErrorInvalidValue, fmt.Sprintf("%s is longer than %d characters.", name, scimProfileMostRunes))
	}
	*target = text
	return nil
}

// readSCIMProfile reads a person's place from a whole user's attributes, as
// a create or a replace sends them: what they leave out is empty.
func readSCIMProfile(attributes scim.ResourceAttributes) (scimProfile, error) {
	profile := scimProfile{}
	if value, present := attributes["title"]; present {
		if err := profile.put(&profile.Title, "title", value); err != nil {
			return profile, err
		}
	}
	if err := putSCIMText(&profile.UserType, "userType", attributes["userType"]); err != nil {
		return profile, err
	}
	if err := profile.putPhones(attributes["phoneNumbers"], true); err != nil {
		return profile, err
	}
	if extension, present := attributes[scimEnterpriseUserSchema]; present && extension != nil {
		values, ok := extension.(map[string]interface{})
		if !ok {
			return profile, scimRefusal(scimErrors.ScimErrorInvalidValue, scimEnterpriseUserSchema+" must be an object.")
		}
		for name, value := range values {
			if target := profile.field(name); target != nil {
				if err := profile.put(target, name, value); err != nil {
					return profile, err
				}
			}
		}
	}
	return profile, nil
}

// patch applies one operation of a patch to a person's place, false when
// the operation names nothing of it.
func (profile *scimProfile) patch(operation scim.PatchOperation) (bool, error) {
	remove := operation.Op == scim.PatchOperationRemove
	if operation.Path == nil {
		values, ok := operation.Value.(map[string]interface{})
		if !ok || remove {
			return false, nil
		}
		handled := false
		for key, value := range values {
			if ok, err := profile.patchNamed(key, value, false); err != nil {
				return false, err
			} else if ok {
				handled = true
			}
		}
		return handled, nil
	}
	path := operation.Path.AttributePath
	name := path.AttributeName
	if strings.EqualFold(name, "phoneNumbers") {
		return true, profile.patchPhones(operation)
	}
	if path.URIPrefix != nil {
		if *path.URIPrefix != scimEnterpriseUserSchema {
			return false, nil
		}
		name = scimEnterpriseUserSchema + ":" + name
	}
	if path.SubAttribute != nil && *path.SubAttribute != "value" {
		return false, nil
	}
	return profile.patchNamed(name, operation.Value, remove)
}

// patchNamed sets the attribute a patch names: "title", "userType", the
// extension's object, or one of its attributes by its full name.
func (profile *scimProfile) patchNamed(name string, value interface{}, remove bool) (bool, error) {
	if remove {
		value = nil
	}
	switch {
	case name == "title":
		return true, profile.put(&profile.Title, "title", value)
	case strings.EqualFold(name, "userType"):
		return true, putSCIMText(&profile.UserType, "userType", value)
	case name == scimEnterpriseUserSchema:
		if value == nil {
			*profile = scimProfile{Title: profile.Title, UserType: profile.UserType, scimContact: profile.scimContact}
			return true, nil
		}
		values, ok := value.(map[string]interface{})
		if !ok {
			return false, scimRefusal(scimErrors.ScimErrorInvalidValue, scimEnterpriseUserSchema+" must be an object.")
		}
		for key, each := range values {
			if target := profile.field(key); target != nil {
				if err := profile.put(target, key, each); err != nil {
					return false, err
				}
			}
		}
		return true, nil
	case strings.HasPrefix(name, scimEnterpriseUserSchema+":"):
		key := strings.TrimPrefix(name, scimEnterpriseUserSchema+":")
		key, _, _ = strings.Cut(key, ".")
		target := profile.field(key)
		if target == nil {
			return false, nil
		}
		return true, profile.put(target, key, value)
	}
	return false, nil
}

// into gives a person's place back in a user's attributes, as sent.
func (profile scimProfile) into(attributes scim.ResourceAttributes) {
	if profile.Title != "" {
		attributes["title"] = profile.Title
	}
	if profile.UserType != "" {
		attributes["userType"] = profile.UserType
	}
	profile.scimContact.into(attributes)
	extension := map[string]interface{}{}
	for name, value := range map[string]string{"employeeNumber": profile.EmployeeNumber, "costCenter": profile.CostCenter,
		"organization": profile.Organization, "division": profile.Division, "department": profile.Department} {
		if value != "" {
			extension[name] = value
		}
	}
	if profile.ManagerID != "" {
		extension["manager"] = map[string]interface{}{"value": profile.ManagerID}
	}
	if len(extension) > 0 {
		attributes[scimEnterpriseUserSchema] = extension
	}
}

// columns are a person's place as the person's row keeps it.
func (profile scimProfile) columns() map[string]any {
	return map[string]any{"title": profile.Title, "department": profile.Department, "division": profile.Division,
		"organization": profile.Organization, "cost_center": profile.CostCenter, "employee_number": profile.EmployeeNumber,
		"manager_id": profile.ManagerID, "user_type": profile.UserType, "work_phone": profile.WorkPhone, "mobile_phone": profile.MobilePhone,
		"email_type": profile.EmailType, "alternate_email": profile.AlternateEmail, "alternate_email_type": profile.AlternateEmailType}
}

// profilePatch applies the operations of a patch that name a person's place
// in the company and answers the others; an operation without a path keeps
// its other attributes for them.
func profilePatch(profile *scimProfile, operations []scim.PatchOperation) ([]scim.PatchOperation, error) {
	rest := []scim.PatchOperation{}
	for _, operation := range operations {
		if operation.Path == nil {
			values, ok := operation.Value.(map[string]interface{})
			if !ok || operation.Op == scim.PatchOperationRemove {
				rest = append(rest, operation)
				continue
			}
			left := map[string]interface{}{}
			for key, value := range values {
				handled, err := profile.patchNamed(key, value, false)
				if strings.EqualFold(key, "phoneNumbers") {
					handled, err = true, profile.putPhones(value, operation.Op == scim.PatchOperationReplace)
				}
				if err != nil {
					return nil, err
				}
				if !handled {
					left[key] = value
				}
			}
			if len(left) > 0 {
				operation.Value = left
				rest = append(rest, operation)
			}
			continue
		}
		handled, err := profile.patch(operation)
		if err != nil {
			return nil, err
		}
		if !handled {
			rest = append(rest, operation)
		}
	}
	return rest, nil
}

// saveProfile keeps a person's place in the company when it changed, true
// when it did.
func (handler *enterpriseSCIMUserHandler) saveProfile(person *storedSSOPerson, profile scimProfile) (bool, error) {
	if profile == person.scimProfile {
		return false, nil
	}
	row := dbx.Params{"updated_at": time.Now().UTC().UnixMilli()}
	for column, value := range profile.columns() {
		row[column] = value
	}
	if _, err := handler.app.DB().Update(leafen.SSOPeopleTable, row, dbx.HashExp{"id": person.ID}).Execute(); err != nil {
		return false, handler.storageError("user-profile", err)
	}
	person.scimProfile = profile
	return true, nil
}

// wrapSCIMManagerPatch gives a patch that sets a user's manager by a bare id
// — as Microsoft Entra ID sends it, though the extension's schema makes the
// manager an object — the object the schema reads, {"value": id}, before the
// protocol's checks read the patch. Any other request goes on as it came.
func wrapSCIMManagerPatch(request *http.Request) error {
	if request.Method != http.MethodPatch || request.Body == nil {
		return nil
	}
	body, err := io.ReadAll(request.Body)
	if err != nil {
		return err
	}
	request.Body = io.NopCloser(bytes.NewReader(body))
	patch := map[string]any{}
	if json.Unmarshal(body, &patch) != nil {
		return nil
	}
	operations, ok := patch["Operations"].([]any)
	if !ok {
		return nil
	}
	changed := false
	for _, each := range operations {
		operation, ok := each.(map[string]any)
		if !ok {
			continue
		}
		path, _ := operation["path"].(string)
		if id, bare := operation["value"].(string); bare && strings.EqualFold(path, scimEnterpriseUserSchema+":manager") {
			operation["value"] = map[string]any{"value": id}
			changed = true
		}
	}
	if !changed {
		return nil
	}
	rewritten, err := json.Marshal(patch)
	if err != nil {
		return err
	}
	request.Body = io.NopCloser(bytes.NewReader(rewritten))
	request.ContentLength = int64(len(rewritten))
	return nil
}
