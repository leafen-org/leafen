//go:build unix

package containerstart

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

// owner is who a file or folder belongs to, as numbers: in a container the
// names of the computer it runs on mean nothing.
type owner struct {
	uid, gid int
}

// statOwner is path's owner and what the system says of it.
func statOwner(path string) (owner, fs.FileInfo, error) {
	info, err := os.Stat(path)
	if err != nil {
		return owner{}, nil, err
	}
	status, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return owner{}, nil, fmt.Errorf("%s: no owner", path)
	}
	return owner{int(status.Uid), int(status.Gid)}, info, nil
}

// FolderRefusal is what a write the system refused in the data folder
// says beside the system's words: why Leafen can't write there and what
// makes it work, or "" where the refusal is another one. The start's own
// note comes first where it couldn't take the folder (TakeFolders).
func FolderRefusal(err error) string {
	if errors.Is(err, syscall.EROFS) {
		return "The folder is mounted read-only: mount it so that Leafen can write there."
	}
	if !errors.Is(err, fs.ErrPermission) {
		return ""
	}
	if started.note != "" {
		return started.note
	}
	runs := owner{os.Geteuid(), os.Getegid()}
	said := fmt.Sprintf("Leafen runs as uid %d (gid %d) and can't write there", runs.uid, runs.gid)
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		// What the system refused: the file where it is there, else the
		// folder it was to be made in.
		refused := pathErr.Path
		if _, _, statErr := statOwner(refused); statErr != nil {
			refused = filepath.Dir(refused)
		}
		if found, info, statErr := statOwner(refused); statErr == nil {
			said = fmt.Sprintf("Leafen runs as uid %d (gid %d), and %s is uid %d's (gid %d, mode %o), so it can't write there",
				runs.uid, runs.gid, refused, found.uid, found.gid, info.Mode().Perm())
			if found.uid == runs.uid && info.Mode().Perm()&0o200 == 0 {
				return said + fmt.Sprintf(": let its owner write it (chmod u+w %s).", refused)
			}
		}
	}
	if inContainer() {
		return said + fmt.Sprintf(": start the container as root (without --user or a platform's user setting) and Leafen takes the folder itself, or give the folder to uid %d where it is stored (sudo chown -R %d:%d <the folder mounted there>).",
			runs.uid, runs.uid, runs.gid)
	}
	return said + fmt.Sprintf(": give the folder to the user Leafen runs as (sudo chown -R %d:%d <the folder>), or choose another one with --dir.",
		runs.uid, runs.gid)
}
