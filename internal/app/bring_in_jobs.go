package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/outbound"
)

// A bringing in on this server: the job that takes its turns (bring_in_run.go),
// what of the server it goes by, and the clearing up after what no one came
// back to.

const (
	bringInJobKind = "bring-in" // one job for each thing brought in, and for undoing it
	// bringInPages is the documents, which are no service mounted.
	bringInPages     = "pages"
	bringInsStoreKey = "leafen.bringIns"

	bringInSweepEvery = time.Hour
	// bringInFileStays is how long the file of one that ended without all of it, or that its person was asked
	// of and left, stays to be gone on with, and bringInAskedStays how long one no one answered is kept at all.
	bringInFileStays  = 24 * time.Hour
	bringInAskedStays = 7 * 24 * time.Hour
)

var bringInFilePattern = regexp.MustCompile(`^([A-Za-z0-9]{15})\.leafenshare(\.coming(\.tag)?)?$`)

type bringInJobPayload struct {
	jobConnection
	BringIn string `json:"bringIn"`
}

// bringInHostOf is the server's one host of what is brought in.
func bringInHostOf(app core.App) *bringInHost {
	return app.Store().GetOrSet(bringInsStoreKey, func() any {
		return &bringInHost{
			app: app, tasks: newBringInTasks(), folder: filepath.Join(app.DataDir(), workspaceImportDirectory),
			kind: bringInKindOf,
			met:  func(ctx context.Context, need bringin.Need) (bool, error) { return bringInNeedMet(ctx, app, need) },
			by:   func(userID string) (account.Identity, bool, error) { return bringInPerson(app, userID) },
			reviewed: func(kind string, version int, sha256 string, bytes int64) (*reviewedEntry, map[string]string, error) {
				return reviewedPart(app, kind, version, sha256, bytes)
			},
			listed: func(share string) (*reviewedEntry, error) { return reviewedByShare(app, share) },
			room: func(bytes int64) error {
				if room, known := dataDiskRoom(app); known && room < bytes {
					return bringInRoomShort{needs: bytes, left: max(room, 0)}
				}
				return nil
			},
			open: func(text string) (string, error) { return decryptAdministratorSetting(app, text) },
			seal: func(text string) (string, error) { return encryptAdministratorSetting(app, cipherBringIn, text) },
			uploaded: func(ctx context.Context, owner, uploadID string) (*outbound.Taken, error) {
				return openBringInUpload(ctx, app, owner, uploadID)
			},
			drops: func(owner, uploadID string) error { return dropBringInUpload(app, owner, uploadID) },
			here: func(ctx context.Context, link outbound.LeafenLink) (bringin.About, *outbound.Taken, error) {
				return openOwnShare(ctx, app, link)
			},
			passes: func(err error) bool { return sqliteOperationalErrorClass(err) != sqliteOperationalNone },
			ended:  func(bring storedBringIn, parts []storedBringInPart) error { return tellBringInEnded(app, bring, parts) },
			changed: func(bring storedBringIn) error {
				return tellBringIn(app, bring, "changed", saysImportChanged, saysImportChangedLine)
			},
		}
	}).(*bringInHost)
}

// bringInPerson is an account as the services know it, false for one that may not act now.
func bringInPerson(app core.App, userID string) (account.Identity, bool, error) {
	acts, err := accountMayAct(app, userID)
	if err != nil || !acts {
		return account.Identity{}, false, err
	}
	user, err := app.FindRecordById("users", userID)
	if err != nil {
		return account.Identity{}, false, err
	}
	return account.Identity{UserID: user.Id, Name: user.GetString("name"), Email: visibleAccountEmail(user.Email())}, true, nil
}

// bringInKindOf is a kind as whoever has it here fills it (bringInOf).
func bringInKindOf(id string) bringInKind {
	filler, known := bringInOf(id)
	if !known {
		return bringInKind{}
	}
	return bringInKind{Kind: filler.Kind, Service: filler.Service, Known: true, On: filler.On, Of: cmp.Or(filler.Name, bringInPages)}
}

// bringInNeedMet says whether what a part needs is here. A service this server
// doesn't have never will be, before a later Leafen.
func bringInNeedMet(ctx context.Context, app core.App, need bringin.Need) (bool, error) {
	switch {
	case need.Service != "":
		if need.Service != bringInPages && !slices.ContainsFunc(mountedServices, func(service Service) bool { return service.Name == need.Service }) {
			return false, bringInUnknown{}
		}
		return ServiceOn(need.Service), nil
	case need.App != nil:
		return slices.ContainsFunc(servicesOn(), func(service Service) bool {
			return service.AppsInstalled != nil && service.AppsInstalled(ctx)[need.App.ID] != ""
		}), nil
	case need.Plugin != nil:
		var installed bool
		err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_app_installs}} WHERE [[app_id]]={:id} AND [[removed_at]]=0)`).
			Bind(dbx.Params{"id": need.Plugin.ID}).Row(&installed)
		return installed, err
	}
	return true, nil
}

// queueBringIn writes the job that goes on with one, beside what has it go on.
func queueBringIn(txApp core.App, bring storedBringIn) error {
	payload, err := json.Marshal(bringInJobPayload{jobConnection: jobConnectionFrom(pageHistoryConnectionOf(txApp)), BringIn: bring.ID})
	if err != nil {
		return err
	}
	now, id := time.Now().UnixMilli(), security.RandomString(15)
	if _, err := txApp.DB().Insert("leafen_jobs", dbx.Params{"id": id, "owner": bring.Owner, "workspace_id": "", "request_id": id, "request_hash": id,
		"kind": bringInJobKind, "page_id": "", "status": durableJobStatusQueued, "error_code": "", "not_before": now, "payload_json": string(payload), "cursor": "",
		"processed_items": 0, "total_items": 0, "attempt": 0, "max_attempts": defaultDurableJobMaxAttempts, "chunk_count": 0, "created": now, "updated": now}).Execute(); err != nil {
		return err
	}
	if _, err := txApp.DB().Update(bringInsTable, dbx.Params{"job_id": id}, dbx.HashExp{"id": bring.ID}).Execute(); err != nil {
		return err
	}
	afterCommit(txApp, func() { wakeDurableJobs(txApp) })
	return nil
}

func wakeDurableJobs(app core.App) {
	if runner, ok := app.Store().Get(durableJobRunnerStoreKey).(*durableJobRunner); ok {
		runner.notify()
	}
}

func afterCommit(app core.App, then func()) {
	transaction := app.TxInfo()
	if transaction == nil {
		then()
		return
	}
	transaction.OnComplete(func(err error) error {
		if err == nil {
			then()
		}
		return nil
	})
}

// applyBringIn is the job's turn.
func (r *durableJobRunner) applyBringIn(ctx context.Context, job storedJob) error {
	payload := bringInJobPayload{}
	if err := json.Unmarshal([]byte(job.PayloadJSON), &payload); err != nil {
		return err
	}
	next, err := bringInHostOf(r.app).step(ctx, payload.BringIn, job.Attempt)
	if err != nil {
		return err
	}
	now := r.clock.now()
	changed := dbx.Params{"updated": now.UnixMilli(), "chunk_count": job.ChunkCount + 1}
	switch {
	case next.Over:
		changed["status"] = durableJobStatusCompleted
	case next.Tried:
		changed["attempt"] = job.Attempt + 1
	case !next.Looks:
		changed["attempt"] = 0
	}
	if next.Total > 0 {
		changed["processed_items"], changed["total_items"] = min(next.Done, next.Total), next.Total
	}
	changed["not_before"] = now.Add(max(next.Rest, durableJobReadyDelay)).UnixMilli()
	_, err = r.app.DB().Update("leafen_jobs", changed, dbx.HashExp{"id": job.ID, "status": durableJobStatusQueued}).Execute()
	return err
}

// settleBringIn is a turn that failed past what is tried again — the server
// ended in it time and again, or what is kept of it can't be read —: the part it
// was at ends there, and the rest goes on.
func (r *durableJobRunner) settleBringIn(job storedJob, applyErr error) error {
	payload := bringInJobPayload{}
	if err := json.Unmarshal([]byte(job.PayloadJSON), &payload); err != nil {
		return errors.Join(applyErr, r.fail(job.ID, newDiagnosticReference(), errorCodeBringInFailed))
	}
	r.app.Logger().Warn("an import from a shared file stopped at a part", "bringIn", payload.BringIn, "error", applyErr)
	over, err := bringInHostOf(r.app).givesUp(payload.BringIn, applyErr)
	if err != nil {
		return errors.Join(applyErr, err)
	}
	changed := dbx.Params{"attempt": 0, "updated": r.clock.now().UnixMilli(), "not_before": r.clock.now().Add(durableJobReadyDelay).UnixMilli()}
	if over {
		changed["status"] = durableJobStatusCompleted
	}
	_, err = r.app.DB().Update("leafen_jobs", changed, dbx.HashExp{"id": job.ID, "status": durableJobStatusQueued}).Execute()
	return err
}

// bringInsGoOn has those that wait look again at once: a service came on, or an app was installed.
func bringInsGoOn(app core.App) {
	if _, err := app.DB().NewQuery(`UPDATE {{leafen_jobs}} SET [[not_before]]={:now} WHERE [[kind]]={:kind} AND [[status]]='queued' AND [[not_before]]>{:now}
			AND [[id]] IN (SELECT [[job_id]] FROM {{leafen_bring_ins}} WHERE [[state]] IN ('waiting','canceled','undoing'))`).
		Bind(dbx.Params{"now": time.Now().UnixMilli(), "kind": bringInJobKind}).Execute(); err != nil {
		app.Logger().Warn("imports that wait weren't told to go on", "error", err)
		return
	}
	wakeDurableJobs(app)
}

// startBringIns has what goes on beside the jobs end with the server, and clears up as it starts and each hour.
func startBringIns(event *core.ServeEvent) {
	app := event.App
	ctx, stop := context.WithCancel(context.Background())
	app.OnTerminate().Bind(&hook.Handler[*core.TerminateEvent]{Id: "leafenBringIns", Func: func(ended *core.TerminateEvent) error {
		stop()
		bringInHostOf(app).tasks.close()
		return ended.Next()
	}})
	go runGuardedLoop(ctx, app, "import sweep", make(chan struct{}), func(ctx context.Context, done chan struct{}) {
		defer close(done)
		ticker := time.NewTicker(bringInSweepEvery)
		defer ticker.Stop()
		for {
			if err := sweepBringIns(app, time.Now()); err != nil {
				app.Logger().Warn("imports weren't swept", "error", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	})
}

// sweepBringIns lets go of what no one came back to: files a day old of those
// that ended or wait for an answer, answers no one gave in a week, and files no
// line has. One that says it goes on and has no job left is given one.
func sweepBringIns(app core.App, now time.Time) error {
	if _, err := app.DB().NewQuery(`DELETE FROM {{leafen_bring_ins}} WHERE [[state]] IN ('asking','failed') AND [[updated]]<{:then}
			AND NOT EXISTS (SELECT 1 FROM {{leafen_bring_in_parts}} [[part]] WHERE [[part]].[[bring_in]]={{leafen_bring_ins}}.[[id]] AND [[part]].[[state]]!='left' AND [[part]].[[state]]!='chosen')`).
		Bind(dbx.Params{"then": now.Add(-bringInAskedStays).UnixMilli()}).Execute(); err != nil {
		return err
	}
	stopped := []storedBringIn{}
	if err := app.DB().NewQuery(`SELECT [[id]],[[owner]] FROM {{leafen_bring_ins}} WHERE ([[state]] IN ('reading','running','waiting','undoing') OR [[state]]='canceled' AND [[ended]]=0)
			AND [[updated]]<{:then}
			AND NOT EXISTS (SELECT 1 FROM {{leafen_jobs}} [[job]] WHERE [[job]].[[id]]={{leafen_bring_ins}}.[[job_id]] AND [[job]].[[status]]='queued')`).
		Bind(dbx.Params{"then": now.Add(-time.Minute).UnixMilli()}).All(&stopped); err != nil {
		return err
	}
	for _, bring := range stopped {
		if err := app.RunInTransaction(func(txApp core.App) error { return queueBringIn(txApp, bring) }); err != nil {
			return err
		}
	}
	return sweepBringInFiles(app, now)
}

func sweepBringInFiles(app core.App, now time.Time) error {
	folder := filepath.Join(app.DataDir(), workspaceImportDirectory)
	entries, err := os.ReadDir(folder)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	// Read after the folder: a file made meanwhile is a line's by then.
	kept := []struct {
		ID      string       `db:"id"`
		State   bringInState `db:"state"`
		Updated int64        `db:"updated"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[id]],[[state]],[[updated]] FROM {{leafen_bring_ins}} WHERE [[file_key]]!=''`).All(&kept); err != nil {
		return err
	}
	stays := map[string]bool{}
	for _, bring := range kept {
		goesOn := slices.Contains([]bringInState{bringInReading, bringInRunning, bringInWaiting}, bring.State)
		stays[bring.ID] = goesOn || now.Sub(time.UnixMilli(bring.Updated)) < bringInFileStays
	}
	var failed error
	for _, entry := range entries {
		named := bringInFilePattern.FindStringSubmatch(entry.Name())
		if named == nil || stays[named[1]] {
			continue
		}
		if info, err := entry.Info(); err == nil && now.Sub(info.ModTime()) > time.Minute {
			failed = errors.Join(failed, os.Remove(filepath.Join(folder, entry.Name())))
		}
	}
	return failed
}
