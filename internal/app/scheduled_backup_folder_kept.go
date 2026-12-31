package app

import (
	"bufio"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// Whether a backup folder outlives the container it is written in. A
// container's own files are a layer that goes when the platform deploys it
// again (an update, a redeploy); only a volume mounted into it stays. On a
// platform whose template mounts one volume at the data folder, Leafen's
// image's /backups is such a layer: a backup written there was gone after a
// redeploy while the screen still counted it, and the screen had pointed
// there. The mounts the container sees (/proc/self/mountinfo) tell it, the
// same on every platform: a folder whose nearest mount is the container's
// root is not kept. Outside a container, or where the mounts can't be read,
// a folder counts as kept.

const containerMountsPath = "/proc/self/mountinfo"

// serverInContainer says the server runs in a container.
func serverInContainer() bool {
	return runningInContainer() || strings.TrimSpace(os.Getenv(containerRuntimeEnvironment)) == "1"
}

// backupFolderKept says whether folder outlives a redeploy of the container
// the server runs in.
func backupFolderKept(folder string) bool {
	folder = strings.TrimSpace(folder)
	if folder == "" || !filepath.IsAbs(folder) || !serverInContainer() {
		return true
	}
	mounts, ok := containerMountPoints()
	if !ok {
		return true
	}
	resolved, answered := readBackupFolderSoon("place", folder, func() string { return resolvedFolder(folder) })
	if !answered {
		resolved = filepath.Clean(folder)
	}
	return nearestMount(resolved, mounts) != "/"
}

// resolvedFolder is folder with the links of its nearest existing part
// followed, as the files written there go.
func resolvedFolder(folder string) string {
	folder = filepath.Clean(folder)
	rest := ""
	for current := folder; ; current = filepath.Dir(current) {
		if resolved, err := filepath.EvalSymlinks(current); err == nil {
			return filepath.Join(resolved, rest)
		}
		if current == filepath.Dir(current) {
			return folder
		}
		rest = filepath.Join(filepath.Base(current), rest)
	}
}

// containerMountPoints lists where the container's filesystems are mounted.
func containerMountPoints() ([]string, bool) {
	file, err := os.Open(containerMountsPath)
	if err != nil {
		return nil, false
	}
	defer file.Close()
	points := []string{}
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64<<10), 1<<20)
	for scanner.Scan() {
		// ID, parent, device, root, mount point, …
		fields := strings.Fields(scanner.Text())
		if len(fields) >= 5 {
			points = append(points, unescapeMountPoint(fields[4]))
		}
	}
	return points, scanner.Err() == nil && len(points) > 0
}

// unescapeMountPoint reads the kernel's octal escapes (a space as \040).
func unescapeMountPoint(point string) string {
	if !strings.Contains(point, `\`) {
		return point
	}
	var out strings.Builder
	for index := 0; index < len(point); index++ {
		if point[index] == '\\' && index+3 < len(point) {
			code := point[index+1 : index+4]
			value := 0
			valid := true
			for _, digit := range code {
				if digit < '0' || digit > '7' {
					valid = false
					break
				}
				value = value*8 + int(digit-'0')
			}
			if valid {
				out.WriteByte(byte(value))
				index += 3
				continue
			}
		}
		out.WriteByte(point[index])
	}
	return out.String()
}

// nearestMount is the deepest of mounts folder lies in.
func nearestMount(folder string, mounts []string) string {
	nearest := ""
	for _, point := range mounts {
		inside := point == "/" || folder == point || strings.HasPrefix(folder, strings.TrimRight(point, "/")+"/")
		if inside && len(point) > len(nearest) {
			nearest = point
		}
	}
	return nearest
}

// folderSnapshotsPresent counts the whole backups a folder target holds now,
// read from the folder as the restore screen reads it, not from the record
// of the runs: a folder that went with a redeploy, or was emptied by hand,
// holds none. A folder that can't be read, or doesn't answer in time, gives
// no count (false); one that isn't there holds none.
func folderSnapshotsPresent(folder string) (int, bool) {
	if strings.TrimSpace(folder) == "" {
		return 0, false
	}
	count, answered := readBackupFolderSoon("backups", folder, func() *int { return countFolderSnapshots(folder) })
	if !answered || count == nil {
		return 0, false
	}
	return *count, true
}

// countFolderSnapshots counts them, nil for a folder it can't read.
func countFolderSnapshots(folder string) *int {
	store, count := newFolderBackupStore(folder), 0
	snapshots := scheduledBackupStoreJoin(scheduledBackupRootName, scheduledBackupSnapshotsName)
	entries, err := store.List(snapshots)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return &count
	}
	if err != nil {
		return nil
	}
	for _, entry := range entries {
		if entry.Dir && !strings.HasPrefix(entry.Name, ".") && !strings.HasPrefix(entry.Name, scheduledBackupIncompletePrefix) &&
			scheduledBackupManifestPresent(store, scheduledBackupStoreJoin(snapshots, entry.Name)) {
			count++
		}
	}
	return &count
}
