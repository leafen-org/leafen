package realtime

// An open connection's person is asked about every so often (CheckEvery):
// may they act, does the sign-in it was opened with still hold. Once one of
// a person's sign-ins ended — logged out, or every one as their account was
// blocked — the server says so, and each of their connections asks at once:
// the messenger's live line, a canvas's and a huddle's alike (Asked).

// Asked is woken when a person's connections are to ask again whether they
// may stay (MayStay), until leave is called.
func (hub *Hub) Asked(accountID string) (asked <-chan struct{}, leave func()) {
	wake := make(chan struct{}, 1)
	hub.mu.Lock()
	defer hub.mu.Unlock()
	if hub.asked == nil {
		hub.asked = map[string]map[chan struct{}]struct{}{}
	}
	if hub.asked[accountID] == nil {
		hub.asked[accountID] = map[chan struct{}]struct{}{}
	}
	hub.asked[accountID][wake] = struct{}{}
	return wake, func() {
		hub.mu.Lock()
		defer hub.mu.Unlock()
		delete(hub.asked[accountID], wake)
		if len(hub.asked[accountID]) == 0 {
			delete(hub.asked, accountID)
		}
	}
}

// Ask wakes every connection of the people named to ask again. It doesn't
// wait: one woken already, and not asked yet, asks once.
func (hub *Hub) Ask(accountIDs []string) {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	for _, accountID := range accountIDs {
		for wake := range hub.asked[accountID] {
			select {
			case wake <- struct{}{}:
			default:
			}
		}
	}
}
