package delivery

import (
	"context"
	"errors"
)

// The official Leafen phone apps get their pushes through Leafen's push
// relay: an app has the relay make its phone a push address — sealed there
// with the phone's push token and the server's VAPID key, and kept nowhere —
// and subscribes with it on its server as a browser does. The server pushes
// to it as to any browser, encrypted to the phone's keys; the relay checks
// the server's key and hands what it can't read to the phone's own push
// service. A server's administrator may turn the relay off
// (Config.PushRelayOff): its subscriptions are then neither taken nor pushed
// to, and those kept wait, unsent and not forgotten, until it is back on.

// PushRelayHost is the official phone apps' push relay.
const PushRelayHost = "push.leafen.org"

// ErrPushRelayOff refuses a subscription to the official apps' push relay
// while the server's administrator has it off.
var ErrPushRelayOff = errors.New("the official apps' push relay is turned off on this server")

// PushRelayEndpoint says whether an endpoint is on the official apps' push
// relay.
func PushRelayEndpoint(raw string) bool {
	return pushServiceOf(raw) == PushRelayHost
}

// relayRefuses is ErrPushRelayOff for a subscription to the relay while it is
// off, the error that kept the switch from being read, or nil.
func (server *Server) relayRefuses(ctx context.Context, endpoint string) error {
	if !PushRelayEndpoint(endpoint) || server.config.PushRelayOff == nil {
		return nil
	}
	off, err := server.config.PushRelayOff(ctx)
	if err != nil {
		return err
	}
	if off {
		return ErrPushRelayOff
	}
	return nil
}

// relayHold is the switch as the sending of one item reads it: once, at the
// first subscription to the relay it meets.
type relayHold struct {
	server    *Server
	read, off bool
}

// holds says whether a subscription waits, unsent and kept, as the relay it
// is on is off.
func (hold *relayHold) holds(ctx context.Context, endpoint string) (bool, error) {
	if !PushRelayEndpoint(endpoint) || hold.server.config.PushRelayOff == nil {
		return false, nil
	}
	if !hold.read {
		off, err := hold.server.config.PushRelayOff(ctx)
		if err != nil {
			return false, err
		}
		hold.read, hold.off = true, off
	}
	return hold.off, nil
}
