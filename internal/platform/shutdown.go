package platform

import (
	"context"
	"fmt"
	"net/http"
	"sync/atomic"
	"time"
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

// running counts a scheduled run while it runs, or says the stop began and
// it doesn't start.
func (service *Service) running() (done func(), started bool) {
	if service.openings.Now().Over() {
		return func() {}, false
	}
	service.under.count.Add(1)
	return func() { service.under.count.Add(-1) }, true
}

// Shutdown waits for the requests and runs under way to end, until ctx ends.
func (service *Service) Shutdown(ctx context.Context) error {
	service.openings.Now().Stop()
	for service.under.count.Load() > 0 {
		select {
		case <-ctx.Done():
			return fmt.Errorf("apps: %d requests and scheduled runs still under way as the server stopped", service.under.count.Load())
		case <-time.After(20 * time.Millisecond):
		}
	}
	return nil
}
