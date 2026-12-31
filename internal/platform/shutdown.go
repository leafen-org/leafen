package platform

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"leafen.org/leafen/internal/approoms"
)

// The platform's part of the server's stop (app.Service.Shutdown;
// 2026-12-14: the stop waited for the server's own file's writes alone, and
// an app's action — its worker writing the app's file by several calls — or
// a scheduled run could be cut halfway as the program ended): requests under
// way and scheduled runs end before the server's listener closes, and no
// scheduled run starts once the stop began, until a server started again in
// the same program opens platform.db again. A run cut all the same, past the
// stop's time, is marked failed as the platform starts again
// (startSchedules).

// underWay counts the platform's requests and scheduled runs under way.
type underWay struct {
	count atomic.Int64
}

// countedWhileServed counts a request while it is served.
func (service *Service) countedWhileServed(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		service.under.count.Add(1)
		defer service.under.count.Add(-1)
		next.ServeHTTP(response, request)
	})
}

// running counts a scheduled run while it runs, or says the stop began, or
// the server holds its own work, and it doesn't start.
func (service *Service) running() (done func(), started bool) {
	if service.openings.Now().Over() || service.held() {
		return func() {}, false
	}
	service.under.count.Add(1)
	return func() { service.under.count.Add(-1) }, true
}

// Shutdown waits for the requests and runs under way to end, until ctx ends.
// The rooms' sockets, which would stay as long as people do, are cut first:
// their screens come back by themselves once the server is on again, to the
// rooms as they stood (room_book.go), and none is let in meanwhile (restarts).
func (service *Service) Shutdown(ctx context.Context) error {
	service.openings.Now().Stop()
	service.rooms.Close(func(approoms.Grant) bool { return true })
	for service.under.count.Load() > 0 {
		select {
		case <-ctx.Done():
			return fmt.Errorf("apps: %d requests and scheduled runs still under way as the server stopped", service.under.count.Load())
		case <-time.After(20 * time.Millisecond):
		}
	}
	// What the kept rooms took is written, their screens cut off (rooms_kept.go),
	// and what the webhooks refused, which was only counted (hook_refused.go).
	service.kept.settle("")
	_ = service.hookRefusals.Keep()
	return nil
}

// restarts says the server's stop began: a room opened now would be cut again
// at once.
func (service *Service) restarts(response http.ResponseWriter) bool {
	if !service.openings.Now().Over() {
		return false
	}
	response.Header().Set("Retry-After", "5")
	refuse(response, http.StatusServiceUnavailable, "room_failed", "The server is starting again; try in a moment.")
	return true
}

// closesAtOnce is how many apps' files close beside each other: each puts what
// its log holds in the file and has the disk keep it, and one after another
// those of a server with some twenty apps took longer than a stop waits.
const closesAtOnce = 8

// closeAppData closes every installed app's file, each once its turn is free.
func (service *Service) closeAppData(ctx context.Context) []error {
	var mu sync.Mutex
	var closing sync.WaitGroup
	failures, room := []error{}, make(chan struct{}, closesAtOnce)
	for _, app := range service.installedApps() {
		if app.data == nil {
			continue
		}
		closing.Go(func() {
			room <- struct{}{}
			defer func() { <-room }()
			if err := app.data.take(ctx); err != nil {
				mu.Lock()
				defer mu.Unlock()
				failures = append(failures, fmt.Errorf("%s: %w", app.manifest.Slug, err))
				return
			}
			guarded("closing an app's data", app.data.close)
			app.data.give()
		})
	}
	closing.Wait()
	return failures
}
