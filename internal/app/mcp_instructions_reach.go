package app

import (
	"fmt"
	"strings"
)

// The instructions say where this connection reaches (because
// an agent at work in a folder whose work is kept outside Leafen, its
// connection reaching one personal workspace, searched Leafen before every
// answer — the rule now sends it to Leafen when a question concerns what is
// kept there, and this line names where that is): its workspaces by name,
// whole where they fit after the rules and the other lists' short lines,
// else how many there are, which leafen_list_workspaces names — the short
// line, whose room the server checks as it starts (checkMCPInstructionsRoom).
// It is the person's reach or less: the rule naming whom the agent works as
// no longer says so itself. Where it reaches several, the line says how to
// choose among them, as a call needing one and naming none is refused with
// it (mcpWorkspaceNeeded): agents chose one they guessed, by a search for
// something like the request, for a Notion move and a memory alike, and
// said afterwards they should have asked (2026-12-09 and 12-10, isolated
// agents asked plainly in Korean).

// mcpWorkspaceChoiceWhere and mcpWorkspaceChoiceElse are how an agent
// chooses among a connection's workspaces: the one the request's pages are
// in, else it asks the person which; the refusal of a call naming none says
// the first in full (mcpWorkspaceNeeded).
const (
	mcpWorkspaceChoiceWhere = "work where the request's pages are"
	mcpWorkspaceChoiceElse  = "else ask which"
)

// mcpReachWholeUnits bounds the line naming the workspaces.
const mcpReachWholeUnits = 240

// mcpReachLines are the line naming the connection's workspaces and the
// short one counting them.
func mcpReachLines(authority mcpAuthority) (whole, short string) {
	named := func(workspaces []mcpGovernanceWorkspace) []string {
		names := make([]string, 0, len(workspaces))
		for _, workspace := range workspaces {
			names = append(names, fmt.Sprintf("%q", workspace.Name))
		}
		return names
	}
	own, plugins := authority.ownApprovedWorkspaces()
	names := named(own)
	short = mcpReachShortLine(len(names))
	if len(names) == 0 {
		return short, short
	}
	whole = "This connection's workspaces: " + strings.Join(names, ", ") + mcpReachChoice(len(names))
	// The page plugins' beside them, where there is room: none is chosen among
	// (connection_plugin_workspaces.go), and leafen_list_workspaces names them.
	if len(plugins) > 0 {
		if with := whole + " Page plugins' databases: " + strings.Join(named(plugins), ", ") + "."; utf16Length(with) <= mcpReachWholeUnits {
			return with, short
		}
	}
	if utf16Length(whole) > mcpReachWholeUnits {
		whole = short
	}
	return whole, short
}

// mcpReachShortLine counts the connection's workspaces.
func mcpReachShortLine(workspaces int) string {
	if workspaces == 0 {
		return "This connection's workspaces: none now, so no pages; the rest of Leafen works."
	}
	return fmt.Sprintf("This connection's workspaces: %d", workspaces) + mcpReachChoice(workspaces)
}

// mcpInNoWorkspace is why a call that needs a workspace can't be done for
// someone in none, and what makes it possible: asked for a workspace_id, or
// sent to a list that is empty, their agent had nothing to give or to tell
// them (2026-12-23).
const mcpInNoWorkspace = "your person is in no workspace now, so there are no pages for you to read or write. The messenger, the drive and their apps " +
	"work as they are. Left to do: they create or join a workspace on Leafen's pages; this connection reaches it from then on, with no new key"

// inNoWorkspace says whether the connection, which reaches all its person's
// workspaces, reaches none because they are in none — not because what they
// are in holds it out.
func (authority mcpAuthority) inNoWorkspace() bool {
	return authority.AllWorkspaces && len(authority.ScopedWorkspaces) == 0
}

// mcpReachChoice ends the line: with how to choose, where there are several.
func mcpReachChoice(workspaces int) string {
	if workspaces < 2 {
		return "."
	}
	return "; " + mcpWorkspaceChoiceWhere + ", " + mcpWorkspaceChoiceElse + "."
}

// mcpReachShortLongest is the short line at its longest.
func mcpReachShortLongest() string {
	return mcpReachShortLine(mcpInstructionsLongestAppCount)
}
