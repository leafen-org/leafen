// Package containerstart is what Leafen's container image does as its
// program starts, before anything opens a file in the data folder: the image
// starts as root only to take the folders mounted for it (/data, /backups),
// then runs as the data's owner (TakeFolders). A host folder mounted there
// with any owner and mode then works with nothing set up: a NAS's (Unraid's
// nobody:users, a TrueNAS or Synology account) is kept as it is and Leafen
// runs as its owner, so the files it writes are that account's; one Docker
// made (root's) is given to the image's own user. It is also what a refused
// data folder's error says (FolderRefusal), so a folder Leafen can't write
// says why and what to do instead of a bare "permission denied".
package containerstart

import (
	"os"
	"path/filepath"
	"strings"
)

// containerRuntimeEnvironment marks Leafen's own image (Dockerfile); outside
// it nothing here changes who the program runs as.
const containerRuntimeEnvironment = "LEAFEN_CONTAINER_RUNTIME"

// imageUser is the image's own user, uid and gid 65532: a new volume's
// folder is its (the image makes /data and /backups so), and a folder nobody
// but root owns yet is given to it.
const imageUser = 65532

// backupsFolder is where the image keeps a folder for backups, the
// "leafen-backups" volume compose.yaml and the launcher mount.
const backupsFolder = "/backups"

// dataDatabase is the data folder's main database: the folder holds Leafen's
// data once it is there, and its owner is the one the data was written as.
const dataDatabase = "data.db"

// started is what the start found where it couldn't take the data folder,
// for the refusal the server's start then gives (FolderRefusal).
var started struct {
	// note says why the folder couldn't be given to the user Leafen runs
	// as, with what to do; "" where nothing went wrong.
	note string
}

// inContainer says whether the program runs in Leafen's image.
func inContainer() bool {
	return os.Getenv(containerRuntimeEnvironment) != ""
}

// dataFolder is the data folder a command line works on: --dir's, else
// "data" in the working directory (internal/app New), which is /data in the
// image.
func dataFolder(args []string) string {
	dir := "data"
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			break
		}
		if value, ok := strings.CutPrefix(arg, "--dir="); ok {
			dir = value
			continue
		}
		if arg == "--dir" && index+1 < len(args) {
			dir = args[index+1]
			index++
		}
	}
	if absolute, err := filepath.Abs(dir); err == nil {
		dir = absolute
	}
	return dir
}
