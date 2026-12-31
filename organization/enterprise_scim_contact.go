package organization

import (
	"cmp"
	"slices"
	"strings"

	"github.com/elimity-com/scim"
	scimErrors "github.com/elimity-com/scim/errors"
	filter "github.com/scim2/filter-parser/v2"
)

// How a person is reached beside the address they log in with, as the
// directory sends it: their work and mobile phones, each a phoneNumbers entry
// by its type, and another address of theirs, the first of emails that isn't
// the primary (enterprise_scim_emails.go). A phone of another type — a fax, a
// home — is passed over. They are kept with the person of the connection and
// given back as sent; the messenger's profiles show them where a workspace
// turns them on.

type scimContact struct {
	WorkPhone   string `db:"work_phone"`
	MobilePhone string `db:"mobile_phone"`
	scimSentEmails
}

// phone is the number of a type, nil for one Leafen keeps nothing of.
func (contact *scimContact) phone(kind string) *string {
	switch strings.ToLower(kind) {
	case "work":
		return &contact.WorkPhone
	case "mobile":
		return &contact.MobilePhone
	}
	return nil
}

// putPhones takes the entries of phoneNumbers: whole, they are all of them,
// and one they leave out is empty. One with no type is the work's where none
// is called so.
func (contact *scimContact) putPhones(value interface{}, whole bool) error {
	entries, ok := value.([]interface{})
	if !ok && value != nil {
		return scimRefusal(scimErrors.ScimErrorInvalidValue, "phoneNumbers must be a list.")
	}
	sent, untyped := scimContact{}, ""
	for _, each := range entries {
		entry, ok := each.(map[string]interface{})
		if !ok {
			return scimRefusal(scimErrors.ScimErrorInvalidValue, "Each entry of phoneNumbers must be an object.")
		}
		kind, _ := entry["type"].(string)
		target := sent.phone(kind)
		if kind == "" {
			target = &untyped
		}
		if target == nil || *target != "" {
			continue
		}
		if err := putSCIMText(target, "phoneNumbers.value", entry["value"]); err != nil {
			return err
		}
	}
	sent.WorkPhone = cmp.Or(sent.WorkPhone, untyped)
	if whole || sent.WorkPhone != "" {
		contact.WorkPhone = sent.WorkPhone
	}
	if whole || sent.MobilePhone != "" {
		contact.MobilePhone = sent.MobilePhone
	}
	return nil
}

// patchPhones applies an operation on phoneNumbers: on all of them, or on the
// one a filter names by its type, as Microsoft Entra ID does
// (phoneNumbers[type eq "work"].value), or by its number.
func (contact *scimContact) patchPhones(operation scim.PatchOperation) error {
	remove := operation.Op == scim.PatchOperationRemove
	if operation.Path.ValueExpression == nil {
		switch {
		case operation.Path.SubAttributeName() != "" || operation.Path.AttributePath.SubAttribute != nil:
			return nil
		case remove:
			return contact.putPhones(nil, true)
		}
		return contact.putPhones(operation.Value, operation.Op == scim.PatchOperationReplace)
	}
	if number, named := scimFilterValue(operation.Path.ValueExpression, "value"); named && remove {
		for _, kept := range []*string{&contact.WorkPhone, &contact.MobilePhone} {
			if *kept != "" && *kept == number {
				*kept = ""
			}
		}
		return nil
	}
	named, _ := scimFilterValue(operation.Path.ValueExpression, "type")
	kind, _ := named.(string)
	target, part := contact.phone(kind), operation.Path.SubAttributeName()
	if target == nil || part != "" && !strings.EqualFold(part, "value") {
		return nil
	}
	if remove {
		*target = ""
		return nil
	}
	return putSCIMText(target, "phoneNumbers.value", scimEntryValue(operation.Value))
}

// into gives the phones back in a user's attributes.
func (contact scimContact) into(attributes scim.ResourceAttributes) {
	phones := []interface{}{}
	for _, kind := range []string{"work", "mobile"} {
		if number := *contact.phone(kind); number != "" {
			phones = append(phones, map[string]interface{}{"value": number, "type": kind})
		}
	}
	if len(phones) > 0 {
		attributes["phoneNumbers"] = phones
	}
}

// scimFilterValue is the value a filter within a path says an attribute has,
// alone or among others all asked for: type eq "work", type eq "work" and
// primary eq true.
func scimFilterValue(expression filter.Expression, attribute string) (value any, named bool) {
	switch each := expression.(type) {
	case *filter.AttributeExpression:
		if each.Operator == filter.EQ && strings.EqualFold(each.AttributePath.AttributeName, attribute) {
			return each.CompareValue, true
		}
	case *filter.LogicalExpression:
		if each.Operator == filter.AND {
			if value, named = scimFilterValue(each.Left, attribute); !named {
				value, named = scimFilterValue(each.Right, attribute)
			}
		}
	}
	return value, named
}

// scimEntryValue is what an operation sets an entry to: the value itself, or
// the entry whole, {"value": …}.
func scimEntryValue(value interface{}) interface{} {
	if entry, ok := value.(map[string]interface{}); ok {
		return entry["value"]
	}
	return value
}

// spreadUserPatch makes an operation of its own of each attribute an
// operation without a path names by a filter — a directory that sends all it
// changes in one sends phoneNumbers[type eq "work"].value among them.
func spreadUserPatch(operations []scim.PatchOperation) []scim.PatchOperation {
	spread := []scim.PatchOperation{}
	for _, operation := range operations {
		values, ok := operation.Value.(map[string]interface{})
		if operation.Path != nil || !ok {
			spread = append(spread, operation)
			continue
		}
		left, own := map[string]interface{}{}, []scim.PatchOperation{}
		for key, value := range values {
			path, err := filter.ParsePath([]byte(key))
			if err != nil || path.ValueExpression == nil {
				left[key] = value
				continue
			}
			own = append(own, scim.PatchOperation{Op: operation.Op, Path: &path, Value: value})
		}
		if len(left) > 0 || len(own) == 0 {
			operation.Value = left
			spread = append(spread, operation)
		}
		slices.SortFunc(own, func(a, b scim.PatchOperation) int { return cmp.Compare(a.Path.String(), b.Path.String()) })
		spread = append(spread, own...)
	}
	return spread
}
