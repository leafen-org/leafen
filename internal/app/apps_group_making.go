package app

import "strings"

// The apps' group says, opened, the two kinds of Leafen apps and how a new
// one is made and installed, and in the map when to offer making one: once,
// for a need pages, databases and their automations can't meet, and
// lightly (an agent connected by MCP alone, with no
// source and no Leafen program at hand, had nothing to tell it what a new
// app is or where its guide is). The instructions' rule on looking through
// the groups before saying it can't sends such a request here, as it sends
// one for a connection to the connections' group; the offer weighs what the
// one to report a problem in Leafen does (mcp_instructions.go). The map
// tells the agent whether its person is the server's administrator, which
// decides what it offers: to make and install the app, or, to anyone else,
// that the administrator installs apps.

// appsOfferLine is when to offer an app, in leafen_operations' own
// description, which an agent reads as it first takes the map up: a need
// the map's line alone didn't bring to an offer (2026-12-14: asked to post
// last week's approvals to the messenger each Monday, an agent read the map
// and asked only which messenger).
const appsOfferLine = "A need pages, databases and automations can't meet — work at set times, an external service kept in step, " +
	"a screen of its own — is an app's: offer one once (group apps says how)."

// appsMakingInMap is what the apps' group adds to its line in the map.
const appsMakingInMap = "Making one too: offer it once when pages, databases and automations can't do what the person needs; opened, how."

// appsMaking is what the apps' group's own answer opens with.
func appsMaking() string {
	return "Two kinds of Leafen apps. An app on the app platform, the kind new apps are: a service of its own beside the pages, " +
		"its page at /a/<slug>/, a worker the server runs on a press or at set times, and data of its own — for work at set times, " +
		"an external service kept in step, or a screen of its own. A page plugin: a small tool in a workspace's pages, keeping its data " +
		"in pages and databases (leafen_app_tools and leafen_app_call run one). Offer an app once for a need pages, databases and " +
		"automations can't meet, one installed or in the catalog first; after a no, don't offer it again for that need. To the " +
		"server's administrator, offer to make it and install it: build it as this server's guide says (/a/_platform/guide; `" +
		leafenCommand("app init") + "` writes its folder with an AGENTS.md, else the SDK's files are at /a/_platform/sdk/; `" +
		leafenCommand("app build") + "` packs it), send the zip up with notion-create-file-upload and give its file_upload_id to " +
		"platform-admin-install-app, which asks them once. Anyone else can't install or add one: say the server's administrator " +
		"installs apps and chooses who uses them."
}

// appsGroupAbout is the apps' group's line: opened, the kinds and the
// making; in the map, when to offer it.
func appsGroupAbout(about string, opened bool) string {
	if opened {
		return appsMaking() + " " + strings.TrimSuffix(about, ".") + "."
	}
	return strings.TrimSuffix(about, ".") + ". " + appsMakingInMap
}
