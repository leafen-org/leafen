package app

import (
	"context"
	"errors"
	"net"
	"net/http"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// How far a workspace's move goes. Whoever owns a workspace moves it to the
// server its code names, a server of their own inside this one's network as
// well, which the company's people keep. Whoever has an account may start a
// workspace, though, the guest of one page too, or whoever signed up where
// anyone may, and make up a code that names any machine there: this server
// called it for them. So someone the company doesn't know (companyKnows) moves
// a workspace to a public address alone, from the first look at the code to the
// last file sent. What their code leads to otherwise, a machine inside, no
// one's name or one that doesn't answer, is told in the same words, at the same
// moments (workspaceMoveCheckOf).

// errorCodeWorkspaceMoveNotPublic refuses someone the company doesn't know a
// code whose server doesn't answer at a public address.
const errorCodeWorkspaceMoveNotPublic = "LEAFEN_WORKSPACE_MOVE_NOT_PUBLIC"

var errWorkspaceMoveNotPublic = errors.New("the new server doesn't answer at a public address, where alone someone the company doesn't know moves a workspace")

// setWorkspaceMoveReach marks a code with how far it is followed: by who gave
// it here, whatever it says of that itself.
func setWorkspaceMoveReach(ctx context.Context, app core.App, code *serverMoveCode, moverID string) error {
	known, err := companyKnows(ctx, app, moverID)
	code.PublicOnly = !known
	return err
}

// workspaceMoveClient calls the server a code names.
func workspaceMoveClient(code serverMoveCode) *http.Client {
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if code.PublicOnly {
		client.Transport = workspaceMovePublicTransport()
	}
	return client
}

var workspaceMovePublicTransport = sync.OnceValue(newWorkspaceMovePublicTransport)

func newWorkspaceMovePublicTransport() http.RoundTripper {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = outboundPublicProxy
	dialer := &net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		return outboundPublicDialContext(ctx, network, address, "", net.DefaultResolver.LookupNetIP, dialer.DialContext)
	}
	return transport
}
