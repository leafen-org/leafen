package app

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
)

// What came in shut, of all the parts of a bringing in, in one window: each
// service says what of its part is shut, open or nowhere to send yet, as the one
// who asks may see it, and opens or shuts what they chose. Whoever may change a
// thing may open it, so it isn't only for who brought it in: another sees what
// their services show them, and none of it where that is nothing.

// bringInHeldApart parts a thing's ID from the part it is of.
const bringInHeldApart = "."

type bringInHeldPart struct {
	kind    bringInKind
	brought bringin.Brought
}

// heldParts are the parts that are in, whose services are on.
func (host *bringInHost) heldParts(parts []storedBringInPart) ([]bringInHeldPart, error) {
	in := []bringInHeldPart{}
	for _, part := range parts {
		kind := host.kind(part.Kind)
		if part.State != bringInPartIn || !kind.Known || !kind.On {
			continue
		}
		brought, err := part.brought()
		if err != nil {
			return nil, err
		}
		in = append(in, bringInHeldPart{kind, brought})
	}
	return in, nil
}

// held gathers them, what runs by itself first, then what sends, then what others' sites show.
func (host *bringInHost) held(ctx context.Context, by account.Identity, bring storedBringIn, parts []storedBringInPart) ([]bringin.Held, error) {
	in, err := host.heldParts(parts)
	if err != nil {
		return nil, err
	}
	all := []bringin.Held{}
	for _, part := range in {
		held, err := part.kind.Service.Held(ctx, by, bring.ID, part.brought)
		if refusal := (*bringin.Refusal)(nil); errors.As(err, &refusal) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, thing := range held {
			thing.ID = strconv.Itoa(part.brought.N) + bringInHeldApart + thing.ID
			all = append(all, thing)
		}
	}
	order := []bringin.HeldWhat{bringin.HeldAutomation, bringin.HeldSends, bringin.HeldFrame}
	slices.SortStableFunc(all, func(a, b bringin.Held) int { return slices.Index(order, a.What) - slices.Index(order, b.What) })
	return all, nil
}

// bringInHeldTurn is what of a part's was chosen, by its service's own IDs.
type bringInHeldTurn struct {
	bringInHeldPart
	held []string
}

// chosenHeld finds, part by part, those a person chose by the IDs the window has them by.
func (host *bringInHost) chosenHeld(parts []storedBringInPart, ids []string) ([]bringInHeldTurn, error) {
	in, err := host.heldParts(parts)
	if err != nil {
		return nil, err
	}
	chosen := []bringInHeldTurn{}
	for _, part := range in {
		chosen = append(chosen, bringInHeldTurn{bringInHeldPart: part})
	}
	for _, id := range ids {
		n, of, found := strings.Cut(id, bringInHeldApart)
		at := slices.IndexFunc(chosen, func(turn bringInHeldTurn) bool { return strconv.Itoa(turn.brought.N) == n })
		if !found || of == "" || at < 0 {
			return nil, refuse(errBringInInvalid, "ids are those of what is held, as this import's held list gives them")
		}
		chosen[at].held = append(chosen[at].held, of)
	}
	return slices.DeleteFunc(chosen, func(turn bringInHeldTurn) bool { return len(turn.held) == 0 }), nil
}

// turnsHeld opens, or shuts, what was chosen, a part's at once. A no of one
// part's leaves what the others did.
func turnsHeld(ctx context.Context, by account.Identity, bring storedBringIn, chosen []bringInHeldTurn, open bool) error {
	var failed error
	for _, turn := range chosen {
		does := turn.kind.Service.Close
		if open {
			does = turn.kind.Service.Open
		}
		failed = errors.Join(failed, does(ctx, by, bring.ID, turn.brought, turn.held))
	}
	return failed
}
