package app

import (
	"regexp"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Where the person sees Leafen while a first-run command or an agent's
// answer names a screen for them, decided here alone for all of them (the
// Mac app's person was once sent to Leafen's import screen in their browser,
// which wasn't signed
// in, while the app's window was; `leafen setup status` said the window and
// the MCP tool a browser address):
//
//   - personWindowApp: the desktop app's own server (LocalOwner), for the
//     person who set it up — the one its window is signed in as. The app
//     opens a screen in a tab of its window, logged in (appShowsScreen); a
//     browser at the app's plain address may not be logged in, so that
//     address goes only beside it, for a browser.
//   - personWindowServer: a server installed on its own (Docker, `leafen
//     serve`), for the person who set it up: their browser at the server's
//     address, signing in first if it asks; a Leafen window of theirs open
//     there opens the screen by itself.
//   - personWindowBrowser: anyone else — a member of the server, or a
//     server not set up yet — in a browser at the server's address.
//
// The setup state's facts carry the setup person's (setupFacts.Window), so
// `leafen setup` says what the MCP tools say.

type personWindowKind string

const (
	personWindowApp     personWindowKind = "app"
	personWindowServer  personWindowKind = "server"
	personWindowBrowser personWindowKind = "browser"
)

// appShowsScreen is where the desktop app opens what it is handed — a screen
// the server asks its window for, a leafen: link —, as an agent is told it:
// the person looks there for it, not in their browser.
const appShowsScreen = "in a tab of its window"

// personWindowFor is the person's, where setupPerson set the server up.
func personWindowFor(app core.App, person, setupPerson string) personWindowKind {
	switch {
	case person == "" || person != setupPerson:
		return personWindowBrowser
	case localOwnerOf(app) != nil:
		return personWindowApp
	}
	return personWindowServer
}

// personWindowOf is the person's, as the server's setup state has it.
func personWindowOf(app core.App, person string) personWindowKind {
	return personWindowFor(app, person, setupOwner(app, setupKeeperOf(app).read()))
}

// setupOpenPaths are the screens a command or an agent asks the setup
// person's window to open (setupOpenScreens), at their address.
var setupOpenPaths = map[string]string{"notion": notionImportScreenPath}

// An agent waiting for what the person puts in a screen asks for it once in
// this long: its next waits don't bring the window up again over the page
// the person is on.
const setupOpenAgainAfter = 10 * time.Minute

// askWindowOpen notes that the setup person's window opens what: a window of
// theirs open on the server follows it (setup_routes.go), and the app opens
// it in a tab of its window (showInAppWindow). The first run's agents step, its
// agent connected, is done with then: the window stayed on its "connected:
// Claude Code — continue" while `leafen setup notion` said the import opened
// (2026-11-19).
func askWindowOpen(app core.App, state *setupState, what string, at int64) {
	state.Open = &setupOpen{What: what, At: at}
	if slices.Contains(state.stepsLeft(), "agents") && len(setupAgentNames(app, setupOwner(app, *state))) > 0 {
		state.Completed = appendOnce(state.Completed, "agents")
		state.Skipped = slices.DeleteFunc(state.Skipped, func(kept string) bool { return kept == "agents" })
	}
}

// showInAppWindow has the desktop app open what for its person, where the
// shell lets the server do so (LocalOwner.ShowsScreens): in a tab of its
// window, logged in, brought forward.
func showInAppWindow(app core.App, what string) {
	if owner := localOwnerOf(app); owner != nil && setupOpenPaths[what] != "" {
		if show := owner.screens.Load(); show != nil {
			(*show)(pagesAddress(setupOpenPaths[what]))
		}
	}
}

// openForAgent is an agent's ask, waiting for what the person puts in the
// screen what, that the person's window open it — once in
// setupOpenAgainAfter. Only the setup person's window follows; anyone
// else's browser opens the address the agent gives them.
func openForAgent(app core.App, person, what string) personWindowKind {
	kind := personWindowOf(app, person)
	if kind == personWindowBrowser {
		return kind
	}
	asked := false
	setupKeeperOf(app).change(app, func(state *setupState) {
		now := time.Now().UnixMilli()
		if state.Open != nil && state.Open.What == what && time.Duration(now-state.Open.At)*time.Millisecond < setupOpenAgainAfter {
			return
		}
		askWindowOpen(app, state, what, now)
		asked = true
	})
	if asked && kind == personWindowApp {
		showInAppWindow(app, what)
	}
	return kind
}

// ShowsScreens lets the app's shell open a screen of the server's for its
// person, as a link handed to the app opens: path is the screen's on this
// server.
func (owner *LocalOwner) ShowsScreens(show func(path string)) {
	owner.screens.Store(&show)
}

// setupAgentNames are the agents connected as the person, by name.
func setupAgentNames(app core.App, person string) []string {
	names := []string{}
	// dropped read: a command's status only; unread, it names none.
	_ = queryColumn(app.DB().NewQuery(`
		SELECT DISTINCT [[client_name]] FROM {{leafen_mcp_connections}}
		WHERE [[owner_id]] = {:owner} AND [[revoked_at]] = 0 AND [[app_install_id]] = ''
		ORDER BY [[client_name]] LIMIT 32
	`).Bind(dbx.Params{"owner": person}), &names)
	return names
}

// A screen's address in a person's words, given in brackets after the
// screen's name ({{url}}), as every language has it.
var personWordsAddress = regexp.MustCompile(`\s?[(（]\{\{url\}\}[)）]|\{\{url\}\}`)

// withScreenAddress puts the screen's address in the person's words, or,
// where the screen has none to give (address ""), leaves it out with its
// brackets.
func withScreenAddress(words, address string) string {
	if address == "" {
		return personWordsAddress.ReplaceAllString(words, "")
	}
	return strings.ReplaceAll(words, "{{url}}", address)
}

// personScreenWay is how an agent takes the person to one of Leafen's
// screens, named as their screens name it, at path on this server: through
// the app, which opens it signed in, by a leafen: link (person_links.go),
// never a browser at its plain address, which may not be; else at its address
// in their browser — in a tab of the agent's own where it has a browser tool
// there, doing the screen's steps itself, else opened for them
// (agent_outside_steps.go).
func personScreenWay(app core.App, authority mcpAuthority, path, name string) string {
	link := personLinkAt(app, authority, path)
	if strings.HasPrefix(link, "leafen:") {
		return "open " + name + " for them through the Leafen app on their device — " + link +
			" opens it there logged in, on a computer " + appShowsScreen + " (run open with it on their computer, or give them the link; a browser at its plain address may not be logged in to Leafen)"
	}
	return "open " + name + " for them (" + link + ") " + agentInTheirBrowser
}
