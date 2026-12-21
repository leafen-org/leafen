package app

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A change between types whose cells are stored alike (text, URL, email and
// phone; select and status) converts nothing: each cell keeps the type it was
// written as, so text made a URL and back is the plain text it was, bold
// kept — but for one that mentions something, which converts
// (database_property_text_mentions_change.go). A URL, email or
// phone made text is the one change that rewrites its cells, in the change
// itself: each value is shown linked to the first link it holds
// ("https://…" itself, "example.com/c" with its scheme, "a@example.com" to
// mailto:), so those cells become text cells holding that link. A later
// conversion reads every cell stored alike with the type it converts from.

var databasePropertyLinkedTextTypes = []string{graphValueTypeURL, graphValueTypeEmail, graphValueTypePhone}

// databasePropertyTextLink is where a URL, email or phone value made text
// links (the web's propertyTextLink): the value's first link as a
// browser reads it (firstTextLink, browserLinkHref), else a "tel:" value as
// written. Any other value stays plain text, as a link to itself would lead
// nowhere (validGraphTextLink).
func databasePropertyTextLink(value string) string {
	value = strings.TrimSpace(value)
	if link := firstTextLink(value); link != "" {
		return browserLinkHref(link)
	}
	if databasePropertyPhoneScheme.MatchString(value) {
		return value
	}
	return ""
}

var databasePropertyPhoneScheme = regexp.MustCompile(`(?i)^tel:`)

// linkDatabaseTextCells makes the property's cells written as a URL, email
// or phone text cells holding their value linked where it leads; a value
// that leads nowhere stays plain text. The change links those among its
// first cells itself, in their rows' order; the rest are linked once it is
// made, by the conversions' runner, a turn of as many cells at a time, each
// its own short write behind people's edits, for as long as the property
// stays text: linked in the change, a database of many rows held everyone's
// saving for as long as its cells took. A server stopped meanwhile leaves the
// rest as they were written, the same words, not linked.
func linkDatabaseTextCells(app core.App, owner, pageID, propertyID string) error {
	linking := databaseTextLinking{owner: owner, pageID: pageID, propertyID: propertyID}
	runner, found := app.Store().Get(databasePropertyConversionRunnerStoreKey).(*databasePropertyConversionRunner)
	running := found && runner.running()
	for {
		done, err := linking.turn(app)
		if err != nil || done {
			return err
		}
		// With no runner to go on, the change links them all.
		if running {
			break
		}
	}
	if transaction := app.TxInfo(); transaction != nil {
		transaction.OnComplete(func(err error) error {
			if err == nil {
				runner.queueTextLinking(linking)
			}
			return nil
		})
		return nil
	}
	runner.queueTextLinking(linking)
	return nil
}

// databaseTextLinking is a property's cells being linked, after the row last read.
type databaseTextLinking struct {
	owner, pageID, propertyID string
	after                     string
}

// turn links the cells written as a URL, an email or a phone among the
// property's next cells, and says whether none follow.
func (linking *databaseTextLinking) turn(app core.App) (bool, error) {
	cells := []databasePropertyConversionCell{}
	if err := app.DB().NewQuery(`SELECT [[row_id]],[[type]],[[value]] FROM {{leafen_database_row_values}}
		WHERE [[owner]]={:owner} AND [[page_id]]={:pageId} AND [[property_id]]={:propertyId} AND [[row_id]]>{:after}
		ORDER BY [[row_id]] LIMIT {:limit}`,
	).Bind(dbx.Params{"owner": linking.owner, "pageId": linking.pageID, "propertyId": linking.propertyID,
		"after": linking.after, "limit": databasePropertyConversionCellsPerTurn}).All(&cells); err != nil {
		return false, err
	}
	for _, cell := range cells {
		if !slices.Contains(databasePropertyLinkedTextTypes, cell.Type) {
			continue
		}
		spans := ""
		if linked := databasePropertyTextLinkSpans(json.RawMessage(cell.Value)); linked != nil {
			encoded, err := json.Marshal(linked)
			if err != nil {
				return false, err
			}
			spans = string(encoded)
		}
		if _, err := app.DB().NewQuery(`UPDATE {{leafen_database_row_values}} SET [[type]]={:type},[[spans]]={:spans}
			WHERE [[row_id]]={:rowId} AND [[property_id]]={:propertyId}`,
		).Bind(dbx.Params{
			"type": graphValueTypeRichText, "spans": spans, "rowId": cell.RowID, "propertyId": linking.propertyID,
		}).Execute(); err != nil {
			return false, err
		}
	}
	if len(cells) < databasePropertyConversionCellsPerTurn {
		return true, nil
	}
	linking.after = cells[len(cells)-1].RowID
	return false, nil
}

// linkTextCells links a turn of a property's cells in a write of its own,
// while the property is text, and queues the rest.
func (runner *databasePropertyConversionRunner) linkTextCells(ctx context.Context, linking databaseTextLinking) error {
	yieldToPeople(ctx)
	done := true
	err := runner.app.RunInTransaction(func(txApp core.App) error {
		property, exists, err := loadDatabasePropertyRecord(txApp, linking.pageID, linking.propertyID)
		if err != nil || !exists || property.Type != graphValueTypeRichText {
			return err
		}
		done, err = linking.turn(txApp)
		return err
	})
	if err == nil && !done {
		runner.queueTextLinking(linking)
	}
	return err
}

// databasePropertyTypesStoredAlike lists the types whose cells read as this
// type's, for a conversion to read every cell a change in place left.
func databasePropertyTypesStoredAlike(valueType string) string {
	alike := []string{}
	for candidate := range graphValueTypes {
		if graphValueTypesShareRepresentation(valueType, candidate) {
			alike = append(alike, candidate)
		}
	}
	encoded, _ := json.Marshal(alike)
	return string(encoded)
}
