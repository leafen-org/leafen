package smoke

import (
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

const (
	backupSnapshotWait = 90 * time.Second
	backupLaterTitle   = "Made after the snapshot"
)

// TestScheduledBackupSnapshot turns scheduled backups on into a folder by
// the server's environment, asks for a backup as Back up now does, and
// brings the data back from that one snapshot into a new folder: it has all
// the snapshot held and nothing made after it. A snapshot whose receipt is
// wrong, or one of whose files was damaged, is refused, leaving the folder
// as it was.
func TestScheduledBackupSnapshot(t *testing.T) {
	t.Parallel()
	b := newBackupWalk(t)
	var snapshot, receipt, laterID string
	steps := []backupStep{{"ServeWithScheduledBackups", func(t *testing.T) {
		if err := os.Mkdir(b.backupsDir(), 0o700); err != nil {
			t.Fatal(err)
		}
		// Only the server's start takes it: the folder it backs up to.
		b.serveEmptyFolderWith(t, "LEAFEN_BACKUP_FOLDER="+b.backupsDir())
	}}}
	steps = append(steps, b.dataSteps()...)
	steps = append(steps, []backupStep{
		{"BackUpNow", func(t *testing.T) {
			// Turned on, the schedule backs up as the server starts;
			// asked once that one ends, it backs up the data made since.
			first := b.waitForSnapshot(t, "")
			if !first.Enabled || !first.SetByEnvironment || first.Folder != b.backupsDir() {
				t.Fatalf("the schedule the environment set is %+v", first)
			}
			api(t, b.server.origin, b.key, http.MethodPost, "/admin/backups/schedule/run", map[string]any{}, nil,
				http.StatusAccepted)
			made := b.waitForSnapshot(t, first.LastSnapshot)
			if !sha256Pattern.MatchString(made.LastSnapshotSHA256) {
				t.Fatalf("the snapshot's receipt is %q", made.LastSnapshotSHA256)
			}
			snapshot = filepath.Join(b.backupsDir(), "Leafen backups", "snapshots", made.LastSnapshot)
			receipt = made.LastSnapshotSHA256
			if got := backupReceiptOf(t, filepath.Join(snapshot, "snapshot.json")); got != receipt {
				t.Fatalf("the snapshot's list has the SHA-256 %s, not its receipt %s", got, receipt)
			}
		}},
		{"AChangeAfterTheSnapshot", func(t *testing.T) {
			var made pageAnswer
			api(t, b.server.origin, b.key, http.MethodPost, "/pages", map[string]any{
				"requestId": "backup-later-" + newID(t), "workspaceId": b.workspaceID, "title": backupLaterTitle,
			}, &made, http.StatusCreated, http.StatusOK)
			laterID = made.Page.ID
		}},
		{"ListsTheSnapshots", func(t *testing.T) {
			var list struct {
				Snapshots []struct {
					Name     string `json:"name"`
					Readable bool   `json:"readable"`
					Files    int    `json:"files"`
				} `json:"snapshots"`
			}
			api(t, b.server.origin, b.key, http.MethodGet, "/admin/backups/schedule/snapshots", nil, &list, http.StatusOK)
			if len(list.Snapshots) != 2 || list.Snapshots[0].Name != filepath.Base(snapshot) ||
				!list.Snapshots[0].Readable || list.Snapshots[0].Files == 0 {
				t.Fatalf("the backups list the snapshots %+v, newest first, not the two made with %s the newest",
					list.Snapshots, filepath.Base(snapshot))
			}
		}},
		{"RefusesAnotherReceipt", func(t *testing.T) {
			b.refusedRestore(t, b.target("never-made"), "snapshot SHA-256 receipt does not match",
				"--input", snapshot, "--sha256", backupOtherReceipt(receipt))
		}},
		{"RefusesADamagedFile", func(t *testing.T) {
			// The snapshot's copy of the page's file, one byte changed and
			// mended after.
			copied := b.snapshotCopyOf(t, b.file.SHA256)
			raw, err := os.ReadFile(copied)
			if err != nil {
				t.Fatal(err)
			}
			damaged := slices.Clone(raw)
			damaged[len(damaged)/2] ^= 0xff
			writeBackupFile(t, copied, damaged)
			defer writeBackupFile(t, copied, raw)
			b.refusedRestore(t, b.emptyTarget(t), "does not match its SHA-256", "--input", snapshot, "--sha256", receipt)
		}},
		{"RestoreTheSnapshot", func(t *testing.T) {
			b.server.stop()
			b.restoreDoctored(t, b.restoredDir(), snapshot, receipt)
		}},
		{"TheSnapshotsDataIsThere", func(t *testing.T) {
			b.server = serve(t, b.owner, b.program, b.restoredDir(), b.port, b.door)
			b.dataIsThere(t, b.restoredDir())
			status, err := request(http.MethodGet, b.server.origin+apiPath+"/pages/"+laterID, b.key, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			if status != http.StatusNotFound {
				t.Fatalf("the page made after the snapshot answered %d, not 404", status)
			}
		}},
	}...)
	walkBackup(t, steps)
}

func (b *backupWalk) backupsDir() string { return filepath.Join(b.root, "backups") }

type backupSchedule struct {
	Enabled            bool   `json:"enabled"`
	SetByEnvironment   bool   `json:"setByEnvironment"`
	Folder             string `json:"folder"`
	Running            bool   `json:"running"`
	LastSuccessAt      string `json:"lastSuccessAt"`
	LastErrorCode      string `json:"lastErrorCode"`
	LastSnapshot       string `json:"lastSnapshot"`
	LastSnapshotSHA256 string `json:"lastSnapshotSha256"`
}

// waitForSnapshot waits until a backup other than the one named has ended
// with its snapshot, and answers the schedule then.
func (b *backupWalk) waitForSnapshot(t *testing.T, before string) backupSchedule {
	t.Helper()
	deadline := time.Now().Add(backupSnapshotWait)
	for {
		var answer struct {
			Schedule backupSchedule `json:"schedule"`
		}
		api(t, b.server.origin, b.key, http.MethodGet, "/admin/backups/schedule", nil, &answer, http.StatusOK)
		state := answer.Schedule
		if state.LastErrorCode != "" {
			t.Fatalf("the scheduled backup failed: %+v", state)
		}
		if !state.Running && state.LastSnapshot != "" && state.LastSnapshot != before && state.LastSuccessAt != "" {
			return state
		}
		if time.Now().After(deadline) {
			t.Fatalf("no new snapshot within %s: the schedule is %+v", backupSnapshotWait, state)
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// snapshotCopyOf finds the backup folder's copy of a content by its
// SHA-256, which an unsealed backup names it by.
func (b *backupWalk) snapshotCopyOf(t *testing.T, sum string) string {
	t.Helper()
	found := ""
	blobs := filepath.Join(b.backupsDir(), "Leafen backups", "blobs")
	err := filepath.WalkDir(blobs, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && entry.Name() == sum {
			found = path
		}
		return err
	})
	if err != nil || found == "" {
		t.Fatalf("the backup folder holds no copy of the content %s (%v)", sum, err)
	}
	return found
}
