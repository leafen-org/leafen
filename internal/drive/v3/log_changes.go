package v3

import "strings"

// What a change the activity records, and a permission given, changed or
// taken away, are as the drive's log tells them (log.go): its events by the
// Reports API's names, with the values before and after.

// changesLogged are the log's events of an action the activity records; a
// permission's is written with the permission itself (sharingLogged).
func changesLogged(person member, item *file, action string, detail map[string]any) []happening {
	one := func(event string, more map[string]any) []happening {
		return []happening{happened(person, item, event, more)}
	}
	word := func(of map[string]any, key string) string {
		text, _ := of[key].(string)
		return text
	}
	switch action {
	case "create":
		if copied, _ := detail["copy"].(map[string]any); copied != nil {
			original, _ := copied["originalObject"].(map[string]any)
			return one("copy", map[string]any{"old_value": titleOf(original)})
		}
		if _, uploaded := detail["upload"]; uploaded {
			return one("upload", nil)
		}
		return one("create", nil)
	case "edit":
		return one(eventEdit, nil)
	case "rename":
		return one("rename", map[string]any{"old_value": word(detail, "oldTitle"), "new_value": word(detail, "newTitle")})
	case "move":
		return one("move", movedBetween(detail))
	case "delete":
		if word(detail, "type") == "TRASH" {
			return one("trash", nil)
		}
		return one("delete", nil)
	case "restore":
		return one("untrash", nil)
	case "appliedLabelChange":
		var events []happening
		changes, _ := detail["changes"].([]any)
		for _, each := range changes {
			change, _ := each.(map[string]any)
			types, _ := change["types"].([]string)
			for _, kind := range types {
				events = append(events, happened(person, item, strings.ToLower(kind), map[string]any{"label_title": word(change, "title"), "rule_name": word(change, "rule")}))
			}
		}
		return events
	case "leafenLock":
		if locked, _ := detail["locked"].(bool); locked {
			return one("add_lock", nil)
		}
		return one("remove_lock", nil)
	case "leafenApproval":
		return one("approval_"+strings.ToLower(word(detail, "event")), nil)
	case "comment":
		post, _ := detail["post"].(map[string]any)
		return one("comment_"+strings.ToLower(word(post, "subtype")), nil)
	}
	return nil
}

// titleOf is the title of an item a detail names (driveItemRef).
func titleOf(ref map[string]any) string {
	item, _ := ref["driveItem"].(map[string]any)
	title, _ := item["title"].(string)
	return title
}

// movedBetween names the folders a move took an item from and to.
func movedBetween(detail map[string]any) map[string]any {
	first := func(key string) string {
		refs, _ := detail[key].([]any)
		if len(refs) == 0 {
			return ""
		}
		ref, _ := refs[0].(map[string]any)
		return titleOf(ref)
	}
	return map[string]any{"old_value": first("removedParents"), "new_value": first("addedParents")}
}

// sharingLogged is a permission given, changed or taken away as the log tells
// it: whose access it is, or how wide the item is open, with the role before
// and after.
func sharingLogged(person member, item *file, added, removed *permission) happening {
	event, target, before, after := "change_user_access", "", "", ""
	for at, perm := range []*permission{removed, added} {
		if perm == nil {
			continue
		}
		switch perm.kind {
		case "anyone":
			event, target = "change_document_visibility", "anyone"
		case "domain":
			if event, target = "change_document_visibility", perm.name; target == "" {
				target = perm.domain
			}
		default:
			if target = perm.email; target == "" {
				target = perm.name
			}
		}
		if at == 0 {
			before = perm.role
		} else {
			after = perm.role
		}
	}
	return happened(person, item, event, map[string]any{"target_user": target, "old_value": before, "new_value": after})
}
