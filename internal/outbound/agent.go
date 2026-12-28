package outbound

// agentName is the name every call goes by where it arrives, whatever the app
// writes in its headers.
const agentName = "Leafen-App-Relay"

// Agent is the name of an app's calls where the app may be named to those it
// calls: by its slug, and the page that says what it is and takes questions
// about it. The server it runs on is no part of it: whose it is, and what they
// watch, is theirs to tell.
func Agent(slug, about string) string {
	return agentName + " (" + slug + "; +" + about + ")"
}
