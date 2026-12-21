package messenger

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/outbound"
)

// A server whose address is read on the way — plain http on the open
// internet (outbound.InTheClear) — shares nothing with other organizations'
// servers: what servers send each other, files' bytes too, would be read
// and could be changed by whoever is on the way. It asks nothing of another
// server, and answers every request with why, signed, and the address it is
// at, which the server asking keeps where it knew it at another; and a
// server sends nothing to one whose address is read on the way, nor takes
// anything from it. Both say why where the administrator looks (the
// organizations they are connected with) and where someone shares a channel
// or a direct message, with the one step: an https address of Leafen's own —
// a quick tunnel or the built-in Tailscale, in Server admin › Access from
// outside —, with no DNS or certificate to set. What waits to be sent waits
// on, and goes once both addresses are fine again.

const (
	// plainHere is this server's address read on the way, plainThere the
	// other server's — as either server says it of itself and of the other.
	plainHere  = "plain_address"
	plainThere = "peer_plain_address"
	// plainRetry is the longest a sender rests while an address is read on
	// the way: the check costs nothing, and an administrator who turns on an
	// https address sees it connect again within it.
	plainRetry = 30 * time.Second
)

// errPlain is a connection to another server refused for an address read on
// the way.
var errPlain = errors.New("messenger: an address read on the way")

// plainClient reaches no one: clientFor's for a call between servers that
// share nothing, so files' bytes, lists, pictures and canvases' connections,
// which go by its transport too, go nowhere either.
// outward: no connection at all — every dial is refused before it is made.
var plainClient = &http.Client{Transport: &http.Transport{DialContext: func(context.Context, string, string) (net.Conn, error) {
	return nil, errPlain
}}}

// plainWith is why this server and the one at an address share nothing —
// this one's address is read on the way, or that one's —, "" while neither
// is. With no address, it says of this server's alone.
func (w *web) plainWith(address string) string {
	switch {
	case outbound.InTheClear(w.issuer()):
		return plainHere
	case outbound.InTheClear(address):
		return plainThere
	}
	return ""
}

// plainRefusal is a call's refusal for an address read on the way, with
// what it means and the one step for an agent reading it.
func plainRefusal(code string) error {
	words := "[ERROR] The other organization's server is at a plain http address on the open internet, where what servers send each other " +
		"would be read on the way: this server shares nothing with it until its administrator gives it an https address — Leafen's own quick " +
		"tunnel or built-in Tailscale, in Server admin › Access from outside."
	if code == plainHere {
		words = "[ERROR] This server's address is plain http on the open internet, where what servers send each other would be read on the " +
			"way: it shares nothing with other organizations' servers until it has an https address. Turn on Leafen's own — a quick tunnel or " +
			"the built-in Tailscale — in Server admin › Access from outside (leafen_remote_access with action tailscale): no DNS or certificate to set."
	}
	return &slackapi.Error{Code: code, Messages: []string{words}}
}

// plainServed answers a request for what another server keeps — the bytes
// of a file or a list a shared channel holds — while code keeps the two
// servers apart, as plainRefusal says it: the code on the first line, which
// the screens say in the reader's language, then its words with the one
// step, for whoever opens the address itself.
func plainServed(response http.ResponseWriter, code string) {
	said := code
	var refusal *slackapi.Error
	if errors.As(plainRefusal(code), &refusal) && len(refusal.Messages) > 0 {
		said += "\n" + strings.TrimPrefix(refusal.Messages[0], "[ERROR] ")
	}
	http.Error(response, said, http.StatusForbidden)
}

// hostSaidPlain is why a host refused a file's bytes for an address read on
// the way (serveFederatedFile), as this server says it: the host's own
// address is the other's here, and the one it refused is this server's.
type hostSaidPlain struct{ code string }

func (said hostSaidPlain) Error() string { return "messenger: a file's host refused it: " + said.code }

// hostPlain reads a host's refusal of a file's bytes for an address read on
// the way, nil for any other answer.
func hostPlain(answer *http.Response) error {
	if answer.StatusCode != http.StatusForbidden {
		return nil
	}
	said, _ := io.ReadAll(io.LimitReader(answer.Body, 64))
	switch strings.TrimSpace(string(said)) {
	case plainHere:
		return hostSaidPlain{plainThere}
	case plainThere:
		return hostSaidPlain{plainHere}
	}
	return nil
}

// plainOr passes a refusal for an address read on the way on, and has any
// other failure say code.
func plainOr(err error, code string) error {
	var refusal *slackapi.Error
	if asRefusal(err, &refusal) && (refusal.Code == plainHere || refusal.Code == plainThere) {
		return refusal
	}
	return slackapi.Refuse(code)
}

// outsideRefused is why this server shares nothing with another organization
// now — no address one reaches it at, or one read on the way —, nil while it
// may.
func (w *web) outsideRefused() error {
	if w.outsideOff() {
		return slackapi.Refuse("outside_access_off")
	}
	if w.plainWith("") == plainHere {
		return plainRefusal(plainHere)
	}
	return nil
}

// plainAnswer is the answer to another server's request while code keeps
// them apart: this server's says where it is, as it can't say so otherwise —
// and, as a server told so keeps it, the address it is at next is told again
// as any move is (tellAddress), however soon it comes.
func (w *web) plainAnswer(ctx context.Context, code string) map[string]any {
	answer := map[string]any{"ok": false, "error": code}
	if code == plainHere {
		address := w.issuer()
		answer["address"] = address
		if data := w.service.Data(); data != nil {
			if told, err := data.ToldAddress(ctx); err == nil && told != address {
				_ = data.Write(ctx, func(writer *store.Writer) error { return writer.TellAddress(address) })
			}
		}
	}
	return answer
}

// heardPlain is another server's answer that the two share nothing, as this
// server says it: that server's address read on the way — which it says,
// signed, and is kept here where it was known at another, so it is shown and
// nothing is sent there — or this one's.
func (w *web) heardPlain(ctx context.Context, data *store.Store, to, code string, answer map[string]any) error {
	if code == plainThere {
		return plainRefusal(plainHere)
	}
	said, _ := answer["address"].(string)
	if at, ok := federationAddress(said); ok && outbound.InTheClear(at) && data != nil {
		if known, err := data.RemoteServerAt(ctx, strings.TrimRight(to, "/")); err == nil && known.Address != at && known.Trust != "blocked" {
			_ = data.Write(ctx, func(writer *store.Writer) error { return writer.MoveServer(known.ID, at) })
		}
	}
	return plainRefusal(plainThere)
}

// stoppedWith is why a connection with a known server stopped, as the
// organizations it is listed with say it: "" while it goes on.
func (w *web) stoppedWith(ctx context.Context, data *store.Store, server string) string {
	if code := w.plainWith(""); code != "" {
		return code
	}
	known, err := data.RemoteServerByID(ctx, server)
	if err != nil {
		return ""
	}
	return w.plainWith(known.Address)
}
