package websocket

// enqueueLocked queues data and charges it to the peer's byte budget and its
// key's (write_share.go), closing a peer already over either on a
// non-handshake frame because such a peer drains only if it reads.
func (p *peer) enqueueLocked(data []byte, path string, handshake bool) (full bool) {
	n := int64(len(data))
	if !handshake && (p.overBudgetLocked() || !p.share.takeLocked(n)) {
		attrs := []any{"room", p.roomName, "path", path, "queuedBytes", p.queuedBytes, "budgetBytes", p.writeBudget,
			"frameBytes", len(data), "queueSize", cap(p.writeCh)}
		if p.share.budget != nil {
			attrs = append(attrs, "key", p.share.key, "keyQueuedBytes", p.share.budget.held.Load(), "keyBudgetBytes", p.share.budget.limit)
		}
		p.server.log().Warn("peer queued bytes over budget; closing peer", attrs...)
		p.closeQueueLocked()
		return false
	}
	select {
	case p.writeCh <- data:
		if p.accounted() {
			p.enqueued++
			if !handshake {
				p.queuedBytes += n
			}
		}
		return false
	default:
		if !handshake {
			p.share.giveBackLocked(n)
		}
		return true
	}
}

// accounted reports whether the peer counts its frames, which it does with a
// budget of its own or its key's.
func (p *peer) accounted() bool {
	return p.writeBudget > 0 || p.share.budget != nil
}

// overBudgetLocked reports whether the charged frames waiting for the peer
// reach its budget, so the frame that crosses it is still queued.
func (p *peer) overBudgetLocked() bool {
	return p.writeBudget > 0 && p.queuedBytes >= p.writeBudget
}

// creditLocked uncharges the next frame runWriter took off writeCh unless it
// is a handshake frame, relying on wmu to keep frames in enqueue order, and
// reports whether it was charged. Its key's budget keeps it charged as the
// frame being written until writtenLocked.
func (p *peer) creditLocked(n int) (charged bool) {
	seq := p.dequeued
	p.dequeued++
	if seq < p.handshakeFrom || seq >= p.handshakeTo {
		p.queuedBytes -= int64(n)
		if p.share.budget != nil {
			p.share.writing = int64(n)
		}
		return true
	}
	return false
}

// writeHandshake queues a peer's connect frames back to back and uncharged,
// because a peer cannot ask for them again.
func (p *peer) writeHandshake(frames ...[]byte) {
	for i, f := range frames {
		frames[i] = p.awarenessView.frame(p.roomName, f)
	}
	p.wmu.Lock()
	defer p.wmu.Unlock()
	p.handshakeFrom = p.enqueued
	for _, f := range frames {
		p.writeLocked(f, true)
	}
	p.handshakeTo = p.enqueued
}
