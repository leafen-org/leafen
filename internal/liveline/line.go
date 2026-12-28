package liveline

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	// lineWriting is how long the server's side of a line may take to read
	// one message of it, as long as its own connections give a screen.
	lineWriting = 30 * time.Second
	// lineClosing is how long the server's side may take to answer a close.
	lineClosing = 5 * time.Second
	// lineWaitingBytes is how much of a line may wait for the server's side
	// before a request that says more of it waits too.
	lineWaitingBytes = 4 << 20
	// abnormalClosure is the code of a connection that ended with no word.
	abnormalClosure = websocket.CloseAbnormalClosure
)

// line is one of a tab's connections: a WebSocket within the server, what the
// screen says written to it and what it says put with what waits for the tab.
type line struct {
	tab    *tab
	number int
	cancel context.CancelFunc

	mu      sync.Mutex
	changed sync.Cond
	said    []spoken
	bytes   int
	ended   bool
}

// spoken is a frame with its message's bytes.
type spoken struct {
	frame
	message []byte
}

// frameBytes is what a frame that waits takes besides its message: one with
// none, as an opening refused, waits too, and not without end.
const frameBytes = 256

func (word spoken) bytes() int { return frameBytes + len(word.message) + len(word.Reason) }

// openLine opens a line the screen asked for and carries it until it ends.
func (whole *tab) openLine(came arrival, opening frame) *line {
	ctx, cancel := context.WithCancel(context.Background())
	one := &line{tab: whole, number: opening.Line, cancel: cancel}
	one.changed.L = &one.mu
	go func() {
		defer cancel()
		defer one.end()
		one.carry(ctx, came, opening)
	}()
	return one
}

func (one *line) carry(ctx context.Context, came arrival, opening frame) {
	conn, status, err := one.tab.door.within.open(ctx, came, opening.Path, opening.Protocols)
	if err != nil {
		one.tab.tell(spoken{frame: frame{Line: one.number, Is: isRefused, Status: status}})
		return
	}
	defer conn.Close()
	// The tab ending cuts the line, as a connection lost does.
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()
	one.tab.tell(spoken{frame: frame{Line: one.number, Is: isOpened, Protocol: conn.Subprotocol()}})
	go one.write(conn)
	for {
		kind, message, err := conn.ReadMessage()
		if err != nil {
			code, reason := abnormalClosure, ""
			if closed, told := errors.AsType[*websocket.CloseError](err); told {
				code, reason = closed.Code, closed.Text
			}
			one.tab.tell(spoken{frame: frame{Line: one.number, Is: isClosed, Code: code, Reason: reason}})
			return
		}
		is := isBinary
		if kind == websocket.TextMessage {
			is = isText
		}
		one.tab.tell(spoken{frame: frame{Line: one.number, Is: is, Bytes: len(message)}, message: message})
	}
}

// say takes a frame for the line in its turn, waiting while much of it waits.
func (one *line) say(word spoken) {
	one.mu.Lock()
	defer one.mu.Unlock()
	for one.bytes > lineWaitingBytes && !one.ended {
		one.changed.Wait()
	}
	if one.ended {
		return
	}
	one.said = append(one.said, word)
	one.bytes += word.bytes()
	one.changed.Broadcast()
}

func (one *line) end() {
	one.mu.Lock()
	one.ended, one.said, one.bytes = true, nil, 0
	one.changed.Broadcast()
	one.mu.Unlock()
	one.tab.forget(one)
}

// next is the next frame the screen said, false once the line ended.
func (one *line) next() (spoken, bool) {
	one.mu.Lock()
	defer one.mu.Unlock()
	for len(one.said) == 0 && !one.ended {
		one.changed.Wait()
	}
	if one.ended {
		return spoken{}, false
	}
	word := one.said[0]
	one.said[0] = spoken{}
	one.said = one.said[1:]
	one.bytes -= word.bytes()
	one.changed.Broadcast()
	return word, true
}

// write writes what the screen says to the server's side, a message in parts
// as one, until the line ends; a side that takes none cuts the line.
func (one *line) write(conn *websocket.Conn) {
	var parts io.WriteCloser
	for {
		word, more := one.next()
		if !more {
			return
		}
		_ = conn.SetWriteDeadline(time.Now().Add(lineWriting))
		err := error(nil)
		switch word.Is {
		case isClose:
			// A close with no code says none.
			reason := []byte{}
			if word.Code != 0 {
				reason = websocket.FormatCloseMessage(word.Code, word.Reason)
			}
			err = conn.WriteControl(websocket.CloseMessage, reason, time.Now().Add(lineClosing))
			_ = conn.SetReadDeadline(time.Now().Add(lineClosing))
		case isText, isBinary:
			if parts == nil {
				kind := websocket.BinaryMessage
				if word.Is == isText {
					kind = websocket.TextMessage
				}
				parts, err = conn.NextWriter(kind)
			}
			if err == nil {
				_, err = parts.Write(word.message)
			}
			if err == nil && !word.More {
				err = parts.Close()
				parts = nil
			}
		}
		if err != nil {
			_ = conn.Close()
			return
		}
	}
}

// refuse says a line wasn't opened, before it began.
func (whole *tab) refuse(number, status int) {
	whole.tell(spoken{frame: frame{Line: number, Is: isRefused, Status: status}})
}
