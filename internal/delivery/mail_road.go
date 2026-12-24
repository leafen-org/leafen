package delivery

import (
	"context"
	"errors"
	"net"
	"net/textproto"
	"strconv"
	"sync"
	"time"
)

// Some mail can't wait: a link or a code to log in by, a password reset, an
// invitation. Its person sits at a screen until it comes. All of the server's
// mail goes by the one mail server its administrator set, though, and some of
// those take one connection at a time, or so many mails a minute. So the mail
// installed apps ask for stands behind (MailQueue.Behind): it sets out only
// while none of the other is under way, and a little after the last of it, one
// at a time; and where a mail that can't wait comes as one from behind is on
// its way, the one from behind stops short of its end, which the mail server
// then drops, and goes again later.

const (
	// mailRoadQuiet is how long after the last mail ahead the road is clear:
	// invitations made together go one right after another.
	mailRoadQuiet = time.Second
	// mailRoadTrouble is how long the road isn't clear after the mail server
	// itself failed a mail: that one tries again in a minute.
	mailRoadTrouble = time.Minute
)

// errGaveWay is a mail from behind that stopped short for one ahead.
var errGaveWay = errors.New("the mail gave way to one that can't wait")

// mailRoad is the way to one mail server.
type mailRoad struct {
	mu sync.Mutex
	// under counts the mails ahead on their way, and clear is when the road
	// is after the last of them.
	under int
	clear time.Time
	// stop has the mail from behind on its way stop short, nil for none on
	// its way, or one whose end is being sent.
	stop context.CancelCauseFunc
}

var mailRoads sync.Map

// mailRoadTo is the way to a mail server, one for all that is sent there.
func mailRoadTo(server MailServer) *mailRoad {
	road, _ := mailRoads.LoadOrStore(net.JoinHostPort(server.Host, strconv.Itoa(server.Port)), &mailRoad{})
	return road.(*mailRoad)
}

// ahead puts a mail that can't wait on the road; passed tells how it went.
func (road *mailRoad) ahead() (passed func(error)) {
	road.mu.Lock()
	defer road.mu.Unlock()
	road.under++
	if road.stop != nil {
		road.stop(errGaveWay)
		road.stop = nil
	}
	return func(err error) {
		road.mu.Lock()
		defer road.mu.Unlock()
		road.under--
		quiet := mailRoadQuiet
		if mailServerFailed(err) {
			quiet = mailRoadTrouble
		}
		if until := time.Now().Add(quiet); until.After(road.clear) {
			road.clear = until
		}
	}
}

// clearAt is when a mail from behind may set out, as things stand now.
func (road *mailRoad) clearAt(now time.Time) time.Time {
	road.mu.Lock()
	defer road.mu.Unlock()
	if road.under > 0 {
		return now.Add(mailRoadQuiet)
	}
	return road.clear
}

// behind puts a mail from behind on the road, false while one that can't wait
// has it. over is over once such a one comes, or the server stops (ctx), till
// ending says the mail's end is about to be sent — false where it was to stop
// short; from then on it goes to its end. end takes it off the road.
func (road *mailRoad) behind(ctx context.Context) (over context.Context, ending func() bool, end func(), ok bool) {
	road.mu.Lock()
	defer road.mu.Unlock()
	if road.under > 0 || time.Now().Before(road.clear) {
		return nil, nil, nil, false
	}
	over, stop := context.WithCancelCause(context.WithoutCancel(ctx))
	road.stop = stop
	stopShort := func(why error) {
		road.mu.Lock()
		defer road.mu.Unlock()
		if road.stop != nil {
			road.stop(why)
			road.stop = nil
		}
	}
	unheard := context.AfterFunc(ctx, func() { stopShort(ctx.Err()) })
	ending = func() bool {
		road.mu.Lock()
		defer road.mu.Unlock()
		road.stop = nil
		return over.Err() == nil
	}
	end = func() {
		unheard()
		road.mu.Lock()
		road.stop = nil
		road.mu.Unlock()
		stop(nil)
	}
	return over, ending, end, true
}

// mailServerFailed says whether a mail failed for what the mail server is or
// how it is set, whoever the mail is to: it wasn't reached, didn't let the
// server in, or said to come back later. One it refused for good for the
// mail's own sake — an address it doesn't know — isn't so.
func mailServerFailed(err error) bool {
	if err == nil {
		return false
	}
	var refused *textproto.Error
	if errors.As(err, &refused) && refused.Code < 500 {
		return true
	}
	var failure StepError
	if !errors.As(err, &failure) {
		return true
	}
	switch failure.Step {
	case StepRecipient, StepMessage:
		return refused == nil
	}
	return true
}
