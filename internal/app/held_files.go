package app

import (
	"context"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/tools/osutils"
)

// Windows renames no file a program has open, nor a folder one is open in,
// and what a restore switches it switches by renames: a command still at work
// on the data as the server starts again to finish a restore — a nightly
// `leafen backup`, say — kept the data from moving aside, and the restore was
// given up at once. So a switch waits for what another program holds, until
// it is let go of or heldFilesWait is over; a rename refused for any other
// reason is refused at once, as before. While it waits nothing is moved: the
// files are looked at first, and every move that finds one held takes back
// what it moved before it waits again. No command opens the data meanwhile,
// as the server's start has the turn (beginStartWork). Elsewhere a file open
// in another program is renamed as any other, and nothing waits.

const (
	// heldFilesWait is how long a switch waits for what another program
	// holds: the server answers no one meanwhile, and the page that asked
	// for the restore looks for it for five minutes (restoredPlace.ts).
	heldFilesWait = 3 * time.Minute
	heldFilesLook = 250 * time.Millisecond
	// heldFilesSaid is when the wait is first told, and heldFilesSaidEach how
	// often after that.
	heldFilesSaid     = time.Second
	heldFilesSaidEach = 30 * time.Second
)

// dataFileHeld is a file another program held past the wait.
type dataFileHeld struct {
	path   string
	waited time.Duration
}

func (held dataFileHeld) Error() string {
	return fmt.Sprintf("another program has %s open and didn't let go of it within %s: end what uses Leafen's data, such as a leafen backup "+
		"still at work, and ask for it again", held.path, held.waited.Round(time.Second))
}

// heldFiles is one switch's wait for what other programs hold, all its
// renames' together; over ends it.
type heldFiles struct {
	began, said time.Time
	// refused is a rename refused once where nothing was found held.
	refused bool
	// told ends what says that the start waits (tellStartWait).
	told func()
}

// over ends the wait, however the switch went.
func (wait *heldFiles) over() {
	if wait.told != nil {
		wait.told()
		wait.told = nil
	}
}

// free waits until no program holds any of paths, or says which one is held
// once the wait is over or ctx ends.
func (wait *heldFiles) free(ctx context.Context, paths ...string) error {
	for {
		held := slices.IndexFunc(paths, heldByProgram)
		if held < 0 {
			return nil
		}
		if err := wait.look(ctx, paths[held]); err != nil {
			return err
		}
	}
}

// look goes between two looks at a path found held.
func (wait *heldFiles) look(ctx context.Context, path string) error {
	now := time.Now()
	if wait.began.IsZero() {
		wait.began = now
	}
	waited := now.Sub(wait.began)
	if waited >= heldFilesWait {
		return dataFileHeld{path: path, waited: waited}
	}
	if waited >= heldFilesSaid && (wait.said.IsZero() || now.Sub(wait.said) >= heldFilesSaidEach) {
		wait.said = now
		if wait.told == nil {
			wait.told = tellStartWait()
		}
		log.Printf("leafen: waiting for another program to let go of %s, for up to %s more", path, (heldFilesWait - waited).Round(time.Second))
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(heldFilesLook):
		return nil
	}
}

// rename makes a rename, or several of which a failure takes back all, once
// no program holds what they move.
func (wait *heldFiles) rename(ctx context.Context, rename func() error) error {
	for {
		err := rename()
		path, held := wait.behind(err)
		if !held {
			return err
		}
		if err := wait.look(ctx, path); err != nil {
			return err
		}
		if err := wait.free(ctx, path); err != nil {
			return err
		}
	}
}

// behind is what another program holds where a rename was refused for it,
// false where it was refused for anything else. One whose moves didn't all
// come back is no plain refusal of a rename (osutils.MoveDirContent), and
// isn't tried again.
func (wait *heldFiles) behind(err error) (string, bool) {
	refused, ok := err.(*os.LinkError)
	if !ok {
		return "", false
	}
	if sure, maybe := renameRefusedForHeld(refused); sure {
		return refused.Old, true
	} else if !maybe {
		return "", false
	}
	// A folder is refused for what is open in it, and as for want of a right
	// to it: only what is open is waited for. Let go of meanwhile, nothing is
	// found, and the rename is tried once more.
	held := ""
	_ = filepath.WalkDir(refused.Old, func(path string, _ fs.DirEntry, err error) error {
		if err == nil && path != refused.Old && openInProgram(path) {
			held = path
			return filepath.SkipAll
		}
		return nil
	})
	if held != "" {
		return held, true
	}
	again := !wait.refused
	wait.refused = true
	return refused.Old, again
}

// moveContent moves what a folder holds but the entries left into another,
// all of it or none (osutils.MoveDirContent), once no program holds any of it.
func (wait *heldFiles) moveContent(from, to string, left ...string) error {
	if err := wait.freeIn(from, left...); err != nil {
		return err
	}
	return wait.rename(context.Background(), func() error { return osutils.MoveDirContent(from, to, left...) })
}

// freeIn waits until no program holds an entry of folder but those left.
func (wait *heldFiles) freeIn(folder string, left ...string) error {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return err
	}
	paths := []string{}
	for _, entry := range entries {
		if !slices.Contains(left, entry.Name()) {
			paths = append(paths, filepath.Join(folder, entry.Name()))
		}
	}
	return wait.free(context.Background(), paths...)
}
