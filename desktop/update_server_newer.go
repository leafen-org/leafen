//go:build (darwin && !ios) || windows || (linux && !android)

package main

import "leafen.org/leafen/internal/app"

// The window draws the pages with the screens this app carries (the
// packaged client), while the server it is signed in to may run a newer
// Leafen, whose addresses and answers those screens don't know yet. The
// window reads the server's release (GET /server-release) and asks here
// whether it comes after this app's: while it does, the window's band says
// so, with a button that updates the app in place — it fetches the newest
// version the update list names and then offers the restart (updateNow),
// or opens a store's page for a store's app (UpdateNow). The app's own
// server is always this app's release, and an older server says nothing.

// NewerThanApp says whether a server's release comes after this app's.
func (updater *Updater) NewerThanApp(release string) bool {
	return app.NewerReleaseVersion(release, app.ReleaseVersion())
}
