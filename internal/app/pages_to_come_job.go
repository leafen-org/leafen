package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const (
	// pagesToComeAtOnce is how many copies the job has made at a time; each is
	// a page duplication of its own, whose steps take turns with one another's.
	pagesToComeAtOnce = 4
	// pagesToComeTurn is how long a turn begins pages before it lets others'
	// work go on.
	pagesToComeTurn = 250 * time.Millisecond
	// pagesToComeLook is how long the job waits for the copies under way.
	pagesToComeLook = 50 * time.Millisecond
	// pageToComeTries is how many times a page that failed otherwise than by a
	// refusal is tried.
	pageToComeTries = 3
	// pagesToComeBesideWait is how long a copy waits for one made beside it
	// that isn't asked for yet: the page that pasted them, which asks, may be
	// gone.
	pagesToComeBesideWait = 30 * time.Second
)

// pageToComeOutcome is what became of an item at a look.
type pageToComeOutcome uint8

const (
	// pageToComeDone: it is there, or its place was taken away meanwhile.
	pageToComeDone pageToComeOutcome = iota
	// pageToComeLink: its place is a link to the page from now on, none of
	// it left out: the page isn't in the trash any more.
	pageToComeLink
	pageToComeCopied
	pageToComeWaits
	pageToComeLeft
)

// pagesToComeTurnOf is one turn of the job.
type pagesToComeTurnOf struct {
	app      core.App
	ygo      *pocketBaseYgoPersistence
	job      storedJob
	items    []pageToComeItem
	progress pagesToComeProgress
	// links are the places this turn made plain links of, whose page's
	// readers hear of it with the turn's end.
	links []string
	wait  time.Duration
}

// applyPagesToComeJob takes the job one turn on: it settles the copies made
// since, begins those next, and waits, or ends.
func (r *durableJobRunner) applyPagesToComeJob(job storedJob) error {
	payload, progress, err := decodePagesToCome(job.PayloadJSON, job.Cursor)
	if err != nil {
		return err
	}
	turn := &pagesToComeTurnOf{app: r.app, ygo: r.ygo, job: job, items: payload.Items, progress: progress}
	begun := []pageToComeCopying{}
	for _, copying := range progress.Begun {
		outcome, err := turn.settle(copying)
		if err != nil {
			return err
		}
		if outcome == pageToComeWaits {
			begun = append(begun, copying)
		}
	}
	for until := time.Now().Add(pagesToComeTurn); turn.progress.Next < len(turn.items) && len(begun) < pagesToComeAtOnce && time.Now().Before(until); {
		index := turn.progress.Next
		outcome, copyJobID, err := turn.bring(index)
		if err != nil {
			if outcome, err = turn.failed(index, err); err != nil {
				return err
			}
		}
		if outcome == pageToComeWaits {
			break
		}
		if outcome == pageToComeCopied {
			begun = append(begun, pageToComeCopying{Item: index, JobID: copyJobID})
		}
		turn.count(index, outcome)
		turn.progress.Next, turn.progress.Tries, turn.wait = index+1, 0, 0
	}
	turn.progress.Begun = begun
	if turn.progress.Next >= len(turn.items) && len(begun) == 0 {
		if err := turn.name(); err != nil {
			return err
		}
	}
	return turn.save()
}

// count keeps what an item's end says of it: a link its place stays.
func (turn *pagesToComeTurnOf) count(index int, outcome pageToComeOutcome) {
	if outcome == pageToComeLink || outcome == pageToComeLeft && !turn.items[index].Asked.Moves {
		turn.links = append(turn.links, turn.items[index].BlockID)
	}
	if outcome == pageToComeLeft && !turn.items[index].Asked.Moves {
		turn.progress.Left.Linked++
	}
}

// failed is what becomes of an item whose try ended in an error: one the
// store gave is the turn's, another is tried again shortly, and past its
// tries the item is left out.
func (turn *pagesToComeTurnOf) failed(index int, failure error) (pageToComeOutcome, error) {
	if sqliteOperationalErrorClass(failure) != sqliteOperationalNone {
		return pageToComeWaits, failure
	}
	if turn.progress.Tries++; turn.progress.Tries < pageToComeTries {
		turn.wait = time.Second
		return pageToComeWaits, nil
	}
	item := turn.items[index]
	turn.app.Logger().Warn("page to come not made", "page", turn.job.PageID, "source", item.SourcePageID, "error", failure)
	return turn.leave(index)
}

// settle looks at a copy begun: under way it waits, and done the page stands
// in its place, or goes with it where that was taken away meanwhile.
func (turn *pagesToComeTurnOf) settle(copying pageToComeCopying) (pageToComeOutcome, error) {
	job, err := loadPageDuplicationJobByID(turn.app, copying.JobID, "")
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return pageToComeWaits, err
	}
	if err == nil && job.Status == durableJobStatusQueued {
		return pageToComeWaits, nil
	}
	if err != nil || job.Status != durableJobStatusCompleted || job.Phase != pageDuplicationPhaseCompleted {
		outcome, err := turn.leave(copying.Item)
		if err == nil {
			turn.count(copying.Item, outcome)
		}
		return outcome, err
	}
	if err := turn.placed(copying.Item); err != nil {
		return pageToComeWaits, err
	}
	return pageToComeDone, nil
}

// name has the blocks that came beside the copies — a button, the lines in
// one block with a copy — name them once all of them are there, those beside
// the same blocks together.
func (turn *pagesToComeTurnOf) name() error {
	beside := map[string][]string{}
	for index := turn.progress.Named; index < turn.progress.Next; index++ {
		if len(turn.items[index].Asked.NamedIn) == 0 {
			continue
		}
		copying, err := loadStoredJobByRequest(turn.app, turn.job.Owner, pageToComeRequestID(turn.job.ID, index))
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		if copying.Status == durableJobStatusCompleted {
			key := strings.Join(turn.items[index].Asked.NamedIn, "\x00")
			beside[key] = append(beside[key], copying.ID)
		}
	}
	turn.progress.Named = turn.progress.Next
	for _, key := range slices.Sorted(maps.Keys(beside)) {
		within := map[string]struct{}{}
		for _, id := range strings.Split(key, "\x00") {
			within[id] = struct{}{}
		}
		if err := nameCopiesInBlocks(turn.app, turn.job.Owner, turn.job.PageID, within, beside[key]); err != nil {
			if sqliteOperationalErrorClass(err) != sqliteOperationalNone {
				return err
			}
			turn.app.Logger().Warn("copied pages not named beside them", "page", turn.job.PageID, "error", err)
		}
	}
	return nil
}

// save keeps where the job is, with what its page's readers hear of it, and
// ends it once nothing is left; items added meanwhile keep it going.
func (turn *pagesToComeTurnOf) save() error {
	progress := turn.progress
	cursor, err := json.Marshal(progress)
	if err != nil {
		return err
	}
	done := progress.Next >= len(turn.items) && len(progress.Begun) == 0
	if turn.wait == 0 && len(progress.Begun) > 0 {
		turn.wait = pagesToComeLook
	}
	now := time.Now().UTC()
	return turn.app.RunInTransaction(func(txApp core.App) error {
		if _, err := txApp.DB().NewQuery(`
			UPDATE {{leafen_jobs}}
			SET [[cursor]]={:cursor}, [[processed_items]]={:processed}, [[not_before]]={:notBefore}, [[updated]]={:updated},
				[[chunk_count]]=[[chunk_count]]+1,
				[[status]]=CASE WHEN {:done} AND [[total_items]]={:total} THEN 'completed' ELSE [[status]] END,
				[[error_code]]=CASE WHEN {:done} AND [[total_items]]={:total} THEN {:code} ELSE '' END
			WHERE [[id]]={:id} AND [[status]]='queued'
		`).Bind(dbx.Params{
			"cursor": string(cursor), "processed": progress.Next - len(progress.Begun) - progress.Left.count(),
			"notBefore": now.Add(turn.wait).UnixMilli(), "updated": now.UnixMilli(),
			"done": done, "total": len(turn.items), "code": progress.Left.code(), "id": turn.job.ID,
		}).Execute(); err != nil || len(turn.links) == 0 {
			return err
		}
		return tellPlacesArePlainLinks(txApp, turn.job.PageID, turn.links)
	})
}
