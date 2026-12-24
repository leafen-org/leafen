//go:build !leafen_noapps

package app

import (
	"context"
	"errors"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An administrator, or their agent, looks for the installed apps' new
// versions now rather than at the server's own next look: every catalog read
// from an address is read again, the versions that come by themselves come
// (app_platform_self_update_pass.go), and the answer is the catalogs' list as
// it then is — each catalog with when it was read and why it couldn't be, and
// each newer version with whether it comes or what it waits for.

const (
	// appCatalogReadJustNow is how lately a catalog was read not to be read again: several people pressing one after another read it once.
	appCatalogReadJustNow = 10 * time.Second
	// appUpdatesLookWait is how long the answer waits for the look: one that brings a large package goes on after it.
	appUpdatesLookWait = 10 * time.Second
)

// errAppUpdatesOutwardOff is a look on a server that reads no list, its outside connections off.
var errAppUpdatesOutwardOff = errors.New("the server's outside connections are off")

func checkAppUpdates(ctx context.Context, app core.App, now time.Time) error {
	catalogs, err := loadAppCatalogs(app)
	if err != nil {
		return err
	}
	var reading sync.WaitGroup
	asked, refused := 0, 0
	for _, catalog := range catalogs {
		if catalog.Source != "url" {
			continue
		}
		asked++
		if outwardURLRefused(catalog.URL) != nil {
			refused++
			continue
		}
		reading.Go(func() {
			// dropped error: the catalog keeps why it couldn't be read (last_error), which the answer says
			_ = guardedError(app, "app catalog read", func() error {
				return appCatalogReads.once(catalog.ID, func() error { return readAppCatalogUnlessJustRead(app, catalog.ID, now) })
			})
		})
	}
	if asked > 0 && refused == asked {
		return errAppUpdatesOutwardOff
	}
	reading.Wait()
	if err := applyAppCatalogRevocations(app, now); err != nil {
		return err
	}
	wait := time.NewTimer(appUpdatesLookWait)
	defer wait.Stop()
	select {
	case <-lookForAppUpdates():
	case <-wait.C:
	case <-ctx.Done():
	}
	return nil
}

// readAppCatalogUnlessJustRead reads a catalog again unless one who asked a moment before had it read.
func readAppCatalogUnlessJustRead(app core.App, catalogID string, now time.Time) error {
	catalog, err := loadAppCatalog(app, catalogID)
	if err != nil {
		return err
	}
	if catalog.LastError == "" && now.Sub(time.UnixMilli(catalog.FetchedAt)) < appCatalogReadJustNow {
		return nil
	}
	return readAppCatalogAgain(app, catalog, now)
}

// appCatalogReads are the catalogs being read now.
var appCatalogReads = catalogReads{under: map[string]*catalogRead{}}

type catalogReads struct {
	mu    sync.Mutex
	under map[string]*catalogRead
}

type catalogRead struct {
	over chan struct{}
	err  error
}

// once reads a catalog, or waits for the read of it under way and answers what came of that.
func (reads *catalogReads) once(id string, read func() error) error {
	reads.mu.Lock()
	if under := reads.under[id]; under != nil {
		reads.mu.Unlock()
		<-under.over
		return under.err
	}
	mine := &catalogRead{over: make(chan struct{}), err: errors.New("the catalog's read ended unfinished")}
	reads.under[id] = mine
	reads.mu.Unlock()
	defer func() {
		reads.mu.Lock()
		delete(reads.under, id)
		reads.mu.Unlock()
		close(mine.over)
	}()
	mine.err = read()
	return mine.err
}
