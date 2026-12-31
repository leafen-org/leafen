package sendroom

import (
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const (
	// shareMost is as far as widen goes: here only how much is written at once
	// follows from it.
	shareMost = 4 * pieceMost
	// pieceMost is how much is written at once at most: each write costs more
	// here, and one who reads fast would be held up by many small ones.
	pieceMost = 256 << 10
	// crumb is how little a reader takes without being seen to take any: the
	// system sends the last bit that the other end has a place for by a timer,
	// seconds later, whoever reads there.
	crumb = 4 << 10
	// glance and glances are how soon, and how often, a connection is looked at
	// again whose reader may take what waits in a moment (soon).
	glance  = 250 * time.Microsecond
	glances = 5
)

// hold leaves a connection as the system has it: what it lets one have grows
// by itself with how fast that is read, and stops growing for good once a
// program sets it.
func (one *conn) hold(int) {}

// queued is how many bytes written to a connection the other end has not
// taken.
func queued(fd uintptr) (int64, bool) {
	bytes, err := unix.GetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_NWRITE)
	return int64(bytes), err == nil
}

// mostHere is a quarter of the memory this system has for all that every
// program of the computer sends and is sent. With none of that left the whole
// computer is without a network, and may stay so until it is started again.
func mostHere() int64 {
	pieces, err := unix.SysctlUint32("kern.ipc.nmbclusters")
	if err != nil {
		return 64 << 20
	}
	return int64(pieces) * 2048 / 4
}

// before has one of Dial's hold little of what comes, set before it connects:
// set after, this system adds it to what it had.
var before = func(_, _ string, raw syscall.RawConn) error {
	_ = raw.Control(func(fd uintptr) { _ = unix.SetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_RCVBUF, besides) })
	return nil
}
