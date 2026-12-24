package approoms

// holdLoopLocked takes a loop's place for a room of a loop's app as its
// first person comes in, under the lock their coming was let in under
// (refusalLocked counted a free one): rooms whose first sockets come at
// the same moment never take more places than the server has, as they
// would if each took its place only once its loop started (Began).
func (hub *Hub) holdLoopLocked(name string) {
	if _, held := hub.loops[name]; !held {
		hub.loops[name] = make(chan Message, LoopQueue)
	}
}

// OpenLoop gives a room's loop its queue of the messages sent to the
// server: the place its first person took as they came in, or a free one;
// false when it has none and the server runs as many loops as it may. One
// loop runs for a room at a time: whoever starts it sees to that.
func (hub *Hub) OpenLoop(name string) (chan Message, bool) {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	if queue, held := hub.loops[name]; held {
		return queue, true
	}
	if len(hub.loops) >= hub.loopsMost {
		return nil, false
	}
	queue := make(chan Message, LoopQueue)
	hub.loops[name] = queue
	return queue, true
}

// SetLoops sets how many loops the server runs at once, as many as the
// engine for loops has children: the loops open keep going.
func (hub *Hub) SetLoops(most int) {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	hub.loopsMost = max(most, 1)
}

// CloseLoop lets a room's loop place go, for a room no loop runs for:
// messages go to Heard again.
func (hub *Hub) CloseLoop(name string) {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	delete(hub.loops, name)
	hub.forgetLocked(name)
}

// LoopEnded lets the place of a room's loop that ended go — unless someone
// came into the room meanwhile, counting on it as they were let in: the
// room keeps it for the loop their coming starts (Began).
func (hub *Hub) LoopEnded(name string) {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	if hub.peers[name] == 0 {
		delete(hub.loops, name)
		hub.forgetLocked(name)
	}
}
