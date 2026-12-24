package app

import "strings"

// A person's ID doesn't always stand alone in what names them. A view
// grouped by people keeps its groups by a key, `person:<ID>`, one grouped by
// a relation `page:<ID>`, and a formula writes the ID among its words. A
// moved workspace's people are the ones here in those too
// (workspace_import_archive_named.go, and its pages' history,
// workspace_move_history_people.go): left as they came, a board lost the
// order and the hiding of its people's columns, and a formula that asked for
// someone found no one.

// workspaceGroupKeyPrefixes begin the key of a view's group that names a
// person or a page by its ID (viewGroupAddKind.ts).
var workspaceGroupKeyPrefixes = []string{"person:", "page:"}

// workspaceGroupKeyNamed is a group key's prefix and the ID it names, and
// false for a value that is no such key.
func workspaceGroupKeyNamed(value string) (string, string, bool) {
	for _, prefix := range workspaceGroupKeyPrefixes {
		if id, found := strings.CutPrefix(value, prefix); found {
			return prefix, id, true
		}
	}
	return "", "", false
}

// workspaceFormulaFields hold a formula as it is written: a property's, a
// step's value or recipients, and a message's.
var workspaceFormulaFields = map[string]bool{
	"formula": true, "expression": true, "messageFormula": true, "automation": true,
}

// peopleNamedWithin is text with each account's or invitee's ID in it that
// here knows made the one here, and whether there was any. An ID stands by
// itself there, no letter or digit against it; one that follows a stand-in's
// prefix is already someone kept by name.
func peopleNamedWithin(text string, here func(id string) (string, bool, error)) (string, bool, error) {
	named := strings.Builder{}
	written := 0
	for start := 0; start < len(text); {
		if !accountIDLetter(text[start]) {
			start++
			continue
		}
		end := start + 1
		for end < len(text) && accountIDLetter(text[end]) {
			end++
		}
		whole := end-start == workspaceMoveAccountIDLength
		if invitee := start + workspaceMoveInviteeIDLength; end-start == 8 && invitee <= len(text) &&
			(invitee == len(text) || !accountIDLetter(text[invitee])) && peopleValueInviteeIDShape(text[start:invitee]) {
			end, whole = invitee, true
		}
		if whole && !strings.HasSuffix(text[:start], workspaceImportPersonPrefix) {
			next, known, err := here(text[start:end])
			if err != nil {
				return "", false, err
			}
			if known && next != text[start:end] {
				named.WriteString(text[written:start])
				named.WriteString(next)
				written = end
			}
		}
		start = end
	}
	if written == 0 {
		return text, false, nil
	}
	named.WriteString(text[written:])
	return named.String(), true, nil
}

func accountIDLetter(letter byte) bool {
	return letter >= 'a' && letter <= 'z' || letter >= '0' && letter <= '9' || letter >= 'A' && letter <= 'Z'
}
