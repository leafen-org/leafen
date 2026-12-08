//go:build linux

package containerstart

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// TakeFolders, in Leafen's image started as root (its default; --user or a
// platform's user setting starts it as another, and then it changes
// nothing), gives the folders mounted for it to the user the data is written
// as and becomes that user, before the command opens anything in them. Every
// command does it, `docker exec … leafen backup` as much as the server, so
// what one writes the other reads.
//
// The user is the data's: the owner of the data folder's database where
// there is one (a volume from before, uid 65532, keeps it, as data written as
// root stays root's), else the folder's own owner where it isn't root (a
// NAS's account, Unraid's 99:100), else the image's user, 65532. Only the
// folders themselves change owner, never what is in them, so a start costs
// the same however much they hold. Where the storage keeps its owners (NFS
// with root_squash, a rootless runtime) and root can still write the data
// folder, Leafen runs as root; where it can't, the server's start says why
// (FolderRefusal).
func TakeFolders(args []string) {
	if !inContainer() || os.Geteuid() != 0 {
		return
	}
	dataDir := dataFolder(args)
	who := dataOwner(dataDir, rootIsHostRoot())
	if who.uid == 0 {
		return
	}
	before, taken, err := takeFolder(dataDir, who, 0o755, true)
	switch {
	case err != nil && rootWrites(dataDir):
		notice("the data folder %s couldn't be given to uid %d (%v), so Leafen runs as root, which can write there", dataDir, who.uid, err)
		return
	case err != nil:
		started.note = fmt.Sprintf("Leafen started as root but couldn't give the folder (uid %d's, gid %d, mode %o) to uid %d, the user it runs as (%v), and root can't write there either. Storage that keeps its own owners (NFS with root_squash, a rootless container runtime) needs it done where the folder is stored: %s, or give it to any account but root, which Leafen then runs as.",
			before.uid, before.gid, before.mode, who.uid, err, takeByHand(before, who))
	case taken:
		notice("%s", tookSaid("data folder", dataDir, before, who))
	}
	// The image's own /backups, where nothing is mounted, is taken as well
	// (a backup written there is copied out with docker cp), but only a
	// folder mounted there is worth a line.
	before, taken, err = takeFolder(backupsFolder, who, 0, false)
	switch {
	case err != nil && mounted(backupsFolder):
		notice("the backups folder %s (uid %d's, gid %d, mode %o) couldn't be given to uid %d, the user Leafen runs as (%v): for backups to be written there, %s where it is stored",
			backupsFolder, before.uid, before.gid, before.mode, who.uid, err, takeByHand(before, who))
	case taken && mounted(backupsFolder):
		notice("%s", tookSaid("backups folder", backupsFolder, before, who))
	}
	// Temporary files go in the data folder (the image's TMPDIR), which the
	// server makes as it starts; with --dir naming another folder the image's
	// is no longer the user's, so the temporary folder is made here.
	if temp := os.Getenv("TMPDIR"); temp != "" {
		inData := strings.HasPrefix(filepath.Clean(temp)+"/", filepath.Clean(dataDir)+"/")
		_, _, _ = takeFolder(temp, who, 0o700, !inData)
	}
	if err := become(who); err != nil {
		notice("couldn't run as uid %d (gid %d), so Leafen runs as root: %v", who.uid, who.gid, err)
	}
}

// dataOwner is the user Leafen runs as on dataDir (TakeFolders); root where
// the data is root's, or where root in the container is not the computer's
// root (a rootless runtime), whose files are then the person's own.
func dataOwner(dataDir string, hostRoot bool) owner {
	if found, info, err := statOwner(filepath.Join(dataDir, dataDatabase)); err == nil && info.Mode().IsRegular() {
		return found
	}
	if found, info, err := statOwner(dataDir); err == nil && info.IsDir() && found.uid != 0 {
		return found
	}
	if !hostRoot {
		return owner{}
	}
	return owner{imageUser, imageUser}
}

// rootIsHostRoot says whether root in this container is the computer's root:
// in a user namespace (rootless Podman or Docker, userns-remap) it is an
// account of the person's.
func rootIsHostRoot() bool {
	content, err := os.ReadFile("/proc/self/uid_map")
	if err != nil {
		return true
	}
	for _, line := range strings.Split(string(content), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 3 && fields[0] == "0" {
			return fields[1] == "0"
		}
	}
	return true
}

// folderBefore is a folder's owner and mode before it was taken.
type folderBefore struct {
	owner
	mode fs.FileMode
}

// takeFolder makes folder one who can write in: given to who where it is
// another's, its owner's write and search added where they are missing. It
// is made first where it isn't there and create is set. taken says whether
// anything changed.
func takeFolder(folder string, who owner, mode fs.FileMode, create bool) (folderBefore, bool, error) {
	found, info, err := statOwner(folder)
	if errors.Is(err, fs.ErrNotExist) && create {
		if err = os.MkdirAll(folder, mode); err != nil {
			return folderBefore{}, false, err
		}
		found, info, err = statOwner(folder)
	}
	if err != nil || !info.IsDir() {
		return folderBefore{}, false, nil
	}
	before := folderBefore{found, info.Mode().Perm()}
	if writableBy(found, before.mode, who) {
		return before, false, nil
	}
	if found.uid != who.uid {
		if err := os.Chown(folder, who.uid, who.gid); err != nil {
			return before, false, err
		}
	}
	if before.mode&0o700 != 0o700 {
		if err := os.Chmod(folder, before.mode|0o700); err != nil {
			return before, false, err
		}
	}
	return before, true, nil
}

// tookSaid is the log's line for a folder takeFolder changed.
func tookSaid(kind, folder string, before folderBefore, who owner) string {
	if before.uid == who.uid {
		return fmt.Sprintf("the %s %s (mode %o) now lets its owner, uid %d, the user Leafen runs as, write there", kind, folder, before.mode, who.uid)
	}
	return fmt.Sprintf("gave the %s %s (uid %d's) to uid %d (gid %d), the user Leafen runs as", kind, folder, before.uid, who.uid, who.gid)
}

// takeByHand is what takeFolder does, said as the command a person runs
// where the folder is stored.
func takeByHand(before folderBefore, who owner) string {
	if before.uid == who.uid {
		return "let its owner write there (chmod u+rwx <the folder>)"
	}
	return fmt.Sprintf("give the folder to uid %d (chown %d:%d <the folder>)", who.uid, who.uid, who.gid)
}

// writableBy says whether who, with its own group alone (become), can make
// files in a folder of found's with mode, as the system decides it: by the
// owner's bits for its owner, the group's for its group, the others' else.
func writableBy(found owner, mode fs.FileMode, who owner) bool {
	switch {
	case found.uid == who.uid:
		return mode&0o300 == 0o300
	case found.gid == who.gid:
		return mode&0o030 == 0o030
	}
	return mode&0o003 == 0o003
}

// mounted says whether folder is a mount of its own, not a folder of the
// image's: it is on another device than the container's root.
func mounted(folder string) bool {
	var root, own syscall.Stat_t
	if syscall.Stat("/", &root) != nil || syscall.Stat(folder, &own) != nil {
		return false
	}
	return root.Dev != own.Dev
}

// rootWrites says whether root can make a file in folder.
func rootWrites(folder string) bool {
	probe, err := os.CreateTemp(folder, ".leafen-write-check-")
	if err != nil {
		return false
	}
	name := probe.Name()
	_ = probe.Close()
	_ = os.Remove(name)
	return true
}

// become makes the program who, for every thread, with who's group as its
// only one. Root's home, which who can't write, becomes who's.
func become(who owner) error {
	if err := syscall.Setgroups([]int{who.gid}); err != nil {
		return err
	}
	if err := syscall.Setgid(who.gid); err != nil {
		return err
	}
	if err := syscall.Setuid(who.uid); err != nil {
		return err
	}
	if home := os.Getenv("HOME"); home == "" || home == "/root" {
		home = "/"
		if account, err := user.LookupId(strconv.Itoa(who.uid)); err == nil && account.HomeDir != "" {
			home = account.HomeDir
		}
		_ = os.Setenv("HOME", home)
	}
	return nil
}

// notice writes one line of what the start did to the log.
func notice(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "leafen: "+format+"\n", args...)
}
