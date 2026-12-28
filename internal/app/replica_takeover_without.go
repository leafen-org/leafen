package app

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A server that took its primary over with a version before 0.10.3 may have
// gone on without its drive or its messenger, where not all of them had come:
// its start began new ones, empty, and nobody was told. They tell it
// themselves, as each says when it was made (datafiles.File's Made): made as
// the server started on what it took over, while the organization they share
// had come from before. The last restore's record then says what it went
// without, as one of this version does, and the administrators hear of it: the
// data is in the former primary's data folder still.

const (
	takeoverWithoutActivityPrefix = "takeover-without:"
	// takeoverBeginsWithin is how long after what it took over went in a server
	// has made the databases that weren't in it.
	takeoverBeginsWithin = 15 * time.Minute
)

func noteTakeoverWithout(ctx context.Context, app core.App) {
	pending, state, err := readRestoreStatus(app.DataDir())
	if err != nil || pending != nil || state == nil || state.Without != nil || !strings.HasPrefix(state.Snapshot, standbySnapshotPrefix) {
		// dropped read: looked at again at the next start
		return
	}
	made, err := databasesMade(ctx, app.DataDir())
	if err != nil {
		app.Logger().Warn("standby: whether the takeover went without some of the data couldn't be read", "error", err)
		return
	}
	from := time.UnixMilli(state.RestoredAt).Add(-time.Minute)
	if shared := made["directory.db"].at(); shared.IsZero() || !shared.Before(from) {
		return
	}
	lacks := &replicaLacks{}
	for name, one := range made {
		if at := one.at(); at.After(from) && at.Before(from.Add(takeoverBeginsWithin)) {
			lacks.reaches(&replicaReach{name: name})
		}
	}
	if !lacks.any() {
		return
	}
	state.Without = lacks.project()
	if err := writeRestoreFile(restoreWorkDir(app.DataDir()), restoreStateName, state); err != nil {
		app.Logger().Warn("standby: what the takeover went without couldn't be kept", "error", err)
		return
	}
	app.Logger().Warn("standby: this server took its primary over without all of its data, which may be in that one's data folder",
		"folder", filepath.Base(app.DataDir()), "lacks", lacks.String())
	notifyAdministratorsOfServer(app, takeoverWithoutActivityPrefix, state.Snapshot, strconv.Itoa(len(lacks.databases)), "", "/server/restore", false)
}
