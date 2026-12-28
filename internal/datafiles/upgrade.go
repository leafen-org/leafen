package datafiles

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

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

// The stages of a start's work on a service's file it brings up to this
// program.
const (
	// StageKeeping is the copy from before the upgrade, begun.
	StageKeeping = "keeping"
	// StageKept is that copy, whole and on the disk.
	StageKept = "kept"
	// StageUpgrading is the upgrade's own steps, begun.
	StageUpgrading = "upgrading"
	// StageFailed is a file that didn't upgrade or open, its service under
	// maintenance from here on.
	StageFailed = "failed"
)

// Progress is what a start does with a service's file now, or has done, as
// Upgrade tells it: between two of these it may work for minutes, on a large
// file and a slow disk.
type Progress struct {
	Service, File string
	// From is the step the file holds, To the newest this program knows.
	From, To int
	Stage    string
	// Bytes, Cloned and Took are the copy's, once it is kept: its size, whether
	// it is a clone of the file, and how long it took.
	Bytes  int64
	Cloned bool
	Took   time.Duration
	// Failure is why the file didn't upgrade or open, once it failed.
	Failure Failure
}

// Upgrade brings the server's files up to this program as it starts: the
// documents' first, by documents, whose error is Upgrade's — the server
// doesn't start on documents it couldn't upgrade — then each service's, in
// the order they were registered. A service's file holding fewer steps than
// this program knows is copied into keep just before its upgrade, by clone
// where the disk takes it (before_upgrade.go), and tell hears of each as it
// begins; one that
// can't be upgraded or opened, or that a newer Leafen upgraded, leaves that
// service under maintenance (Maintenance) while the rest of the server
// serves; tell hears why, and the server logs it and notes it where its
// administrator reads it (failure.go).
func Upgrade(ctx context.Context, dataDir, keep string, documents func() error, clone Clone, tell func(Progress), logger *slog.Logger) error {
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
		from, err := upgradeService(startOpens(ctx, file.Service), dataDir, keep, file, atRest(clone), tell)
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
		tell(Progress{Service: file.Service, File: file.Name, From: from, To: file.Newest, Stage: StageFailed, Failure: failure})
		if err := noteFailure(keep, failure); err != nil {
			logger.Warn("a service's upgrade that failed couldn't be noted for leafen update-failure", "service", file.Service, "error", err)
		}
	}
	return nil
}

// upgradeService copies a file that needs an upgrade aside and has its
// service upgrade and open it, and says the step the file held; a panic in
// the service's own code is its failure alone.
func upgradeService(ctx context.Context, dataDir, keep string, file File, copies copying, tell func(Progress)) (from int, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("its upgrade stopped: %v", recovered)
		}
	}()
	if why := withheld(file.Service); why != nil {
		return 0, why
	}
	path := filepath.Join(dataDir, file.Name)
	if err := Writable(path); err != nil {
		return 0, err
	}
	_, statErr := os.Stat(path)
	if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return 0, statErr
	}
	if statErr == nil {
		held, err := openFile(path)
		if err != nil {
			return 0, err
		}
		// Closed as the last one open, it has SQLite put the whole log in the
		// file: with a large change in it as the server stopped, a start waited a
		// minute for what the file had already, and the service's own opening
		// read the log once more. So one with nothing to bring up closes once the
		// service has the file open. One that is to be copied has it closed first.
		defer held.Close()
		version, err := file.Version(ctx, held)
		if err != nil {
			return 0, fmt.Errorf("reading its upgrade step: %w", err)
		}
		if version != file.Newest {
			if err := held.Close(); err != nil {
				return version, fmt.Errorf("reading its upgrade step: %w", err)
			}
		}
		if version > file.Newest {
			return version, fmt.Errorf("%w: it is at step %d, this Leafen knows %d; run that newer Leafen again", ErrNewer, version, file.Newest)
		}
		if version < file.Newest && !file.Itself {
			step := Progress{Service: file.Service, File: file.Name, From: version, To: file.Newest}
			if err := keepTelling(ctx, path, keep, file, step, copies, tell); err != nil {
				return version, noCopy{err}
			}
			step.Stage = StageUpgrading
			tell(step)
		}
		from = version
	}
	// One whose opening stops partway may hold its file open too.
	noteOpened(dataDir, file.Service)
	if err := file.Open(ctx, path); err != nil {
		return from, err
	}
	putLargeLog(path)
	return from, nil
}

// Maintenance is why a service is under maintenance, nil for one that
// upgraded and opened its file at the server's start.
func Maintenance(service string) error {
	maintenance.Lock()
	defer maintenance.Unlock()
	return maintenance.reasons[service]
}

// MaintenanceRetryAfter is when a request to a service under maintenance is
// worth making again, in seconds: once someone has seen to its data and
// started the server again.
const MaintenanceRetryAfter = "3600"

// Guard answers every request to a service under maintenance before its
// handler does: 503, in the shape the service's file registered (Refuse), or
// {"ok":false,"error":"under_maintenance"} where it registered none. A
// browser's visit is answered before it, by the server's own page saying so
// (internal/app's sayingMaintenance).
func Guard(service string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if Maintenance(service) == nil {
			next.ServeHTTP(response, request)
			return
		}
		said := "This part of Leafen is under maintenance: its data couldn't be brought up to this version of Leafen. " +
			"The rest of Leafen works; let the server's administrator know."
		response.Header().Set("Retry-After", MaintenanceRetryAfter)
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
		file.Unavailable(response, status, code, said)
		return
	}
	response.Header().Set("Content-Type", "application/json; charset=utf-8")
	response.WriteHeader(status)
	_ = json.NewEncoder(response).Encode(map[string]any{"ok": false, "error": code, "message": said})
}
