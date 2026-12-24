package platform

// What the platform lets go of in an app's file — what was done later, with
// the input it was given, the links that ended, a room's document — is gone
// from it, as from the platform's own (log_emptied.go). What the app itself
// deletes there is not wiped: it takes as long as it did, where wiping has a
// large table dropped, or many pictures deleted, take some fifteen to eighty
// times as long.
//
// So the connection wipes (SQLite's secure_delete) from when the file has the
// platform's tables, but for the app's own SQL. That is told apart in two
// places and by no caller: runsOwn, which all of the app's SQL runs by, held to
// its rules (authorize), ends the wiping; and it is on again for the
// platform's next statement among the app's (platformRows), or as the turn at
// the file ends (give). An app whose file has none of the platform's tables is
// never asked.

// runsOwn has the SQL that compiles and runs next be the app's own, until done
// is called. The caller holds the turn and is within the connection's Raw.
func (data *appData) runsOwn() (done func()) {
	data.wipe(false)
	data.own = true
	return func() { data.own = false }
}

// wipe has what is let go of next wiped, or not. The caller holds the turn and
// is within the connection's Raw.
func (data *appData) wipe(on bool) {
	if data.wiping == on || on && !data.keepsLater.Load() {
		return
	}
	turn := "PRAGMA secure_delete = OFF"
	if on {
		turn = "PRAGMA secure_delete = ON"
	}
	if data.plain(turn) == nil {
		data.wiping = on
	}
}

// give ends the caller's turn at the app's data: what writes there next is the
// platform, until the app's own SQL runs.
func (data *appData) give() {
	if !data.wiping && data.keepsLater.Load() {
		// A file closed meanwhile has no more to wipe.
		_ = data.conn.Raw(func(any) error {
			data.wipe(true)
			return nil
		})
	}
	<-data.turn
}

// letGo has the file's log emptied in a moment, as it still has what was let go of.
func (data *appData) letGo() {
	if data.emptyLog != nil {
		data.emptyLog()
	}
}
