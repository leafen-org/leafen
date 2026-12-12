package app

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// A refused automation names every field at fault at once, as other native
// operations' refusals do (2026-12-09: a scheduled automation made by an agent
// was refused for its scope, then its time zone, then its start date, one
// call each). Each check says its field and why (databaseAutomationRefusedField);
// those of one request go out together, their fields in the answer's fields
// and their reasons one after another in its words.

// databaseAutomationRefusedField refuses an automation for one field.
func databaseAutomationRefusedField(name, format string, args ...any) error {
	return refuseFields(errDatabaseAutomationInvalid, apiErrorField{Name: name, Problem: fmt.Sprintf(format, args...)})
}

// joinedDatabaseAutomationRefusals are a request's refusals as one, each
// field once; nil for none. A refusal naming no field is named by the field
// its reason starts with ("trigger.conditions[0].operator is …").
func joinedDatabaseAutomationRefusals(refusals []error) error {
	switch len(refusals) {
	case 0:
		return nil
	case 1:
		return refusals[0]
	}
	// One that isn't a refusal of what was sent (a step this server doesn't
	// run) is answered alone, as its own.
	for _, refusal := range refusals {
		if !errors.Is(refusal, errDatabaseAutomationInvalid) {
			return refusal
		}
	}
	fields := []apiErrorField{}
	seen := map[string]bool{}
	for _, refusal := range refusals {
		own := refusalFields(refusal)
		if len(own) == 0 {
			reason := refusalReason(refusal)
			own = []apiErrorField{{Name: databaseAutomationReasonField(reason), Problem: reason}}
		}
		for _, field := range own {
			if !seen[field.Name+"\x00"+field.Problem] {
				seen[field.Name+"\x00"+field.Problem] = true
				fields = append(fields, field)
			}
		}
	}
	return refuseFields(errDatabaseAutomationInvalid, fields...)
}

// databaseAutomationReasonField is the field a reason starts with: its first
// word, as a request names a field (letters, digits, dots and brackets).
func databaseAutomationReasonField(reason string) string {
	word, _, _ := strings.Cut(reason, " ")
	word = strings.TrimSuffix(word, "'s")
	if word == "" || strings.IndexFunc(word, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(".[]_", r)
	}) >= 0 {
		return ""
	}
	return word
}
