package app

import (
	"path/filepath"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What the two servers of a takeover say of its files that were left behind
// (replica_left_behind.go): how many hadn't come as the one took over, kept
// in its takeover's note until the other has sent them all; and the numbers
// of now, once the two have met at the place.

// readTakeover is the note of the takeover this server last made, nil for
// none, and the name of its file.
func readTakeover(app core.App) (map[string]any, string) {
	work := restoreWorkDir(app.DataDir())
	for _, name := range []string{standbyTakeoverName, "announced-" + standbyTakeoverName} {
		takeover := map[string]any{}
		if readRestoreFile(filepath.Join(work, name), &takeover) == nil {
			return takeover, name
		}
	}
	return nil, ""
}

// takeoverLeft is the files that hadn't come as a takeover was made.
func takeoverLeft(takeover map[string]any) replicaFilesLeft {
	files, _ := takeover["leftFiles"].(float64)
	bytes, _ := takeover["leftBytes"].(float64)
	return replicaFilesLeft{Files: int(files), Bytes: int64(bytes)}
}

// filesLeftOf is the files a server still sends to the one that took over
// from it, or still waits for as the one that did.
func filesLeftOf(app core.App, runner *replicationRunner, takeover map[string]any) replicaFilesLeft {
	if runner == nil {
		return replicaFilesLeft{}
	}
	left := runner.leftBehind()
	if left.known || takeover == nil || readReplicaFence(app.DataDir()) != nil {
		return left.replicaFilesLeft
	}
	return takeoverLeft(takeover)
}

// noteTakeoverFilesCame keeps that every file the server writer names still
// held, as this one took over from it, has come.
func noteTakeoverFilesCame(app core.App, writer string) error {
	takeover, name := readTakeover(app)
	// One not announced yet, about to be renamed, is left to the next turn.
	if takeover == nil || name == standbyTakeoverName || takeover["leftBy"] != writer || takeoverLeft(takeover).Files == 0 {
		return nil
	}
	takeover["leftFiles"], takeover["leftBytes"] = 0, 0
	return writeRestoreFile(restoreWorkDir(app.DataDir()), name, takeover)
}
