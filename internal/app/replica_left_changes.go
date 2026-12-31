package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"slices"
	"strconv"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Changes left behind at a takeover. A primary that stopped as its standby took
// over may have taken changes in its last seconds that never reached the
// replica. The files it holds alone follow by themselves (replica_left_behind.go);
// its databases' changes don't: the other server went on from where the replica
// ended, and the two can't be put together. What they are is told instead, so
// that somebody can go and copy them. The server that took over leaves in
// "replica/left" as of when each database came:
//
//   - "<server>.asof.json", by the name of the server taken over, with what each
//     holds of the last minutes before it (replica_left_held.go);
//   - "<server>.changes.json", what that server, once it runs again, finds it
//     took beyond: the pages by name, how many comments, and what each service
//     counts of its own (Service.ChangedSince).
//
// Both servers' settings say it, and the administrators of the one that goes on
// are told in their inbox. One handed over whole left nothing, and isn't asked.

const (
	replicaLeftAsOfSuffix    = ".asof.json"
	replicaLeftChangesSuffix = ".changes.json"
	// replicaLeftPagesNamed is how many pages are told by name.
	replicaLeftPagesNamed = 20
	// replicaLeftChangesTold is how long the settings go on saying it: as long
	// as a server that takes over again keeps its data from before.
	replicaLeftChangesTold = 30 * 24 * time.Hour

	takeoverChangesLeftActivityPrefix = "takeover-changes-left:"
	// takeoverHeldName is what the databases held (replicaHeld) in the takeover's note, until it is asked with.
	takeoverHeldName = "held"
)

// replicaLeftAsOf is as of when, in milliseconds, each database came, and what
// each then held, none where the server that took over doesn't say.
type replicaLeftAsOf struct {
	Databases map[string]int64       `json:"databases"`
	Held      map[string]replicaHeld `json:"held,omitempty"`
}

func takeoverAsOf(reaches []replicaReach) map[string]int64 {
	asOf := map[string]int64{}
	for _, reach := range reaches {
		if !reach.at.IsZero() {
			asOf[reach.name] = reach.at.UnixMilli()
		}
	}
	return asOf
}

func (left *administratorChangesLeft) any() bool { return left != nil && left.count() > 0 }

func (left *administratorChangesLeft) count() int {
	count := len(left.Pages) + left.MorePages + left.Comments
	for _, service := range left.Services {
		count += service.Count
	}
	return count
}

// putReplicaLeftNote writes one of the two notes, sealed where the place is.
func putReplicaLeftNote(store scheduledBackupStore, key *scheduledBackupKey, path string, note any) error {
	raw, err := json.Marshal(note)
	if err != nil {
		return err
	}
	if key != nil {
		sealed := bytes.Buffer{}
		if err := key.seal(&sealed, bytes.NewReader(raw)); err != nil {
			return err
		}
		raw = sealed.Bytes()
	}
	return errors.Join(store.MakeDir(replicaLeftFolder()), store.Replace(path, raw))
}

func readReplicaLeftNote(store scheduledBackupStore, key *scheduledBackupKey, path string, note any) (bool, error) {
	reader, err := key.reader(store, path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	err = json.NewDecoder(reader).Decode(note)
	return err == nil, errors.Join(err, reader.Close())
}

// changesDue is whether the server that took this one over is still to be told
// what this one took since; one of an earlier version never asks, and isn't
// waited for longer than it takes one to start.
func (sender *replicaLeftSender) changesDue(fence *replicaFence) bool {
	return fence != nil && !fence.Handed && !fence.ChangesSaid && time.Since(sender.began) < replicaLeftTakeLately
}

// sayChanges answers it, once it has said as of when its databases came.
func (sender *replicaLeftSender) sayChanges(ctx context.Context, source *replicaSource, writer string, fence *replicaFence) error {
	asOf := replicaLeftAsOf{}
	if asked, err := readReplicaLeftNote(source.store, source.key, replicaLeftListPath(source.key, writer, replicaLeftAsOfSuffix), &asOf); err != nil || !asked {
		return err
	}
	left, err := changesLeftSince(ctx, sender.app, asOf)
	if err != nil {
		return err
	}
	if err := putReplicaLeftNote(source.store, source.key, replicaLeftListPath(source.key, writer, replicaLeftChangesSuffix), left); err != nil {
		return err
	}
	fence.ChangesSaid = true
	if left.any() {
		fence.Changes = left
		sender.app.Logger().Warn("replica: this server took changes the server that took over doesn't have",
			"pages", len(left.Pages)+left.MorePages, "comments", left.Comments, "services", len(left.Services))
	}
	return writeRestoreFile(sender.app.DataDir(), replicaFencedName, *fence)
}

// hearChangesLeft asks the server this one took over what it took that didn't
// come, and keeps and tells the answer, once.
func (taker *replicaLeftTaker) hearChangesLeft(ctx context.Context, entries []scheduledBackupStoreEntry) error {
	session := taker.session
	app := session.runner.app
	takeover, name := readTakeover(app)
	// One not announced yet, about to be renamed, is left to the next turn.
	if takeover == nil || name == standbyTakeoverName || takeover["changesLeft"] != nil {
		return nil
	}
	writer, _ := takeover["leftBy"].(string)
	said, _ := takeover["asOf"].(map[string]any)
	if writer == "" || len(said) == 0 {
		return nil
	}
	there := func(suffix string) bool {
		return slices.ContainsFunc(entries, func(entry scheduledBackupStoreEntry) bool {
			return entry.Name == writer+session.key.fileName(suffix)
		})
	}
	changes, asked := replicaLeftListPath(session.key, writer, replicaLeftChangesSuffix), replicaLeftListPath(session.key, writer, replicaLeftAsOfSuffix)
	if !there(replicaLeftChangesSuffix) {
		if there(replicaLeftAsOfSuffix) {
			return nil
		}
		asOf := replicaLeftAsOf{Databases: map[string]int64{}}
		for database, at := range said {
			if moment, ok := at.(float64); ok {
				asOf.Databases[database] = int64(moment)
			}
		}
		if held, err := json.Marshal(takeover[takeoverHeldName]); err != nil || json.Unmarshal(held, &asOf.Held) != nil {
			asOf.Held = nil
		}
		if err := session.guard(ctx); err != nil {
			return err
		}
		return putReplicaLeftNote(session.store, session.key, asked, asOf)
	}
	left := &administratorChangesLeft{}
	if answered, err := readReplicaLeftNote(session.store, session.key, changes, left); err != nil || !answered {
		return err
	}
	if err := session.guard(ctx); err != nil {
		return err
	}
	takeover["changesLeft"], takeover["changesLeftAt"] = left, time.Now().UnixMilli()
	delete(takeover, takeoverHeldName)
	if err := writeRestoreFile(restoreWorkDir(app.DataDir()), name, takeover); err != nil {
		return err
	}
	if left.any() {
		at, _ := takeover["at"].(float64)
		notifyAdministratorsOfServer(app, takeoverChangesLeftActivityPrefix, strconv.FormatInt(int64(at), 10), strconv.Itoa(left.count()), "", "/server/standby", false)
	}
	return errors.Join(store404(session.store.RemoveAll(changes)), store404(session.store.RemoveAll(asked)))
}

// projectChangesLeft is what the settings say of it: a server taken over of its
// own changes, and the one that took over of the other's.
func projectChangesLeft(app core.App, takeover map[string]any) *administratorChangesLeft {
	if fence := readReplicaFence(app.DataDir()); fence != nil {
		return fence.Changes
	}
	at, _ := takeover["changesLeftAt"].(float64)
	raw, err := json.Marshal(takeover["changesLeft"])
	left := &administratorChangesLeft{}
	if at == 0 || time.Since(time.UnixMilli(int64(at))) > replicaLeftChangesTold || err != nil || json.Unmarshal(raw, left) != nil || !left.any() {
		return nil
	}
	return left
}
