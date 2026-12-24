package tryapps

import (
	"slices"
	"time"
)

// What a server started to try apps would have sent out: every mail and push
// of it, an app's and its own. They are kept in memory, the latest of them, for
// whoever makes an app to read, and are gone as the server ends.

// How a thing kept would have gone.
const (
	Mail = "mail"
	Push = "push"
)

const (
	// mostSent is how many are kept, and mostSentBytes how large they are together.
	mostSent      = 500
	mostSentBytes = 64 << 20
)

// Sent is a mail or a push as it would have gone.
type Sent struct {
	// ID counts them from the server's start.
	ID   int
	Kind string
	// At is when, on the apps' clock.
	At time.Time
	// To is the address a mail was to, or the device's push service.
	To string
	// Message is the whole mail as a mail server is handed it, or a push's
	// words before they are sealed for the device.
	Message []byte
}

// Keep keeps what would have gone.
func (server *Server) Keep(kind, to string, message []byte) {
	at := server.Now()
	server.mu.Lock()
	defer server.mu.Unlock()
	server.count++
	server.sent = append(server.sent, Sent{ID: server.count, Kind: kind, At: at, To: to, Message: slices.Clone(message)})
	size := 0
	for index := len(server.sent) - 1; index >= 0; index-- {
		if size += len(server.sent[index].Message); size > mostSentBytes || len(server.sent)-index > mostSent {
			server.sent = slices.Clone(server.sent[index+1:])
			break
		}
	}
}

// Sent are those kept after one, the earliest first: 0 for all of them.
func (server *Server) Sent(after int) []Sent {
	server.mu.Lock()
	defer server.mu.Unlock()
	at := slices.IndexFunc(server.sent, func(each Sent) bool { return each.ID > after })
	if at < 0 {
		return []Sent{}
	}
	return slices.Clone(server.sent[at:])
}
