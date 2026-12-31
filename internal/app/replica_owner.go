package app

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Whose replica it is (replica_runner.go): the place's "owner.json", this
// server's mark and the place it last held, the note that its data moved
// elsewhere, and how a place is named.

// errReplicaMoved says another server took the replica over.
type errReplicaMoved struct{ origin string }

func (moved errReplicaMoved) Error() string { return "another server took the replica over" }

// replicaOwner is the replica's "owner.json".
type replicaOwner struct {
	Holder string `json:"holder"`
	// Origin is the owner's address, for a server it replaced to point to.
	Origin string `json:"origin,omitempty"`
	// KeyID is the backup key the replica is sealed with, "" for none: a
	// replica sealed another way starts again.
	KeyID string `json:"keyId,omitempty"`
	Since int64  `json:"since"`
	// Succeeds names, as snapshots name their writer, the servers the owner
	// took the replica over from: a server taking it over in turn goes on
	// as them too (replica_takeover_lineage.go).
	Succeeds []string `json:"succeeds,omitempty"`
}

// replicaHolder is this server's mark, and the place whose replica it last
// held (named as replicaPlace names it).
type replicaHolder struct {
	Holder  string `json:"holder"`
	Claimed string `json:"claimed,omitempty"`
	// Paired is whether a standby followed this server when it last looked:
	// a paired primary that can't raise its beat pauses.
	Paired bool `json:"paired,omitempty"`
	// PairSecret signs the pair's direct checks (replica_pair_check.go): a
	// primary's own, which its connection code carries, or the primary's,
	// on its standby. Only this mark holds it; no backup or replica does.
	PairSecret string `json:"pairSecret,omitempty"`
	// Pairing is this server's last joining as a standby, whose ID no backup
	// or replica holds either (replica_standby_pairing.go).
	Pairing string `json:"pairing,omitempty"`
	// JoinToken is a primary's newest connection code's: a standby joins
	// only with it, so making a code again closes the codes before it that
	// nobody used (2026-11-05: a code copied where it shouldn't have been
	// couldn't be taken back). A standby already paired goes on by the pair
	// secret, which stays.
	JoinToken string `json:"joinToken,omitempty"`
	// Succeeds names, as snapshots name their writer, the servers this one
	// took the replica over from: their backups in the place are its own
	// (replica_takeover_lineage.go).
	Succeeds []string `json:"succeeds,omitempty"`
	// Compared is how far the replica was compared with what its place holds
	// (replica_files_compare.go).
	Compared replicaCompared `json:"compared,omitzero"`
	// Aside is what this server keeps aside of the replica it took over
	// (replica_set_aside.go).
	Aside *replicaAside `json:"keepsAside,omitempty"`
}

// replicaFence is what a moved server keeps: where its data went.
type replicaFence struct {
	MovedTo string `json:"movedTo,omitempty"`
	At      int64  `json:"at"`
	// Settled is that the other server has every file this one held alone
	// as it was taken over (replica_left_behind_send.go).
	Settled bool `json:"settled,omitempty"`
	// Handed is that this server had sent all it held as the other took over,
	// and took no change since.
	Handed bool `json:"handed,omitempty"`
	// ChangesSaid is that the other was told what this server took that didn't
	// reach it, and Changes what that is, nil for nothing (replica_left_changes.go).
	ChangesSaid bool                      `json:"changesSaid,omitempty"`
	Changes     *administratorChangesLeft `json:"changes,omitempty"`
}

// nothingAlone is whether what a standby holds of its own is nowhere else but
// here for nobody: it handed all of it over to the server it follows now, or is
// a new server's, with no workspace yet.
func nothingAlone(app core.App) (bool, error) {
	if fence := readReplicaFence(app.DataDir()); fence != nil && fence.Handed {
		return true, nil
	}
	held := false
	err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_workspaces}})`).Row(&held)
	return !held, err
}

func replicaRoot() string {
	return scheduledBackupStoreJoin(scheduledBackupRootName, replicaFolderName)
}

func readReplicaOwner(store scheduledBackupStore) (*replicaOwner, error) {
	raw, err := scheduledBackupStoreReadAll(store, scheduledBackupStoreJoin(replicaRoot(), replicaOwnerName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	owner := &replicaOwner{}
	if err := json.Unmarshal(raw, owner); err != nil || owner.Holder == "" {
		return nil, errors.New("the replica's owner.json is not valid")
	}
	return owner, nil
}

func writeReplicaOwner(store scheduledBackupStore, owner replicaOwner) error {
	raw, err := json.MarshalIndent(owner, "", " ")
	if err != nil {
		return err
	}
	if err := store.MakeDir(replicaRoot()); err != nil {
		return err
	}
	return store.Replace(scheduledBackupStoreJoin(replicaRoot(), replicaOwnerName), raw)
}

// replicaHolderMu keeps this server's mark whole. Each part of it has its
// own writer — the replication session's claim, the pair's secret and join
// token a connection code makes, a standby's pair secret, whether a standby
// follows — and each changes only its part of the mark as it is when written
// (updateReplicaHolder): a copy read earlier and written back whole undid
// what another wrote meanwhile (a session settling its claim for two
// seconds wiped a code's pair secret and join token, which then let any
// code join).
var replicaHolderMu sync.Mutex

// loadReplicaHolder reads this server's mark, making it the first time.
func loadReplicaHolder(dataDir string) (replicaHolder, error) {
	replicaHolderMu.Lock()
	defer replicaHolderMu.Unlock()
	return loadReplicaHolderLocked(dataDir)
}

// updateReplicaHolder changes this server's mark as it is now, writing it
// only if it changed; an error from change leaves it as it was.
func updateReplicaHolder(dataDir string, change func(*replicaHolder) error) (replicaHolder, error) {
	replicaHolderMu.Lock()
	defer replicaHolderMu.Unlock()
	holder, err := loadReplicaHolderLocked(dataDir)
	if err != nil {
		return holder, err
	}
	changed := holder
	changed.Succeeds = slices.Clone(holder.Succeeds)
	if err := change(&changed); err != nil {
		return holder, err
	}
	if reflect.DeepEqual(changed, holder) {
		return holder, nil
	}
	return changed, writeReplicaHolderLocked(dataDir, changed)
}

// replaceReplicaHolder puts a mark handed on by the server whose data this
// one takes in place of this server's own.
func replaceReplicaHolder(dataDir string, raw []byte) error {
	replicaHolderMu.Lock()
	defer replicaHolderMu.Unlock()
	return writeRestoreFile(dataDir, replicaHolderName, json.RawMessage(raw))
}

// forgetReplicaHolder lets this server's mark go once it was handed on.
func forgetReplicaHolder(dataDir string) error {
	replicaHolderMu.Lock()
	defer replicaHolderMu.Unlock()
	return os.Remove(filepath.Join(dataDir, replicaHolderName))
}

func loadReplicaHolderLocked(dataDir string) (replicaHolder, error) {
	holder := replicaHolder{}
	raw, err := os.ReadFile(filepath.Join(dataDir, replicaHolderName))
	if err == nil && json.Unmarshal(raw, &holder) == nil && holder.Holder != "" {
		return holder, nil
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return holder, err
	}
	mark := make([]byte, 16)
	if _, err := rand.Read(mark); err != nil {
		return holder, err
	}
	holder = replicaHolder{Holder: hex.EncodeToString(mark)}
	return holder, writeReplicaHolderLocked(dataDir, holder)
}

func writeReplicaHolderLocked(dataDir string, holder replicaHolder) error {
	raw, err := json.Marshal(holder)
	if err != nil {
		return err
	}
	return writeRestoreFile(dataDir, replicaHolderName, json.RawMessage(raw))
}

// claimReplicaPlace keeps, in this server's mark, the place whose replica it
// holds now ("" for none).
func claimReplicaPlace(dataDir, place string) (replicaHolder, error) {
	return updateReplicaHolder(dataDir, func(holder *replicaHolder) error {
		holder.Claimed = place
		return nil
	})
}

func readReplicaFence(dataDir string) *replicaFence {
	fence := &replicaFence{}
	if readRestoreFile(filepath.Join(dataDir, replicaFencedName), fence) != nil {
		return nil
	}
	return fence
}

// replicaPlace names a place, as this server keeps whose replica it held.
func replicaPlace(stored storedScheduledBackup) string {
	digest := sha256.Sum256([]byte(strings.Join([]string{stored.Target, stored.Folder, stored.WebDAVURL, stored.WebDAVUsername,
		stored.S3Endpoint, stored.S3Bucket, stored.S3Prefix}, "\x00")))
	return hex.EncodeToString(digest[:12])
}

// replicaDestination names a place and how its replica is sealed, kept only
// in memory: a change in either starts the replica again.
func replicaDestination(app core.App, stored storedScheduledBackup) string {
	secret, _ := scheduledBackupSecretOf(app, stored)
	identity := stored.PasswordCipher + "\x00" + secret.Password
	if secret.Record != nil {
		identity = "key\x00" + secret.Record.ID
	}
	sealed := sha256.Sum256([]byte(identity))
	return replicaPlace(stored) + "-" + hex.EncodeToString(sealed[:8])
}
