//go:build !linux && !darwin

package sendroom

const (
	shareMost = share
	pieceMost = piece
)

// hold leaves a connection as the system has it.
func (one *conn) hold(int) {}

// queued says that the system doesn't tell what waits: what is being written
// is counted alone.
func queued(uintptr) (int64, bool) { return 0, false }

func failure(uintptr) bool { return false }
