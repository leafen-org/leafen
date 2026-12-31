package app

import (
	"context"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
)

// What a part can't come in without — a service that is off, an app or a page
// plugin that isn't installed — is waited for: the rest comes in meanwhile, and
// once it is here the part goes on by itself. A person who may turn it on or
// install it does so by the windows there are for it; anyone else asks the
// administrators (askBringInAdministrator). Its file is here already, so the
// link it came by may go meanwhile.

const (
	// bringInWaitsMost is how long it waits, after which the part is left out.
	bringInWaitsMost = 30 * 24 * time.Hour
	// bringInWaitLook is how often one that waits looks by itself whether it still has to;
	// it is told at once where a service comes on or an app is installed (bringInsGoOn).
	// It is longer than work a workspace's move waits for (workspaceMoveWaitAhead):
	// nobody knows when an administrator comes.
	bringInWaitLook = 15 * time.Minute
)

// waits has a part wait for what it needs, a need of none asked of its service again each time it is looked at.
func (host *bringInHost) waits(part storedBringInPart, need *bringin.Need, administrator bool) error {
	before, err := readKept[bringInWaits](part.WaitsJSON)
	if err != nil {
		return err
	}
	waits := bringInWaits{Need: need, Administrator: administrator, Since: before.Since, Asked: before.Asked}
	if waits.Since == 0 {
		waits.Since = time.Now().UnixMilli()
	}
	kept, err := keptJSON(waits)
	if err != nil {
		return err
	}
	return keepBringInPart(host.app, part, dbx.Params{"state": bringInPartWaiting, "waits_json": kept})
}

// waiting looks at the parts that wait. It says whether the bringing in isn't
// over for them: some go on, or they wait still.
func (host *bringInHost) waiting(ctx context.Context, bring storedBringIn, parts []storedBringInPart) (bool, bringInNext, error) {
	waits, goes := false, false
	for _, part := range parts {
		if part.State != bringInPartWaiting {
			continue
		}
		wait, err := readKept[bringInWaits](part.WaitsJSON)
		if err != nil {
			return false, bringInNext{}, err
		}
		here := false
		switch {
		case time.Since(time.UnixMilli(wait.Since)) > bringInWaitsMost:
			err = host.waitsNoMore(part)
			goes = true
		case wait.Need == nil:
			// Only its service knows, and says so again.
			here = bring.State == bringInWaiting
		default:
			here, err = host.met(ctx, *wait.Need)
		}
		if err != nil {
			return false, bringInNext{}, err
		}
		if here {
			// One its service had begun with goes on from there; another is still to be looked through.
			before, err := readKept[bringInTurnState](part.TurnState)
			if err != nil {
				return false, bringInNext{}, err
			}
			state := bringInPartChosen
			if before.Looked {
				state = bringInPartRunning
			}
			if err := keepBringInPart(host.app, part, dbx.Params{"state": state}); err != nil {
				return false, bringInNext{}, err
			}
			goes = true
		}
		waits = true
	}
	switch {
	case goes:
		_, err := moveBringIn(host.app, bring, dbx.Params{"state": bringInRunning})
		return true, bringInNext{}, err
	case waits:
		_, err := moveBringIn(host.app, bring, dbx.Params{"state": bringInWaiting})
		return true, bringInNext{Rest: bringInWaitLook}, err
	}
	return false, bringInNext{}, nil
}

// came says whether something one of the parts waits for is here now.
func (host *bringInHost) came(ctx context.Context, by account.Identity, parts []storedBringInPart) (bool, error) {
	for _, part := range parts {
		if part.State != bringInPartWaiting {
			continue
		}
		wait, err := readKept[bringInWaits](part.WaitsJSON)
		if err != nil {
			return false, err
		}
		if kind := host.kind(part.Kind); wait.Need == nil && kind.On && kind.Placed && part.Place == "" {
			if place, err := firstBringInPlace(ctx, kind, by); err != nil || place != "" {
				return place != "", err
			}
		}
		if wait.Need == nil {
			continue
		}
		if here, err := host.met(ctx, *wait.Need); err != nil || here {
			return here, err
		}
	}
	return false, nil
}

// waitsNoMore leaves out a part that waited all that while, what was made of it put away first.
func (host *bringInHost) waitsNoMore(part storedBringInPart) error {
	if before, err := readKept[bringInTurnState](part.TurnState); err != nil {
		return err
	} else if !before.Looked {
		return leavesBringInPart(host.app, part, errBringInWaited)
	}
	why, err := keptJSON(bringInFailure(errBringInWaited))
	if err != nil {
		return err
	}
	return keepBringInPart(host.app, part, dbx.Params{"state": bringInPartRunning, "failure_json": why, "waits_json": "", "turn_state": "", "brought_json": ""})
}
