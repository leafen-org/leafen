package app

import (
	"errors"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An answer done is the server's work done: what is left is its receiver's
// network, which may take as long as the server gives an answer (five
// minutes). So a request is over as its route returns, and what its receiver
// hasn't taken of the answer by then is kept here and goes after: the request
// has given its turn back (request_admission.go) and left everything else it
// held, as its place among people's edits (write_lane.go) and what it answers
// from. Held till the last byte had gone, a long page's words read by eight
// people on a slow network, or by one with eight such reads, held every turn
// there is, and everyone else's reads and changes were refused as busy for as
// long (2026-12-31).
//
// The turns were also what bounded how many answers the server holds in
// memory. What is kept is counted instead: at most answersGoingMost in all,
// and a quarter of that by one answer. Past either, a route waits for its
// receiver, its turn given back only while the piece it waits with is counted
// too, and held, as before, when there is no room for it. A route that still
// writes is never left waiting without a turn otherwise: what it writes from
// isn't known by its size, as JSON goes out in pieces of at most 64 KB, and
// compressed in pieces of a few hundred bytes.

const (
	// answerSentApartAt is how much of an answer is kept before a goroutine
	// of its own sends it while its route writes on; a shorter one goes once
	// the route returned.
	answerSentApartAt = 32 << 10
	// answerKeptLeast is what an answer may keep however much others do.
	answerKeptLeast = 64 << 10
	// answerKeptShare is one answer's share of answersGoingMost.
	answerKeptShare = 4
	// answerRoomWait is how often a route that waits looks whether others left it room.
	answerRoomWait = time.Second
)

// answerTakenWithin is how long a write's receiver has to take a piece of its
// answer, and what is left of it once the write is done: as long as the server
// gives any other answer. The write itself has no such limit
// (answerWritesWhenDone), and with no room to keep more of its answer, one
// whose receiver took nothing would hold its turn for as long as that stayed
// connected.
var answerTakenWithin = 5 * time.Minute

var errAnswerBrokenOff = errors.New("the answer was broken off")

// answersGoing is the bytes kept of answers on their way.
var answersGoing atomic.Int64

// answersGoingMost is an eighth of the memory the server plans for (memory_plan.go).
var answersGoingMost = sync.OnceValue(func() int64 {
	limit, _ := serverMemoryLimit()
	return limit / 8
})

// countAnswerGoing counts length bytes more as kept, and says whether they
// are: not past answersGoingMost.
func countAnswerGoing(length int) bool {
	if answersGoing.Add(int64(length)) <= answersGoingMost() {
		return true
	}
	answersGoing.Add(-int64(length))
	return false
}

// answerOnItsWay keeps what a request's receiver hasn't taken of its answer.
type answerOnItsWay struct {
	out   http.ResponseWriter
	turns *requestTurns

	lock sync.Mutex
	// header is the answer's headers for whoever looks at them once a
	// goroutine sends it: the server reads its own as it does.
	header http.Header
	kept   []byte
	// going is how many bytes are being sent, no longer among those kept.
	going int
	// apart is whether a goroutine sends what is kept.
	apart bool
	// over is whether the route returned and all it wrote went: what is
	// written past that goes straight out.
	over   bool
	failed error
	// taken tells who waits that some of it went, or that it failed.
	taken chan struct{}
}

// answerGoesOnceDone has a request's answer kept while its receiver takes it.
// rest, called as its route returns, gives the request's turns back and
// returns once the rest of the answer went.
func answerGoesOnceDone(event *core.RequestEvent, turns *requestTurns) (rest func()) {
	writer, writes := event.Get(apiAnswerWriterKey).(*apiErrorFormWriter)
	if !writes {
		return turns.give
	}
	writer.answer = &answerOnItsWay{out: writer.ResponseWriter, turns: turns, taken: make(chan struct{}, 1)}
	return writer.answer.rest
}

// headers are the answer's.
func (answer *answerOnItsWay) headers() http.Header {
	answer.lock.Lock()
	defer answer.lock.Unlock()
	if answer.header != nil {
		return answer.header
	}
	return answer.out.Header()
}

// write keeps a piece of the answer to be sent, or sends one too large to keep.
func (answer *answerOnItsWay) write(data []byte) (int, error) {
	for {
		kept, empty, err := answer.keep(data)
		switch {
		case err != nil:
			return 0, err
		case kept:
			return len(data), nil
		case empty:
			var count int
			answer.turns.answerGoes(len(data), func() {
				defer answer.takenInTime()()
				count, err = answer.out.Write(data)
			})
			return count, err
		}
		answer.turns.answerGoes(len(data), answer.wait)
	}
}

// keep keeps a piece when there is room for it, and says otherwise whether
// all before it went.
func (answer *answerOnItsWay) keep(data []byte) (kept, empty bool, err error) {
	answer.lock.Lock()
	defer answer.lock.Unlock()
	held := len(answer.kept) + answer.going
	switch {
	case answer.failed != nil:
		return false, false, answer.failed
	case answer.over:
		return false, true, nil
	case held+len(data) <= answerKeptLeast:
		answersGoing.Add(int64(len(data)))
	case int64(held+len(data)) > answersGoingMost()/answerKeptShare || !countAnswerGoing(len(data)):
		if held > 0 {
			answer.sendApart()
		}
		return false, held == 0, nil
	}
	if answer.kept == nil {
		answer.kept = make([]byte, 0, max(len(data), 4<<10))
	}
	answer.kept = append(answer.kept, data...)
	if len(answer.kept) >= answerSentApartAt {
		answer.sendApart()
	}
	return true, false, nil
}

// sendApart has a goroutine send what is kept, when none does; the caller
// holds the lock.
func (answer *answerOnItsWay) sendApart() {
	if answer.apart {
		return
	}
	answer.apart = true
	if answer.header == nil {
		answer.header = answer.out.Header().Clone()
	}
	go runGuarded(nil, "answer on its way", func() {
		ended := false
		defer func() {
			if !ended { // a defect ends the answer, not its request's wait for it
				answer.lock.Lock()
				defer answer.lock.Unlock()
				answer.apart = false
				answer.sent(errAnswerBrokenOff)
			}
		}()
		for answer.sendNext() {
		}
		ended = true
	})
}

// sendNext sends what is kept, and says whether there was any: with none, no
// goroutine sends any longer.
func (answer *answerOnItsWay) sendNext() bool {
	answer.lock.Lock()
	piece := answer.kept
	answer.kept, answer.going = nil, len(piece)
	if len(piece) == 0 {
		answer.apart = false
		answer.sent(nil)
	}
	answer.lock.Unlock()
	if len(piece) == 0 {
		return false
	}
	again := answer.takenInTime()
	_, err := answer.out.Write(piece)
	again()
	answer.lock.Lock()
	defer answer.lock.Unlock()
	answer.sent(err)
	return true
}

// sent counts the bytes sent off, and all kept when they couldn't be; the
// caller holds the lock.
func (answer *answerOnItsWay) sent(err error) {
	answersGoing.Add(-int64(answer.going))
	answer.going = 0
	if err != nil {
		answer.failed = err
		answersGoing.Add(-int64(len(answer.kept)))
		answer.kept = nil
	}
	select {
	case answer.taken <- struct{}{}:
	default:
	}
}

// takenInTime gives a write's receiver answerTakenWithin from now to take what
// is sent. done takes the limit off again, for a route that has more to do
// before the next piece of its answer; with the route returned, it stays.
func (answer *answerOnItsWay) takenInTime() (done func()) {
	if !answer.turns.write {
		return func() {}
	}
	control := http.NewResponseController(answer.out)
	_ = control.SetWriteDeadline(time.Now().Add(answerTakenWithin))
	return func() {
		answer.lock.Lock()
		defer answer.lock.Unlock()
		if !answer.over {
			_ = control.SetWriteDeadline(time.Time{})
		}
	}
}

// wait waits for some of the answer to go, or answerRoomWait.
func (answer *answerOnItsWay) wait() {
	look := time.NewTimer(answerRoomWait)
	defer look.Stop()
	select {
	case <-answer.taken:
	case <-look.C:
	}
}

// goesApart is whether a goroutine sends the answer now.
func (answer *answerOnItsWay) goesApart() bool {
	answer.lock.Lock()
	defer answer.lock.Unlock()
	return answer.apart
}

// flush sends all there is of the answer now, as a stream does.
func (answer *answerOnItsWay) flush() (err error) {
	for answer.goesApart() {
		answer.turns.answerGoes(0, answer.wait)
	}
	answer.turns.answerGoes(0, func() {
		answer.sendNext()
		defer answer.takenInTime()()
		err = http.NewResponseController(answer.out).Flush()
	})
	answer.lock.Lock()
	defer answer.lock.Unlock()
	return errors.Join(answer.failed, err)
}

// rest gives the request's turns back, its route returned, and sends what is
// left of its answer.
func (answer *answerOnItsWay) rest() {
	answer.turns.give()
	for answer.goesApart() {
		answer.wait()
	}
	answer.sendNext()
	answer.takenInTime() // the server sends the last of it once the request returned
	answer.lock.Lock()
	answer.over = true
	answer.lock.Unlock()
}

// lentWhile runs act, the turns given back once it has waited for what is on
// the other end of the network for a while, where may says they may be.
func (turns *requestTurns) lentWhile(may func() bool, act func()) {
	if turns == nil || !turns.holds() {
		act()
		return
	}
	given := make(chan struct{})
	wait := time.AfterFunc(requestBodyTurnWait, func() {
		defer close(given)
		if may() {
			turns.give()
		}
	})
	act()
	if !wait.Stop() {
		<-given
	}
}

// answerGoes runs send, which waits for an answer's receiver with length
// bytes of it in hand, as lentWhile runs it: the turns are given back while
// those are counted with the answers kept, and not taken again — a route has
// little left to do past its answer, and one that writes a long one in pieces
// makes each as the last has gone.
func (turns *requestTurns) answerGoes(length int, send func()) {
	counted := false
	turns.lentWhile(func() bool {
		counted = countAnswerGoing(length)
		return counted
	}, send)
	if counted {
		answersGoing.Add(-int64(length))
	}
}
