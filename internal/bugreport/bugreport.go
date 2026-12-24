// Package bugreport is the report of a problem in Leafen itself that an
// agent drafts with its person, on whichever of the server's MCP endpoints it
// is connected to: Leafen's own, or a service's that answers as its original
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
	ToolTitle       = "Draft a bug report about Leafen"
	ToolDescription = "Draft a report of a problem in Leafen itself — a Leafen tool failing or doing other than its description says, or something in Leafen " +
		"the person finds hard to use — for Leafen's public issue tracker. Never for the content of the person's own data, and never a security " +
		"weakness: those go privately (SECURITY.md). Offer it once per problem, after the task the person asked for, and write it with them. " +
		"Made-up data only: never the person's pages, names, addresses, tokens or codes. Returns the finished report in the form's six fields with " +
		"the server's version and system filled in, a link to GitHub's form with it filled in, and existing issues with the same words. It posts " +
		"nothing: show the person the finished report, and only on their yes post it (with your GitHub login) or give them the link."
)

// OfferRule is the line of an endpoint's instructions offering it, where
// "them" is the person the agent works for.
const OfferRule = "If Leafen itself fails or irks them, offer one report after the task (" + ToolName + ")."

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
	// The form with the draft filled in; answers that didn't fit are named.
	NewIssueURL string   `json:"newIssueUrl"`
	NotInLink   []string `json:"notInLink,omitempty"`
	// Issues with the same words, open ones first, and the search itself.
	Similar       []Issue `json:"similar"`
	SimilarSearch string  `json:"similarSearch"`
	SimilarNote   string  `json:"similarNote,omitempty"`
	Repository    string  `json:"repository"`
	Security      string  `json:"security"`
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
