package platform

import "leafen.org/leafen/internal/account"

// What set a run going, as its worker is told it (by): who or what started
// it, never who wrote what it reads — a guest's words kept in the app's data
// are a guest's words whoever's run reads them later.
const (
	byPerson      = "person"      // a person, at the app's screen
	byAgent       = "agent"       // a person's agent, or a program with their key
	byGuest       = "guest"       // someone with no account
	bySchedule    = "schedule"    // a set time
	byJob         = "job"         // something set to be done later
	byHook        = "hook"        // an outside service's webhook
	byEvent       = "event"       // a change in the app's tables, or in a database it follows
	byEndpoint    = "endpoint"    // a program at one of its endpoints
	byCaller      = "caller"      // another app
	byRoom        = "room"        // a message in a room, or a room's loop
	byLongRunning = "longRunning" // the platform, which keeps the action running
	bySharing     = "sharing"     // someone who shares what they set up, or brings in what they were given
)

// byWhom is what a request for an action by its person was set going by.
func byWhom(identity account.Identity) string {
	if identity.SessionID == "" {
		return byAgent
	}
	return byPerson
}

// byProgram says an agent of the run's person, or a program with a key or an
// app password of theirs, set it going, and not the person at a screen: itself,
// or by what it set to be done later, however many times over.
func (run performance) byProgram() bool {
	if run.later != nil {
		return run.later.First == byAgent
	}
	return run.made != nil && run.person.SessionID == ""
}

// toldGuest is the guest a run is told set it going: their visit's ID, as from
// and senders have it, and the app's link they came by, nil for one by the
// app's address or a room's invite link.
type toldGuest struct {
	ID   string         `json:"id"`
	Link *toldGuestLink `json:"link,omitempty"`
}

// toldGuestLink is that link: Open is where the app made it open, which
// neither the guest nor a screen can change.
type toldGuestLink struct {
	ID   string `json:"id"`
	Open string `json:"open"`
}
