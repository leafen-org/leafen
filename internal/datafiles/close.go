package datafiles

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"time"
)

// SQLite keeps a file's last changes in its write-ahead log beside it, and
// puts them in the file, the log gone, as the last connection to it closes.
// The server closes the services' files as it stops, as PocketBase closes the
// documents' (2026-12-16: it left them open as the program ended — nothing was
// lost, the log read at the next start, but a person who copied the .db files
// of a stopped server was without their last changes; and on Windows the start
// that finishes a restore, in the same program as the desktop app's own server
// starts again or in one beside it, couldn't put them aside, and gave every
// restore up).

// opened are the services whose files the start opened, or tried to, by data
// folder, until they close.
var (
	opened   = map[string]map[string]bool{}
	openedMu sync.Mutex
)

func noteOpened(dataDir, service string) {
	openedMu.Lock()
	defer openedMu.Unlock()
	if opened[dataDir] == nil {
		opened[dataDir] = map[string]bool{}
	}
	opened[dataDir][service] = true
}

// Close closes the services' files the start opened in the data folder, all
// at once, once their requests and work have ended; what still asks a service
// then is refused by its closed file. It waits until limit at most — a large
// log on a slow disk takes its time —, and names what didn't close: the
// program ends with that log beside its file, which the next start reads.
func Close(dataDir string, limit time.Duration) error {
	openedMu.Lock()
	closing := opened[dataDir]
	delete(opened, dataDir)
	openedMu.Unlock()
	return closeOpened(dataDir, closing, limit)
}

// closeAgain closes the files of some services opened while the server
// serves, those of them the server's stop hasn't closed already.
func closeAgain(dataDir string, services []string, limit time.Duration) error {
	openedMu.Lock()
	closing := map[string]bool{}
	for _, service := range services {
		if opened[dataDir][service] {
			closing[service] = true
			delete(opened[dataDir], service)
		}
	}
	openedMu.Unlock()
	return closeOpened(dataDir, closing, limit)
}

func closeOpened(dataDir string, closing map[string]bool, limit time.Duration) error {
	if len(closing) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	type closed struct {
		name string
		err  error
	}
	services := Services()
	defer keepReplicaLogs(ctx, dataDir, services)()
	done, waiting, failures := make(chan closed, len(services)), map[string]bool{}, []error{}
	for _, file := range services {
		if !closing[file.Service] || file.Close == nil {
			continue
		}
		waiting[file.Name] = true
		go func() {
			one := closed{name: file.Name}
			defer func() {
				// A panic in a service's own code is its failure alone.
				if recovered := recover(); recovered != nil {
					one.err = fmt.Errorf("its closing stopped: %v", recovered)
				}
				done <- one
			}()
			leaveLargeLog(ctx, filepath.Join(dataDir, file.Name))
			one.err = file.Close(ctx)
		}()
	}
	for len(waiting) > 0 {
		select {
		case one := <-done:
			delete(waiting, one.name)
			if one.err != nil {
				failures = append(failures, fmt.Errorf("%s: %w", one.name, one.err))
			}
		case <-ctx.Done():
			for name := range waiting {
				failures = append(failures, fmt.Errorf("%s didn't close within %s", name, limit))
			}
			return errors.Join(failures...)
		}
	}
	return errors.Join(failures...)
}
