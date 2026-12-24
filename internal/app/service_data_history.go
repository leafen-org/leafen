package app

import (
	"strconv"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
)

// What a service hears of where the server's data came from
// (account.DataHistory). The whole server's data that came back says so by
// its epoch, whose cause tells a restore and its undoing, and a reset, from a
// standby or a restored replica that took over and from a server moved here,
// both of which go on where the data stood (data_epoch_cause.go). The server
// the data went from has it still, and goes on by itself only once its
// administrator says so (keepServerApart). A service's
// file put back alone changes no epoch: its restore's record says it
// (serviceRestoreRecord), whether the page or the command line made it.
func serviceDataHistory(app core.App) (account.DataHistory, error) {
	history := account.DataHistory{}
	writers, err := scheduledBackupWritersOf(app.DataDir())
	if err != nil {
		return history, err
	}
	history.Servers = append([]string{writers.own}, writers.succeeded...)
	epoch, cause, changed := "", "", int64(0)
	if _, err := queryRow(app.DB().NewQuery(`SELECT [[epoch]], [[cause]], [[changed_at]] FROM {{leafen_data_epoch}} WHERE [[id]] = 'current'`),
		&epoch, &cause, &changed); err != nil {
		return history, err
	}
	switch cause {
	case dataEpochCauseRestore, dataEpochCauseUndo, dataEpochCauseReset:
		history.Restored = append(history.Restored, account.DataRestored{Mark: epoch, At: time.UnixMilli(changed), Backup: readDataMoment(app.DataDir(), epoch)})
	}
	// The last of the two is what the data is now.
	if at, apart := keptApartAt(app); apart && (len(history.Restored) == 0 || at > changed) {
		history.Restored = []account.DataRestored{{Mark: "apart@" + strconv.FormatInt(at, 10), At: time.UnixMilli(at), Apart: true}}
	}
	for service, record := range readServiceRestores(app.DataDir()) {
		if record.Failed {
			continue
		}
		// dropped read: a backup that didn't say when it was made is of a time not known
		made, _ := time.Parse(time.RFC3339, record.Made)
		history.Restored = append(history.Restored, account.DataRestored{Service: service, Mark: service + "@" + strconv.FormatInt(record.At, 10),
			At: time.UnixMilli(record.At), Backup: made})
	}
	return history, nil
}
