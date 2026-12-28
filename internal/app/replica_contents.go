package app

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"time"

	"github.com/benbjohnson/litestream"
	"github.com/superfly/ltx"

	"leafen.org/leafen/internal/datafiles"
)

// What a replica is to hold, which it says itself. A replica that starts sends
// each database whole, and a large one takes minutes, or hours on a slow line.
// Lost meanwhile, the server's replica had no trace of the databases that
// hadn't gone: a restore put the rest back, said it went well, and the drive or
// the messenger was empty. So the server that sends says first which databases
// there are, before any of them goes, and once every file was there. Whoever
// reads the replica — a restore, a standby — tells what hasn't come from that.
//
// A server of a version before said nothing. What its replica should have is
// made out from what it does have: the services every server since
// replicaServicesSince has a database of, but those turned off, and the apps its
// platform's records name. Whether one that isn't there was never sent or never
// used can't be told, and is said so (replicaReach.unsaid).

const (
	replicaContentsName = "contents.json"
	// replicaServicesSince is the first version whose servers have databases
	// beside the documents'.
	replicaServicesSince = "0.10.0"
)

type replicaContents struct {
	Holder string `json:"holder"`
	// Databases are the files' names.
	Databases []string `json:"databases"`
	// Went are those of them that were there once.
	Went []string `json:"went"`
	// Files is that every file was there once.
	Files bool `json:"files"`
	// Behind are the databases with a change that has waited for
	// replicaBehindSaid, or that a stop left, each with the transaction it is;
	// said until it is there.
	Behind map[string]uint64 `json:"behind,omitempty"`
}

// replicaBehindSaid is how far behind its server a database may be with nothing
// lacking of it: what a replica is for loses the last seconds. Further behind,
// as after an outage of its place or a large import, it lacks what it waits for.
const replicaBehindSaid = 10 * time.Second

// readReplicaContents answers nil where the replica doesn't say.
func readReplicaContents(store scheduledBackupStore) (*replicaContents, error) {
	contents := &replicaContents{}
	if present, err := readReplicaJSON(store, replicaContentsName, contents); err != nil || !present {
		return nil, err
	}
	return contents, nil
}

// wentNames are the databases that were in the replica once, none for one that
// doesn't say.
func (contents *replicaContents) wentNames() []string {
	if contents == nil {
		return nil
	}
	return contents.Went
}

// sayContents says in the replica what it is to hold, where that isn't what it
// says already: as a session starts, before it sends a database more, and once
// every file was there.
func (session *replicationSession) sayContents(more ...*litestream.DB) error {
	return session.sayContentsBehind(replicaBehindSaid, more...)
}

// sayContentsBehind is that, with what has waited for so long said to be behind.
func (session *replicationSession) sayContentsBehind(long time.Duration, more ...*litestream.DB) error {
	now := time.Now()
	contents := replicaContents{Holder: session.holder, Databases: []string{}, Went: []string{}, Behind: session.stillBehind(session.behindFor(long, now)),
		Files: session.contents.Files || session.files.sending.state(now).once}
	for _, database := range append(session.databases(), more...) {
		// An app removed with its data has no file any more.
		if _, err := os.Stat(database.Path()); err == nil {
			contents.Databases = append(contents.Databases, filepath.Base(database.Path()))
		}
	}
	slices.Sort(contents.Databases)
	for _, name := range contents.Databases {
		if session.went(name) {
			contents.Went = append(contents.Went, name)
		}
	}
	if reflect.DeepEqual(contents, session.contents) {
		return nil
	}
	if err := writeReplicaJSON(session.store, replicaContentsName, contents); err != nil {
		return err
	}
	session.contents = contents
	return nil
}

// replicaServicesUnsaid are the files of the services a server that said nothing
// has a database of; those of a service that came later said so.
var replicaServicesUnsaid = []string{"directory.db", "drive.db", "messenger.db", "platform.db"}

// replicaExpects are the services' databases a replica is to hold, by their
// files' names, and whether it is only made out that it is: folder has the
// databases put together of it, sentBy is its server's version.
func replicaExpects(ctx context.Context, contents *replicaContents, folder, sentBy string) (names []string, unsaid bool, err error) {
	if contents != nil {
		return slices.DeleteFunc(contents.Databases, func(name string) bool { return name == dataDatabaseFile || !datafiles.ServiceName(name) }), false, nil
	}
	if sentBy == "" || NewerReleaseVersion(replicaServicesSince, sentBy) {
		return nil, true, nil
	}
	off := map[string]bool{}
	if err := datafiles.OpenAt(folder, datafiles.File{Name: datafiles.DocumentsFile}, func(db *sql.DB) error {
		off, err = servicesOffIn(ctx, db)
		return err
	}); err != nil {
		return nil, true, err
	}
	for _, file := range datafiles.Services() {
		if !slices.Contains(replicaServicesUnsaid, file.Name) || restsWith(file, off) {
			continue
		}
		names = append(names, file.Name)
		if _, err := os.Stat(filepath.Join(folder, file.Name)); file.Names == nil || errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err := datafiles.OpenAt(folder, file, func(db *sql.DB) error {
			others, err := file.Names(ctx, db)
			names = append(names, others...)
			return err
		}); err != nil {
			return nil, true, err
		}
	}
	return names, true, nil
}

// restsWith is whether a file's service, or every one it is for, is off.
func restsWith(file datafiles.File, off map[string]bool) bool {
	services := file.For
	if len(services) == 0 {
		services = []string{file.Service}
	}
	return !slices.ContainsFunc(services, func(service string) bool { return !off[service] })
}

// replicaSentBy is the version of the server that sends a replica, or sent it
// last, "" unknown.
func replicaSentBy(store scheduledBackupStore) (string, error) {
	lease := replicaLease{}
	_, err := readReplicaJSON(store, replicaLeaseName, &lease)
	return lease.Version, err
}

// servicesOffIn is the services off (loadServiceSwitches) of a data.db that may be of a version
// before the setting.
func servicesOffIn(ctx context.Context, documents *sql.DB) (map[string]bool, error) {
	kept, stored := 0, ""
	if err := documents.QueryRowContext(ctx, `SELECT count(*) FROM pragma_table_info('leafen_server_settings') WHERE name = 'services_off'`).Scan(&kept); err != nil || kept == 0 {
		return map[string]bool{}, err
	}
	err := documents.QueryRowContext(ctx, `SELECT services_off FROM leafen_server_settings WHERE id = 'default'`).Scan(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return splitServiceNames(stored), err
}

// replicaLastFile is the file of a database's replica that goes furthest, nil
// for none; one that goes to enough ends the search, 0 for all of them.
func replicaLastFile(ctx context.Context, client *replicaStoreClient, enough ltx.TXID) (*ltx.FileInfo, error) {
	last := (*ltx.FileInfo)(nil)
	for level := 0; level <= litestream.SnapshotLevel; level++ {
		listed, err := client.LTXFiles(ctx, level, 0, false)
		if err != nil {
			return nil, err
		}
		for listed.Next() {
			if info := listed.Item(); last == nil || info.MaxTXID > last.MaxTXID {
				last = info
			}
		}
		if err := listed.Close(); err != nil {
			return nil, err
		}
		if enough > 0 && last != nil && last.MaxTXID >= enough {
			break
		}
	}
	return last, nil
}

// replicaFileChangedAt is the time of a file's last change, as the server that
// sent it had it: the time its place has for the file is that of its copying.
func replicaFileChangedAt(ctx context.Context, client *replicaStoreClient, file *ltx.FileInfo) (time.Time, error) {
	opened, err := client.OpenLTXFile(ctx, file.Level, file.MinTXID, file.MaxTXID, 0, 0)
	if err != nil {
		return time.Time{}, err
	}
	header, _, err := ltx.PeekHeader(opened)
	return time.UnixMilli(header.Timestamp), errors.Join(err, opened.Close())
}

// replicaAsOf is as of when a database of a replica is, and what of it the
// replica is known to lack: nil where its server had it all there but the last
// seconds.
func replicaAsOf(ctx context.Context, client *replicaStoreClient, name string, contents *replicaContents) (asOf replicaReach, short *replicaReach, err error) {
	last, err := replicaLastFile(ctx, client, 0)
	if err != nil || last == nil {
		return replicaReach{name: name}, nil, err
	}
	asOf = replicaReach{name: name, last: last.MaxTXID}
	if asOf.at, err = replicaFileChangedAt(ctx, client, last); err != nil {
		return asOf, nil, err
	}
	if contents != nil && uint64(last.MaxTXID) < contents.Behind[name] {
		short = &replicaReach{name: name, at: asOf.at, last: last.MaxTXID, unsent: true}
	}
	return asOf, short, nil
}
