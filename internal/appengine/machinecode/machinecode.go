// Package machinecode says where the machine code apps' modules compile to is
// kept. It is apart from the engine that runs them, so that an edition of the
// program without apps can clear their folders and still carries no engine.
package machinecode

import (
	"os"
	"path/filepath"
	"regexp"
	"sync"
)

// Compiled is where the apps of one kind keep the machine code their modules
// compile to (appengine.Call.CompiledIn): a folder for each app and its package, which
// the next child started for it reads back rather than compiling the module
// again. A child ends after resting a while, one ends with a run past its
// time, and a server with one more to run starts another; each compiled the
// whole module anew, seconds of a small server's core for one of a few
// megabytes. The folders lie in the server's scratch folder, which backups
// leave out; only the child's own side reads and writes them, and no app
// reaches another's. A new package of the app keeps its code in a folder of
// its own, and the one before goes; the app's folder goes with the app.
type Compiled struct {
	// Folder is the name of the kind's folder in the root it is given.
	Folder string
	// pruned are the apps whose folder this process has already cleared of
	// their earlier packages' code.
	pruned sync.Map
}

// compiledName is what an app's name and a package's digest may be to name a
// folder: nothing that leads outside it.
var compiledName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// In is the folder an app's package, named by its digest, keeps its compiled
// code in under root, or "" when there is none to give.
func (compiled *Compiled) In(root, app, digest string) string {
	if root == "" || !compiledName.MatchString(app) || len(digest) < 16 || !compiledName.MatchString(digest[:16]) {
		return ""
	}
	folder, pack := filepath.Join(root, compiled.Folder, app), digest[:16]
	if _, done := compiled.pruned.LoadOrStore(app+"\x00"+pack, true); !done {
		// The code of the app's earlier packages is no one's any more.
		if entries, err := os.ReadDir(folder); err == nil {
			for _, entry := range entries {
				if entry.Name() != pack {
					_ = os.RemoveAll(filepath.Join(folder, entry.Name()))
				}
			}
		}
	}
	return filepath.Join(folder, pack)
}

// Forget lets an app's compiled code go with the app.
func (compiled *Compiled) Forget(root, app string) {
	if root == "" || !compiledName.MatchString(app) {
		return
	}
	_ = os.RemoveAll(filepath.Join(root, compiled.Folder, app))
}
