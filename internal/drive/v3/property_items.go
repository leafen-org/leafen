package v3

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
)

// A property's value may name another item of the drive, a word of it
// written drive:<ID> — as a document's chart kept linked to a spreadsheet
// names the spreadsheet. Whoever reads the file later may follow it as
// themselves, filling the chart again from the spreadsheet's newest version,
// and what they read then goes into the file, where all its readers see it.
// So a file names only items its writer may read, as a shortcut's target:
// whoever may change a shared file could otherwise name in it one only its
// next reader may open. One they may not read and one that isn't there are
// answered alike, as not found. What a write gives as it was already kept —
// on the item, or on the item a copy is made of — isn't the writer's naming;
// what it changes is, every item it names.

// namedWord begins a word of a property's value that names an item of the drive.
const namedWord = "drive:"

// namedMost is how many items one write's properties may name: each is looked up.
const namedMost = 100

// mayName refuses properties written onto those kept where they name an item
// the person may not read.
func (api *API) mayName(ctx context.Context, q querier, person member, kept sql.NullString, changes map[string]*string) error {
	had := map[string]string{}
	if kept.Valid {
		_ = json.Unmarshal([]byte(kept.String), &had)
	}
	var named []string
	asked := map[string]bool{}
	for key, value := range changes {
		if before, ok := had[key]; value == nil || ok && before == *value {
			continue
		}
		for _, word := range strings.Fields(*value) {
			if id, ok := strings.CutPrefix(word, namedWord); ok && !asked[id] {
				asked[id] = true
				named = append(named, id)
			}
		}
	}
	if len(named) > namedMost {
		return invalid("A write's properties may name at most " + strconv.Itoa(namedMost) + " items of the drive.")
	}
	for _, id := range named {
		if _, _, err := api.find(ctx, q, person, id, "reader"); errors.Is(err, errNotFound) || errors.Is(err, errInsufficient) {
			return notFound(id)
		} else if err != nil {
			return err
		}
	}
	return nil
}
