package drive

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/drive/thumbs"
)

// The server's stop: the drive's requests under way that may write end
// before the server closes the drive's file, and its log is written. A
// server started again in this program opens the file again, and the drive
// then answers by handlers made anew (ready): those of the start before hold
// its file, closed, and the checks of a server that stopped.

// close closes the drive's file as the server stops: no request reaches it
// until it opens again, in a server started again in this program.
func (service *Service) close(ctx context.Context) error {
	service.mu.RLock()
	data := service.data
	service.mu.RUnlock()
	if data == nil {
		return nil
	}
	ended := service.openings.End(ctx)
	service.made.Store(false)
	return errors.Join(ended, data.Close())
}

// use takes the server's checks as its routes are made, for the file it has
// open now.
func (service *Service) use(checks account.Checks) {
	// The pictures being drawn hold a share of the memory the server plans for.
	if checks.Memory != nil {
		thumbs.Plan(checks.Memory())
	}
	service.mu.Lock()
	defer service.mu.Unlock()
	service.checks, service.checked = checks, service.openings.Now()
}

// mayWrite says whether a request may change what the drive keeps: one
// that reads — a download, a folder listed, a synced folder's look — is cut
// by a stop and asked again, and a live connection is ended by it.
func mayWrite(request *http.Request) bool {
	switch request.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, "PROPFIND":
		return false
	}
	return request.Header.Get("Upgrade") == ""
}

// counted counts the requests under way that may write.
func (service *Service) counted(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if mayWrite(request) {
			service.inFlight.Add(1)
			defer service.inFlight.Add(-1)
		}
		next.ServeHTTP(response, request)
	})
}

// Shutdown is the drive's (and the office's) part of the server's stop, once
// the server takes no more requests: those under way that may write end —
// an upload's last parts, a tree moved, a version kept are each more than
// one write —, and what its log holds in memory is written, until ctx ends.
func (service *Service) Shutdown(ctx context.Context) error {
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for service.inFlight.Load() > 0 {
		select {
		case <-ctx.Done():
			return fmt.Errorf("drive: %d requests still under way as the server stopped", service.inFlight.Load())
		case <-tick.C:
		}
	}
	if !service.made.Load() {
		return nil
	}
	if left := service.api.WriteLog(ctx); left > 0 {
		return fmt.Errorf("drive: %d events of its log not written as the server stopped", left)
	}
	return nil
}
