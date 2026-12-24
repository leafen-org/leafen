package app

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// storeYgoChange adds a change the server made in a document to the stored
// one. One too large for an update, or on a document with too many waiting
// to be compacted, is stored with the whole document.
func storeYgoChange(app core.App, stream ygoStreamTables, room string, update []byte) error {
	err := appendYgoStreamUpdate(app, stream, room, update)
	if err == nil || err.Error() != errorCodeYgoUpdateTooLarge && err.Error() != errorCodeYgoPendingBacklogFull {
		return err
	}
	stored, _, err := loadMaterializedYgoStream(app, stream, room)
	if err != nil {
		return err
	}
	if len(stored.State) > 0 {
		if update, err = crdt.MergeUpdatesV1(stored.State, update); err != nil {
			return err
		}
	}
	return replaceYgoStreamSnapshot(app, stream, room, update)
}
