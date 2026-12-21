package account

// AppAdministratorNotice is a notice about an app for the server's
// administrators (Checks.TellAdministrators), worded as Leafen words its own
// about apps.
type AppAdministratorNotice struct {
	// Kind is what happened: AppStopped, AppRevoked or AppCallsLost.
	Kind string
	// Key names this happening: a notice is put once for it.
	Key string
	// Names are the app's name by language.
	Names map[string]string
	// Target is where pressing it goes, a path of the server's.
	Target string
	// Count is how many it is about, for AppCallsLost.
	Count int
}

const (
	// AppStopped is an app stopped for being refused too often.
	AppStopped = "stopped"
	// AppRevoked is an app whose signing key was revoked.
	AppRevoked = "revoked"
	// AppCallsLost is webhook calls an app had taken and never ran, let go
	// as it stayed stopped for a week.
	AppCallsLost = "calls-lost"
)
