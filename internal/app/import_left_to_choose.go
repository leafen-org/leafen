package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An automation or a button of a Leafen file one of whose actions uses what
// is closed to its importer (settings_as_imported.go) comes in with
// everything it had, and waits: the automation is off until that action is
// chosen again, the button does the others. Neither is empty nor simpler than
// it was, which the import's end said of both among the places that are, and
// so left its reader nothing to do (2026-12-31). They are kinds of their own
// among what an import left out (import_left_out.go), told by the database,
// the name and which of the actions, as something to do.

// workspaceImportToChoose is whether a place left out is one that waits for
// its importer to choose something again.
func workspaceImportToChoose(what string) bool {
	return what == workspaceImportLeftOutAutomations || what == workspaceImportLeftOutButtons
}

// importedButtonsLeft are the buttons of a page's changes some steps of which
// are to be chosen again, each once.
type importedButtonsLeft struct {
	pageID string
	places []workspaceImportLeftOut
}

// note keeps that a button, a block or a property by its ID, has such steps,
// counted from 1.
func (left *importedButtonsLeft) note(id string, steps []int) {
	at := slices.IndexFunc(left.places, func(place workspaceImportLeftOut) bool { return place.ID == id })
	if at < 0 {
		at = len(left.places)
		left.places = append(left.places, workspaceImportLeftOut{
			PageID: left.pageID, ID: id, What: workspaceImportLeftOutButtons, Why: importedStepsLeft,
		})
	}
	merged := append(slices.Clone(left.places[at].Steps), steps...)
	slices.Sort(merged)
	left.places[at].Steps = slices.Compact(merged)
}

// named are they with what each is called, as the changes that bring them say.
func (left *importedButtonsLeft) named(app core.App, operations []graphOperation) ([]workspaceImportLeftOut, error) {
	for index := range left.places {
		place := &left.places[index]
		for _, operation := range operations {
			if operation.Block != nil && operation.Block.ID == place.ID {
				content := map[string]any{}
				_ = json.Unmarshal(operation.Block.Content, &content)
				document, _ := content[buttonBlockStepsKey].(map[string]any)
				place.Name = strings.TrimSpace(firstNonempty(mapString(content, "label"), mapString(document, "label")))
			}
			if operation.Property != nil && operation.Property.ID == place.ID {
				place.Name = strings.TrimSpace(operation.Property.Name)
				var err error
				if place.Database, err = importedDatabaseTitle(app, operation.Property.DataSourceID); err != nil {
					return nil, err
				}
			}
		}
	}
	return left.places, nil
}

// importedDatabaseTitle is what a database that came in is called, "" for
// one that has no name, or isn't there.
func importedDatabaseTitle(app core.App, dataSourceID string) (string, error) {
	var title string
	_, err := queryRow(app.DB().NewQuery(`SELECT [[title]] FROM {{leafen_data_sources}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": dataSourceID}), &title)
	return strings.TrimSpace(title), err
}

// importedAutomationClosed is why an automation can't run as whoever imports
// it, with what of it is to be chosen again.
type importedAutomationClosed struct {
	places  []automationClosedPlace
	refusal error
}

func (closed *importedAutomationClosed) Error() string { return closed.refusal.Error() }
func (closed *importedAutomationClosed) Unwrap() error { return closed.refusal }

// left is that of it as a place left out says it.
func (closed *importedAutomationClosed) left() workspaceImportLeftOut {
	place := workspaceImportLeftOut{}
	for _, one := range closed.places {
		if one.step == 0 {
			place.Trigger = true
		} else {
			place.Steps = append(place.Steps, one.step)
		}
	}
	return place
}

// workspaceImportWarnedToChoose says those that wait, for whoever reads the
// import's answer without the screen; "" for none.
func workspaceImportWarnedToChoose(left *workspaceImportLeftOutSaid) string {
	said := []string{}
	for _, kind := range []struct{ what, one, words string }{
		{workspaceImportLeftOutAutomations, "automation",
			"%d automation(s) came in turned off, all their settings with them: choose again what is named here of each, then turn it on: %s%s."},
		{workspaceImportLeftOutButtons, "button", "%d button(s) have actions to choose again, and do their others until then: %s%s."},
	} {
		count, places := left.ofKind(kind.what), []string{}
		if count == 0 {
			continue
		}
		for _, place := range left.Places {
			if place.What == kind.what && len(places) < workspaceImportLeftOutSaidPlaces {
				places = append(places, workspaceImportWaitingPlace(kind.one, place))
			}
		}
		more := ""
		if count > len(places) {
			more = fmt.Sprintf("; and %d more", count-len(places))
		}
		said = append(said, fmt.Sprintf(kind.words, count, strings.Join(places, "; "), more))
	}
	return strings.Join(said, " ")
}

// workspaceImportWaitingPlace is one that waits, by its name, its database,
// its page and what of it is to be chosen again.
func workspaceImportWaitingPlace(what string, place workspaceImportLeftOutPlace) string {
	if place.Name != "" {
		what += fmt.Sprintf(" %q", place.Name)
	}
	if place.Database != "" {
		what += fmt.Sprintf(" of %q", place.Database)
	}
	if place.PageID != "" {
		what += fmt.Sprintf(" on %q", firstNonempty(place.PageTitle, place.PageID))
	}
	again := []string{}
	if place.Trigger {
		again = append(again, "what starts it or the view it applies to")
	}
	for _, step := range place.Steps {
		again = append(again, "action "+strconv.Itoa(step))
	}
	if len(again) == 0 {
		return what
	}
	return what + " (" + strings.Join(again, ", ") + ")"
}
