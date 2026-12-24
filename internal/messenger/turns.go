package messenger

import (
	"context"
	"time"

	"leafen.org/leafen/internal/messenger/store"
)

// turnAtMost is about how long one write of a long run — an import, old
// messages let go of — holds the file, for which everyone else's writes
// wait: a few hundred messages at once took a slow server most of a second.
const turnAtMost = 20 * time.Millisecond

// inTurns writes count things of a long run, put writing the one at an
// index, as many in one write as fit in turnAtMost (oldAtOnce at most);
// those who wait to write do so between. wrote, where given, hears of each
// write once it is kept.
func inTurns(ctx context.Context, data *store.Store, count int, put func(writer *store.Writer, at int) error, wrote func() error) error {
	return inTurnsEnding(ctx, data, count, put, nil, wrote)
}

// claimInTurns gives what someone brought over wrote and did to who they
// are here, a turn at a time, then has whatever names them name the person:
// the messages one by one, the rest in the last write, the canvases as they
// are edited. Stopped halfway, it is asked again and goes on with the rest.
func (w *web) claimInTurns(ctx context.Context, data *store.Store, imported, person store.User) error {
	ctx = context.WithoutCancel(ctx)
	for step := range store.ClaimSteps {
		for done := false; !done; {
			if err := data.Write(ctx, func(writer *store.Writer) error {
				done = false
				for began := time.Now(); !done && time.Since(began) < turnAtMost; {
					moved, err := writer.ClaimSome(step, imported.PK, person.PK, claimedAtOnce)
					if err != nil {
						return err
					}
					done = moved < claimedAtOnce
				}
				return nil
			}); err != nil {
				return err
			}
		}
	}
	naming, err := data.Naming(ctx, imported.ID)
	if err != nil {
		return err
	}
	if err := inTurns(ctx, data, len(naming), func(writer *store.Writer, at int) error {
		return writer.NameAs(naming[at], imported.ID, person.ID)
	}, nil); err != nil {
		return err
	}
	claimed := store.Claimed{}
	if err := data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.ClaimRest(imported.PK, person.PK); err != nil {
			return err
		}
		claimed, err = writer.ClaimBrought(imported.PK, person.PK)
		return err
	}); err != nil {
		return err
	}
	w.inviteesInCanvases(ctx, []store.Claimed{claimed})
	return nil
}

// claimedAtOnce is how many rows of a claim are moved at once, as many
// times as fit in a write's turn.
const claimedAtOnce = 50

// inTurnsEnding is inTurns with end, where given, closing each write: what
// it notes is kept with the things of that write, or neither is.
func inTurnsEnding(ctx context.Context, data *store.Store, count int, put func(writer *store.Writer, at int) error,
	end func(writer *store.Writer) error, wrote func() error) error {
	for next := 0; next < count; {
		if err := ctx.Err(); err != nil {
			return err
		}
		from := next
		if err := data.Write(ctx, func(writer *store.Writer) error {
			for began := time.Now(); next < count && next-from < oldAtOnce && (next == from || time.Since(began) < turnAtMost); next++ {
				if err := put(writer, next); err != nil {
					return err
				}
			}
			if end != nil {
				return end(writer)
			}
			return nil
		}); err != nil {
			return err
		}
		if wrote != nil {
			if err := wrote(); err != nil {
				return err
			}
		}
	}
	return nil
}
