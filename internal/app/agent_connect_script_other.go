package app

import (
	"strings"

	"leafen.org/leafen/internal/countwords"
)

// otherAgentConnectSteps are the steps another agent that runs commands
// connects itself by (agent_connect_script.go): the same check, trade and
// lines as Claude Code's and Codex's scripts, carried out by the agent in
// its own settings.
func otherAgentConnectSteps(facts agentConnectScriptFacts) string {
	check := apiRoot + mcpOwnConnectionPath
	if facts.Reach.Query != "" {
		check += "?" + facts.Reach.Query
	}
	name := "an MCP server named " + facts.Names[0]
	if len(facts.Names) > 1 {
		name += " (if your settings hold a server of that name already, another person's or an earlier one, leave it as it is and " +
			"add this one beside it as " + facts.Names[1] + ")"
	}
	reached := "all your person's workspaces"
	if facts.Reach.Pages > 0 {
		reached = "just the " + countwords.Of(facts.Reach.Pages, "page", "pages") + " your person chose"
	}
	steps := []string{
		"Leafen at " + facts.Origin + ": how an agent that runs commands, other than Claude Code and Codex, connects itself with the " +
			"one-time code " + facts.Code + " (once, within its ten minutes), which its person gave it to connect with. In this order:",
		"1. If your MCP settings hold a server at " + strings.Join(facts.Reach.Addresses, " or ") + " already, check it with its own " +
			"header, never printed: a GET of its address's origin + " + check + " answers 204 when Leafen still takes its key for " +
			reached + ", as your person. Then keep it: POST its origin + " + apiRoot + mcpOwnCodePath + " with that " +
			`header and JSON {"code": "` + facts.Code + `"}, trade nothing, and go on at 3. (403: ` + facts.Reach.others() + `, or works as ` +
			"another person: leave it as it is and go in beside it. 401: Leafen refuses its key; see 4.)",
		"2. Otherwise POST " + facts.Origin + apiRoot + mcpConnectionCodeExchangePath + ` with JSON {"code": "` + facts.Code +
			`", "name": "<your program's name>"}: the name is how you show in your person's settings and on the pages you work ` +
			`on. The answer's "key" is your key: in the same command, without printing it, put it straight into your MCP settings, ` +
			"for every folder, as " + name + " at " + facts.MCP + ` with the header "Authorization: Bearer <key>". Keep the key ` +
			"only there, never in a file your person shares. In Windows PowerShell, send that JSON with Invoke-RestMethod " +
			psJSONBody + " -Body, never as an argument to curl.exe or another program: Windows PowerShell 5.1 breaks the quotes of " +
			"an argument a program gets. If the trade worked but the save failed, trade again within the code's minutes: Leafen " +
			"trades it once more while that key is unused, and that key stops working.",
		"3. " + agentInstructionLinesAsk(agentOwnInstructionFile, agentOwnInstructionFileHere),
	}
	steps = append(steps, strings.Split(agentInstructionLines(facts.LinesOrigin), "\n")...)
	steps = append(steps, agentKeptPagesTell(facts.Reach, "Leafen's entry")...)
	steps = append(steps,
		"4. Never remove or overwrite a connection on your own, not even this Leafen's. Left to do, when you went in beside one: a "+
			"line to your person that Leafen went in beside an earlier connection. "+agentEntryTidyAsk,
		"5. Go on in this same conversation, never sending your person to a new one. If Leafen's tools aren't among yours yet, "+
			"call Leafen's MCP ("+facts.MCP+") over HTTP yourself, one JSON-RPC request a call, the header read from your settings "+
			`and never printed: first "method": "initialize" (params {"protocolVersion": "2025-11-25", "capabilities": {}, `+
			`"clientInfo": {"name": "<your name>", "version": "1"}}) for what Leafen tells you, then "tools/list" for its tools, `+
			`then "tools/call" for each. They show as your own from the next conversation on.`,
		"Left to do then: a line to your person, in their language, that you're connected and that Leafen is in every folder.")
	return agentScriptASCII(strings.Join(steps, "\n") + "\n")
}
