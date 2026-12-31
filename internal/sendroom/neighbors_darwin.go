package sendroom

import (
	"encoding/binary"
	"errors"
	"net"
	"sync/atomic"
	"time"

	"golang.org/x/sys/unix"
)

// neighbor is what is kept of a connection whose other end is a program of
// this same computer, as a proxy before the server is. What that program has
// not read waits in this computer's memory too, and the connection doesn't
// count it: the system takes hundreds of kilobytes for one that reads nothing.
type neighbor struct {
	near bool
	// other is how the system's list names the other end (ask).
	other end
	// keeps is how much the system keeps for the program there: the most it ever
	// said to have a place for, or as follows from the list. What of that it has
	// no place for now waits there unread.
	keeps atomic.Int64
	// read is how much the program there had read when the list was last asked,
	// where that was all it was sent, and nothing otherwise.
	read atomic.Int64
}

// end is one end of a connection: its address and port, and the other's port.
type end struct {
	address  [16]byte
	port, to uint16
}

// deaf is that the system's list says nothing this can read, as another version
// of it may: then no one is a neighbor.
var deaf atomic.Bool

// meet finds whether the other end is a program of this same computer.
func (one *conn) meet() {
	here, ok := one.LocalAddr().(*net.TCPAddr)
	there, too := one.RemoteAddr().(*net.TCPAddr)
	if one.near = ok && too && (there.IP.IsLoopback() || there.IP.Equal(here.IP)); one.near {
		one.other = end{[16]byte(there.IP.To16()), uint16(there.Port), uint16(here.Port)}
		_ = one.raw.Control(func(fd uintptr) {
			place, _ := place(fd)
			one.keeps.Store(place)
		})
	}
}

// stays is that letting go of a connection frees nothing: what waits unread at
// a neighbor's end does so until the program there reads it or ends too, and
// once this end is gone nothing says any more that it does.
func (one *conn) stays() bool { return one.near && !deaf.Load() }

// unread is what waits at the other end for a program of this computer's own.
func (one *conn) unread(fd uintptr) int64 {
	if !one.stays() {
		return 0
	}
	place, open := place(fd)
	if keeps := one.keeps.Load(); open && place < keeps {
		return keeps - place
	}
	one.keeps.Store(place)
	return 0
}

// place is how much more the other end of a connection said it has a place
// for, and whether it is there still.
func place(fd uintptr) (bytes int64, open bool) {
	const closed, timeWait = 0, 10 // TCPS_CLOSED, TCPS_TIME_WAIT
	said, err := unix.GetsockoptTCPConnectionInfo(int(fd), unix.IPPROTO_TCP, unix.TCP_CONNECTION_INFO)
	if err != nil || said.State == closed || said.State == timeWait {
		return 0, false
	}
	return int64(said.Snd_wnd), true
}

// over is that the other end is gone: whoever reads or writes hears of it as a
// failure, and then the system says that no more, but goes on saying that what
// was written waits.
func over(fd uintptr) bool {
	_, open := place(fd)
	return !open
}

// unsure is how much a program may have read of what is counted as unread
// there: the system lets the place a neighbor has shrink by what is read, and
// widens it again, over and over. little is what goes on being let to each
// where that alone could fill the computer.
const (
	unsure = 288 << 10
	little = 64 << 10
)

// doubt is how much of what it is counted to hold may not be there. Where all
// of them hold half as much again as there is room for, each one's part would
// add up: then one has twice as much as it was seen to read, as a proxy reads
// some for whoever it is that takes none.
func (one *conn) doubt() int64 {
	held, most := one.room.held.Load(), one.room.most.Load()
	switch {
	case !one.stays():
		return 0
	case held <= most+most/2:
		return unsure
	case held <= 2*most+most/2:
		return min(unsure, 2*one.read.Load())
	}
	return min(little, 2*one.read.Load())
}

// askEvery is how often the list is asked at most, and askSoon where all hold so
// much that only what it says lets a neighbor go on (doubt), if that takes no
// more than a part of the time, one in askPart.
const (
	askEvery = time.Second
	askSoon  = 20 * time.Millisecond
	askPart  = 20
)

// ask has what the neighbors keep known as the system's list says it, now and
// then: while half of the room is held, or for one that is closed.
func (room *room) ask(now time.Time, closed bool) {
	if deaf.Load() || !closed && room.held.Load() < room.most.Load()/2 {
		return
	}
	room.mu.Lock()
	var near map[end]*conn
	every := askEvery
	if most := room.most.Load(); room.held.Load() > most+most/2 {
		every = min(max(askSoon, askPart*room.asking), askEvery)
	}
	if now.Sub(room.asked) >= every {
		room.asked = now
		near = map[end]*conn{}
		for one := range room.conns {
			if one.near {
				near[one.other] = one
			}
		}
	}
	room.mu.Unlock()
	if len(near) == 0 {
		return
	}
	wrote := make(map[end]int64, len(near)) // before the list is made: what is written meanwhile isn't read by it
	for other, one := range near {
		wrote[other] = one.wrote.Load()
	}
	began := time.Now()
	defer func() {
		room.mu.Lock()
		room.asked = time.Now()
		room.asking = room.asked.Sub(began)
		room.mu.Unlock()
	}()
	list, err := unix.SysctlRaw("net.inet.tcp.pcblist64")
	if errors.Is(err, unix.ENOMEM) { // it grew as it was asked for: the next time, then
		return
	}
	unread, ok := listed(list, near)
	if err != nil || !ok {
		deaf.Store(true)
		return
	}
	for other, one := range near {
		_ = one.raw.Control(func(fd uintptr) {
			waits, _ := queued(fd)
			place, _ := place(fd)
			one.keeps.Store(unread[other] + place)
			if waits += unread[other]; waits > 0 {
				one.read.Store(0)
			} else {
				one.read.Store(wrote[other])
			}
		})
	}
}

// Where the list, net.inet.tcp.pcblist64, has what is read of it: each is the
// SDK's struct xtcpcb64 (netinet/tcp_var.h), and begins with its length. One of
// another length is of a system this doesn't know, and nothing is read of it.
const (
	listOne     = 472
	listHead    = 24
	listTo      = 20  // xt_inpcb.inp_fport
	listPort    = 22  // xt_inpcb.inp_lport
	listVersion = 96  // xt_inpcb.inp_vflag
	listAddress = 116 // xt_inpcb.inp_dependladdr
	listUnread  = 204 // xt_inpcb.xi_socket.so_rcv.sb_cc
	listIPv4    = 1
)

// listed is what waits unread at these ends as the list says, and false where
// it says nothing that this knows how to read.
func listed(list []byte, ends map[end]*conn) (map[end]int64, bool) {
	if len(list) < 2*listHead || binary.NativeEndian.Uint32(list) != listHead {
		return nil, false
	}
	found := make(map[end]int64, len(ends))
	for list = list[listHead:]; ; list = list[listOne:] {
		// It ends as it began, with a word on the list itself.
		if len(list) >= 4 && binary.NativeEndian.Uint32(list) == listHead {
			return found, true
		}
		if len(list) < listOne || binary.NativeEndian.Uint32(list) != listOne {
			return nil, false
		}
		at := end{port: binary.BigEndian.Uint16(list[listPort:]), to: binary.BigEndian.Uint16(list[listTo:])}
		switch address := net.IP(list[listAddress : listAddress+16]); {
		case list[listVersion]&listIPv4 != 0:
			at.address = [16]byte(address[12:].To16())
		case address.IsLinkLocalUnicast():
			copy(at.address[:], address)
			at.address[2], at.address[3] = 0, 0 // which of the computer's lines it is of
		default:
			copy(at.address[:], address)
		}
		if _, ours := ends[at]; ours {
			found[at] = int64(binary.NativeEndian.Uint32(list[listUnread:]))
		}
	}
}
