package sendroom

import "golang.org/x/sys/unix"

// shareMost is what one connection may have waiting unsent of its own at most,
// however fast it is read.
const shareMost = 1 << 20

// pieceMost is how much is written at once at most: no more helps here.
const pieceMost = piece

// hold has a connection take no more to send while so much of it waits unsent.
// What is on its way comes on top, as much as the line lets it: one who takes
// nothing has none on its way.
func (one *conn) hold(bytes int) {
	_ = one.raw.Control(func(fd uintptr) {
		_ = unix.SetsockoptInt(int(fd), unix.IPPROTO_TCP, unix.TCP_NOTSENT_LOWAT, bytes)
	})
}

// queued is how many bytes written to a connection the other end has not
// taken.
func queued(fd uintptr) (int64, bool) {
	bytes, err := unix.IoctlGetInt(int(fd), unix.SIOCOUTQ)
	return int64(bytes), err == nil
}
