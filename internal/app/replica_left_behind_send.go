package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A server taken over sending what it holds alone (replica_left_behind.go),
// while it runs: taking no changes, or following the server that took over
// as its standby. It is done once the other wants no more of it.

const (
	// How soon it looks again: while the other answers or is about to, and
	// once it hasn't for a while — starting still, or of an earlier version,
	// which asks for nothing.
	replicaLeftSendEvery   = 5 * time.Second
	replicaLeftSendWait    = time.Minute
	replicaLeftSendPatient = 10 * time.Minute
	// A content that went and is still wanted after this long goes again.
	replicaLeftSendAgain = 5 * time.Minute
)

// replicaLeftSender is one server's sending of what it left.
type replicaLeftSender struct {
	app core.App
	// files are what it left, in their order; nil until looked for.
	files  []replicaFile
	listed bool
	// heard is when it began or last had an answer.
	heard time.Time
	sent  map[string]time.Time
	show  func(replicaServerLeft)
	// source is the place as it was last opened, at destination: opening one
	// a password seals takes the processor a while.
	source      *replicaSource
	destination string
}

// startLeftBehind starts sending what this server left, if it was taken over
// and hasn't sent it; one at a time.
func (runner *replicationRunner) startLeftBehind(ctx context.Context, fence *replicaFence) {
	if fence == nil || fence.Settled || !runner.leaving.CompareAndSwap(false, true) {
		return
	}
	runner.leavingWait.Go(func() {
		defer runner.leaving.Store(false)
		sender := &replicaLeftSender{app: runner.app, heard: time.Now(), sent: map[string]time.Time{}, show: runner.setLeftBehind}
		defer runner.setLeftBehind(replicaServerLeft{})
		defer sender.close()
		for ctx.Err() == nil {
			done, pause := false, replicaLeftSendEvery
			// A defect in one turn is its failure; the next goes on (panic_guard.go).
			err := guardedError(runner.app, "files left behind", func() (err error) {
				done, pause, err = sender.turn(ctx)
				return err
			})
			if done {
				return
			}
			if err != nil && ctx.Err() == nil {
				runner.app.Logger().Warn("replica: couldn't send the files left behind; trying again", "error", err)
				sender.close()
				pause = replicaLeftSendWait
			}
			select {
			case <-ctx.Done():
			case <-time.After(pause):
			}
		}
	})
}

// turn lists what was left, or sends what of it is wanted; done once none is.
func (sender *replicaLeftSender) turn(ctx context.Context) (done bool, pause time.Duration, err error) {
	dataDir := sender.app.DataDir()
	fence := readReplicaFence(dataDir)
	if fence != nil && fence.Settled {
		return true, 0, nil
	}
	holder, err := loadReplicaHolder(dataDir)
	if err != nil {
		return false, 0, err
	}
	// A server that never wrote a replica left nothing out of one: its data
	// moved whole (server_move_out.go).
	if holder.Claimed == "" {
		return true, 0, settleReplicaFence(dataDir)
	}
	if sender.files == nil && fence != nil {
		if sender.files, err = filesLeftBehind(ctx, sender.app); err != nil {
			return false, 0, err
		}
		if len(sender.files) == 0 {
			return true, 0, settleReplicaFence(dataDir)
		}
	}
	stored, err := loadScheduledBackup(sender.app)
	if err != nil {
		return false, 0, err
	}
	if !stored.targetSet() {
		return fence == nil, replicaLeftSendPatient, nil
	}
	source, err := sender.open(ctx, stored)
	if err != nil {
		return false, 0, err
	}
	writer := scheduledBackupWriterNamed(holder.Holder)
	if fence == nil {
		// Kept apart as a server of its own: what it left stays its own.
		return true, 0, removeReplicaLeft(source.store, source.key, writer)
	}
	if source.owner == nil || source.owner.Holder == holder.Holder || !source.readable {
		return false, replicaLeftSendWait, nil
	}
	if !sender.listed {
		if err := sender.list(source, writer); err != nil {
			return false, 0, err
		}
	}
	// Of the list the other answers, only what this server left is kept.
	held := make(map[string]bool, len(sender.files))
	for _, file := range sender.files {
		held[file.path] = true
	}
	wanted, asked := map[string]bool{}, 0
	answered, err := readReplicaLeftList(source.store, source.key, replicaLeftListPath(source.key, writer, replicaLeftWantedSuffix), func(file replicaLeftFile) error {
		asked++
		if held[file.Path] {
			wanted[file.Path] = true
		}
		return nil
	})
	if err != nil {
		return false, 0, err
	}
	if !answered {
		sender.show(replicaServerLeft{replicaLeftTotal(sender.left(nil)), true})
		switch waited := time.Since(sender.heard); {
		case waited > time.Hour:
			return false, replicaLeftSendPatient, nil
		case waited > replicaLeftSendPatient:
			return false, replicaLeftSendWait, nil
		}
		return false, replicaLeftSendEvery, nil
	}
	sender.heard = time.Now()
	if asked == 0 {
		if err := removeReplicaLeft(source.store, source.key, writer); err != nil {
			return false, 0, err
		}
		sender.app.Logger().Info("replica: the server that took over has every file this one left")
		return true, 0, settleReplicaFence(dataDir)
	}
	return false, replicaLeftSendEvery, sender.send(ctx, source, writer, wanted)
}

// open is the place's replica with its owner of now, opened again where the
// settings name another place or its owner seals it with another key.
func (sender *replicaLeftSender) open(ctx context.Context, stored storedScheduledBackup) (*replicaSource, error) {
	destination := replicaDestination(sender.app, stored)
	if sender.source != nil && sender.source.readable && sender.destination == destination {
		owner, err := readReplicaOwner(sender.source.store)
		if err != nil {
			return nil, err
		}
		if owner != nil && owner.KeyID == sender.source.keyID {
			sender.source.owner = owner
			return sender.source, nil
		}
	}
	sender.close()
	source, err := openReplicaSource(ctx, sender.app, stored, nil)
	if err != nil {
		return nil, err
	}
	sender.source, sender.destination = source, destination
	return source, nil
}

func (sender *replicaLeftSender) close() {
	if sender.source != nil {
		sender.source.close()
		sender.source = nil
	}
}

// list tells the server that took over what there is.
func (sender *replicaLeftSender) list(source *replicaSource, writer string) error {
	err := writeReplicaLeftList(source.store, source.key, replicaLeftListPath(source.key, writer, replicaLeftListSuffix), sender.left(nil))
	sender.listed = err == nil
	return err
}

// left is what of what it left is in wanted, all of it for nil.
func (sender *replicaLeftSender) left(wanted map[string]bool) []replicaLeftFile {
	files := []replicaLeftFile{}
	for _, file := range sender.files {
		if wanted == nil || wanted[file.path] {
			files = append(files, replicaLeftFile{Path: file.path, Bytes: file.bytes})
		}
	}
	return files
}

// send puts the wanted contents at the place, in their order, while fewer
// than replicaLeftWaitingMost wait there to be taken.
func (sender *replicaLeftSender) send(ctx context.Context, source *replicaSource, writer string, wanted map[string]bool) (err error) {
	sender.show(replicaServerLeft{replicaLeftTotal(sender.left(wanted)), true})
	folder := scheduledBackupStoreJoin(replicaLeftFolder(), writer)
	if err := source.store.MakeDir(folder); err != nil {
		return err
	}
	entries, err := source.store.List(folder)
	if errors.Is(err, errBackupPlaceListTooLong) {
		// More wait there than a listing reads — an earlier version sent all it
		// left at once, while the other server was off or slower —, and neither
		// server can tell which: they go, and go again a few thousand at a time.
		sender.app.Logger().Info("replica: more of the files left behind waited at the place than it lists; sending them again")
		entries, err = nil, errors.Join(store404(source.store.RemoveAll(folder)), source.store.MakeDir(folder))
		clear(sender.sent)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	there, gone := replicaLeftContents(entries), map[string]bool{}
	waiting := len(there)
	// Those gone from here too are listed no more, so the other doesn't wait
	// for them: the list goes again once for all of them.
	defer func() {
		if len(gone) > 0 {
			sender.files = slices.DeleteFunc(sender.files, func(file replicaFile) bool { return gone[file.path] })
			err = errors.Join(err, sender.list(source, writer))
		}
	}()
	for _, file := range slices.Clone(sender.files) {
		if err := ctx.Err(); err != nil {
			return err
		}
		sent := sender.sent[file.path]
		if !wanted[file.path] || time.Since(sent) < replicaLeftSendAgain {
			continue
		}
		// The rest go as those there are taken.
		if waiting >= replicaLeftWaitingMost {
			break
		}
		// One sent a while ago that still waits there isn't sent again.
		_, waits := there[replicaLeftContentStart(source.key, file.path)]
		if waits && !sent.IsZero() {
			continue
		}
		err := sender.put(ctx, source, folder, file)
		if errors.Is(err, fs.ErrNotExist) {
			gone[file.path] = true
			continue
		}
		if err != nil {
			return fmt.Errorf("sending %s: %w", file.path, err)
		}
		sender.sent[file.path] = time.Now()
		if !waits {
			waiting++
		}
	}
	return nil
}

func (sender *replicaLeftSender) put(ctx context.Context, source *replicaSource, folder string, file replicaFile) error {
	path := filepath.Join(sender.app.DataDir(), filepath.FromSlash(file.path))
	content, err := os.Open(path)
	if err != nil {
		return err
	}
	defer content.Close()
	until := readerUntil(ctx)
	hash := sha256.New()
	if _, err := io.Copy(hash, until(content)); err != nil {
		return err
	}
	if _, err := content.Seek(0, io.SeekStart); err != nil {
		return err
	}
	target := scheduledBackupStoreJoin(folder, replicaLeftContentName(source.key, file.path, hex.EncodeToString(hash.Sum(nil))))
	// One cut off before may be there in part: it goes anew.
	if err := store404(source.store.RemoveAll(target)); err != nil {
		return err
	}
	output, err := source.store.Create(target)
	if err != nil {
		return err
	}
	sealed, err := source.key.writer(output)
	if err != nil {
		return errors.Join(err, output.Close(), source.store.RemoveAll(target))
	}
	_, copyErr := io.Copy(sealed, until(content))
	if err := errors.Join(copyErr, sealed.Close(), output.Close()); err != nil {
		return errors.Join(err, store404(source.store.RemoveAll(target)))
	}
	return nil
}

// removeReplicaLeft takes a server's lists and contents away from the place.
func removeReplicaLeft(store scheduledBackupStore, key *scheduledBackupKey, writer string) error {
	return errors.Join(store404(store.RemoveAll(scheduledBackupStoreJoin(replicaLeftFolder(), writer))),
		store404(store.RemoveAll(replicaLeftListPath(key, writer, replicaLeftListSuffix))),
		store404(store.RemoveAll(replicaLeftListPath(key, writer, replicaLeftWantedSuffix))))
}

// settleReplicaFence keeps, in the note that this server's data moved, that
// nothing of it is left to send.
func settleReplicaFence(dataDir string) error {
	fence := readReplicaFence(dataDir)
	if fence == nil || fence.Settled {
		return nil
	}
	fence.Settled = true
	return writeRestoreFile(dataDir, replicaFencedName, *fence)
}

// keepLeftBehind gives the data a server switches to, as it takes the
// replica back from the one that took over from it, the files it holds alone
// still and that one wanted, or hadn't answered about; what it was sending
// at the place goes.
func (session *standbySession) keepLeftBehind(ctx context.Context, staged string) error {
	app := session.runner.app
	if fence := readReplicaFence(app.DataDir()); fence == nil || fence.Settled {
		return nil
	}
	files, err := filesLeftBehind(ctx, app)
	if err != nil || len(files) == 0 {
		return err
	}
	writer := scheduledBackupWriterNamed(session.holder)
	held := make(map[string]bool, len(files))
	for _, file := range files {
		held[file.path] = true
	}
	asked := map[string]bool{}
	answered, err := readReplicaLeftList(session.store, session.key, replicaLeftListPath(session.key, writer, replicaLeftWantedSuffix), func(file replicaLeftFile) error {
		if held[file.Path] {
			asked[file.Path] = true
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, file := range files {
		if answered && !asked[file.path] {
			continue
		}
		source, target := filepath.Join(app.DataDir(), filepath.FromSlash(file.path)), filepath.Join(staged, filepath.FromSlash(file.path))
		if _, err := os.Lstat(target); err == nil {
			continue
		}
		info, err := os.Stat(source)
		if err == nil {
			err = errors.Join(os.MkdirAll(filepath.Dir(target), 0o700), copyMigrationRecoveryFile(source, target, info))
		}
		if err != nil {
			return err
		}
	}
	return removeReplicaLeft(session.store, session.key, writer)
}
