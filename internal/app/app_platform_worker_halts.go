//go:build !leafen_noapps

package app

// The calls of an app's workers ended before they are done: all of them by an
// emergency stop, or those for an organization as the app is turned off there
// (app_platform_turned_off.go).

// halt ends the call it runs at once, and what that waits for. pool.mu is held.
func (conn *appWorkerConn) halt(as error) {
	conn.halted = as
	if conn.end != nil {
		conn.end()
	}
	go conn.stop()
}

// appWorkerHalts is how often a call's app was halted: everywhere, and where
// the call is for.
type appWorkerHalts struct{ app, there int }

// since is what halted the call since the halts it came at, or nil.
func (halts appWorkerHalts) since(came appWorkerHalts) error {
	switch {
	case halts.app != came.app:
		return errAppWorkerHalted
	case halts.there != came.there:
		return errAppTurnedOff
	}
	return nil
}

// haltsOf are the halts of a call's app till now. pool.mu is held.
func (pool *appWorkerPool) haltsOf(call appWorkerCall) appWorkerHalts {
	return appWorkerHalts{app: pool.halts[call.InstallID], there: pool.halts[call.InstallID+"\x00"+call.Tenancy]}
}

// haltIn ends at once the calls an app runs in an organization it is turned
// off in, and those waiting to; its workers for others go on.
func (pool *appWorkerPool) haltIn(installID, tenancyKey string) {
	pool.mu.Lock()
	defer pool.mu.Unlock()
	pool.halts[installID+"\x00"+tenancyKey]++
	for conn := range pool.busy[installID] {
		if conn.tenancy == tenancyKey {
			conn.halt(errAppTurnedOff)
		}
	}
}

// halt ends at once every worker of an app the emergency stop reached: the
// calls it is running fail as ended by it, so do the calls waiting for one,
// and its idle workers go.
func (pool *appWorkerPool) halt(installID string) {
	pool.mu.Lock()
	defer pool.mu.Unlock()
	pool.halts[installID]++
	for conn := range pool.busy[installID] {
		conn.halt(errAppWorkerHalted)
	}
	for _, conn := range pool.idle[installID] {
		go conn.stop()
	}
	delete(pool.idle, installID)
}
