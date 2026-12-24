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
}
