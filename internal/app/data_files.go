package app

import (
	"context"
	"log"
	"path/filepath"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/datafiles"
)

// The server's SQLite files are one set (internal/datafiles): data.db, the
// documents', and each service's own file beside it. The backups, restores,
// the replica and the start's upgrades here read the set from there, so a
// service's file is in all of them the day it registers. What is the
// documents' alone stays here: data.db's copy at one moment goes through
// PocketBase's own connections, and its upgrade is the product's migrations.

const (
	// logDatabaseFile is the server's log database, beside the set.
	logDatabaseFile = "auxiliary.db"
	// serviceUpgradesFolderName, in the data folder's backups folder, keeps
	// each service's file as it was before its last upgrades.
	serviceUpgradesFolderName = "service-upgrades"
	// serviceRestoresFolderName keeps a service's file a restore of it alone
	// replaced.
	serviceRestoresFolderName = "service-restores"
)

// What the app platform downloads into the data folder and keeps there, each
// named by its SHA-256. Named here for a build without apps as well, whose
// backups of the same data go by the same rule (scheduledBackupMachineOnly).
const (
	// appScreenshotsFolder is the pictures of their apps the trusted catalogs
	// name (appCatalogScreenshotKept), downloaded again when next asked for,
	// so left out of backups and the replica.
	appScreenshotsFolder = "app-screenshots"
	// appPagePacksFolder is the pages an app serves from a package of their
	// own (app_platform_page_packs.go). Backups carry them: a server without
	// the internet has its archive put there by hand, and one restored where
	// its release can't be had would be without the app's pages.
	appPagePacksFolder = "app-page-packs"
)

func serviceUpgradesFolder(dataDir string) string {
	return filepath.Join(dataDir, core.LocalBackupsDirName, serviceUpgradesFolderName)
}

func serviceRestoresFolder(dataDir string) string {
	return filepath.Join(dataDiskWorkFolder(dataDir), serviceRestoresFolderName)
}

// upgradeDataFiles brings the set up to this program as the server starts:
// data.db by the product's migrations, whose failure stops the start, then,
// in a process that serves, each service's file (datafiles.Upgrade), both told
// to whoever waits (schema_migration_answer.go, service_update_answer.go). A
// command run beside a server — a backup, a restore — upgrades data.db as
// it always has and leaves the services' files to the server that opens
// them.
func upgradeDataFiles(pb *pocketbase.PocketBase) error {
	// The files that come and go with what a service holds join the set first (datafiles.Discover).
	datafiles.Found(pb.DataDir())
	// Which services are on is read from data.db once it is upgraded, before any of theirs opens (service_switches.go).
	documents := func() error {
		if err := runProductMigrations(pb); err != nil {
			return err
		}
		if err := chooseServices(pb); err != nil {
			return err
		}
		if !processServes(pb) {
			return nil
		}
		return chooseCatchingUp(pb)
	}
	if !processServes(pb) {
		return documents()
	}
	var server core.App = pb
	sealingServer.Store(&server)
	services := serviceUpdate{app: pb}
	defer services.over()
	return datafiles.Upgrade(context.Background(), pb.DataDir(), serviceUpgradesFolder(pb.DataDir()), documents,
		// A clone opens and closes the file, which lets go of the locks SQLite
		// holds on one this process has open: it has none of these open yet.
		cloneMigrationRecoveryFile, services.tell, pb.Logger())
}

// serviceFilesCloseWait is how long a stop waits for the services' files to
// close: what isn't closed by then is as a server cut off leaves it.
const serviceFilesCloseWait = 2 * time.Second

// registerServiceFilesClose closes the services' files as data.db closes, and
// beside it, so the stop takes no longer: at the end of every stop, once the
// requests, the server's work and the replica have ended (app.go), and where
// a start that opened them doesn't go on.
func registerServiceFilesClose(pb core.App) {
	pb.OnBootstrapClear().BindFunc(func(event *core.BootstrapEvent) error {
		closed := make(chan error, 1)
		go func() { closed <- datafiles.Close(event.App.DataDir(), serviceFilesCloseWait) }()
		err := event.Next()
		if closeErr := <-closed; closeErr != nil {
			log.Printf("leafen: a service's data was left as a server cut off leaves it, and the next start takes it up from there: %v", closeErr)
		}
		return err
	})
}

// copyDocuments copies data.db, as it is at one moment, through the server's
// own connections, the read log's gathered records in first
// (read_log_buffer.go).
func copyDocuments(app core.App) func(ctx context.Context, target string) error {
	return func(ctx context.Context, target string) error {
		flushReadLog(app)
		_, err := app.ConcurrentDB().NewQuery("VACUUM INTO {:path}").WithContext(ctx).Bind(dbx.Params{"path": target}).Execute()
		return err
	}
}

// dataFolderLeftOut says whether a walk through the data folder's files
// leaves a top-level entry out: a file of the set or one beside it, which a
// backup copies apart; the log database and the work folders; and what
// belongs to this machine.
func dataFolderLeftOut(top string) bool {
	return scheduledBackupLeftOut[top] || scheduledBackupMachineOnly[top] || datafiles.LeftOut(top)
}

// serviceReplicaState says whether a top-level entry of the data folder is
// the replica's working state of a service's file, which belongs to this
// machine as the documents' does (scheduledBackupMachineOnly).
func serviceReplicaState(top string) bool {
	return slices.ContainsFunc(datafiles.Services(), func(file datafiles.File) bool {
		return datafiles.ReplicaState(file.Name) == top
	})
}
