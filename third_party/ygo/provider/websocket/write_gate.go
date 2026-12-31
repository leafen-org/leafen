package websocket

import "time"

// gateReopenCheck is how often a peer whose write the gate dropped asks the
// gate again (Leafen fork).
const gateReopenCheck = time.Second

// closeWhenGateOpens closes a peer whose write the gate dropped once the gate
// lets its writes through again (Leafen fork), or ends with the peer.
func (p *peer) closeWhenGateOpens() {
	tick := time.NewTicker(gateReopenCheck)
	defer tick.Stop()
	for {
		select {
		case <-p.done:
			return
		case <-tick.C:
			if (p.writeStopped == nil || !p.writeStopped()) && (p.writeGate == nil || p.writeGate()) {
				p.enqueueCloseOutside(wsCodeResetConnection, wsReasonResetConnection)
				return
			}
		}
	}
}

// enqueueCloseOutside is enqueueClose for a goroutine other than the peer's
// read loop (Leafen fork): the directive is queued with wmu held, so it can't
// meet handleDisconnect closing the queue.
func (p *peer) enqueueCloseOutside(code int, reason string) {
	p.inputClosed.Store(true)
	p.wmu.Lock()
	if p.closed {
		p.wmu.Unlock()
		return
	}
	p.closeCode, p.closeReason = code, reason
	queued := true
	select {
	case p.writeCh <- nil:
	default:
		queued = false
	}
	p.wmu.Unlock()
	if !queued {
		p.sendCloseFrame()
	}
}
