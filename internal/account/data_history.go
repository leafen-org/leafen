package account

import "time"

// DataHistory is what a service with work waiting in its data needs to know
// of where that data came from (Checks.DataHistory): a reminder set for
// tomorrow is in every backup, so data that comes back from one brings back
// what was done since.
type DataHistory struct {
	// Servers name this server: first the name its data folder goes by, then
	// those of the servers it took over from and goes on as. A copy of its
	// data unpacked in another folder goes by another name, and the server
	// that data was moved to by the same.
	Servers []string
	// Restored are the times the server's data came back from a backup, or
	// parted from another server's (Apart), the latest of each of its files:
	// a standby that took over and a server that was moved go on where the
	// data stood, and make none.
	Restored []DataRestored
}

// DataRestored is one time data came back from a backup, or a restore was
// taken back.
type DataRestored struct {
	// Service is whose file alone came back, as internal/datafiles names it,
	// "" for the whole server's data.
	Service string
	// Mark is this time's own name, another each time.
	Mark string
	// At is when it came back, and Backup the moment the backup was made,
	// zero where it isn't known.
	At, Backup time.Time
	// Apart says it is no backup's: another server went on with the whole
	// server's data, and this one was told to go on by itself, with it as it
	// was before. Both have what waits in it.
	Apart bool
	// Before is, for data that parted so (Apart), when it had come back from a
	// backup before it did, zero where it never had: a restored server that
	// found another went on holds its work until it is told to go on by itself,
	// and what waited in the backup is no newer for that. Undone is of that
	// restore then.
	Before time.Time
	// Anew says the whole server's data went into a folder, or a server, that
	// held nothing of its own: the server the backup is of is another one, and
	// may be at work yet.
	Anew bool
	// Undone says the restore was taken back: the data is this server's own as
	// it was just before. Its set times came while the other data was open, and
	// what waited in it to go outside went nowhere meanwhile.
	Undone bool
}

// CameBack is when it came back from a backup: for data that parted from
// another server's since, the time before that, zero where there was none.
func (restored DataRestored) CameBack() time.Time {
	if restored.Apart {
		return restored.Before
	}
	return restored.At
}

// OutsideSince is when the data of the service of that name ("" for the
// documents') last came back from a backup: what waited in it by then to go
// out of the server went since, as like as not, and stays unsent. It is zero
// for data that never did, for what a restore's undoing put back, which goes on
// with all that waits, and where the clock it is told by ran ahead and was put
// back, as ahead says of a moment (internal/clockback).
func (history DataHistory) OutsideSince(service string, ahead func(at time.Time) bool) time.Time {
	last := time.Time{}
	for _, each := range history.Restored {
		at := each.CameBack()
		if (each.Service == "" || each.Service == service) && !each.Undone && at.After(last) && !ahead(at) {
			last = at
		}
	}
	return last
}
