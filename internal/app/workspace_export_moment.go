package app

import (
	"context"
	"errors"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An export reads its workspace at one moment, however long it takes and
// whatever people do meanwhile: its windows, turn after turn, read one
// snapshot of the database, opened before the first and let go of after the
// last. An archive is brought back whole, so it has to hold what its parts
// name; read as the workspace went on, one a page or a database item was made
// or deleted under ended, and in a workspace in use one always was. A page
// changed between two turns was read again, and one that changed each time
// taken as it was read, part before the change and part after.
//
// The snapshot is this process's. An export taken up again after the server
// started, or begun by a version before this, starts over from its first
// window. While one is open the database's log keeps what is written since
// (wal_checkpoint.go), as a backup's reading does, so only a few exports
// read at once and the others wait their turn.

// workspaceExportMoments are the moments the exports under way read.
type workspaceExportMoments struct {
	mu   sync.Mutex
	open map[string]*workspaceExportMoment
}

type workspaceExportMoment struct {
	// app reads the database as it stood then.
	app core.App
	// taken is when that was: all saved by then is in it.
	taken time.Time
	// began says the export's parts so far were read at this moment.
	began bool
	// Kept is what an export of another module keeps beside its moment
	// (organization_kernel_export_moment.go), gone with it.
	Kept any
	over <-chan struct{}
	end  context.CancelFunc
}

const (
	workspaceExportMomentsStoreKey = "leafenWorkspaceExportMoments"
	// workspaceExportMomentsAtOnce is how many exports read at once, evidence
	// exports among them; each holds one of the read snapshots' connections.
	workspaceExportMomentsAtOnce = 2
	// workspaceExportMomentLook is how often a moment looks whether its export
	// still goes on, and how long an export waits before it asks for one again.
	workspaceExportMomentLook = 2 * time.Second
)

// errWorkspaceExportMomentsTaken is as many exports reading as may.
var errWorkspaceExportMomentsTaken = errors.New("as many exports are reading as may at once")

func workspaceExportMomentsOf(app core.App) *workspaceExportMoments {
	return app.Store().GetOrSet(workspaceExportMomentsStoreKey, func() any {
		return &workspaceExportMoments{open: map[string]*workspaceExportMoment{}}
	}).(*workspaceExportMoments)
}

// at is the moment an export reads at, opened now where it has none; nil
// where the server keeps no read snapshots, whose exports read as they go.
func (moments *workspaceExportMoments) at(app core.App, jobID string) (*workspaceExportMoment, error) {
	if db, ok := app.Store().Get(readSnapshotPoolStoreKey).(*dbx.DB); !ok || db == nil {
		return nil, nil
	}
	moments.mu.Lock()
	defer moments.mu.Unlock()
	if moment := moments.open[jobID]; moment != nil {
		return moment, nil
	}
	if len(moments.open) >= workspaceExportMomentsAtOnce {
		return nil, errWorkspaceExportMomentsTaken
	}
	moment, ready := &workspaceExportMoment{}, make(chan error, 1)
	if !serverBackgroundOf(app).run("an export's reading", func(ctx context.Context) {
		ctx, end := context.WithCancel(ctx)
		defer end()
		moment.end, moment.over, moment.taken = end, ctx.Done(), time.Now().UTC()
		ready <- runReadSnapshot(ctx, app, func(snapshot core.App) error {
			// It begins with its first read.
			if going, err := workspaceExportGoesOn(snapshot, jobID); err != nil || !going {
				return errors.Join(err, context.Canceled)
			}
			moment.app = snapshot
			ready <- nil
			look := time.NewTicker(workspaceExportMomentLook)
			defer look.Stop()
			for {
				select {
				case <-ctx.Done():
					return nil
				case <-look.C:
				}
				// An export cancelled or failed has no turn to let it go.
				// dropped read: unread, the next look asks again
				if going, err := workspaceExportGoesOn(app, jobID); err == nil && !going {
					return nil
				}
			}
		})
		moments.mu.Lock()
		defer moments.mu.Unlock()
		if moments.open[jobID] == moment {
			delete(moments.open, jobID)
		}
	}) {
		return nil, context.Canceled
	}
	if err := <-ready; err != nil {
		return nil, err
	}
	moments.open[jobID] = moment
	return moment, nil
}

// release lets an export's moment go once its last window is read.
func (moments *workspaceExportMoments) release(jobID string) {
	moments.mu.Lock()
	defer moments.mu.Unlock()
	if moment := moments.open[jobID]; moment != nil {
		delete(moments.open, jobID)
		moment.end()
	}
}

// workspaceExportGoesOn says whether an export still has windows to read.
func workspaceExportGoesOn(app core.App, jobID string) (bool, error) {
	var going bool
	err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_jobs}} WHERE [[id]] = {:id} AND [[status]] = 'queued')`).
		Bind(dbx.Params{"id": jobID}).Row(&going)
	return going, err
}

// startWorkspaceExportOver takes an export back to its first window: the
// parts it wrote go, and the files they named.
func startWorkspaceExportOver(app core.App, jobID string, payload *workspaceExportJobPayload) error {
	for _, table := range []string{workspaceExportFilesTable, "leafen_workspace_export_chunks", "leafen_job_chunks"} {
		if _, err := app.DB().NewQuery(`DELETE FROM {{` + table + `}} WHERE [[job_id]] = {:jobId}`).
			Bind(dbx.Params{"jobId": jobID}).Execute(); err != nil {
			return err
		}
	}
	payload.Phase, payload.InventoryCursor, payload.Taken = workspaceExportPhaseInventory, "", &workspaceExportTaken{}
	payload.OmittedFiles, payload.OmittedFilePages = 0, nil
	payload.PagesExported, payload.RowsExported = 0, 0
	return nil
}
