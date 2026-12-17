package datafiles

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// keptCopies is how many copies of a service's file from just before an
// upgrade stay, the newest.
const keptCopies = 3

// ErrNewer is a service's file a newer Leafen upgraded.
var ErrNewer = errors.New("a newer Leafen upgraded it")

var maintenance struct {
	sync.Mutex
	reasons  map[string]error
	failures map[string]Failure
	// keep is where the server keeps the copies from before its upgrades.
	keep string
	// withheld are the services whose files stay closed at this start
	// (Withhold), each with why.
	withheld map[string]error
}

// Withhold keeps a service's file closed at this start, before Upgrade,
// leaving the service under maintenance: its restore stopped halfway
// and the file there may not be its own, or not be there, and opening it
// would make a new one in its place.
func Withhold(service string, why error) {
	maintenance.Lock()
	defer maintenance.Unlock()
	if maintenance.withheld == nil {
		maintenance.withheld = map[string]error{}
	}
	maintenance.withheld[service] = why
}

func withheld(service string) error {
	maintenance.Lock()
	defer maintenance.Unlock()
	return maintenance.withheld[service]
}

// Upgrade brings the server's files up to this program as it starts: the
// documents' first, by documents, whose error is Upgrade's — the server
// doesn't start on documents it couldn't upgrade — then each service's, in
// the order they were registered. A service's file holding fewer steps than
// this program knows is copied into keep just before its upgrade; one that
// can't be upgraded or opened, or that a newer Leafen upgraded, leaves that
// service under maintenance (Maintenance) while the rest of the server
// serves; the server logs why, and notes it where its administrator reads it
// (failure.go).
func Upgrade(ctx context.Context, dataDir, keep string, documents func() error, logger *slog.Logger) error {
	if err := documents(); err != nil {
		return err
	}
	maintenance.Lock()
	maintenance.reasons, maintenance.failures = map[string]error{}, map[string]Failure{}
	maintenance.keep = keep
	maintenance.Unlock()
	for _, file := range Services() {
		// A service that is off keeps its file as it is, closed (rest.go).
		if Resting(file) {
			continue
		}
		from, err := upgradeService(ctx, dataDir, keep, file)
		if err == nil {
			if err := forgetFailure(keep, file.Service); err != nil {
				logger.Warn("a service's note of an upgrade that failed before couldn't be taken away", "service", file.Service, "error", err)
			}
			continue
		}
		failure := failureOf(file, from, err, time.Now())
		maintenance.Lock()
		maintenance.reasons[file.Service], maintenance.failures[file.Service] = err, failure
		maintenance.Unlock()
		logger.Error("a service's data didn't upgrade: it is under maintenance, and the rest of the server serves",
			"service", file.Service, "file", file.Name, "error", err)
		if err := noteFailure(keep, failure); err != nil {
			logger.Warn("a service's upgrade that failed couldn't be noted for leafen update-failure", "service", file.Service, "error", err)
		}
	}
	return nil
}

// upgradeService copies a file that needs an upgrade aside and has its
// service upgrade and open it, and says the step the file held; a panic in
// the service's own code is its failure alone.
func upgradeService(ctx context.Context, dataDir, keep string, file File) (from int, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("its upgrade stopped: %v", recovered)
		}
	}()
	if why := withheld(file.Service); why != nil {
		return 0, why
	}
	path := filepath.Join(dataDir, file.Name)
	_, statErr := os.Stat(path)
	if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return 0, statErr
	}
	if statErr == nil {
		version, err := VersionOf(ctx, file, path)
		if err != nil {
			return 0, fmt.Errorf("reading its upgrade step: %w", err)
		}
		if version > file.Newest {
			return version, fmt.Errorf("%w: it is at step %d, this Leafen knows %d; run that newer Leafen again", ErrNewer, version, file.Newest)
		}
		if version < file.Newest && !file.Itself {
			if err := keepBeforeUpgrade(ctx, path, filepath.Join(keep, file.Service), version, file.Newest); err != nil {
				return version, noCopy{err}
			}
		}
		from = version
	}
	// One whose opening stops partway may hold its file open too.
	noteOpened(dataDir, file.Service)
	return from, file.Open(ctx, path)
}

// KeepBefore copies a service's file in the data folder, as it is, beside the
// copies from before the server's own upgrades, just before the service
// takes it from one step to another itself (File.Itself).
func KeepBefore(ctx context.Context, dataDir, service string, from, to int) error {
	file, found := Lookup(service)
	maintenance.Lock()
	keep := maintenance.keep
	maintenance.Unlock()
	if !found || keep == "" {
		return errors.New("the server's copies have no place yet")
	}
	return keepBeforeUpgrade(ctx, filepath.Join(dataDir, file.Name), filepath.Join(keep, service), from, to)
}

// keepBeforeUpgrade copies a file as it is into folder, named by when and
// between which steps, and lets go of the copies past the newest few.
func keepBeforeUpgrade(ctx context.Context, path, folder string, from, to int) error {
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return err
	}
	name := fmt.Sprintf("%s-step-%d-to-%d-%s", time.Now().UTC().Format("20060102T150405.000000000Z"), from, to, filepath.Base(path))
	partial := filepath.Join(folder, "."+name+".partial")
	_ = os.Remove(partial)
	if err := Copy(ctx, path, partial); err != nil {
		_ = os.Remove(partial)
		return err
	}
	if err := os.Rename(partial, filepath.Join(folder, name)); err != nil {
		_ = os.Remove(partial)
		return err
	}
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil
	}
	copies := []string{}
	for _, entry := range entries {
		if !entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") && strings.HasSuffix(entry.Name(), ".db") {
			copies = append(copies, entry.Name())
		}
	}
	slices.Sort(copies)
	for _, old := range copies[:max(len(copies)-keptCopies, 0)] {
		_ = os.Remove(filepath.Join(folder, old))
	}
	return nil
}

// Maintenance is why a service is under maintenance, nil for one that
// upgraded and opened its file at the server's start.
func Maintenance(service string) error {
	maintenance.Lock()
	defer maintenance.Unlock()
	return maintenance.reasons[service]
}

// Guard answers every request to a service under maintenance before its
// handler does: 503, with a page for a browser and, for anything else, the
// answer in the shape the service's file registered (Refuse), or
// {"ok":false,"error":"under_maintenance"} where it registered none.
func Guard(service string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if Maintenance(service) == nil {
			next.ServeHTTP(response, request)
			return
		}
		said := "This part of Leafen is under maintenance: its data couldn't be brought up to this version of Leafen. " +
			"The rest of Leafen works; let the server's administrator know."
		response.Header().Set("Cache-Control", "no-store")
		response.Header().Set("Retry-After", "3600")
		if (request.Method == http.MethodGet || request.Method == http.MethodHead) &&
			strings.Contains(request.Header.Get("Accept"), "text/html") {
			response.Header().Set("Content-Type", "text/html; charset=utf-8")
			response.WriteHeader(http.StatusServiceUnavailable)
			_, _ = fmt.Fprintf(response, "<!doctype html>\n<meta charset=\"utf-8\">\n<title>Under maintenance</title>\n<p>%s</p>\n", html.EscapeString(said))
			return
		}
		Refuse(service, response, http.StatusServiceUnavailable, "under_maintenance", said)
	})
}

// Refuse answers a request a service can't take now — while it is under
// maintenance (Guard), or one the server refuses: a change while the server
// takes no changes of its own, one whose key or app's token is refused, one
// past its request limit, while it stops or while its memory is near its
// limit —
// with the status and the sentence that says why, in the shape the
// service's file registered (File.Unavailable), or as
// {"ok":false,"error":code,"message":said} where it registered none; no
// cache keeps it.
func Refuse(service string, response http.ResponseWriter, status int, code, said string) {
	response.Header().Set("Cache-Control", "no-store")
	if file, found := Lookup(service); found && file.Unavailable != nil {
		file.Unavailable(response, status, said)
		return
	}
	response.Header().Set("Content-Type", "application/json; charset=utf-8")
	response.WriteHeader(status)
	_ = json.NewEncoder(response).Encode(map[string]any{"ok": false, "error": code, "message": said})
}
