package app

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"sync"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a standby followed is its primary's data whole, as large as it, in a
// folder of its own (standbyFolder). It stayed for good where the server
// stopped being a standby — left by its administrator, or let go by its
// primary —, though nothing reads it again: a server paired anew starts from
// nothing. It goes once the server follows no one, as it stops being a standby
// and as it starts, behind the replica's runner: a large copy takes a while,
// and a primary's beat mustn't wait for it.

// standbyFolderTurn is had by what takes the folder away or begins to fill it:
// a server may be paired again while the copy from before still goes.
var standbyFolderTurn sync.Mutex

// dropLeftStandbyFolder takes away, behind the caller, what this server
// followed while it was a standby. Its following has ended.
func dropLeftStandbyFolder(app core.App) {
	if _, err := os.Lstat(standbyFolder(app)); errors.Is(err, fs.ErrNotExist) {
		return
	}
	serverBackgroundOf(app).run("the copy a standby left", func(context.Context) {
		standbyFolderTurn.Lock()
		defer standbyFolderTurn.Unlock()
		// dropped read: unread, the copy stays until the next start looks again
		if stored, err := loadScheduledBackup(app); err != nil || stored.StandbyEnabled {
			return
		}
		if err := dropStandbyFolder(app); err != nil {
			app.Logger().Warn("standby: what this server followed as one couldn't be taken away; the next start tries again", "error", err)
		}
	})
}
