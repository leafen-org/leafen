package app

import (
	"context"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"leafen.org/leafen/internal/bringin"
)

// What was brought in is put away again part by part, the last first, as later
// parts may stand on earlier ones: undone by the person who brought it in, given
// up while it was on its way, or one part that came to nothing. Its service puts
// it where its deleted things wait. A part that never came to its end has no
// Ref: its service finds what it made by the bringing in's ID and the part's
// number, which all it makes is named by.

// putAway takes a turn of undoing, or of giving up, one.
func (host *bringInHost) putAway(ctx context.Context, bring storedBringIn, parts []storedBringInPart, tries int) (bringInNext, error) {
	stays := false
	for at := len(parts) - 1; at >= 0; at-- {
		part := parts[at]
		switch part.State {
		case bringInPartChosen:
			return bringInNext{}, keepBringInPart(host.app, part, dbx.Params{"state": bringInPartLeft})
		case bringInPartIn:
			// One its service keeps is passed by, and said (undoes).
			if part.FailureJSON != "" {
				stays = true
				continue
			}
			return host.undoes(ctx, bring, part, tries, bringInPartUndone)
		case bringInPartRunning, bringInPartWaiting:
			return host.undoes(ctx, bring, part, tries, bringInPartLeft)
		}
	}
	changed := dbx.Params{"ended": time.Now().UnixMilli(), "state": bring.State}
	if bring.State == bringInUndoing {
		changed["state"] = bringInUndone
		if stays {
			changed["state"] = bringInDone
		}
	}
	moved, err := moveBringIn(host.app, bring, changed)
	if err == nil && moved {
		host.drop(bring)
	}
	return bringInNext{Over: err == nil}, err
}

// clears puts away what was made of a part that has a failure, and leaves it out.
func (host *bringInHost) clears(ctx context.Context, bring storedBringIn, part storedBringInPart, tries int) (bringInNext, error) {
	return host.undoes(ctx, bring, part, tries, bringInPartLeft)
}

// undoes takes a turn of putting a part away, after which it is as after says.
func (host *bringInHost) undoes(ctx context.Context, bring storedBringIn, part storedBringInPart, tries int, after bringInPartState) (bringInNext, error) {
	// A part on its way in is first marked as one being put away: what its service
	// gave for its next turn is no state of this.
	if part.State != bringInPartIn && part.BroughtJSON == "" {
		unended, err := keptJSON(bringin.Brought{N: part.N, Kind: part.Kind})
		if err != nil {
			return bringInNext{}, err
		}
		return bringInNext{}, keepBringInPart(host.app, part, dbx.Params{"state": bringInPartRunning, "brought_json": unended, "turn_state": "", "waits_json": ""})
	}
	brought, err := part.brought()
	if err != nil {
		return bringInNext{}, err
	}
	state, err := readKept[bringInTurnState](part.TurnState)
	if err != nil {
		return bringInNext{}, err
	}
	kind, came := host.kind(part.Kind), bringin.Turn{}
	switch {
	case !kind.Known:
		err = errBringInFailed
	case !kind.On && time.Since(time.UnixMilli(bring.Updated)) > bringInWaitsMost:
		err = errBringInWaited
	case !kind.On:
		// Its service is off: what it has stays as it is, and is put away once it is on.
		return bringInNext{Rest: bringInWaitLook, Looks: true}, nil
	default:
		came, err = kind.Service.Undo(ctx, bring.Owner, bring.ID, brought, state.State)
	}
	if err == nil && came.End == nil {
		kept, keepErr := keptJSON(bringInTurnState{State: came.State})
		if keepErr != nil {
			return bringInNext{}, keepErr
		}
		return bringInNext{Rest: came.Rest, Done: came.Done, Total: came.Total}, keepBringInPart(host.app, part, dbx.Params{"turn_state": kept, "done": came.Done, "total": came.Total})
	}
	if err != nil {
		if next, again, err := host.again(ctx, tries, err); again {
			return next, err
		}
		host.app.Logger().Warn("an imported part wasn't put away", "bringIn", bring.ID, "part", part.N, "kind", part.Kind, "error", err)
		if after == bringInPartUndone {
			why, keepErr := keptJSON(bringInFailure(err))
			if keepErr != nil {
				return bringInNext{}, keepErr
			}
			return bringInNext{}, keepBringInPart(host.app, part, dbx.Params{"failure_json": why, "turn_state": ""})
		}
	}
	// What it became is kept, though it is put away: it may be restored, or read where it waits, and came from outside all
	// the same (outside_service_reads.go). Beside it is what its service had to leave where it is.
	kept, put := "", bringin.Brought{N: part.N, Kind: part.Kind, Ref: brought.Ref}
	if err == nil && came.End != nil {
		put.LeftOut = came.End.LeftOut
	}
	if len(put.Ref) > 0 || len(put.LeftOut) > 0 {
		if kept, err = keptJSON(put); err != nil {
			return bringInNext{}, err
		}
	}
	return bringInNext{}, keepBringInPart(host.app, part, dbx.Params{"state": after, "brought_json": kept, "turn_state": "", "waits_json": ""})
}
