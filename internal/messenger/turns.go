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

// claimInTurns gives what someone brought over wrote and did to a person
// here (store.Writer.Claim) as many rows a write as fit in turnAtMost, so
// that one who wrote for years doesn't keep everyone else from writing as
// long as it takes. It goes on to the end once asked; stopped meanwhile —
// the server ending — it goes on from where it was when asked again.
func claimInTurns(ctx context.Context, data *store.Store, imported, person int64) error {
	ctx = context.WithoutCancel(ctx)
	for step := range store.ClaimSteps {
		for done := false; !done; {
			if err := data.Write(ctx, func(writer *store.Writer) error {
				done = false
				for began := time.Now(); !done && time.Since(began) < turnAtMost; {
					moved, err := writer.ClaimSome(step, imported, person, claimedAtOnce)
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
	return data.Write(ctx, func(writer *store.Writer) error { return writer.ClaimRest(imported, person) })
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
