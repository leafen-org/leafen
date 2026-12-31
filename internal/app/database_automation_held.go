package app

import (
	"encoding/json"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// An automation whose step writes another page's database stays turned on
// while an operation holds that page for a while (page_busy.go): the events
// it was to run for wait, no outcome written, and it runs for them once the
// page takes changes again, as they were when they came. The run's other
// automations go on meanwhile. Changed or turned off while it waits, it runs
// for none of them, as for any event from before its change. So does a run
// whose next step may name a page it added to another page, until that page is
// written (databaseAutomationAwaitsAddedPage).

// databaseAutomationHeld is an automation's step stopped at a page the
// operation busy holds.
type databaseAutomationHeld struct {
	busy  string
	cause error
}

func (held *databaseAutomationHeld) Error() string { return held.cause.Error() }
func (held *databaseAutomationHeld) Unwrap() error { return held.cause }

// databaseAutomationHeldBy is what stopped an automation as a held page's
// refusal, or as one that waits already; nil for any other, which turns it off.
func databaseAutomationHeldBy(stopped error) error {
	var held *databaseAutomationHeld
	if errors.As(stopped, &held) {
		return held
	}
	if busy := refusedAsHeld(stopped); busy != "" {
		return &databaseAutomationHeld{busy: busy, cause: stopped}
	}
	return nil
}

// databaseAutomationsHeld are the automations of a run that wait, by ID, and
// the operation each waits on.
type databaseAutomationsHeld map[string]string

// definitions are their IDs, as JSON.
func (held databaseAutomationsHeld) definitions() string {
	ids := make([]string, 0, len(held))
	for id := range held {
		ids = append(ids, id)
	}
	encoded, _ := json.Marshal(ids)
	return string(encoded)
}

// wait is how long the run waits before it looks at them again: as long as
// the one it may go on with first.
func (held databaseAutomationsHeld) wait() time.Duration {
	least := heldBackJobLook
	for _, busy := range held {
		least = min(least, heldJobWait(busy))
	}
	return least
}

// databaseAutomationChunk is what a turn of a run did: whether it changed
// the page, and the last event and automation it settled.
type databaseAutomationChunk struct {
	changed bool
	cursor  string
}

// evaluateNext evaluates the run's next events against the automations
// waiting on them, going past those that meet a held page to the ones after.
func (state *databaseAutomationEvaluationState) evaluateNext(txApp core.App, doc *crdt.Doc, jobID string) (databaseAutomationChunk, error) {
	chunk := databaseAutomationChunk{}
	for {
		candidates, err := loadDatabaseAutomationEvaluationCandidates(txApp, jobID, state.held.definitions())
		if err != nil || len(candidates) == 0 {
			return chunk, err
		}
		gone, err := state.gather(txApp, jobID, candidates)
		if err != nil {
			return chunk, err
		}
		for index, candidate := range candidates {
			if _, waits := state.held[candidate.DefinitionID]; waits {
				continue
			}
			settled := candidate.EventID + "\x00" + candidate.DefinitionID
			if gone[index] {
				if err := insertDatabaseAutomationOutcome(txApp, candidate, databaseAutomationOutcomeStale, "", "{}"); err != nil {
					return chunk, err
				}
				chunk.cursor = settled
				continue
			}
			applied, stop, err := evaluateDatabaseAutomationCandidateAhead(txApp, doc, state, candidate)
			var held *databaseAutomationHeld
			if errors.As(err, &held) {
				state.held[candidate.DefinitionID] = held.busy
				continue
			}
			if err != nil || stop {
				return chunk, err
			}
			// The page's other events it took in wait no more; what is changed from now on has a run of its own.
			if err := candidate.settleFolded(txApp); err != nil {
				return chunk, err
			}
			chunk.changed, chunk.cursor = chunk.changed || applied, settled
		}
		if chunk.cursor != "" {
			return chunk, nil
		}
	}
}
