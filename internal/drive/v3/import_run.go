package v3

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/drive/guarded"
)

// How an import runs: on the server's own, importsAtOnce at a time and one a
// person, each archive as soon as it is in (import_unpack.go), from where it
// was — the archive's next entry is written in the same write as what came
// before it, so a server that stops loses at most the turn it was in, and
// takes that turn again. What the source says of the items besides their
// bytes follows (import_facts.go), then the sharing the person asked to have
// made again (import_shares.go).

const (
	importsAtOnce = 2
	// importAgain is how long an import the server couldn't go on with or
	// even stop waits before it is taken up again.
	importAgain = 30 * time.Second
)

// importGoing is the SQL condition, on an import i, for one that hasn't ended.
const importGoing = `i.state IN ('receiving', 'waiting', 'running')`

// importing are the imports running now.
type importing struct {
	mutex   sync.Mutex
	running map[string]*importRun
}

func (all *importing) stop(id string) {
	all.mutex.Lock()
	defer all.mutex.Unlock()
	if run := all.running[id]; run != nil {
		run.cancel()
	}
}

// reading is how much of the files an import is bringing in now it has read.
func (all *importing) reading(id string) int64 {
	all.mutex.Lock()
	defer all.mutex.Unlock()
	if run := all.running[id]; run != nil {
		return run.reading.Load()
	}
	return 0
}

// ResumeImports goes on with the imports a server that stopped left
// unfinished: the drive calls it as it starts serving.
func (api *API) ResumeImports() {
	api.importSoon()
}

// importSoon starts the imports waiting their turn.
func (api *API) importSoon() {
	go func() {
		defer func() { guarded.Note("starting the waiting imports", recover()) }()
		api.importing.mutex.Lock()
		defer api.importing.mutex.Unlock()
		if api.importing.running == nil {
			api.importing.running = map[string]*importRun{}
		}
		for len(api.importing.running) < importsAtOnce {
			ctx, cancel := context.WithCancel(context.Background())
			var ids, people []string
			for id, run := range api.importing.running {
				ids, people = append(ids, id), append(people, run.userID)
			}
			run := &importRun{api: api, cancel: cancel}
			if err := api.store.DB().QueryRowContext(ctx, `SELECT i.id, i.user_id FROM imports i WHERE `+importGoing+`
				AND i.id NOT IN (SELECT value FROM json_each(?)) AND i.user_id NOT IN (SELECT value FROM json_each(?))
				AND (i.state <> 'receiving' OR EXISTS (SELECT 1 FROM import_archives a WHERE a.import_id = i.id AND a.done = 0 AND NOT (`+archiveWaits+`)))
				ORDER BY i.created_time LIMIT 1`, listed(ids), listed(people)).Scan(&run.id, &run.userID); err != nil {
				cancel()
				return
			}
			api.importing.running[run.id] = run
			go run.do(ctx)
		}
	}()
}

// importRun is an import while it runs.
type importRun struct {
	api        *API
	id, userID string
	cancel     context.CancelFunc
	// reading counts the bytes read of the turn's files.
	reading atomic.Int64

	person member
	source string
	// settings are those of the organization's move it is part of, which
	// files come (data_migration_settings.go).
	settings migrationSettings
	// place is the import's own folder: named before it is made, so what is
	// known of the source before anything comes has where to be kept.
	place string
	turns *pace
	// folders are the import's folders met in this turn, by their path: the
	// item each is, or that it was deleted here.
	folders map[string]importFolder
	// names are the names the source spells otherwise than the paths they end
	// (spell), by those paths.
	names map[string]string
	// ahead are the archive's entries read ahead, from start on.
	ahead struct {
		start   int
		entries []incoming
	}
}

type importFolder struct {
	id   string
	gone bool
}

// importStop is why an import stops before its end, kept on it.
type importStop string

func (stop importStop) Error() string { return importReason(string(stop)) }

// errImportEnded is an import stopped or put away while it ran: nothing is
// written any more. errImportWaits is one with nothing to do until more of
// it has come.
var (
	errImportEnded = errors.New("drive: the import was stopped")
	errImportWaits = errors.New("drive: the import waits for more of it")
)

// do runs the import to its end, or to what stops it.
func (run *importRun) do(ctx context.Context) {
	api := run.api
	settled := false
	defer func() {
		if guarded.Note("running an import", recover()) {
			settled = run.settle(importStop("backendError"))
		}
		run.cancel()
		api.importing.mutex.Lock()
		delete(api.importing.running, run.id)
		api.importing.mutex.Unlock()
		if settled {
			api.importSoon()
		} else {
			time.AfterFunc(importAgain, api.importSoon)
		}
		api.indexSoon()
	}()
	err := run.bring(ctx)
	if ctx.Err() != nil || errors.Is(err, errImportEnded) || errors.Is(err, errImportWaits) {
		settled = true
		return
	}
	settled = run.settle(err)
}

// settle writes how the import ended, saying whether it could.
func (run *importRun) settle(err error) bool {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db, now := run.api.store.DB(), Now()
	if err == nil {
		if _, err := db.ExecContext(ctx, `UPDATE imports AS i SET state = 'done', reason = '', updated_time = ?, finished_time = ?
			WHERE i.id = ? AND `+importGoing, now, now, run.id); err != nil {
			return false
		}
		run.removeArchives(ctx)
		return true
	}
	var stop importStop
	if !errors.As(err, &stop) {
		stop = "backendError"
	}
	_, err = db.ExecContext(ctx, `UPDATE imports AS i SET state = 'stopped', reason = ?, updated_time = ? WHERE i.id = ? AND `+importGoing,
		string(stop), now, run.id)
	return err == nil
}

// removeArchives deletes the drive's own ZIPs an import was asked to delete
// once done, where the person may.
func (run *importRun) removeArchives(ctx context.Context) {
	files, err := idsOf(ctx, run.api.store.DB(), `SELECT file_id FROM import_archives WHERE import_id = ? AND remove = 1 AND file_id IS NOT NULL`, run.id)
	if err != nil {
		return
	}
	for _, id := range files {
		item, role, err := run.api.find(ctx, run.api.store.DB(), run.person, id, "reader")
		if err == nil && (role == "owner" || item.Drive.Valid && role == "organizer") {
			_ = run.api.removeTree(ctx, run.person, item, stillGoing(`SELECT id FROM files WHERE trashed = 0`, id))
		}
	}
}

// memberOf is a person of the drive by their ID, for work done as them with
// no sign-in of theirs; sql.ErrNoRows for one who may no longer act.
func (api *API) memberOf(ctx context.Context, userID string) (member, error) {
	person := member{Identity: account.Identity{UserID: userID}}
	err := api.store.DB().QueryRowContext(ctx, `SELECT organization_id, root_folder_id, display_name, email_address FROM members WHERE user_id = ?`,
		userID).Scan(&person.organizationID, &person.rootFolderID, &person.Name, &person.Email)
	if err == nil && api.checks.MayAct != nil {
		may, err := api.checks.MayAct(ctx, userID)
		if err != nil {
			return person, err
		}
		if !may {
			return person, sql.ErrNoRows
		}
	}
	return person, err
}

// ready fills in what the run needs of its import.
func (run *importRun) ready(ctx context.Context, one *importRow) error {
	run.source, run.place = one.source, one.folderID
	run.turns = newPace(ctx, run.api.store.DB(), &run.api.requests, importTurn, importMost)
	run.folders = map[string]importFolder{}
	var err error
	if run.person, err = run.api.memberOf(ctx, run.userID); errors.Is(err, sql.ErrNoRows) {
		return importStop("accountEnded")
	}
	if err != nil {
		return err
	}
	run.settings, err = settingsOf(ctx, run.api.store.DB(), one.migration)
	return err
}

// bring brings in what the import has left, each archive as it is in.
func (run *importRun) bring(ctx context.Context) error {
	db := run.api.store.DB()
	one, err := scanImport(db.QueryRowContext(ctx, importSelect+` WHERE i.id = ?`, run.id))
	if err != nil {
		return err
	}
	if err := run.ready(ctx, one); err != nil {
		return err
	}
	for {
		now := Now()
		if _, err := db.ExecContext(ctx, `UPDATE imports AS i SET state = CASE state WHEN 'waiting' THEN 'running' ELSE state END,
			started_time = COALESCE(started_time, ?), updated_time = ? WHERE i.id = ? AND `+importGoing, now, now, run.id); err != nil {
			return err
		}
		archive, left, err := run.nextArchive(ctx)
		if err != nil {
			return err
		}
		if archive != nil {
			if err := run.archive(ctx, archive); err != nil {
				return err
			}
			continue
		}
		if left > 0 {
			return errImportWaits
		}
		break
	}
	if one.door {
		if err := run.closeDoor(ctx); err != nil {
			return err
		}
	}
	if err := run.settleFacts(ctx); err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, `UPDATE imports SET had_shares = EXISTS (SELECT 1 FROM import_listed WHERE place = imports.folder_id
		AND facts LIKE '%"shares":%') WHERE id = ?`, run.id); err != nil {
		return err
	}
	return run.share(ctx)
}

// makePlace makes the import's own folder, once there is something to put
// in it: not before, when it may yet be given up.
func (run *importRun) makePlace(ctx context.Context) error {
	api := run.api
	one, err := scanImport(api.store.DB().QueryRowContext(ctx, importSelect+` WHERE i.id = ?`, run.id))
	if err != nil || one.made {
		return err
	}
	return run.commit(ctx, func(q querier, _ *importTally) error {
		// Another of the import's files, sent at the same time, may have made it.
		var made bool
		if err := q.QueryRowContext(ctx, `SELECT made FROM imports WHERE id = ?`, run.id).Scan(&made); err != nil || made {
			return err
		}
		// A day's second folder from a source says it is another.
		name, kind, id := importSources[run.source]+" — "+time.Now().Format("2006-01-02"), FolderType, run.place
		taken, err := idsOf(ctx, q, `SELECT name FROM files WHERE parent_id = ? AND trashed = 0 AND name >= ? AND name < ?`, one.parentID, name, name+"\U0010ffff")
		if err != nil {
			return err
		}
		for day, number := name, 2; slices.Contains(taken, name); number++ {
			name = fmt.Sprintf("%s (%d)", day, number)
		}
		_, err = api.insertFile(ctx, q, run.person, metadata{fileChangeWire: fileChangeWire{ID: &id, Name: &name, MimeType: &kind, Parents: []string{one.parentID}}, unseen: true}, nil)
		var refused *apiError
		if errors.As(err, &refused) {
			return importStop("noAccess")
		}
		if err == nil {
			_, err = q.ExecContext(ctx, `UPDATE files SET origin_source = ?, origin_path = '' WHERE id = ?`, "import:"+run.source, id)
		}
		if err == nil {
			_, err = q.ExecContext(ctx, `UPDATE imports SET made = 1 WHERE id = ?`, run.id)
		}
		return err
	})
}

// importTally is what a turn did, written on the import with it.
type importTally struct {
	files, bytes, imported, updated, unchanged, shared int64
	failures                                           []importFailure
}

func (tally *importTally) left(path, reason, message string, count int64) {
	tally.failures = append(tally.failures, importFailure{Path: path, Reason: reason, Message: message, Count: count})
}

// commit runs a turn's write with its tally, while the import still goes on.
func (run *importRun) commit(ctx context.Context, write func(querier, *importTally) error) error {
	tx, err := run.api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	tally := &importTally{}
	if err := write(&prepared{Tx: tx, made: map[string]*sql.Stmt{}}, tally); err != nil {
		return err
	}
	var failed int64
	for _, line := range tally.failures {
		failed += line.Count
		if _, err := tx.ExecContext(ctx, `INSERT INTO import_failures (import_id, path, reason, message, count) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (import_id, path, reason) DO UPDATE SET count = count + excluded.count`, run.id, line.Path, line.Reason, line.Message, line.Count); err != nil {
			return err
		}
	}
	kept, err := tx.ExecContext(ctx, `UPDATE imports AS i SET files_done = files_done + ?, bytes_done = bytes_done + ?, imported = imported + ?,
		updated = updated + ?, unchanged = unchanged + ?, failed = failed + ?, shared = shared + ?, updated_time = ? WHERE i.id = ? AND `+importGoing,
		tally.files, tally.bytes, tally.imported, tally.updated, tally.unchanged, failed, tally.shared, Now(), run.id)
	if err != nil {
		return err
	}
	if changed, err := kept.RowsAffected(); err != nil || changed != 1 {
		return errors.Join(errImportEnded, err)
	}
	run.reading.Store(0)
	return tx.Commit()
}
