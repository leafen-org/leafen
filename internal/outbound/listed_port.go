package outbound

import (
	"context"
	"errors"
	"net"
	"slices"
	"syscall"
	"time"

	"leafen.org/leafen/internal/netproxy"
)

// What became of looking at a port.
const (
	PortOpen    = "open"
	PortRefused = "refused"
	// PortTimeout is one that said nothing in time, or that no way leads to.
	PortTimeout = "timeout"

	// OutcomePortClosed and OutcomePortSilent are what its record says of the last two.
	OutcomePortClosed = "port_closed"
	OutcomePortSilent = "port_silent"
	// portMethod stands for the method in the record.
	portMethod = "PORT"
	portSaid   = "whether it takes connections"
	// portWait is how long a port is waited for where the app says nothing.
	portWait = 10 * time.Second
)

// LookedAtPort says a record is of a port that was looked at, whatever it said.
func LookedAtPort(record Record) bool {
	return record.Method == portMethod && slices.Contains([]string{"connected", OutcomePortClosed, OutcomePortSilent}, record.Outcome)
}

// PortAnswer is what an app hears of a port.
type PortAnswer struct {
	Port   string `json:"port"`
	TookMS int64  `json:"tookMs"`
}

// LookAtPort connects to an address of a list and lets go at once, sending
// nothing: whether the port takes connections, and how long it took to say so.
func LookAtPort(ctx context.Context, call Call, entry Entry, seconds *int) (PortAnswer, Record, error) {
	started := time.Now()
	record := Record{Method: portMethod, Outcome: "denied"}
	said, err := lookAtPort(ctx, call, entry, seconds, &record)
	err = call.ended(err, Way{Entry: &entry})
	record.Took = time.Since(started)
	return PortAnswer{Port: said, TookMS: record.Took.Milliseconds()}, record, err
}

func lookAtPort(ctx context.Context, call Call, entry Entry, seconds *int, record *Record) (string, error) {
	denied, failed := call.Errors.Denied, call.Errors.Failed
	at, err := ReadListed(entry.URL)
	if err != nil {
		return "", refuse(denied, WhyRequest, "%v", err)
	}
	record.Host = net.JoinHostPort(at.host, at.port)
	wait := portWait
	if most := int(Timeout / time.Second); seconds != nil {
		if *seconds < 1 || *seconds > most {
			return "", refuse(denied, WhyRequest, "timeoutSeconds is 1 to %d", most)
		}
		wait = time.Duration(*seconds) * time.Second
	}
	switch {
	case atLeafen(at.host, at.port):
		return "", refuse(denied, WhyClosed, "%s", listedLeafen)
	case entry.lets(MayPort, portSaid) != "":
		return "", refuse(denied, WhyClosed, "%s", entry.lets(MayPort, portSaid))
	}
	if call.Admit != nil {
		release, admitted := call.Admit()
		if !admitted {
			record.Outcome = "limited"
			return "", call.Errors.Limited
		}
		defer release()
	}
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	on, under := call.held(ctx)
	defer under.over()
	if err := under.goes(Way{Entry: &entry}, at.host); err != nil {
		return "", err
	}
	conn, err := DialContext(on, "tcp", record.Host, entry.PrivateNetwork)
	if err == nil {
		_ = conn.Close()
		record.Outcome = "connected"
		return PortOpen, nil
	}
	none := (*unfound)(nil)
	switch {
	case errors.Is(err, ErrUnsafeDestination):
		return "", refuse(denied, WhyClosed, "%s", entry.unsafe(err))
	case errors.As(err, &none):
		record.Outcome = "failed"
		return "", caused(CauseDNS, refuse(failed, WhyFailed, "%v", none))
	case (&way{}).cause(err) == CauseRefused:
		record.Outcome = OutcomePortClosed
		return PortRefused, nil
	case ctx.Err() != nil, (&way{}).cause(err) == CauseTimeout, within(err, noWayThere):
		record.Outcome = OutcomePortSilent
		return PortTimeout, nil
	case on.Err() != nil:
		return "", refuse(failed, WhyFailed, "%v", errTurnedOff)
	}
	if off := netproxy.Guard(ctx, at.host); off != nil {
		return "", refuse(denied, WhyClosed, "%v", off)
	}
	record.Outcome = "failed"
	return "", refuse(failed, WhyFailed, "%s", plainly(err))
}

// noWayThere says a network has no way to a place, or that no machine is there.
func noWayThere(err error) bool {
	return isErrno(err, syscall.EHOSTUNREACH, 10065) || isErrno(err, syscall.ENETUNREACH, 10051) || isErrno(err, syscall.EHOSTDOWN, 10064)
}
