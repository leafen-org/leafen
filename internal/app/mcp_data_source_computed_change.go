package app

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A formula's or a rollup's number shows in a number format, set on the
// screen under its settings: ALTER COLUMN … SET NUMBER FORMAT '…' on one sets
// that format alone, its kind and its formula or calculation kept. Read as a
// change to a number property, it turned the formula into an empty number
// column (2026-11-29: three formulas and a rollup at once, their values
// gone). A statement that does change such a column's kind still changes it,
// and its answer warns that the formula or calculation went with the cells
// it made, and how the change is undone: the screen's undo of a type change,
// which brings the column back as it was (database_property_conversion_restore.go).

// mcpComputedFormatOnly is whether an ALTER COLUMN … SET statement only
// names a number format for a formula or a rollup.
func mcpComputedFormatOnly(property storedMCPDataSourceProperty, statement mcpDataSourceUpdateStatement) bool {
	computed := property.Type == graphValueTypeFormula || property.Type == graphValueTypeRollup
	return computed && statement.Kind == mcpDataSourceStatementAlter && statement.Option == nil &&
		statement.Type == graphValueTypeNumber && statement.Column != nil && statement.Column.NumberFormat != ""
}

// mcpComputedTypeChange is a statement taking a formula or a rollup to
// another kind, read before it applies.
type mcpComputedTypeChange struct {
	property storedMCPDataSourceProperty
	to       string
}

// mcpComputedTypeChanges are the statements that take a formula or a rollup
// to another kind.
func mcpComputedTypeChanges(
	app core.App, location mcpDataSourceLocation, statements []mcpDataSourceUpdateStatement,
) ([]mcpComputedTypeChange, error) {
	properties, err := mcpPageLayoutProperties(app, location)
	if err != nil {
		return nil, err
	}
	byName := make(map[string]storedMCPDataSourceProperty, len(properties))
	for _, property := range properties {
		byName[property.Name] = property
	}
	changes := []mcpComputedTypeChange{}
	for _, statement := range statements {
		property, found := byName[statement.Name]
		if found && statement.Kind == mcpDataSourceStatementAlter && statement.Option == nil && statement.Type != property.Type &&
			(property.Type == graphValueTypeFormula || property.Type == graphValueTypeRollup) && !mcpComputedFormatOnly(property, statement) {
			changes = append(changes, mcpComputedTypeChange{property: property, to: statement.Type})
		}
	}
	return changes, nil
}

// mcpComputedTypeChangeWarnings say, once the changes applied, what each
// took away and the call that undoes it.
func mcpComputedTypeChangeWarnings(app core.App, authority mcpAuthority, location mcpDataSourceLocation, changes []mcpComputedTypeChange) []string {
	warnings := make([]string, 0, len(changes))
	for _, change := range changes {
		property, made := change.property, "formula"
		if property.Type == graphValueTypeRollup {
			made = "calculation"
		}
		warnings = append(warnings, fmt.Sprintf("%q was a %s and is a %s now: its %s went, and its cells start empty. "+
			"To bring it back as it was, with its values, call %s, as the screen's undo of the change does; "+
			"ALTER COLUMN %q SET NUMBER FORMAT '…' sets a %s's number format alone.",
			property.Name, property.Type, change.to, made, mcpTypeChangeUndo(app, authority, location.PageID, property.ID), property.Name, property.Type))
	}
	return warnings
}

// mcpTypeChangeUndo is the call that undoes a property's latest change of
// type, as the screen's undo does, and where leafen_call is: the
// Notion-compatible address has Notion's tools alone (mcp_strict_entrance.go).
func mcpTypeChangeUndo(app core.App, authority mcpAuthority, pageID, propertyID string) string {
	at := " (leafen_call is at " + mcpNativeAddress(authority) + ", under the same key)"
	path := "/pages/" + pageID + "/database-properties/" + propertyID + "/conversion"
	// dropped read: unread, the answer names the call that reads its ID
	if conversion, _, _, err := latestDatabasePropertyConversion(app, pageID, propertyID); err == nil && conversion.ID != "" {
		return fmt.Sprintf("leafen_call POST %s/restore with {\"conversionId\": %q}", path, conversion.ID) + at
	}
	return "leafen_call GET " + path + " gives its conversionId for POST " + path + "/restore" + at
}

// mcpRelationsEmptiedWarnings say what each relation made another type lost
// and the call that gives it back: no statement makes a column a relation.
func mcpRelationsEmptiedWarnings(app core.App, authority mcpAuthority, pageID string, emptied map[string]int) []string {
	return databaseRelationsEmptiedSaid(app, pageID, emptied, func(propertyID string) string {
		return "To have them back by then, call " + mcpTypeChangeUndo(app, authority, pageID, propertyID) +
			", as the screen's undo of the change does, or have it made a relation to the same database again on the screen."
	})
}
