package app

import (
	"context"
	"errors"
	"io"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
)

// A part on its way in: what it needs is here, its service looks it through,
// brings it in over its turns, and, where Leafen reviewed it, what came in shut
// is opened. A turn that fails is taken again a few times; a part that comes to
// nothing is put away (bring_in_undo.go), and the rest goes on.

// bringInPartTurn is a turn of one part.
type bringInPartTurn struct {
	host  *bringInHost
	bring storedBringIn
	about bringin.About
	parts []storedBringInPart
	part  storedBringInPart
	by    account.Identity
	tries int
}

func (turn bringInPartTurn) take(ctx context.Context) (bringInNext, error) {
	kind := turn.host.kind(turn.part.Kind)
	if turn.part.BroughtJSON != "" {
		return turn.opens(ctx, kind)
	}
	said, found := aboutPart(turn.about, turn.part.N)
	if !kind.Known || !found || !kind.reads(turn.part.Version) {
		return bringInNext{}, leavesBringInPart(turn.host.app, turn.part, bringInUnknown{needs: said.NeedsLeafen})
	}
	needs := turn.host.needs(said, turn.part)
	if !kind.On {
		needs = append([]bringin.Need{{Service: kind.Of}}, needs...)
	}
	for _, need := range needs {
		met, err := turn.host.met(ctx, need)
		if unknown := (bringInUnknown{}); errors.As(err, &unknown) {
			unknown.needs = said.NeedsLeafen
			return bringInNext{}, leavesBringInPart(turn.host.app, turn.part, unknown)
		}
		if err != nil {
			return bringInNext{}, err
		}
		if !met {
			return bringInNext{}, turn.host.waits(turn.part, &need, false)
		}
	}
	if kind.Placed && turn.part.Place == "" {
		if placed, err := turn.placed(ctx, kind); err != nil || !placed {
			return bringInNext{}, err
		}
	}
	if turn.part.State == bringInPartChosen {
		return turn.looks(kind, said)
	}
	return turn.brings(ctx, kind, said)
}

// placed puts a part that was chosen while its service was off where it would
// have gone by itself, now that its places can be asked. With none yet — a
// service just turned on, no workspace of which its person is in — it waits
// for one.
func (turn *bringInPartTurn) placed(ctx context.Context, kind bringInKind) (bool, error) {
	place, err := firstBringInPlace(ctx, kind, turn.by)
	if err != nil {
		return false, err
	}
	if place == "" {
		return false, turn.host.waits(turn.part, nil, false)
	}
	turn.part.Place = place
	return true, keepBringInPart(turn.host.app, turn.part, dbx.Params{"place": place})
}

// firstBringInPlace is the likeliest place for a kind, "" where its person may put it nowhere.
func firstBringInPlace(ctx context.Context, kind bringInKind, by account.Identity) (string, error) {
	places, err := kind.Service.Places(ctx, by, kind.ID, "")
	if err != nil || len(places) == 0 {
		return "", err
	}
	return places[0].ID, nil
}

// opener opens the part's bytes, each time from the file as it was counted.
func (turn bringInPartTurn) opener() func() (bringin.Opened, error) {
	path, n := turn.host.path(turn.bring), turn.part.N
	return func() (bringin.Opened, error) {
		file, share, err := openShareFile(path)
		if err != nil {
			return nil, err
		}
		bytes := share.Part(n)
		if bytes == nil {
			return nil, errors.Join(errBringInFileDamaged, file.Close())
		}
		return openedSharePart{bytes, file}, nil
	}
}

// openedSharePart is a part's bytes, the file going with them.
type openedSharePart struct {
	*io.SectionReader
	io.Closer
}

// looks has the part's service read it through, beside the jobs, and keeps what
// differs from what was said: what came of it is what is there.
func (turn bringInPartTurn) looks(kind bringInKind, said bringin.Part) (bringInNext, error) {
	host := turn.host
	over, value, err := host.beside(bringInLookTask(turn.bring.ID), "", func(ctx context.Context, _ *bringInTask) (any, error) {
		return kind.Service.Look(ctx, bringin.Looking{By: turn.by, Part: said, Open: turn.opener()})
	})
	if !over {
		return bringInNext{Rest: bringInLook, Looks: true}, nil
	}
	if err != nil {
		return turn.failed(err)
	}
	holds := value.(bringin.Contents)
	take, err := chosenRisky(turn.part.TakeJSON, said.Holds.Risky, holds.Risky)
	if err != nil {
		return bringInNext{}, err
	}
	before, err := readKept[bringInTurnState](turn.part.TurnState)
	if err != nil {
		return bringInNext{}, err
	}
	// Looked at once more, it is held to what was found the first time.
	more := before.Unsaid
	if more == nil {
		more = unsaid(said.Holds, holds)
	}
	state, err := keptJSON(bringInTurnState{Looked: true, Unsaid: more})
	if err != nil {
		return bringInNext{}, err
	}
	// The windows show from here on what was found, not what was said.
	about := turn.about
	about.Parts = slices.Clone(about.Parts)
	about.Parts[slices.IndexFunc(about.Parts, func(part bringin.Part) bool { return part.N == said.N })].Holds = holds
	told, err := keptJSON(about)
	if err != nil {
		return bringInNext{}, err
	}
	return bringInNext{}, host.app.RunInTransaction(func(txApp core.App) error {
		if _, err := moveBringIn(txApp, turn.bring, dbx.Params{"about_json": told}); err != nil {
			return err
		}
		return keepBringInPart(txApp, turn.part, dbx.Params{"state": bringInPartRunning, "take_json": take, "turn_state": state})
	})
}

// brings gives the part's service its next turn.
func (turn bringInPartTurn) brings(ctx context.Context, kind bringInKind, said bringin.Part) (bringInNext, error) {
	state, err := readKept[bringInTurnState](turn.part.TurnState)
	if err != nil {
		return bringInNext{}, err
	}
	bringing := bringin.Bringing{ID: turn.bring.ID, By: turn.bring.Owner, Part: said, Open: turn.opener(), Place: turn.part.Place, State: state.State}
	bringing.From, _ = turn.bring.cameFrom()
	if bringing.People, err = readKept[map[string]string](turn.bring.PeopleJSON); err != nil {
		return bringInNext{}, err
	}
	if bringing.Take, err = readKept[[]string](turn.part.TakeJSON); err != nil {
		return bringInNext{}, err
	}
	for _, part := range turn.parts {
		if part.State == bringInPartIn && part.N != turn.part.N {
			done, err := part.brought()
			if err != nil {
				return bringInNext{}, err
			}
			bringing.Done = append(bringing.Done, done)
		}
	}
	came, err := kind.Service.Bring(ctx, bringing)
	if err != nil {
		if ctx.Err() != nil {
			return bringInNext{}, ctx.Err()
		}
		return turn.failed(err)
	}
	if came.End != nil {
		return turn.ends(*came.End, state.Unsaid)
	}
	state.State = came.State
	kept, err := keptJSON(state)
	if err != nil {
		return bringInNext{}, err
	}
	if err := keepBringInPart(turn.host.app, turn.part, dbx.Params{"turn_state": kept, "done": came.Done, "total": came.Total}); err != nil {
		return bringInNext{}, err
	}
	if came.Waits != nil || came.WaitsAdministrator {
		turn.part.State = bringInPartRunning
		return bringInNext{}, turn.host.waits(turn.part, came.Waits, came.WaitsAdministrator)
	}
	if came.State == nil {
		return turn.failed(errors.New("the service's turn said nothing of what is next"))
	}
	return bringInNext{Rest: came.Rest, Done: came.Done, Total: came.Total}, nil
}

// ends keeps what a part became. One Leafen reviewed, by the bytes as they were
// counted here, is opened next.
func (turn bringInPartTurn) ends(brought bringin.Brought, unsaid *bringin.Contents) (bringInNext, error) {
	brought.N, brought.Kind = turn.part.N, turn.part.Kind
	brought.Unsaid = unsaid
	kept, err := keptJSON(brought)
	if err != nil {
		return bringInNext{}, err
	}
	said, _ := aboutPart(turn.about, turn.part.N)
	entry, _, err := turn.host.reviewed(turn.part.Kind, turn.part.Version, turn.part.SHA256, said.Bytes)
	if err != nil {
		// Whether it was isn't known: it stays shut, as one that wasn't.
		turn.host.app.Logger().Warn("whether a part was reviewed couldn't be read", "bringIn", turn.bring.ID, "part", turn.part.N, "error", err)
		entry = nil
	}
	changed := dbx.Params{"state": bringInPartIn, "brought_json": kept, "turn_state": "", "waits_json": "", "reviewed_id": "", "reviewed_version": ""}
	if entry != nil {
		changed["state"], changed["reviewed_id"], changed["reviewed_version"] = bringInPartRunning, entry.ID, entry.Version
	}
	return bringInNext{}, keepBringInPart(turn.host.app, turn.part, changed)
}

// opens opens what came in shut of a part Leafen reviewed. It is the one place
// anything is opened that no one asked for, and asked again after a start it
// opens what is still shut. What has somewhere outside to send, or may have,
// stays shut and is shown as any other: a review lets none of the first by, so
// one that is there was missed.
func (turn bringInPartTurn) opens(ctx context.Context, kind bringInKind) (bringInNext, error) {
	brought, err := turn.part.brought()
	if err != nil {
		return bringInNext{}, err
	}
	in := dbx.Params{"state": bringInPartIn}
	if turn.part.ReviewedID != "" && kind.On {
		held, err := kind.Service.Held(ctx, turn.by, turn.bring.ID, brought)
		shut := []string{}
		for _, thing := range held {
			if opensReviewed(thing) {
				shut = append(shut, thing.ID)
			}
		}
		if err == nil && len(shut) > 0 {
			err = kind.Service.Open(ctx, turn.by, turn.bring.ID, brought, shut)
		}
		if err != nil {
			if next, again, err := turn.host.again(ctx, turn.tries, err); again {
				return next, err
			}
			// It stays shut, for the person to open.
			turn.host.app.Logger().Warn("a reviewed part stayed shut", "bringIn", turn.bring.ID, "part", turn.part.N, "error", err)
		} else {
			in["opened_at"] = time.Now().UnixMilli()
		}
	}
	return bringInNext{}, keepBringInPart(turn.host.app, turn.part, in)
}

// opensReviewed says whether a thing that came in shut with a part Leafen
// reviewed is opened with no one asked: one that sends nothing outside, as far
// as anybody can say before it runs.
func opensReviewed(thing bringin.Held) bool {
	return thing.State == bringin.HeldShut && (thing.What == bringin.HeldFrame || len(thing.To) == 0 && !thing.Unsaid)
}

// failed is a turn its service didn't take: a no, which ends the part, or a
// failure, which is tried again a few times first.
func (turn bringInPartTurn) failed(cause error) (bringInNext, error) {
	if next, again, err := turn.host.again(context.Background(), turn.tries, cause); again {
		return next, err
	}
	turn.host.app.Logger().Warn("a part of a shared file wasn't imported", "bringIn", turn.bring.ID, "part", turn.part.N, "kind", turn.part.Kind, "error", cause)
	if turn.part.State == bringInPartChosen {
		return bringInNext{}, leavesBringInPart(turn.host.app, turn.part, cause)
	}
	why, err := keptJSON(bringInFailure(cause))
	if err != nil {
		return bringInNext{}, err
	}
	// What was made of it is put away first (clears).
	return bringInNext{}, keepBringInPart(turn.host.app, turn.part, dbx.Params{"failure_json": why, "turn_state": "", "brought_json": ""})
}

// again says whether a turn that failed is taken once more, and when.
func (host *bringInHost) again(ctx context.Context, tries int, cause error) (bringInNext, bool, error) {
	if ctx.Err() != nil {
		return bringInNext{}, true, ctx.Err()
	}
	if host.passes(cause) {
		return bringInNext{}, true, cause
	}
	if refusal := (*bringin.Refusal)(nil); errors.As(cause, &refusal) || errors.Is(cause, errBringInFileDamaged) || tries >= len(bringInTries) {
		return bringInNext{}, false, nil
	}
	return bringInNext{Rest: bringInTries[tries], Tried: true}, true, nil
}

// unsaid is what a part holds past what was said of it, nil for nothing.
func unsaid(said, there bringin.Contents) *bringin.Contents {
	more := bringin.Contents{Shut: map[bringin.HeldWhat]int{}}
	for _, file := range there.Risky {
		if !slices.Contains(said.Risky, file) {
			more.Risky = append(more.Risky, file)
		}
	}
	for _, count := range there.Counts {
		before := 0
		for _, each := range said.Counts {
			if each.Of == count.Of {
				before = each.N
			}
		}
		if count.N > before {
			more.Counts = append(more.Counts, bringin.Count{Of: count.Of, N: count.N - before})
		}
	}
	for what, n := range there.Shut {
		if n > said.Shut[what] {
			more.Shut[what] = n - said.Shut[what]
		}
	}
	if len(more.Risky)+len(more.Counts)+len(more.Shut) == 0 {
		return nil
	}
	return &more
}

// chosenRisky keeps of the risky files a person chose those that are the ones they were shown.
func chosenRisky(chosen string, shown, there []bringin.RiskyFile) (string, error) {
	take, err := readKept[[]string](chosen)
	if err != nil {
		return "", err
	}
	kept := []string{}
	for _, id := range take {
		if slices.ContainsFunc(there, func(file bringin.RiskyFile) bool { return file.ID == id && slices.Contains(shown, file) }) {
			kept = append(kept, id)
		}
	}
	return keptJSON(kept)
}

// leavesBringInPart ends a part nothing was made of, with why.
func leavesBringInPart(app core.App, part storedBringInPart, cause error) error {
	why, err := keptJSON(bringInFailure(cause))
	if err != nil {
		return err
	}
	return keepBringInPart(app, part, dbx.Params{"state": bringInPartLeft, "failure_json": why, "waits_json": "", "turn_state": "", "brought_json": ""})
}
