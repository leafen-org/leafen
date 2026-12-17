package app

import (
	"os"
	"path/filepath"
	"regexp"
	"sync"
)

// An app's workers keep the machine code its module compiles to in a
// folder of the server's own, one for each app and its package, which the
// next worker started for the app reads back rather than compiling the
// module again (appengine.Call.CompiledIn): a worker ends after resting
// five minutes (appWorkerIdle), and the first action after that waited for
// the whole module to compile anew — the approvals app's 5.5 MB took a small
// server's core some seven seconds. The folder is in Leafen's own work
// folder, which backups leave out; only the worker's own side reads and
// writes it, and no app reaches another's. A new package of the app keeps its
// code in a folder of its own, and the one before goes; the app's folder goes
// with the app (removeAppInstall).

const appCompiledCodeFolder = "app-engine"

// appCompiledCodeName is what an install's id and a package's digest may
// be to name a folder: nothing that leads outside it.
var appCompiledCodeName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// appCompiledCodePruned are the apps whose folder this process has
// already cleared of their earlier packages' code.
var appCompiledCodePruned sync.Map

// appCompiledCodeIn is the folder an app's package keeps its compiled code
// in, or "" when there is none to give.
func appCompiledCodeIn(dataDir, installID, packageHash string) string {
	if dataDir == "" || !appCompiledCodeName.MatchString(installID) || len(packageHash) < 16 ||
		!appCompiledCodeName.MatchString(packageHash[:16]) {
		return ""
	}
	app := filepath.Join(leafenTempDir(dataDir), appCompiledCodeFolder, installID)
	if _, done := appCompiledCodePruned.LoadOrStore(installID+"\x00"+packageHash[:16], true); !done {
		// The code of the app's earlier packages is no one's any more.
		if entries, err := os.ReadDir(app); err == nil {
			for _, entry := range entries {
				if entry.Name() != packageHash[:16] {
					_ = os.RemoveAll(filepath.Join(app, entry.Name()))
				}
			}
		}
	}
	return filepath.Join(app, packageHash[:16])
}

// forgetAppCompiledCode lets an app's compiled code go with the app.
func forgetAppCompiledCode(dataDir, installID string) {
	if dataDir == "" || !appCompiledCodeName.MatchString(installID) {
		return
	}
	_ = os.RemoveAll(filepath.Join(leafenTempDir(dataDir), appCompiledCodeFolder, installID))
}
