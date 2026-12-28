package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
)

// A background runner's item can end the server as a job's window can. The
// runners take up what waits as the server starts — the pages waiting for
// their search entries, for their reminders and mentions, for their saved
// changes to be merged — and an item whose work took the server past the
// memory its container allows ended it again at every start, nothing there
// to stop it, and everyone on the server cut off each time. So such an
// item's work runs in a window of the job windows' marks
// (jobs_window_marks.go), named by its runner and the item. An item whose
// window ended the server durableJobWindowStops times at about the same size
// — within half and twice it — is held: its mark stays through every start,
// its hold is logged once under a reference, and its runner does without its
// work as it does for a page larger than the server reads on its own
// (ygo_document_reach.go): search finds the page by its title and marks it
// partial, its reminders and mentions stay as they were made before, its
// saved changes stay unmerged, the page opening as it is. The item is tried
// again once it is half that size or smaller, or twice or larger, or once
// the server plans for more memory than when it ended there. An item someone
// asked for — an import, an export — isn't kept waiting for that: they are
// told that it stopped, and its hold is let go of then, for them to have it
// go on (account.Checks.BeginAsked).

var runnerItemWindowKey = regexp.MustCompile(`^[a-z]{1,24}\.[A-Za-z0-9_-]{1,128}$`)

// heldItemError is the error of an item held from its work: what a defect
// stopped, to the runners that rest such an item (panicReference).
type heldItemError struct{ key, reference string }

func (held *heldItemError) Error() string {
	return fmt.Sprintf("%s is set aside: the server ended in its work again and again, logged as %s", held.key, held.reference)
}

// Is has a service know its item's hold by account's own error.
func (held *heldItemError) Is(target error) bool { return target == account.ErrSetAside }

// itemHeld says whether err is an item's hold.
func itemHeld(err error) bool {
	var held *heldItemError
	return errors.As(err, &held)
}

// sameItemSize says whether an item of size bytes is still the work its
// mark was left by: more than half and less than twice that size.
func sameItemSize(mark durableJobWindowMark, size int64) bool {
	return size*2 > mark.Size && size < mark.Size*2
}

// takeItemMark takes up an item's mark the server found as it started: a
// held one stays held, unless the server now plans for more memory; any
// other is one more end of its window, the last of durableJobWindowStops
// holding it. What it finds goes to the server's log and, outside
// development, to its own output, as a job's failure does.
func (marks *durableJobWindowMarks) takeItemMark(app core.App, key string, mark durableJobWindowMark) {
	if mark.outgrown() {
		_ = os.Remove(filepath.Join(marks.folder, key+".json"))
		if mark.Held {
			marks.letGo = append(marks.letGo, key)
		}
		logItemWindow(app, slog.LevelWarn, "a background item held for ending the server is tried again: the server has more memory now",
			"item", key)
		return
	}
	if !mark.Held {
		mark.Ends++
		logItemWindow(app, slog.LevelWarn, "the server ended during a background item's work", "item", key, "times", mark.Ends)
		if mark.Ends < durableJobWindowStops {
			_ = os.Remove(filepath.Join(marks.folder, key+".json"))
			marks.ended[key] = mark
			return
		}
		mark.Held, mark.Reference = true, newDiagnosticReference()
		marks.write(key, mark)
		again := "it is set aside until it is half or twice its size, or the server has more memory"
		if mark.Asked {
			again = "it stops, and is tried again once whoever asked for it has it go on"
		}
		logItemWindow(app, slog.LevelError, "a background item's work ended the server again and again; "+again,
			"item", key, "bytes", mark.Size, "times", mark.Ends, "diagnosticReference", mark.Reference)
	}
	marks.ended[key] = mark
}

func logItemWindow(app core.App, level slog.Level, message string, attributes ...any) {
	app.Logger().Log(context.Background(), level, message, attributes...)
	if !app.IsDev() {
		productionDiagnosticLogger.Log(context.Background(), level, message, attributes...)
	}
}

// outgrown says whether the server plans for more memory now than when the
// item's mark was left.
func (mark durableJobWindowMark) outgrown() bool {
	limit, _ := serverMemoryLimit()
	return mark.Memory > 0 && limit > mark.Memory
}

// beginItem marks the work of a runner's item of size bytes as under way,
// and gives what takes the mark away as it ends; a held item's work doesn't
// begin, its error saying so (heldItemError). The hold of one someone asked
// for ends as it is told: its next window counts anew.
func (marks *durableJobWindowMarks) beginItem(runner, id string, size int64, asked bool) (func(), error) {
	key, size := runner+"."+id, max(size, 1)
	if marks == nil || !runnerItemWindowKey.MatchString(key) {
		return func() {}, nil
	}
	marks.mu.Lock()
	mark, found := marks.ended[key]
	if found && !sameItemSize(mark, size) {
		delete(marks.ended, key)
		found = false
	}
	marks.mu.Unlock()
	if found && mark.Held {
		if asked {
			marks.letGoOf(key)
		}
		return func() {}, &heldItemError{key: key, reference: mark.Reference}
	}
	if !found {
		mark = durableJobWindowMark{Size: size, Asked: asked}
	}
	mark.Memory, _ = serverMemoryLimit()
	// A held mark whose item changed in size is written over: the window's
	// own mark, taken away as it ends.
	return marks.write(key, mark), nil
}

// letGoOf takes an item's hold away.
func (marks *durableJobWindowMarks) letGoOf(key string) {
	marks.mu.Lock()
	delete(marks.ended, key)
	marks.mu.Unlock()
	_ = os.Remove(filepath.Join(marks.folder, key+".json"))
}

// serviceWindows are a service's checks with windows of its own for its
// background work (account.Checks.Begin): every service mounted has them, its
// items named after it, so that no two services' are one.
func serviceWindows(app core.App, checks account.Checks, service string) account.Checks {
	checks.Window = func(work, item string, size int64, asked bool) (func(), error) {
		return serverWindowMarks(app).beginItem(service+work, item, size, asked)
	}
	return checks
}

// The runners whose items have windows, as their marks name them. A
// service's are named by itself (serviceWindows).
const (
	runnerItemSearch         = "search"
	runnerItemReminders      = "reminders"
	runnerItemMerge          = "merge"
	runnerItemMergeStructure = "mergestructure"
)

// queueLetGoAgain has each item whose hold the start let go of made again
// by its runner, once and behind the caller: what was made without its
// work — a page's search entry of its title, its reminders as they were —
// is made whole now, and a merge waits no longer.
func (marks *durableJobWindowMarks) queueLetGoAgain(app core.App) {
	marks.againOnce.Do(func() {
		if len(marks.letGo) == 0 {
			return
		}
		keys := append([]string(nil), marks.letGo...)
		serverBackgroundOf(app).run("background items tried again", func(ctx context.Context) {
			for _, key := range keys {
				runner, id, _ := strings.Cut(key, ".")
				if err := queueRunnerItemAgain(ctx, app, runner, id); err != nil {
					app.Logger().Warn("a background item couldn't be queued again", "item", key, "error", err)
				}
			}
		})
	})
}

// queueRunnerItemAgain puts an item back among those its runner waits on.
func queueRunnerItemAgain(ctx context.Context, app core.App, runner, id string) error {
	switch runner {
	case runnerItemSearch:
		_, err := app.DB().NewQuery(`
			INSERT INTO {{leafen_search_dirty}} ([[page_id]], [[workspace_id]], [[version]], [[enqueued_at]])
			SELECT [[page_id]], [[workspace_id]], 1, {:now} FROM {{leafen_search_pages}} WHERE [[page_id]] = {:id}
			ON CONFLICT ([[page_id]]) DO UPDATE SET [[version]] = [[leafen_search_dirty]].[[version]] + 1,
				[[enqueued_at]] = excluded.[[enqueued_at]]
		`).WithContext(ctx).Bind(dbx.Params{"id": id, "now": time.Now().UnixMilli()}).Execute()
		if err == nil {
			wakeWorkspaceSearchIndexer(app)
		}
		return err
	case runnerItemReminders:
		return markReminderPagesDirty(ctx, app, []string{id}, time.Now())
	case runnerItemMerge, runnerItemMergeStructure:
		stream := ygoCollaborationStream
		if runner == runnerItemMergeStructure {
			stream = ygoStructuralStream
		}
		_, err := app.DB().NewQuery(`UPDATE {{` + stream.head + `}} SET [[next_attempt_at]] = 0
			WHERE [[room]] = {:id} AND [[compaction_status]] = 'pending'`).WithContext(ctx).Bind(dbx.Params{"id": id}).Execute()
		return err
	}
	return nil
}

// beginRunnerItem is beginItem on the server's marks.
func beginRunnerItem(app core.App, runner, id string, size int64) (func(), error) {
	return serverWindowMarks(app).beginItem(runner, id, size, false)
}
