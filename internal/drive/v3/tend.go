package v3

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"leafen.org/leafen/internal/drive/guarded"
	"leafen.org/leafen/internal/drive/store"
)

// The drive's upkeep: what stayed in the trash thirty days goes for good,
// and versions no longer kept go. It runs at most once an hour, on the first
// request after the hour, beside it, so a drive no one opens keeps its trash
// until someone does, and a failure or a panic in it never reaches a request.

const tendEvery = time.Hour

type tending struct {
	mutex sync.Mutex
	last  time.Time
	busy  bool
}

func (api *API) tendIfDue() {
	api.tended.mutex.Lock()
	due := !api.tended.busy && time.Since(api.tended.last) >= tendEvery
	if due {
		api.tended.busy = true
	}
	api.tended.mutex.Unlock()
	if !due {
		return
	}
	go func() {
		defer func() {
			guarded.Note("tending the drive", recover())
			api.tended.mutex.Lock()
			api.tended.busy, api.tended.last = false, time.Now()
			api.tended.mutex.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		_ = api.Tend(ctx, time.Now())
		// What waits for the index — texts a migration asked to read again,
		// a read put off after a failure — goes on with the first request
		// and each hour's upkeep, not only after the next change.
		api.indexSoon()
	}()
}

// A long piece of work — emptying a large trash, deleting or bringing back
// a folder of thousands, giving a drive away — writes in turns, paced so it
// stays out of others' way. The drive has one connection, and a request asks
// it many times over (a list reads, then asks each item's role): without
// standing aside, the work's next write takes the connection at each of
// those asks, and the request waits for the whole work.

// requests counts the drive's requests from people and their agents: how
// many are running, and when the last came (UnixNano).
type requests struct {
	active, last atomic.Int64
}

// inRequest marks the context of a request the drive is answering.
type inRequest struct{}

// quietFor is how long no other request of a person or an agent has come
// before a long piece of work takes larger turns, and asideMost the longest
// it stands aside at once for requests that are running (pace).
const (
	quietFor  = time.Second
	asideMost = 250 * time.Millisecond
)

// pace keeps a long piece of work out of others' way only when there are
// others. Between its writes it looks at the requests of people and agents
// besides the one the work answers. When one is running and the connection
// that writes was waited for meanwhile (database/sql's wait count: the
// request had something to write while the work held it), the work stands aside
// until those requests end — at most asideMost, so it still moves under a
// stream of them — and goes on in its smallest turn. When one is running
// without waiting (a long download), or one came in the last second
// (quietFor), it goes on at once in its smallest turn, so the next waits
// little. When the drive has been quiet, it goes on with a turn twice as
// large, up to its largest: alone, the work runs nearly as fast as one long
// write. The drive's own background work (reading texts, upkeep) isn't a
// request and doesn't hold it back.
type pace struct {
	db                *store.DB
	counted           *requests
	seen, own, waits  int64
	turn, least, most int
}

func newPace(ctx context.Context, db *store.DB, counted *requests, least, most int) *pace {
	p := &pace{db: db, counted: counted, seen: counted.last.Load(), waits: db.Writes().Stats().WaitCount, turn: least, least: least, most: most}
	if ctx.Value(inRequest{}) != nil {
		p.own = 1
	}
	return p
}

// size is how many items the next turn takes.
func (p *pace) size() int {
	return p.turn
}

// next goes between two turns.
func (p *pace) next(ctx context.Context) error {
	others := func() bool { return p.counted.active.Load() > p.own }
	waited := p.db.Writes().Stats().WaitCount > p.waits
	switch {
	case others() && waited:
		p.turn = p.least
		for until := time.Now().Add(asideMost); others() && time.Now().Before(until); {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(2 * time.Millisecond):
			}
		}
	case others():
		p.turn = p.least
	case p.counted.last.Load() != p.seen && time.Since(time.Unix(0, p.counted.last.Load())) < quietFor:
		p.turn = p.least
	default:
		p.turn = min(p.turn*2, p.most)
	}
	p.waits = p.db.Writes().Stats().WaitCount
	return ctx.Err()
}

// Tend does the drive's upkeep as of now.
func (api *API) Tend(ctx context.Context, now time.Time) error {
	cutoff := now.Add(-trashKept).UTC().Format(timeLayout)
	if err := api.removeInTurns(ctx, member{}, `SELECT id FROM files WHERE trashed = 1 AND explicitly_trashed = 1 AND trashed_time < ?`,
		cutoff); err != nil {
		return err
	}
	// Each part works in short writes that stand aside for people (pace); one
	// that fails leaves the rest to go on, and itself to the next hour.
	var failed []error
	for _, part := range []func(context.Context, time.Time) error{api.purgeDrives, api.forgetPurged, api.pruneRevisions, api.forgetContents,
		api.forgetThumbnails, api.forgetCopies, api.forgetImports, api.dropOldUploads, api.purgeSpam, api.forgetLog, api.forgetAlerts, api.tendSignatures,
		api.expireKept, api.forgetVersions, api.forgetExports, api.forgetMatters, api.forgetChannels, api.forgetMedia, api.queueDigests,
		api.forgetShut, api.forgetWaiting} {
		if err := part(ctx, now); err != nil {
			failed = append(failed, err)
		}
	}
	return errors.Join(failed...)
}
