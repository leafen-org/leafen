package app

import (
	"net"

	"tailscale.com/tsnet"
)

// What runs beside a Tailscale run ends that run on a defect, rather than
// the server; the run starts again as after any failure (panic_guard.go).

// tailscaleBeside runs work beside a Tailscale run, a defect in it ending
// the run.
func (tunnel *serverTunnel) tailscaleBeside(what string, fail func(tunnelFailure), work func()) {
	if err := guardedError(tunnel.app, what, func() error { work(); return nil }); err != nil {
		fail(failedTunnel(tunnelFailurePublicAddress, err.Error()))
	}
}

// listenTailscaleBeside opens a Tailscale address beside its run, a defect
// in it given as its error.
func (tunnel *serverTunnel) listenTailscaleBeside(node *tsnet.Server) (listener net.Listener, err error) {
	err = guardedError(tunnel.app, "Tailscale address", func() (err error) {
		listener, err = listenTailscaleAddress(node)
		return err
	})
	return listener, err
}
