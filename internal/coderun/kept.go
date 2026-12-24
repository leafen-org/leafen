package coderun

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Kept is where the modules' machine code lies between two children: under
// Root, a folder for each app and in it one for each of its modules, so no
// app's code is read for another's. Root is in the server's scratch folder,
// which no backup carries, and wazero names each piece by the module's bytes,
// its own version and the computer's kind, so what another computer or
// version compiled is never run. Nothing here is needed: what is gone is
// compiled again.
type Kept struct {
	Root string
	// Most is how many bytes all of it takes, one app's half of that at most,
	// beside what the module that comes in now adds.
	Most int64
}

// keptModule is one module's folder.
type keptModule struct {
	owner, path string
	bytes       int64
	used        time.Time
}

// In is a module's folder, room made for it: those used the longest ago go.
// owner is a folder's name.
func (kept Kept) In(owner, module string) string {
	name := sha256.Sum256([]byte(module))
	folder := filepath.Join(kept.Root, owner, hex.EncodeToString(name[:16]))
	kept.makeRoom(folder)
	now := time.Now()
	_ = os.Chtimes(folder, now, now)
	return folder
}

// Forget lets go of an app's.
func (kept Kept) Forget(owner string) { _ = os.RemoveAll(filepath.Join(kept.Root, owner)) }

func (kept Kept) makeRoom(but string) {
	all, total, of := []keptModule{}, int64(0), map[string]int64{}
	owners, _ := os.ReadDir(kept.Root)
	for _, owner := range owners {
		modules, _ := os.ReadDir(filepath.Join(kept.Root, owner.Name()))
		for _, each := range modules {
			module := keptModule{owner: owner.Name(), path: filepath.Join(kept.Root, owner.Name(), each.Name())}
			if about, err := each.Info(); err == nil {
				module.used = about.ModTime()
			}
			module.bytes = sizeOf(module.path)
			all, total = append(all, module), total+module.bytes
			of[module.owner] += module.bytes
		}
	}
	slices.SortFunc(all, func(a, b keptModule) int { return a.used.Compare(b.used) })
	for _, each := range all {
		if each.path == but || total <= kept.Most && of[each.owner] <= kept.Most/2 {
			continue
		}
		_ = os.RemoveAll(each.path)
		total, of[each.owner] = total-each.bytes, of[each.owner]-each.bytes
	}
}

// sizeOf is what a folder's files take, those a child was ended in the middle
// of writing let go of: nothing writes there now.
func sizeOf(folder string) (bytes int64) {
	_ = filepath.WalkDir(folder, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return nil
		}
		if strings.HasSuffix(path, ".tmp") {
			_ = os.Remove(path)
			return nil
		}
		if about, err := entry.Info(); err == nil {
			bytes += about.Size()
		}
		return nil
	})
	return bytes
}
