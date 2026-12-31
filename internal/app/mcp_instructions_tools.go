package app

import (
	"context"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/bugreport"
)

// The instructions name only tools the connection has. One held to chosen
// pages has some fourteen, and a token's page may turn any off: told to look
// through leafen_operations before saying it can't, to report a problem with
// leafen_bug_report and to suggest leafen_services, an agent held to one
// table called tools its list didn't have and was refused each
// (2026-12-30).

// mcpInstructionsTools are the tools the instructions may name: a
// connection's, or, for the instructions as they are measured and before a
// connection is known, every one.
type mcpInstructionsTools struct{ of *mcpAuthority }

func (tools mcpInstructionsTools) have(names ...string) bool {
	for _, name := range names {
		if tools.of != nil && !mcpToolOffered(*tools.of, name, false) {
			return false
		}
	}
	return true
}

func (tools mcpInstructionsTools) keptToPages() bool {
	return tools.of != nil && tools.of.PagesNarrowed
}

// mcpKeptToPagesTools is the rule saying which tools do what, to a
// connection held to chosen pages: its leafen_* tools read and write those
// pages as its notion-* ones do.
const mcpKeptToPagesTools = "- Leafen's tools call no Notion. This connection reads and writes only the pages chosen for it and what is " +
	"under them, with the tools you have; anything else in Leafen takes a wider connection, which the person makes."

// steps are the rules for a step an agent would leave to its person: a
// secret by its own command, which goes through the API, and what else the
// connection can run.
func (tools mcpInstructionsTools) steps() string {
	said := ""
	if tools.have("leafen_call") {
		said += " Secrets: prefer `" + leafenTypedProgram() + " mcp secret`."
	}
	if tools.have("leafen_operations") {
		said += " Before saying you can't or handing a step over (connecting a folder or tool too), see leafen_operations' groups; " +
			"do what this connection can."
	}
	return said
}

func (tools mcpInstructionsTools) report() string {
	if !tools.have(bugreport.ToolName) {
		return ""
	}
	return "- " + bugreport.OfferRule + "\n"
}

// mcpInstructionsOf are the endpoint's rules for a connection, with the
// screens they name in its person's words.
func mcpInstructionsOf(ctx context.Context, app core.App, authority mcpAuthority) string {
	return mcpNativeInstructionsHaving(mcpScreenLanguage(app, authority.owner()), serviceToolWords(ctx, app, authority), mcpInstructionsTools{&authority})
}
