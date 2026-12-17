package realtime

// watchMost is the most files one connection watches.
const watchMost = 20

// watch makes a connection watch the files it named — those open on its
// screen, whose every change it wants to hear — instead of those it did
// before. Naming one proves nothing: who may hear of a file is asked each
// time there is something to say (Watchers, SendWatching).
func (hub *Hub) watch(conn *connection, files []string) {
	if len(files) > watchMost {
		files = files[:watchMost]
	}
	watches := make(map[string]struct{}, len(files))
	for _, file := range files {
		watches[file] = struct{}{}
	}
	hub.mu.Lock()
	conn.watches = watches
	hub.mu.Unlock()
}

// Watchers are the accounts of those with a file open, by its ID.
func (hub *Hub) Watchers(file string) []string {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	accounts := []string{}
	for account, all := range hub.connections {
		for conn := range all {
			if _, watches := conn.watches[file]; watches {
				accounts = append(accounts, account)
				break
			}
		}
	}
	return accounts
}

// SendWatching queues an event for the connections of some accounts that
// watch a file. One that can't keep up is closed, as Send's is: it reads the
// file again as it comes back.
func (hub *Hub) SendWatching(file string, accounts []string, event Event) {
	own := hub.shown(accounts, event)
	hub.mu.Lock()
	defer hub.mu.Unlock()
	var to []*connection
	for _, account := range accounts {
		if theirs, ok := own[account]; ok {
			hub.sendOwn(account, theirs, file)
			continue
		}
		for conn := range hub.connections[account] {
			if _, watches := conn.watches[file]; watches {
				to = append(to, conn)
			}
		}
	}
	sendTo(to, event)
}
