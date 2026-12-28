package app

import (
	"errors"

	"github.com/benbjohnson/litestream"
)

// replicationErrorCode names why a replica's place didn't answer, for the
// primary that writes it and the standby that follows it alike: another
// server's replica there, this one's or the primary's not there (or not
// opening), a file the list names not there whole or part of the list gone, a
// primary's data from before the schema baseline, which the standby doesn't
// take over (replica_standby.go), else what the place itself
// said, as a backup's (2026-11-07: a standby whose place went said only
// "백업하지 못했습니다").
func replicationErrorCode(err error) string {
	switch {
	case errors.Is(err, errReplicaStaysBehind) && errors.Is(err, litestream.ErrDiskFull):
		// The place is all right: this server has no room to ready what goes.
		return errorCodeReplicaServerDiskFull
	case errors.Is(err, errReplicaStaysBehind):
		// Nothing failed: the screen says changes aren't reaching it.
		return ""
	case errors.Is(err, errReplicaOwnedElsewhere):
		return errorCodeReplicaOwnedElsewhere
	case errors.Is(err, errReplicaLacksFile), errors.Is(err, errReplicaListGap):
		return errorCodeReplicaIncomplete
	case errors.Is(err, errReplicaMissing), errors.Is(err, errStandbyReplicaUnreadable):
		return errorCodeReplicaUnavailable
	case errors.Is(err, errStandbyNoRoom):
		return errorCodeStandbyNoRoom
	case errors.Is(err, errReplicaPlaceSilent):
		return errorCodeScheduledBackupPlaceUnreachable
	case errors.Is(err, errSchemaHistoryBeforeBaseline):
		return errorCodeDataBeforeSchemaBaseline
	}
	return scheduledBackupErrorCode(err)
}

// errReplicaLacksFile is a file the replica's list names whose content isn't at
// its place, or not whole: its primary sends it again (replica_files_compare.go).
var errReplicaLacksFile = errors.New("the replica lacks a file its list names")

// errReplicaStaysBehind is a replica a minute behind with no send failing.
var errReplicaStaysBehind = errors.New("the replica stays behind")
