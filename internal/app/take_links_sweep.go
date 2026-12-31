package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
)

const takeLinkSweepEvery = time.Hour

// takeLinkWorkSince is when this server's process began: what was being made
// before it is no one's any more, a data folder having one server at a time.
var takeLinkWorkSince = time.Now()

// startTakeLinkSweep sweeps as the server starts and each hour, until it stops.
func startTakeLinkSweep(event *core.ServeEvent) {
	ctx, stop := context.WithCancel(context.Background())
	event.App.OnTerminate().Bind(&hook.Handler[*core.TerminateEvent]{Id: "leafenTakeLinkSweep", Func: func(ended *core.TerminateEvent) error {
		stop()
		takeLinkPacks.end()
		return ended.Next()
	}})
	startTakeLinkSites(ctx, event.App)
	go runGuardedLoop(ctx, event.App, "take link sweep", make(chan struct{}), func(ctx context.Context, done chan struct{}) {
		defer close(done)
		ticker := time.NewTicker(takeLinkSweepEvery)
		defer ticker.Stop()
		for {
			if err := sweepTakeLinks(event.App, time.Now()); err != nil {
				event.App.Logger().Warn("take links weren't swept", "error", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	})
}

// takeLinksKeep are the files the links hold now and their bytes, for the
// server's usage; none where there are none.
func takeLinksKeep(app core.App) (*administratorTakeLinks, error) {
	keep := &administratorTakeLinks{}
	if err := app.DB().NewQuery(`SELECT COUNT(*),COALESCE(SUM([[file_bytes]]),0) FROM (SELECT [[file_bytes]] FROM {{leafen_take_links}} WHERE [[file_key]]!=''
		UNION ALL SELECT [[file_bytes]] FROM {{leafen_take_link_kept}})`).Row(&keep.Files, &keep.Bytes); err != nil || keep.Files == 0 {
		return nil, err
	}
	return keep, nil
}

// sweepTakeLinks takes away the files no link gives — one turned off while
// its file was open, one whose maker's account is gone, what a server that
// stopped had begun — and says of a link whose making ended without a word,
// as a server that ended in it again and again gives it up, that it wasn't made.
func sweepTakeLinks(app core.App, now time.Time) error {
	lost, err := json.Marshal(takeLinkSaid{Code: errorCodeTakeLinkFailed})
	if err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(`UPDATE {{leafen_take_links}} SET [[state]]=CASE [[file_key]] WHEN '' THEN 'failed' ELSE 'on' END,[[error_code]]={:why},[[updated]]={:now}
		WHERE [[state]]='packing' AND NOT EXISTS (SELECT 1 FROM {{leafen_jobs}} [[job]] WHERE [[job]].[[kind]]={:kind} AND [[job]].[[status]]='queued'
			AND [[job]].[[owner]]={{leafen_take_links}}.[[owner]] AND json_extract([[job]].[[payload_json]],'$.linkId')={{leafen_take_links}}.[[id]])`).
		Bind(dbx.Params{"why": string(lost), "kind": takeLinkJobKind, "now": now.UnixMilli()}).Execute(); err != nil {
		return err
	}
	return errors.Join(sweepKeptTakeLinks(app, now), sweepRefusedTakeLinks(app, now), sweepTakeLinkFiles(app, now), sweepTakeLinkWork(app, takeLinkWorkSince))
}

// takeLinkRefused is since when each link's maker was found unable to share
// what it gives, at every sweep since.
var takeLinkRefused = struct {
	sync.Mutex
	since map[string]time.Time
}{since: map[string]time.Time{}}

// takeLinkRefusedFor is how long that is before the link's file goes: long
// enough for a setting turned off and on again to leave the link as it was.
const takeLinkRefusedFor = 24 * time.Hour

// sweepRefusedTakeLinks takes away the file of a link that gives nothing for
// good, its thing deleted, say, with the workspace it was in: the link stays
// its maker's to see, and says it has to be made again.
func sweepRefusedTakeLinks(app core.App, now time.Time) error {
	links := []storedTakeLink{}
	if err := app.DB().NewQuery(`SELECT ` + takeLinkColumns + ` FROM {{leafen_take_links}} WHERE [[file_key]]!='' AND [[state]]='on'`).All(&links); err != nil {
		return err
	}
	takeLinkRefused.Lock()
	defer takeLinkRefused.Unlock()
	refused := map[string]time.Time{}
	var failed error
	for _, link := range links {
		// A link whose maker's account is closed for now, or whose service is
		// off, isn't refused: it gives again as they are back.
		standing, err := takeLinkStandingOf(context.Background(), app, link)
		if err != nil || !standing.Refused && (standing.Stopped == nil || link.Follows != takeLinkWithSite) {
			failed = errors.Join(failed, err)
			continue
		}
		since, known := takeLinkRefused.since[link.ID]
		if !known {
			since = now
		}
		if now.Sub(since) < takeLinkRefusedFor {
			refused[link.ID] = since
			continue
		}
		if err := loseTakeLinkFile(app, link); err != nil {
			failed = errors.Join(failed, err)
			continue
		}
		failed = errors.Join(failed, removeTakeLinkFile(app, link.FileKey))
	}
	takeLinkRefused.since = refused
	return failed
}

// sweepKeptTakeLinks takes away the files kept past their hour.
func sweepKeptTakeLinks(app core.App, now time.Time) error {
	files := []string{}
	if err := app.RunInTransaction(func(txApp core.App) (err error) {
		files, err = dropTakeLinkKept(txApp, `[[until]]<={:now}`, dbx.Params{"now": now.UnixMilli()})
		return err
	}); err != nil {
		return err
	}
	removeTakeLinkFiles(app, files...)
	return nil
}

func sweepTakeLinkFiles(app core.App, now time.Time) error {
	entries, err := os.ReadDir(takeLinkFolder(app))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	// Read after the folder: a file made meanwhile is a link's by then.
	given := []string{}
	if err := app.DB().NewQuery(`SELECT [[file_key]] FROM {{leafen_take_links}} WHERE [[file_key]]!='' UNION SELECT [[file_key]] FROM {{leafen_take_link_kept}}`).Column(&given); err != nil {
		return err
	}
	var failed error
	for _, entry := range entries {
		if !takeLinkFilePattern.MatchString(entry.Name()) || slices.Contains(given, entry.Name()) {
			continue
		}
		// One just made: its link is about to say so.
		if info, err := entry.Info(); err == nil && now.Sub(info.ModTime()) > time.Minute {
			failed = errors.Join(failed, os.Remove(filepath.Join(takeLinkFolder(app), entry.Name())))
		}
	}
	return failed
}

func sweepTakeLinkWork(app core.App, before time.Time) error {
	place := dataDiskWorkFolder(app.DataDir())
	entries, err := os.ReadDir(place)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var failed error
	for _, entry := range entries {
		if info, err := entry.Info(); err == nil && entry.IsDir() && strings.HasPrefix(entry.Name(), takeLinkWorkPrefix) && info.ModTime().Before(before) {
			failed = errors.Join(failed, os.RemoveAll(filepath.Join(place, entry.Name())))
		}
	}
	return failed
}
