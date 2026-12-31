package app

import (
	"fmt"
	"strings"
)

// Leafen goes into an agent's settings beside any entry there already, never
// in place of one (told by the connection text to remove a
// leafen entry of the same address and add it again, an agent once removed its
// person's earlier connection; connecting goes beside it, and cutting the
// earlier one off is for the person, in settings). Leafen's entry is named
// leafen-<server>-<code>, or, where that is taken — another person's
// connection, an earlier one — leafen-<server>-<code>-<person>
// (agent_entry_names.go);
// nothing an agent runs from Leafen removes or overwrites an entry, and one
// at this Leafen that works here already as the person connecting is kept
// instead of another added (agent_connect_reuse.go). An earlier one
// Leafen refuses the key of, or one to this Leafen the agent won't use any
// more, it asks its person once whether to remove, and only on their yes
// disconnects it with its own key and takes it out of its settings (rather
// than ending with "disconnect it yourself in Settings";
// agentEntryTidyAsk); another person's stays as it is. The connection
// text's scripts take the same names and say the same
// (agent_connect_script.go).

// agentEntryTidyAsk is what the agent does with an earlier entry Leafen went
// in beside: never removed unasked; asked about once when it no longer
// serves; on a yes, disconnected here with its own key (DELETE
// /mcp/connections/current, mcp_connection_self_disconnect.go) and taken
// out of the agent's settings.
const agentEntryTidyAsk = "Look at the earlier one: if Leafen refuses its key, or it is an earlier connection to this Leafen you won't use any more, " +
	"ask your person once whether to remove it, and only on their yes remove it — while its key still works, first disconnect it with that key " +
	"(DELETE this Leafen's address, the one this text gave, + " + apiRoot + mcpOwnConnectionPath + " — not the entry's own address, which may no " +
	"longer reach it —, its header read from your settings and never printed; where agents or logins it let in end with it, Leafen has you ask that first), " +
	"then take it out of your settings (claude mcp remove <its name> --scope user; Codex: its [mcp_servers.<its name>] table). " +
	"Another person's connection, or another Leafen's, that works stays as it is: it is not your person's to remove."

// claudeCodeAddLine is the shell line that adds Leafen's entry, which source
// prints, to Claude Code in scope under the first name it doesn't hold yet,
// as the connection text's script does — unless an entry it holds at this Leafen works
// already (agent_connect_reuse.go), which it keeps: source runs only once
// none works and a name is free, so otherwise nothing is made. Once it
// added Leafen, it names the entries at this Leafen whose key Leafen refuses.
func claudeCodeAddLine(scope string, names []string, reach agentEntryReach, source, kept string) string {
	return `C="${CLAUDE_CODE_EXECPATH:-claude}"; S=` + scope + `; W=""; R=""; ` + claudeCodeHeldLine(reach) + claudeCodeMoveLine(reach) +
		`if [ -n "$W" ]; then ` + kept + `echo "Claude Code is connected to this Leafen already as $W, which works: nothing was made"; ` +
		`else ` + claudeCodeFreeNameLine(names) +
		`if [ -z "$N" ]; then echo "Claude Code has ` + strings.Join(names, ", ") + ` already: nothing was made"; ` +
		`else E="$(` + source + `)" && "$C" mcp add-json --scope "$S" "$N" "$E" && { [ -z "$R" ] || echo "Leafen refuses the key of:$R"; }; fi; fi`
}

// agentEntryBesideTell is what the agent does once Leafen went in beside
// entries taken: names, the one Leafen's has, for what follows, and asks
// about an earlier one that no longer serves (agentEntryTidyAsk).
func agentEntryBesideTell(taken, refused []string, name string) string {
	held, them := "a server named "+taken[0]+" already, which stays as it was and doesn't reach this Leafen as this connection does", "it"
	if len(taken) > 1 {
		held, them = "servers named "+strings.Join(taken, " and ")+" already, which stay as they were and don't reach this Leafen "+
			"as this connection does", "them"
	}
	refuses := ""
	if len(refused) > 0 {
		refuses = " Leafen refuses the key of " + strings.Join(refused, " and ") + "."
	}
	return fmt.Sprintf("Claude Code held %s — Leafen never removes or overwrites one — so Leafen is beside %s as %s, the name "+
		"of Leafen's entry in what follows. Left to do: a line to your person that Leafen went in beside an earlier connection.%s %s",
		held, them, name, refuses, agentEntryTidyAsk)
}

// agentEntryBesideLine says, with the lines that add Leafen's entry, to add
// it beside one there already rather than in its place.
func agentEntryBesideLine(names []string) string {
	if len(names) < 2 {
		return "Name it " + names[0] + ". If your settings hold a server of that name already, leave it as it is and ask your person. " +
			agentEntryTidyAsk
	}
	return "Name it " + names[0] + ". If your settings hold a server of that name already — another person's connection, or an " +
		"earlier one — leave it as it is: add this one beside it as " + names[1] + " in place of " + names[0] +
		"; left to do then: a line to your person that it went in beside. " + agentEntryTidyAsk
}
