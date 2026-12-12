package app

import (
	"io"
	"net/http"
	"strings"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// decodeNotionCreditAccessBody reads a credit access request's body into
// target: what it refuses, gathered for the request's own checks, so one
// refusal names every field that is wrong (notion_admin_api_body.go).
func decodeNotionCreditAccessBody(event *core.RequestEvent, target any) (*notionAdminBody, error) {
	event.Request.Body = http.MaxBytesReader(event.Response, event.Request.Body, notionCreditAccessMaxBodyBytes)
	raw, err := io.ReadAll(event.Request.Body)
	if err != nil {
		return nil, notionAdminInvalid(errNotionCreditAccessInvalid, notionAdminValidationReason(err))
	}
	return readNotionAdminBody(raw, target, errNotionCreditAccessInvalid, true)
}

// normalizeNotionCreditAccessPolicy reads a policy's name and limit, each
// when given, refusing what is wrong through body.
func normalizeNotionCreditAccessPolicy(body *notionAdminBody, rawName *string, rawLimit *notionCreditAccessLimitBody) (*string, *notionCreditAccessLimit) {
	if rawName != nil {
		if runes := utf8.RuneCountInString(*rawName); runes < 1 || runes > notionCreditAccessMaxNameRunes {
			body.Refuse("body.name should be 1 to 128 characters.")
		}
	}
	if rawLimit == nil {
		return rawName, nil
	}
	limit := notionCreditAccessLimit{}
	if rawLimit.Kind != nil {
		limit.Kind = *rawLimit.Kind
	}
	switch limit.Kind {
	case notionCreditAccessNoAccess, notionCreditAccessUnlimited:
		if rawLimit.Credits != nil {
			body.Refuse("body.limit.credits goes only with kind limited.")
		}
	case notionCreditAccessLimited:
		if rawLimit.Credits == nil || *rawLimit.Credits < 1 || *rawLimit.Credits > notionCreditAccessMaxCredits {
			body.Refuse("body.limit.credits should be a whole number from 1 to 100000000.")
			break
		}
		credits := *rawLimit.Credits
		limit.Credits = &credits
	default:
		body.Refuse("body.limit.kind should be `no_access`, `limited`, or `unlimited`.")
	}
	return rawName, &limit
}

// normalizeNotionCreditAccessSelector reads an assignment's selector, its
// user and group as internal IDs, refusing what is wrong through body;
// whether they are in the workspace is checked with the write.
func normalizeNotionCreditAccessSelector(body *notionAdminBody, raw *notionCreditAccessSelectorBody) notionCreditAccessSelector {
	if body.WrongKey("selector") {
		return notionCreditAccessSelector{}
	}
	if raw == nil || raw.Type == nil {
		body.Refuse("body.selector.type is needed.")
		return notionCreditAccessSelector{}
	}
	selector := notionCreditAccessSelector{Type: *raw.Type}
	// Each type takes exactly its own fields.
	user, group, scim := raw.UserID != nil, raw.GroupID != nil, raw.Attribute != nil || raw.Value != nil
	switch selector.Type {
	case notionCreditAccessSelectorAll:
		if user || group || scim {
			body.Refuse("A selector of type all_space_members takes no other field.")
		}
	case notionCreditAccessSelectorUser:
		if !user || group || scim {
			body.Refuse("A selector of type user takes user_id only.")
		} else if userID, err := resolveNotionCompatibleUserID(strings.TrimSpace(*raw.UserID)); err != nil {
			body.Refuse("body.selector.user_id isn't a user ID.")
		} else {
			selector.UserID = userID
		}
	case notionCreditAccessSelectorGroup:
		if !group || user || scim {
			body.Refuse("A selector of type space_permission_group takes group_id only.")
		} else if groupID, err := resolveNotionCompatibleGroupID(strings.TrimSpace(*raw.GroupID)); err != nil {
			body.Refuse("body.selector.group_id isn't a group ID.")
		} else {
			selector.GroupID = groupID
		}
	case notionCreditAccessSelectorSCIM:
		if raw.Attribute == nil || raw.Value == nil || user || group {
			body.Refuse("A selector of type scim_attribute takes attribute and value only.")
			break
		}
		if !notionCreditAccessSCIMAttributes[*raw.Attribute] {
			body.Refuse("body.selector.attribute should be `cost_center`, `department`, `division`, or `user_type`.")
		}
		if runes := utf8.RuneCountInString(*raw.Value); runes < 1 || runes > notionCreditAccessMaxScimValueRunes {
			body.Refuse("body.selector.value should be 1 to 1024 characters.")
		}
		selector.Attribute, selector.Value = *raw.Attribute, *raw.Value
	default:
		body.Refuse("body.selector.type should be `all_space_members`, `user`, `space_permission_group`, or `scim_attribute`.")
	}
	return selector
}
