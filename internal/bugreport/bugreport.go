// Package bugreport is the report of a problem in Leafen itself, or in an app
// installed on it, that an agent drafts with its person, on whichever of the
// server's MCP endpoints it is connected to: Leafen's own, or a service's that answers as its original
// does (the messenger's Slack-compatible one, /messenger/mcp). One tool,
// under one name and in the same words everywhere, offered by the same line
// of the endpoint's instructions, taking the same input and answering the
// same draft — an agent connected for the messenger's tools alone had no way to
// offer one (2026-12-16). The server drafts it (internal/app's
// leafen_bug_report, handed to a service as account.Checks.BugReport).
//
// The package keeps to the standard library, so a service built on it
// carries nothing of the documents' code.
package bugreport

// ToolName, ToolTitle and ToolDescription are the tool as every endpoint
// lists it.
const (
	ToolName        = "leafen_bug_report"
	ToolTitle       = "Draft a bug report about Leafen or an app on it"
	ToolDescription = "Draft a report of a problem in Leafen itself — a Leafen tool failing or doing other than its description says, or something the person " +
		"finds hard to use — or in an app installed on it (app). The answer names the repository it goes to, or none: never look for one. " +
		"Never for the content of the person's own data, and never a security weakness: those go privately (SECURITY.md). Offer it once per " +
		"problem, after the task the person asked for, and write it with them. Made-up data only: never the person's pages, names, addresses, tokens " +
		"or codes. Returns the report with version and system filled in, a GitHub link with it filled in, and issues with the same words. " +
		"It posts nothing: show the person the finished report, and only on their yes post it (with your GitHub login) or give them the link."
)

// OfferRule is the line of an endpoint's instructions offering it, where
// "them" is the person the agent works for.
const OfferRule = "If Leafen/its apps fail or irk them, offer one report after the task (" + ToolName + ")."

// Input is what the agent writes of the problem.
type Input struct {
	Title   string `json:"title,omitempty" jsonschema:"One line naming the symptom, as someone searching the issues for it would put it."`
	Data    string `json:"data,omitempty" jsonschema:"Synthetic data: made-up content that shows the problem, or the steps that make it in a new workspace. When only real data shows it, its counts, kinds and structure, never its content."`
	Steps   string `json:"steps,omitempty" jsonschema:"Numbered steps from a known state (a new workspace, or the data above just imported), one action each."`
	Result  string `json:"result,omitempty" jsonschema:"What was expected and what happened instead: the exact message, the error's reference (LF-…) when one shows, and whether it happens every time."`
	Fix     string `json:"fix,omitempty" jsonschema:"The fix you think of, in words: where it goes wrong and what should happen instead. No code, patches or diffs."`
	Details string `json:"details,omitempty" jsonschema:"Optional: the error's reference, logs or what the screen showed, with personal data and secrets taken out."`
	Client  string `json:"client,omitempty" jsonschema:"Where the person saw it when not through you: the browser or the phone app, with its version."`
	Service string `json:"service,omitempty" jsonschema:"The part of Leafen it is in: Pages for the notion-* and leafen_* tools' pages and databases, else the service whose tools failed (drive-… Drive, messenger-… Messenger), Office for a file in its editor, or the desktop or phone app. Left out or not one of the form's parts, the draft lists them in parts."`
	App     string `json:"app,omitempty" jsonschema:"The installed app or page plugin it is in, by what the person calls it or its name in its address, whether or not a list of apps shows it. Left out for Leafen's own parts, and where Leafen is plainly the cause, as when several apps show it."`
}

// InstalledApp is an app installed on the server, or a page plugin, as a
// report of a problem in it is made: what a service that installs apps tells
// the server of each (app.Service.AppsReported).
type InstalledApp struct {
	// ID is its manifest's id, Slug its name in an address, Names what it is
	// called in each language, Name in English or its first.
	ID, Slug, Name string
	Names          []string
	Version        string
	// Maker is who its manifest says made it, MakerURL their https address.
	Maker, MakerURL string
	// Repository is its source's on GitHub, owner/name, as the catalog or
	// the release it was installed from has it; "" where that isn't known.
	Repository string
	// Reviewed is one from Leafen's own list, which takes a version back when
	// a weakness is found in it: that is told to Leafen.
	Reviewed bool
}

// ReportedApp is the installed app a draft is of.
type ReportedApp struct {
	// App is what the tool's app names it by; for one not found, as asked.
	App string `json:"app"`
	// Name, Version, Maker and MakerURL are its maker's own words.
	Name     string `json:"name,omitempty"`
	Version  string `json:"version,omitempty"`
	Maker    string `json:"maker,omitempty"`
	MakerURL string `json:"makerUrl,omitempty"`
}

// Draft is the report as the repository's form would take it, and what the
// agent does with it next.
type Draft struct {
	Title   string `json:"title"`
	Version string `json:"version"`
	System  string `json:"system"`
	// Service is the part of Leafen it is in, as the form names it; Parts,
	// where it is "", the form's parts to choose from.
	Service string   `json:"service,omitempty"`
	Parts   []string `json:"parts,omitempty"`
	// The issue's body as the form makes it, its headings kept, for posting.
	Body string `json:"body"`
	// The form's required fields still empty.
	Missing []string `json:"missing,omitempty"`
	// What looks like the person's own data, to replace with made-up data.
	Personal []string `json:"personal,omitempty"`
	// GitHub's new issue with the draft filled in; answers that didn't fit are
	// named. "" for a report that goes nowhere public.
	NewIssueURL string   `json:"newIssueUrl,omitempty"`
	NotInLink   []string `json:"notInLink,omitempty"`
	// Issues with the same words, open ones first, and the search itself: none
	// where the words name an installed app whose repository isn't known.
	Similar       []Issue `json:"similar"`
	SimilarSearch string  `json:"similarSearch,omitempty"`
	SimilarNote   string  `json:"similarNote,omitempty"`
	// Repository is where the report goes, owner/name on GitHub: Leafen's, or
	// the installed app's it is of. "" for an app whose repository isn't
	// known: the report goes nowhere public, but to the administrator.
	Repository string `json:"repository,omitempty"`
	// Security is where a weakness goes instead, privately; "" where that is
	// the administrator too.
	Security string `json:"security,omitempty" jsonschema:"Where a security weakness goes instead, privately, never as an issue."`
	// App is the installed app the report is of; none for one of Leafen's own.
	App *ReportedApp `json:"app,omitempty"`
	// Apps are the installed apps it may be of, where which isn't said.
	Apps []ReportedApp `json:"apps,omitempty"`
	// Where a server holding Leafen's commercial license sends it privately.
	Licensed *Licensed `json:"licensed,omitempty"`
	Next     string    `json:"next"`
}

// Issue is an issue of the repository's with the same words.
type Issue struct {
	Number   int    `json:"number"`
	Title    string `json:"title"`
	URL      string `json:"url"`
	State    string `json:"state"`
	Comments int    `json:"comments"`
}

// Licensed is the private way a report goes from a server whose commercial
// license holds today: by mail, with the license's number.
type Licensed struct {
	Number   string `json:"number"`
	Licensee string `json:"licensee"`
	// The address the license names for private reports, and a subject
	// that carries the number.
	Mail    string `json:"mail"`
	Subject string `json:"subject"`
	Note    string `json:"note"`
}
