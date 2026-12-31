package app

import (
	"context"
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// notion-update-page writes a database page's values over what its caller
// read: expected holds the values it read, as notion-fetch and a query give
// them, and the write is made only while the page still holds each of them;
// idempotency_key makes the same call sent again after a lost answer the one
// change it was, and refuses another call given it (mcp_tool_idempotency.go).
// The API's own write of a row has both (databaseRowValuesAsRead, its
// mutationId), but a token held to chosen pages reaches no API, and this is
// the only write of a row it has: a shop's till given the one table it needs
// couldn't take one from the stock without the chance of another till's sale
// between its read and its write (2026-12-30).

// mcpRowWriteKeyed are the arguments of a row's write that hold it to what
// was read.
type mcpRowWriteKeyed struct {
	Expected       map[string]any
	IdempotencyKey string
}

func (keyed mcpRowWriteKeyed) given() bool {
	return len(keyed.Expected) > 0 || keyed.IdempotencyKey != ""
}

// refusal is why they can't go with the rest of the call, or nil.
func (keyed mcpRowWriteKeyed) refusal(command string, properties map[string]any) error {
	switch {
	case !keyed.given():
		return nil
	case strings.TrimSpace(command) != "update_properties" || len(properties) == 0:
		return mcpInvalid("expected and idempotency_key go with update_properties and its properties")
	case utf8.RuneCountInString(keyed.IdempotencyKey) > mcpIdempotencyKeyRunes:
		return mcpInvalid("idempotency_key is text of at most %d characters", mcpIdempotencyKeyRunes)
	}
	return nil
}

// errMCPExpectedNotARow refuses them for a page that has no such values.
var errMCPExpectedNotARow = mcpInvalid("expected and idempotency_key go with a database page's properties, and this page isn't in a database")

// mcpKeyedRowWriteTool is the tool whose write of a database page's
// properties takes a key.
const mcpKeyedRowWriteTool = "notion-update-page"

// mcpRowWriteChange is the change a row's write is made as: a new one of its
// own, or, given a key, the one its connection's key names, known again by
// what the call says. Its receipt is kept with the change, so another call
// given the key changes nothing even while the first is being answered.
func mcpRowWriteChange(ctx context.Context) (mutationID, asked string) {
	if call, keyed := ctx.Value(mcpIdempotencyContextKey{}).(mcpIdempotentCall); keyed && call.tool == mcpKeyedRowWriteTool {
		return "mcp-row-update:" + call.key, call.said
	}
	return "mcp-row-update:" + newDiagnosticReference(), ""
}

// mcpRowWriteKeyTaken refuses a write whose key another was given, which
// changed page: a till whose answer was lost, deciding again from the stock
// it had already taken from, took a second one with the same key.
func mcpRowWriteKeyTaken(page string) error {
	return mcpInvalid("this idempotency_key was given to another "+mcpKeyedRowWriteTool+" call, which said something else and was made: "+
		"it changed %s. Nothing was changed now. For that call's answer, send it as it was; to make this change too, give it a key of its own.", page)
}

// mcpRowValueChanged is a write refused as a value it was made over is
// another now, which it says: the caller decides again from that one.
type mcpRowValueChanged struct{ said string }

func (changed mcpRowValueChanged) Error() string { return changed.said }
func (changed mcpRowValueChanged) Unwrap() error { return errDatabaseRowPageValueChanged }

// mcpRowStillAsRead refuses a write of a row that no longer holds a value it
// was read with, by the column notion-fetch and a query name.
func mcpRowStillAsRead(app core.App, authority mcpAuthority, current notionDatabaseRowPageAuthorization, expected map[string]any) error {
	if len(expected) == 0 {
		return nil
	}
	schema, err := notionRowPropertiesWritten(app, current)
	if err != nil {
		return err
	}
	// As its caller may read it: a value closed to them reads as none.
	queried := map[string]any{}
	now, err := mcpDatabasePageReadProperties(app, authority, current.Authority, queried)
	if err != nil {
		return err
	}
	columns := map[string]string{}
	for _, property := range schema {
		if !mcpDatabasePropertyShown(property.Type) {
			continue
		}
		for _, column := range mcpRowColumns(property) {
			columns[column] = normalizeNotionDatabaseRowPagePropertyType(property.Type)
		}
	}
	changed := []string{}
	for _, column := range slices.Sorted(maps.Keys(expected)) {
		kind, found := columns[column]
		if !found && mcpRowOwnColumns[column] {
			continue
		}
		if !found {
			return mcpInvalid("expected names no column of this page's database: %q. Name each as notion-fetch does, a date's as date:{name}:start", column)
		}
		read := mcpValueCompared(app, kind, expected[column])
		if reflect.DeepEqual(read, mcpValueCompared(app, kind, now[column])) || reflect.DeepEqual(read, mcpValueCompared(app, kind, queried[column])) {
			continue
		}
		held, err := mcpFetchJSON(now[column])
		if err != nil {
			return err
		}
		if runes := []rune(held); len(runes) > mcpValueSaidRunes {
			held = string(runes[:mcpValueSaidRunes]) + "…"
		}
		changed = append(changed, strconv.Quote(column)+" is "+held+" now")
	}
	if len(changed) == 0 {
		return nil
	}
	return mcpRowValueChanged{said: errorCodeDatabaseRowPageValueChanged + ": nothing was written, as the page changed since it was read: " +
		strings.Join(changed, ", ") + ". Decide again from what it holds now, and send that as expected."}
}

// mcpValueSaidRunes bounds a value a refusal says.
const mcpValueSaidRunes = 300

// mcpRowOwnColumns are what a read gives beside a row's values, of the row
// itself: they never change, so a row's values sent as they were read may
// hold them. A property of such a name has its own (mcpDatabaseUserDefined).
var mcpRowOwnColumns = map[string]bool{"id": true, "url": true, "createdTime": true}

// mcpRowColumns are the columns a property's value is given in.
func mcpRowColumns(property storedNotionDatabaseRowPageProperty) []string {
	parts := []string{""}
	switch normalizeNotionDatabaseRowPagePropertyType(property.Type) {
	case graphValueTypeDate:
		parts = []string{"start", "end", "is_datetime", "deadline"}
	case graphValueTypePlace:
		parts = []string{"name", "address", "latitude", "longitude", "google_place_id"}
	}
	columns := make([]string, 0, len(parts))
	for _, part := range parts {
		columns = append(columns, mcpDatabaseColumnName(property, part))
	}
	return columns
}

// mcpValueCompared is a value of a property of this kind as it is compared:
// an empty one the same however it was given, a list as itself or as the
// JSON a query gives, and a page or a person by its ID or its address.
func mcpValueCompared(app core.App, kind string, value any) any {
	encoded, err := json.Marshal(value)
	if err != nil {
		return value
	}
	var plain any
	if json.Unmarshal(encoded, &plain) != nil {
		return value
	}
	switch kind {
	case graphValueTypeCheckbox:
		// Unchecked is __NO__, or nothing in a query.
		return plain == databaseSQLCheckedValue || plain == true
	case graphValueTypeNumber, graphValueTypeUniqueID, graphValueTypeDate, graphValueTypePlace:
		// A number given as its text, as fetch gives an ID's.
		if text, ok := plain.(string); ok {
			if number, err := strconv.ParseFloat(strings.TrimSpace(text), 64); err == nil {
				plain = number
			}
		}
		// A date that isn't there has is_datetime 0, or nothing in a query.
		if kind == graphValueTypeDate && plain == float64(0) {
			return nil
		}
	case graphValueTypeMultiSelect, graphValueTypePerson, graphValueTypeRelation, graphValueTypeFiles, graphValueTypeRollup, graphValueTypeFormula:
		if text, ok := plain.(string); ok && strings.HasPrefix(strings.TrimSpace(text), "[") {
			var listed []any
			if json.Unmarshal([]byte(text), &listed) == nil {
				plain = listed
			}
		}
	}
	switch typed := plain.(type) {
	case string:
		if typed == "" {
			return nil
		}
	case []any:
		if len(typed) == 0 {
			return nil
		}
		for index, item := range typed {
			text, ok := item.(string)
			switch {
			case ok && kind == graphValueTypeRelation:
				typed[index] = mcpLocalID(app, text)
			case ok && kind == graphValueTypePerson:
				typed[index] = notionPersonReferenceID(text)
			}
		}
	}
	return plain
}
