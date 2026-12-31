package sendroom

import (
	"io"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// conn is a connection whose bytes not taken yet are counted.
type conn struct {
	*net.TCPConn
	raw  syscall.RawConn
	room *room
	neighbor

	// writing is held for a whole write, whose pieces no other's come between.
	writing sync.Mutex
	// share is what the system lets it have waiting; span is what was taken as
	// that was last widened, or weighed, and spanned when. Kept by writing.
	share   int
	span    int64
	spanned time.Time

	// counted is what it holds of the room's: what waited as last counted, and
	// what was written since, or is being written.
	counted atomic.Int64
	// wrote is how much the system took of what was written, taken how much of
	// that the other end took, as last counted, since when it took none of what
	// waits, and for how long it had taken none as it took some last.
	wrote, taken, since, paused atomic.Int64
	// until is the time its writes may take, in nanoseconds, 0 for any.
	until atomic.Int64
	// failed is that a write to it failed, so what waits is no whole answer;
	// shut that it writes no more; closed that its program closed it, and cut
	// that it was let go.
	failed, shut, closed, cut atomic.Bool
}

// left is how many bytes wait for the other end to take them, and false where
// the system doesn't say, or the connection is closed.
func (one *conn) left() (bytes int64, known bool) {
	if one.raw.Control(func(fd uintptr) {
		bytes, known = queued(fd)
		bytes += one.unread(fd)
	}) != nil {
		return 0, false
	}
	return bytes, known
}

// count has it hold so much of the room's.
func (one *conn) count(bytes int64) { one.room.held.Add(bytes - one.counted.Swap(bytes)) }

// look counts what waits anew.
func (one *conn) look(now time.Time) int64 {
	left, _ := one.left()
	if taken := one.wrote.Load() - left; taken > one.taken.Load()+crumb {
		one.taken.Store(taken)
		one.paused.Store(now.UnixNano() - one.since.Swap(now.UnixNano()))
	}
	one.count(left)
	return left
}

// nothing is whether it holds none of the room's, as last counted, or no more
// than may be so much as counted (doubt).
func (one *conn) nothing() bool { return one.counted.Load() <= one.doubt() }

// still is whether its reader took nothing for so long, or for twice as long
// as they did before: a program that reads slowly is seen to take some only
// now and then, as its own system asks for more once a part of what that
// keeps for it is free.
func (one *conn) still(now time.Time, long time.Duration) bool {
	quiet := now.UnixNano() - one.since.Load()
	return quiet > int64(long) && quiet > min(2*one.paused.Load(), int64(gone))
}

// over is why a write to it can't go on: it was closed or let go, or its time
// is over.
func (one *conn) over(now time.Time) error {
	err := net.ErrClosed
	switch until := one.until.Load(); {
	case one.cut.Load():
		err = errLetGo
	case one.closed.Load():
	case until != 0 && now.UnixNano() >= until:
		err = os.ErrDeadlineExceeded
	default:
		return nil
	}
	return &net.OpError{Op: "write", Net: "tcp", Source: one.LocalAddr(), Addr: one.RemoteAddr(), Err: err}
}

// put writes one piece, once there is room for it.
func (one *conn) put(bytes int64, write func() (int64, error)) (int64, error) {
	now := time.Now()
	if err := one.over(now); err != nil {
		return 0, err
	}
	if one.counted.Load() == 0 {
		one.since.Store(now.UnixNano())
		one.span, one.spanned = one.taken.Load(), now
	}
	if err := one.room.take(one, bytes); err != nil {
		one.failed.Store(true)
		return 0, err
	}
	wrote, err := write()
	one.wrote.Add(wrote)
	if err != nil {
		one.failed.Store(true)
		now = time.Now()
		one.look(now)
		if known := one.over(now); known != nil {
			err = known
		}
		return wrote, err
	}
	// What was written counts whole for a while: asking costs a little too.
	if one.counted.Load() >= share*2 {
		now = time.Now()
		one.look(now)
		one.widen(now)
	}
	return wrote, nil
}

// atOnce is how much is written at once now: more to one who took a lot
// quickly (widen), while there is room.
func (one *conn) atOnce() int {
	held, most := one.room.held.Load(), one.room.most.Load()
	switch {
	case one.taken.Load() < share && held > most+most/2:
		return sliver
	case held > most/2:
		return piece
	}
	return max(piece, min(one.share/4, pieceMost))
}

func (one *conn) Write(words []byte) (int, error) {
	if len(words) == 0 {
		return one.TCPConn.Write(words)
	}
	one.writing.Lock()
	defer one.writing.Unlock()
	for wrote := 0; ; {
		part := words[wrote:min(len(words), wrote+one.atOnce())]
		n, err := one.put(int64(len(part)), func() (int64, error) {
			n, err := one.TCPConn.Write(part)
			return int64(n), err
		})
		if wrote += int(n); err != nil || wrote == len(words) {
			return wrote, err
		}
	}
}

// ReadFrom sends what a reader has: the system sends a file's bytes itself, a
// piece at a time, as it would to the connection alone.
func (one *conn) ReadFrom(from io.Reader) (sent int64, err error) {
	limited, ok := from.(*io.LimitedReader)
	if !ok {
		limited = &io.LimitedReader{R: from, N: 1<<63 - 1}
	}
	file, ok := limited.R.(*os.File)
	if !ok {
		return io.Copy(struct{ io.Writer }{one}, from)
	}
	one.writing.Lock()
	defer one.writing.Unlock()
	for limited.N > 0 {
		part := min(limited.N, int64(one.atOnce()))
		n, err := one.put(part, func() (int64, error) { return one.TCPConn.ReadFrom(&io.LimitedReader{R: file, N: part}) })
		sent += n
		limited.N -= n
		if err != nil || n < part {
			return sent, err
		}
	}
	return sent, nil
}

func (one *conn) Read(into []byte) (int, error) {
	n, err := one.TCPConn.Read(into)
	if err != nil && one.closed.Load() {
		err = net.ErrClosed
	}
	return n, err
}

func (one *conn) SetDeadline(at time.Time) error {
	one.expect(at)
	return one.TCPConn.SetDeadline(at)
}

func (one *conn) SetWriteDeadline(at time.Time) error {
	one.expect(at)
	return one.TCPConn.SetWriteDeadline(at)
}

// expect keeps the time its writes may take, for one that waits for room.
func (one *conn) expect(at time.Time) {
	if at.IsZero() {
		one.until.Store(0)
		return
	}
	one.until.Store(max(at.UnixNano(), 1))
}

func (one *conn) CloseWrite() error {
	err := one.TCPConn.CloseWrite()
	if err == nil {
		one.shut.Store(true)
	}
	return err
}

// Close ends the connection for its program. What it still has for a reader
// goes on to them, as it would from the system, but counted, and only for as
// long as they take it, or it is there (stays): nothing says how much a closed
// connection holds.
func (one *conn) Close() error {
	if one.closed.Swap(true) {
		return net.ErrClosed
	}
	left, _ := one.left()
	if left == 0 {
		return one.end()
	}
	if one.failed.Load() && !one.stays() {
		return one.reset()
	}
	// One whose other end is gone writes no more, and says so.
	if !one.failed.Load() && !one.shut.Load() && one.TCPConn.CloseWrite() != nil {
		return one.end()
	}
	// Whoever reads it still, or writes to it, hears that it is closed.
	_ = one.TCPConn.SetDeadline(time.Unix(1, 0))
	go one.linger()
	return nil
}

func (one *conn) linger() {
	often := time.Second
	if one.stays() {
		often = lingers
	}
	for wait := 10 * time.Millisecond; ; wait = min(wait*2, often) {
		time.Sleep(wait)
		now := time.Now()
		if one.stays() {
			one.room.ask(now, wait >= time.Second)
		}
		if one.look(now) == 0 || one.broken() {
			if one.failed.Load() {
				_ = one.reset()
				return
			}
			_ = one.end()
			return
		}
		if one.still(now, lingers) && !one.stays() {
			_ = one.reset()
			return
		}
	}
}

// broken is whether the other end is known to be gone.
func (one *conn) broken() (gone bool) {
	err := one.raw.Control(func(fd uintptr) { gone = failure(fd) })
	return gone || err != nil
}

// end closes it with nothing more to send.
func (one *conn) end() error {
	defer one.room.leave(one)
	return one.TCPConn.Close()
}

// reset closes it with what waits thrown away, which a system otherwise keeps.
func (one *conn) reset() error {
	_ = one.TCPConn.SetLinger(0)
	return one.end()
}

func (one *conn) letGo() {
	one.cut.Store(true)
	_ = one.reset()
}
