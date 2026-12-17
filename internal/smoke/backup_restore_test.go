package smoke

import (
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestBackupRestore backs a server up with its pages, databases, files and
// accounts, refuses the backup when its receipt is wrong or the zip is
// damaged and refuses a folder that isn't fresh, each time leaving the
// folder as it was, and then restores the backup into a new folder that has
// it all.
func TestBackupRestore(t *testing.T) {
	t.Parallel()
	b := newBackupWalk(t)
	var backup, receipt string
	steps := []backupStep{{"ServeEmptyFolder", b.serveEmptyFolder}}
	steps = append(steps, b.dataSteps()...)
	steps = append(steps, []backupStep{
		{"BackupWhileServing", func(t *testing.T) {
			b.backupWhileServing(t)
			backup, receipt = b.backupPath, b.backupSHA256
		}},
		{"RefusesAnotherReceipt", func(t *testing.T) {
			b.refusedRestore(t, b.target("never-made"), "SHA-256 receipt does not match",
				"--input", backup, "--sha256", backupOtherReceipt(receipt))
		}},
		{"RefusesATargetBelowMissingFolders", func(t *testing.T) {
			// The start makes the folders above a target that isn't there
			// too; a refusal takes them all away, up to the walk's own.
			top := b.target("never-made-above")
			b.refusedRestore(t, filepath.Join(top, "below", "data"), "SHA-256 receipt does not match",
				"--input", backup, "--sha256", backupOtherReceipt(receipt))
			if _, err := os.Stat(top); !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("the refused restore left %s, a folder it made above its target (%v)", top, err)
			}
		}},
		{"RefusesWithoutReceipt", func(t *testing.T) {
			b.refusedRestore(t, b.target("never-made"), "SHA-256 receipt is required", "--input", backup)
		}},
		{"RefusesADamagedCopyByItsReceipt", func(t *testing.T) {
			damaged := damagedBackupZip(t, backup, filepath.Join(b.root, "damaged.zip"))
			b.refusedRestore(t, b.emptyTarget(t), "SHA-256 receipt does not match",
				"--input", damaged, "--sha256", receipt)
		}},
		{"RefusesADamagedZip", func(t *testing.T) {
			// The receipt is the damaged file's own, so only the zip's
			// own checks can find the damage.
			damaged := damagedBackupZip(t, backup, filepath.Join(b.root, "damaged-own-receipt.zip"))
			b.refusedRestore(t, b.emptyTarget(t), "", "--input", damaged, "--sha256", backupReceiptOf(t, damaged))
			cut := cutBackupZip(t, backup, filepath.Join(b.root, "cut.zip"))
			b.refusedRestore(t, b.target("never-made"), "", "--input", cut, "--sha256", backupReceiptOf(t, cut))
		}},
		{"RefusesAFolderWithItsOwnFiles", func(t *testing.T) {
			dir := b.emptyTarget(t)
			writeBackupFile(t, filepath.Join(dir, "notes.txt"), []byte("A person's own file, not Leafen's.\n"))
			b.refusedRestore(t, dir, "not fresh", "--input", backup, "--sha256", receipt)
		}},
		{"RefusesTheServingDataFolder", b.refusesTheServingDataFolder},
		{"RestoreIntoNewFolder", func(t *testing.T) {
			b.server.stop()
			b.restoreDoctored(t, b.restoredDir(), backup, receipt)
		}},
		{"RestoredDataIsThere", func(t *testing.T) {
			b.server = serve(t, b.owner, b.program, b.restoredDir(), b.port, b.door)
			b.dataIsThere(t, b.restoredDir())
		}},
	}...)
	walkBackup(t, steps)
}

// target is a folder in the walk's own that isn't there yet.
func (b *backupWalk) target(name string) string { return filepath.Join(b.root, name) }

// emptyTarget is a new empty folder in the walk's own.
func (b *backupWalk) emptyTarget(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp(b.root, "empty-target-")
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// The backup restored over the data folder of the server running on it is
// refused, and the server goes on with all its data.
func (b *backupWalk) refusesTheServingDataFolder(t *testing.T) {
	before := backupFolderState(t, b.dataDir())
	out, err := tryLeafen(b.program, b.dataDir(), b.door, "restore", "--input", b.backupPath, "--sha256", b.backupSHA256)
	if err == nil {
		t.Fatalf("restore over the serving data folder was taken, answering %s", out)
	}
	for _, want := range []string{"LEAFEN_RESTORE_FAILED", "not fresh"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("restore over the serving data folder was refused without saying %q: %v", want, err)
		}
	}
	// The server writes as it runs and its scratch comes and goes, so the
	// folder is checked by what lasts in it — its databases and its stored
	// files, each still there — and the data by reading it.
	after := backupFolderState(t, b.dataDir())
	for name := range before {
		_, kept := after[name]
		lasting := name == "data.db" || name == "auxiliary.db" ||
			strings.HasPrefix(name, "storage"+string(filepath.Separator)) && !strings.HasSuffix(name, "/")
		if lasting && !kept {
			t.Fatalf("the refused restore took %s from the data folder", name)
		}
	}
	b.dataIsThere(t, b.dataDir())
	var health struct {
		Status string `json:"status"`
	}
	api(t, b.server.origin, "", http.MethodGet, "/health", nil, &health, http.StatusOK)
	if health.Status != "ok" {
		t.Fatalf("after the refused restore, the server's health is %q", health.Status)
	}
}
