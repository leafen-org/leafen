package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/filesystem"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/filesystem/blob"

	"leafen.org/leafen/internal/datafiles"
	"leafen.org/leafen/internal/storedfiles"
)

// The large-file folder as the services reach it (internal/storedfiles): the
// documents' own store of the bytes of their attachments — the filesystem
// over the data folder's storage, with its check of its disk's room
// before a write (stored_files_disk.go) — handed to the package as the server
// starts serving, so a service's bytes are written, kept, backed up and read
// back by the one store the documents' are. Each service's area is cleared
// of the bytes its records no longer point to behind the server, as it
// starts and every hour; a service under maintenance is left alone, as its
// records can't be asked, and so is every area while a backup reads the data
// folder (stored_files_backup_lease.go).

// serveStoredFiles hands the package the server's store and starts the
// areas' clean-up.
func serveStoredFiles(event *core.ServeEvent) {
	app := event.App
	storedfiles.Install(storedFilesBackend(app))
	dropAbandonedServiceRestores(app)
	serverBackgroundOf(app).run("stored files looked for", func(ctx context.Context) { noteStoredFilesThere(ctx, app) })
	serverBackgroundOf(app).run("what a restore left", func(ctx context.Context) {
		noteTakeoverWithout(ctx, app)
		measureRestoreAsides(ctx, app)
	})
	if len(storedfiles.Areas()) == 0 {
		return
	}
	sweep := func() {
		serverBackgroundOf(app).run("stored files clean-up", func(ctx context.Context) {
			sweepStoredFiles(ctx, app, time.Now().Add(-storedfiles.Grace))
			dropPassedServiceRestores(ctx, app, time.Now().Add(-restoreKeepFor))
			if err := expireRestoreAsides(restoreWorkDir(app.DataDir()), time.Now()); err != nil {
				app.Logger().Warn("leafen restore: data kept aside past its time couldn't be let go of", "error", err)
			}
		})
	}
	sweep()
	app.Cron().MustAdd("leafenStoredFilesSweep", "47 * * * *", sweep)
}

// sweepStoredFiles clears each service's area of the bytes written before
// before that its records no longer point to; an area waits for the next
// hour while a backup reads the data folder (stored_files_backup_lease.go).
func sweepStoredFiles(ctx context.Context, app core.App, before time.Time) {
	for _, area := range storedfiles.Areas() {
		// A service that is off can't say what its records point to: its bytes wait for it (service_switches.go).
		if datafiles.Maintenance(area.Service()) != nil || !ServiceOn(area.Service()) {
			continue
		}
		release, alone, err := tryStoredFilesClearLease(app.DataDir())
		if err != nil || !alone {
			if err != nil {
				app.Logger().Warn("stored files: a service's clean-up didn't start; it goes on next hour",
					"service", area.Service(), "error", err)
			}
			continue
		}
		swept, err := area.Sweep(ctx, before)
		release()
		if err != nil && ctx.Err() == nil {
			app.Logger().Warn("stored files: a service's clean-up stopped; it goes on next hour",
				"service", area.Service(), "files", swept.Files, "error", err)
			continue
		}
		if swept.Files > 0 {
			app.Logger().Info("stored files: let go of the bytes no record points to",
				"service", area.Service(), "files", swept.Files, "bytes", swept.Bytes)
		}
	}
}

// storedFilesBackend is the server's store of bytes in the large-file
// folder, as the package reaches it.
func storedFilesBackend(app core.App) storedfiles.Backend {
	return storedfiles.Backend{
		Write: func(ctx context.Context, key string, body io.Reader) error {
			fsys, err := app.NewFilesystem()
			if err != nil {
				return err
			}
			defer fsys.Close()
			// Ending the writer's context before it closes leaves nothing
			// at the key.
			writing, cancel := context.WithCancel(ctx)
			defer cancel()
			fsys.SetContext(writing)
			writer, err := fsys.NewWriter(key, &blob.WriterOptions{ContentType: "application/octet-stream"})
			if err != nil {
				return err
			}
			// Written out a window at a time, as the documents' files are
			// (stored_file_write_pace.go).
			if _, err := io.Copy(writer, pacedStoredBody(app, body)); err != nil {
				cancel()
				return errors.Join(err, ignoreCanceled(writer.Close()))
			}
			if err := writer.Close(); err != nil {
				return err
			}
			tellReplicaFileCame(app, key)
			return nil
		},
		Open: func(ctx context.Context, key string) (storedfiles.Reader, error) {
			fsys, err := app.NewFilesystem()
			if err != nil {
				return nil, err
			}
			reader, err := fsys.GetReader(key)
			if err != nil {
				fsys.Close()
				if errors.Is(err, filesystem.ErrNotFound) {
					return nil, fmt.Errorf("%s: %w", key, fs.ErrNotExist)
				}
				return nil, err
			}
			return storedFileReader{Reader: reader, fsys: fsys}, nil
		},
		Delete: func(ctx context.Context, key string) error {
			fsys, err := app.NewFilesystem()
			if err != nil {
				return err
			}
			defer fsys.Close()
			if err := fsys.Delete(key); err != nil && !errors.Is(err, filesystem.ErrNotFound) {
				return err
			}
			return nil
		},
		List: func(ctx context.Context, prefix string) ([]storedfiles.Info, error) {
			return listStoredFiles(ctx, app, prefix)
		},
		Room:     func(size int64) error { return requireStoredFilesDiskRoom(app, size) },
		Clearing: func() (func(), bool, error) { return tryStoredFilesClearLease(app.DataDir()) },
	}
}

// storedFileReader is bytes opened from the store, which closes the store's
// handle with them.
type storedFileReader struct {
	*blob.Reader
	fsys *filesystem.System
}

func (reader storedFileReader) Close() error {
	return errors.Join(reader.Reader.Close(), reader.fsys.Close())
}

// ignoreCanceled is a writer's close after its write was given up: the
// cancel it reports is that giving up.
func ignoreCanceled(err error) error {
	if errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}
