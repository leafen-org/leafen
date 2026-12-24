package messenger

import (
	"bufio"
	"context"
	"errors"
	"net"
	"net/http"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/datafiles"
	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/slackapi"
)

// loops runs what the messenger does beside its requests, again and again,
// for as long as its file is open this time (datafiles.Opening). A server
// started again in the same program makes the messenger's routes anew with
// loops of their own, and those of the start before are over: they begin
// nothing more once the stop begins, and the file closes after them.
// Without an opening, as in a test's own web, they go on until the program
// ends.
type loops struct{ opening *datafiles.Opening }

// run runs a loop, guarded, until it returns, as it does once over is
// closed; one that panicked isn't started again then.
func (loops loops) run(where string, loop func()) {
	if loops.opening == nil {
		guard.GoLoop(where, loop)
		return
	}
	loops.opening.Go(where, func() { guard.LoopUntil(loops.over(), where, loop) })
}

// over is closed once a loop is to begin nothing more.
func (loops loops) over() <-chan struct{} { return loops.opening.Stopping() }

// ctx is what a loop asks the file and others with: cut off as the file
// closes, with what it was sending left to go out at the next start.
func (loops loops) ctx() context.Context {
	if loops.opening == nil {
		return context.Background()
	}
	return loops.opening
}

// begun does work that goes on by itself as the server starts and whose
// memory grows with what it works on, as work the server may end in
// (account.Checks.Begin): one that ended it again and again at one place isn't
// done but fails, saying that the server stopped, and whoever asks for it
// again has it tried anew.
func (w *web) begun(work, place string, size int64, do func() error) error {
	over, err := w.checks.Begin(work, place, size)
	defer over()
	if errors.Is(err, account.ErrSetAside) {
		w.checks.BeginAnew(work, place)
		return slackapi.Refuse("server_stopped")
	}
	if err != nil {
		return err
	}
	return do()
}

// liveLine is the answer to a request that becomes a live connection. Once
// taken over (Hijack) the server neither counts nor ends it, and it ends as
// the messenger's file closes: the one at its other end comes again and
// finds the start after, rather than waiting on a line nothing is said on.
type liveLine struct {
	http.ResponseWriter
	opening *datafiles.Opening
	let     func() bool
}

func (line *liveLine) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	conn, buffered, err := http.NewResponseController(line.ResponseWriter).Hijack()
	if err == nil {
		line.let = context.AfterFunc(line.opening, func() { _ = conn.Close() })
	}
	return conn, buffered, err
}

// Unwrap is the answer itself, for what else it can do.
func (line *liveLine) Unwrap() http.ResponseWriter { return line.ResponseWriter }

// left lets go of a connection that ended.
func (line *liveLine) left() {
	if line.let != nil {
		line.let()
	}
}
