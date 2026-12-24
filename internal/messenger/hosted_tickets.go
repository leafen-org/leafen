package messenger

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"sync"
	"time"

	"leafen.org/leafen/internal/messenger/store"
)

// The Slack CLI's tickets to log in with (hosted_login.go). Anyone may ask
// for one, signed in or not, so asking keeps nothing: a ticket carries its
// own end and whether it is for a service token, hidden and sealed with the
// server's key of the moment, and is a random UUID's text in base64 as the CLI
// expects. The server keeps only the tickets a person let in, a few for each,
// and the ones ended, until they would have expired anyway; a key made anew as
// the server starts ends every ticket of before, as the server's restart ended
// them when it kept each.

const (
	// ticketLife is how long a ticket waits to be allowed and traded.
	ticketLife = 15 * time.Minute
	// allowedMost is how many tickets a person has let in that wait to be
	// traded, and endedMost how many ended tickets are kept at most for
	// those no one let in: one let in is always kept as ended once traded.
	allowedMost = 16
	endedMost   = 4096
	// ticketSealed is how much of a ticket's 16 bytes is its seal.
	ticketSealed = 6
)

// authTicket is a ticket the Slack CLI asked for: whether for a service
// token, and, once someone allowed it, who and where, and the code it is
// traded with.
type authTicket struct {
	service bool
	expires time.Time
	user    int64
	userID  string
	place   store.Workspace
	// org is whether it logs the CLI in to the whole organization
	// (hosted_org.go).
	org  bool
	code string
}

// authTickets are the tickets people let in, by their values, and those
// ended, with when they would have expired.
type authTickets struct {
	mu      sync.Mutex
	key     []byte
	allowed map[string]*authTicket
	ended   map[string]time.Time
}

// sum is the server's keyed hash of what a ticket says, as one of what.
func (kept *authTickets) sum(what string, said []byte) []byte {
	kept.mu.Lock()
	if kept.key == nil {
		kept.key = make([]byte, 32)
		_, _ = rand.Read(kept.key)
	}
	mac := hmac.New(sha256.New, kept.key)
	kept.mu.Unlock()
	mac.Write([]byte(what))
	mac.Write(said)
	return mac.Sum(nil)
}

// veil hides a ticket's end behind what is random of it, so a ticket shows
// nothing but chance, as a random UUID does; and veiled once more, the end
// shows again.
func (kept *authTickets) veil(raw []byte) {
	pad := kept.sum("end", raw[4:10])
	for at := range 4 {
		raw[at] ^= pad[at]
	}
}

// open makes a ticket: its end, whether it is for a service token and some
// chance in its first ten bytes, as a version 4 UUID's bits allow, and their
// seal in the rest.
func (kept *authTickets) open(service bool, now time.Time) string {
	raw := make([]byte, 16)
	_, _ = rand.Read(raw[4:10])
	binary.BigEndian.PutUint32(raw, uint32(now.Add(ticketLife).Unix()))
	raw[4] &^= 1
	if service {
		raw[4] |= 1
	}
	raw[6], raw[8] = raw[6]&0x0f|0x40, raw[8]&0x3f|0x80
	kept.veil(raw)
	copy(raw[10:], kept.sum("seal", raw[:10])[:ticketSealed])
	hexed := hex.EncodeToString(raw)
	return base64.StdEncoding.EncodeToString([]byte(hexed[:8] + "-" + hexed[8:12] + "-" + hexed[12:16] + "-" + hexed[16:20] + "-" + hexed[20:]))
}

// read is what a ticket says of itself, if this server made it and it
// hasn't expired.
func (kept *authTickets) read(id string, now time.Time) (authTicket, bool) {
	text, err := base64.StdEncoding.DecodeString(id)
	if err != nil || len(text) != 36 || text[8] != '-' || text[13] != '-' || text[18] != '-' || text[23] != '-' {
		return authTicket{}, false
	}
	raw, err := hex.DecodeString(string(bytes.ReplaceAll(text, []byte("-"), nil)))
	if err != nil || len(raw) != 16 || !hmac.Equal(raw[10:], kept.sum("seal", raw[:10])[:ticketSealed]) {
		return authTicket{}, false
	}
	kept.veil(raw)
	expires := time.Unix(int64(binary.BigEndian.Uint32(raw)), 0)
	if now.After(expires) {
		return authTicket{}, false
	}
	return authTicket{service: raw[4]&1 == 1, expires: expires}, true
}

// challengeValue is a new challenge code: eight letters to type.
func challengeValue() string {
	const letters = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	raw := make([]byte, 8)
	_, _ = rand.Read(raw)
	for at, one := range raw {
		raw[at] = letters[int(one)%len(letters)]
	}
	return string(raw)
}

// seen is a ticket waiting, as it is now.
func (kept *authTickets) seen(id string, now time.Time) (authTicket, bool) {
	one, made := kept.read(id, now)
	if !made {
		return authTicket{}, false
	}
	kept.mu.Lock()
	defer kept.mu.Unlock()
	if _, ended := kept.ended[id]; ended {
		return authTicket{}, false
	}
	if allowed := kept.allowed[id]; allowed != nil {
		return *allowed, true
	}
	return one, true
}

// forget lets go of what expired; held to kept.mu.
func (kept *authTickets) forget(now time.Time) {
	for id, one := range kept.allowed {
		if now.After(one.expires) {
			delete(kept.allowed, id)
		}
	}
	for id, expires := range kept.ended {
		if now.After(expires) {
			delete(kept.ended, id)
		}
	}
}

// allow lets a ticket in for a person of a workspace, answering the code it
// is traded with: the same code to the same person again, none to another;
// or why not.
func (kept *authTickets) allow(id string, me caller, now time.Time) (string, string) {
	one, made := kept.read(id, now)
	kept.mu.Lock()
	defer kept.mu.Unlock()
	if _, ended := kept.ended[id]; !made || ended {
		return "", "invalid_ticket"
	}
	if allowed := kept.allowed[id]; allowed != nil {
		if allowed.user != me.user.PK || allowed.place.ID != me.workspace.ID {
			return "", "invalid_ticket"
		}
		return allowed.code, ""
	}
	kept.forget(now)
	theirs := 0
	for _, allowed := range kept.allowed {
		if allowed.user == me.user.PK {
			theirs++
		}
	}
	if theirs >= allowedMost {
		return "", "ratelimited"
	}
	if kept.allowed == nil {
		kept.allowed = map[string]*authTicket{}
	}
	one.user, one.userID, one.place, one.org, one.code = me.user.PK, me.user.ID, me.workspace, len(loginPlaces(me)) > 1, challengeValue()
	kept.allowed[id] = &one
	return one.code, ""
}

// trade ends a ticket for its code: what it was, or why not. A code given
// before anyone allowed the ticket is no code it was shown with.
func (kept *authTickets) trade(id, code string, now time.Time) (authTicket, string) {
	made, valid := kept.read(id, now)
	kept.mu.Lock()
	defer kept.mu.Unlock()
	if _, ended := kept.ended[id]; !valid || ended {
		return authTicket{}, "invalid_ticket"
	}
	one := kept.allowed[id]
	delete(kept.allowed, id)
	kept.forget(now)
	if one != nil || len(kept.ended) < endedMost {
		if kept.ended == nil {
			kept.ended = map[string]time.Time{}
		}
		kept.ended[id] = made.expires
	}
	if one == nil || subtle.ConstantTimeCompare([]byte(code), []byte(one.code)) != 1 {
		return authTicket{}, "invalid_challenge"
	}
	return *one, ""
}
