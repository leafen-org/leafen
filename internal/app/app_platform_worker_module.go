package app

import (
	"database/sql"
	"errors"
	"fmt"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A worker's module is as large as the apps' engine runs at most
// (appWorkerModuleMaxBytes, the engine's own number: app_platform_worker_child.go
// builds only while the two are one). A larger one is refused while its maker
// or the administrator can still act — as the app is validated, built,
// uploaded, read from a catalog or installed. One installed before it was
// asked there fails every run of that worker with the same reason, in the
// run's record and in the answer to whoever called it.

var errAppWorkerModuleTooLarge = errors.New(errorCodeAppWorkerModuleTooLarge)

// appWorkerModuleFailure refuses a manifest one of whose workers' modules,
// size bytes long in its package, is larger than the engine runs.
func appWorkerModuleFailure(manifest appManifest, size func(module string) (int64, error)) error {
	problems := []string{}
	for _, worker := range manifest.Workers {
		bytes, err := size(worker.Module)
		if err != nil {
			return err
		}
		if bytes > appWorkerModuleMaxBytes {
			problems = append(problems, fmt.Sprintf("worker %q: %q is %d bytes, and a worker's module is at most %d (%d MB)",
				worker.Name, worker.Module, bytes, appWorkerModuleMaxBytes, appWorkerModuleMaxBytes>>20))
		}
	}
	if len(problems) == 0 {
		return nil
	}
	return appPackageFailure(errAppWorkerModuleTooLarge, problems...)
}

// keptAppWorkerModuleFailure is appWorkerModuleFailure for a package kept
// here, one kept before modules were measured among them.
func keptAppWorkerModuleFailure(app core.App, packageHash string, manifest appManifest) error {
	return appWorkerModuleFailure(manifest, func(module string) (int64, error) {
		var size int64
		err := app.DB().NewQuery(`SELECT [[size]] FROM {{leafen_app_package_files}} WHERE [[package_hash]] = {:hash} AND [[path]] = {:path}`).
			Bind(dbx.Params{"hash": packageHash, "path": module}).Row(&size)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, nil
		}
		return size, err
	})
}
