package app

import (
	"encoding/json"
	"path/filepath"
	"time"
)

// The moment the server's data is of, once it came back from a backup
// (account.DataRestored.Backup): a snapshot's list says when it was begun, a
// backup file its own list's time, and an undone restore brings back the data
// as it stood when the restore was made. It goes with the restore's note, or
// with the note a restored folder's first start reads, and is kept beside the
// restore's record under the epoch the data took. A backup that says none — a
// file made before it did, a replica's copy — leaves none. Whether the data went
// where there was none of a server's own (account.DataRestored.Anew) is kept with it.

// dataMomentName keeps it, in the restores' own folder.
const dataMomentName = "data-moment.json"

type dataMoment struct {
	Epoch string `json:"epoch"`
	Made  string `json:"made"`
	Anew  bool   `json:"anew,omitempty"`
	// GoesOn is the histories the data goes on from (data_goes_on.go).
	GoesOn *dataGoesOn `json:"goesOn,omitempty"`
}

// momentSaid is a moment as the notes keep it, "" for one not known.
func momentSaid(made time.Time) string {
	if made.IsZero() {
		return ""
	}
	return made.UTC().Format(time.RFC3339)
}

// restoredMoment is the moment the data a start took in is of: a restore's
// asked for here (waiting, with the record of the one before it), or that of
// the note the command line left (made).
func restoredMoment(applied bool, before restoreBeforeStart, made restoreEpochMarker) string {
	switch {
	case !applied:
		return made.Made
	case before.pending == nil:
		return ""
	case before.pending.Kind == restoreKindUndo:
		undone := restoredState{}
		if json.Unmarshal(before.state, &undone) != nil || undone.RestoredAt == 0 {
			return ""
		}
		return momentSaid(time.UnixMilli(undone.RestoredAt))
	}
	return before.pending.Made
}

// keepDataMoment keeps the moment under the epoch the data took.
func keepDataMoment(dataDir string, moment dataMoment) error {
	return writeRestoreFile(restoreWorkDir(dataDir), dataMomentName, moment)
}

// readDataMoment is the moment the data in the epoch is of, zero where it
// isn't known, and whether the data went where there was none.
func readDataMoment(dataDir, epoch string) (made time.Time, anew bool) {
	kept := dataMoment{}
	// dropped read: a moment that can't be read is one not known
	if !readDataMomentOf(dataDir, epoch, &kept) {
		return time.Time{}, false
	}
	made, _ = time.Parse(time.RFC3339, kept.Made)
	return made, kept.Anew
}

// readDataMomentOf reads what is kept of the data in the epoch, false where nothing is.
func readDataMomentOf(dataDir, epoch string, kept *dataMoment) bool {
	return readRestoreFile(filepath.Join(restoreWorkDir(dataDir), dataMomentName), kept) == nil && kept.Epoch == epoch
}
