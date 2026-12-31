package app

import (
	"slices"
	"strings"
)

// Claude Code's connect scripts (agent_connect_script.go), for a POSIX shell
// and for Windows PowerShell, with the rules the connection text's commands
// had: a working entry at this Leafen in the settings the entry goes in, as
// the code's person, is kept and nothing traded (agent_connect_reuse.go);
// otherwise Leafen goes in under the first name free (agentEntryNames),
// beside what is there (agent_connect_alongside.go), the key going from the
// exchange straight into Claude Code's settings. PowerShell's hands Claude
// Code no JSON in an argument, which Windows PowerShell 5.1's quoting breaks
// (agent_connect_powershell.go): `claude mcp add --transport http … --header`,
// its output, which repeats the header, kept back.

// claudeCodeConnectHead is what a Claude Code script says at its head.
func claudeCodeConnectHead(facts agentConnectScriptFacts, comment string) string {
	where, free := "every folder (its user settings)", ""
	if facts.Scope == claudeCodeThisFolder {
		where, free = "the folder it runs in alone (its local settings)", "; with every one held, the last that only settings "+
			"beyond this folder's hold, in this folder's own, which Claude Code reads first here"
	}
	return agentScriptHead(comment, slices.Concat([]string{"Leafen at " + facts.Origin + " connects Claude Code for " + where +
		", for the person whose one-time code this is:",
		"- A connection to this Leafen that Claude Code holds and that works already, as that person, is kept: nothing is traded.",
		"- Otherwise the code is traded for that person's key, which goes straight into Claude Code's settings under a name they " +
			"don't hold yet (" + strings.Join(facts.Names, ", ") + free + "), beside what is there: nothing is removed or overwritten, and the key " +
			"shows in no output."}, agentKeptPagesHead(facts.Reach), []string{"- Then it says what is left to do."})...)
}

// claudeCodeConnectScript is Claude Code's script for a POSIX shell.
func claudeCodeConnectScript(facts agentConnectScriptFacts) string {
	names := strings.Join(facts.Names, ", ")
	return agentScriptASCII(claudeCodeConnectHead(facts, "#") + "{\n" +
		"same_conversation() {\n" + claudeCodeSameConversationScript(facts, shSay, false) + "}\n" +
		`C="${CLAUDE_CODE_EXECPATH:-claude}"; S=` + facts.Scope + `; W=""; R=""` + "\n" +
		claudeCodeHeldLine(facts.Reach) + "\n" + claudeCodeMoveLine(facts.Reach) + "\n" +
		`if [ -n "$W" ]; then` + "\n" +
		shKeptCodeCall(facts.Code) + "\n" +
		`printf '%s\n' "Claude Code is connected to this Leafen already as $W, which works: nothing was traded, and the code stays unused"` + "\n" +
		`NAME="$W"; ` + claudeCodeLinesFiles + "\n" +
		scriptSays(shSay, claudeCodeKeptLines(facts)...) +
		"same_conversation\nexit 0\nfi\n" +
		claudeCodeFreeNameLine(facts.Names) + "\n" +
		`if [ -z "$N" ]; then` + "\n" +
		shSay("Claude Code has "+names+" already: nothing was traded. "+agentEntryTidyAsk) + "\nexit 1\nfi\n" +
		agentListNameComputer + `D=""; [ "$S" = user ] || ` + agentListNameFolder + "\n" +
		`E="$(` + shLeafenAnswer(shellQuoted(facts.Origin+apiRoot+mcpConnectionCodeExchangePath)+` -H 'Content-Type: application/json' `+
		`-d '{"code": "`+facts.Code+`", "name": "Claude Code'"`+agentListNameWordsEscaped+`"'", "answer": "claude-code"}'`) + `)" || {` + "\n" +
		shSay(agentConnectTradeRefused) + "\nexit 1\n}\n" +
		`"$C" mcp add-json --scope "$S" "$N" "$E" || {` + "\n" + shSay(claudeCodeAddFailed) + "\nexit 1\n}\n" +
		`[ -z "$R" ] || printf '%s\n' "Leafen refuses the key of:$R"` + "\n" +
		`NAME="$N"; ` + claudeCodeLinesFiles + "\n" +
		`if [ -n "$X" ]; then` + "\n" + shSay(agentEntryOwnSettingsTell(facts.Names, "{entry}")) + "\n" +
		`elif [ "$N" != ` + shellQuoted(facts.Names[0]) + ` ]; then` + "\n" + shSay(agentConnectBesideWords(facts.Names[0])) + "\n" +
		`elif [ -n "$R" ]; then` + "\n" + shSay(agentEntryTidyAsk) + "\nfi\n" +
		scriptSays(shSay, claudeCodeAddedLines(facts)...) +
		"same_conversation\n}\n")
}

// claudeCodeConnectScriptPowerShell is Claude Code's script for Windows PowerShell.
func claudeCodeConnectScriptPowerShell(facts agentConnectScriptFacts) string {
	names := strings.Join(facts.Names, ", ")
	exchange := "Invoke-RestMethod -Method Post -Uri " + psQuoted(facts.Origin+apiRoot+mcpConnectionCodeExchangePath) + " " + psJSONBody +
		" -Body (" + psQuoted(`{"code": "`+facts.Code+`", "name": "`) + " + " + psListName("Claude Code", "$S -ne 'user'") + " + " +
		psQuoted(`", "answer": "claude-code"}`) + ")"
	return agentScriptASCII(claudeCodeConnectHead(facts, "#") +
		psStart + "\n" + psClaudeCode + "\n" +
		"function Show-LeafenSameConversation {\n" + claudeCodeSameConversationScript(facts, psSay, true) + "}\n" +
		"$S = " + psQuoted(facts.Scope) + "; $W = ''; $R = ''\n" +
		"if (-not $C) { 'Claude Code''s program (claude) is not found here: nothing was traded, and the code stays unused' } else {\n" +
		psClaudeCodeHeldLine(facts.Reach) + "\n" + psClaudeCodeMoveLine(facts.Reach) + "\n" +
		"if ($W) {\n" +
		psKeptCodeCall(facts.Code) + "\n" +
		`"Claude Code is connected to this Leafen already as $($W), which works: nothing was traded, and the code stays unused"` + "\n" +
		"$NAME = $W; " + claudeCodeLinesFilesPowerShell + "\n" +
		scriptSays(psSay, claudeCodeKeptLines(facts)...) +
		"Show-LeafenSameConversation\n} else {\n" +
		psClaudeCodeFreeNameLine(facts.Names) + "\n" +
		"if (-not $N) { " + psSay("Claude Code has "+names+" already: nothing was traded. "+agentEntryTidyAsk) + " } else {\n" +
		"$E = $null; try { $E = " + exchange + " } catch { " + psSay(agentConnectTradeRefused) + " + ' ' + " + psReason + " }\n" +
		"if ($E) {\n" +
		"$V = $E.headers.Authorization\n" +
		"$O = " + psNativeText(`& $C mcp add --transport http --scope $S $N $E.url --header "Authorization: $V"`) + ".Replace($V, '<key>')\n" +
		"if ($LASTEXITCODE -ne 0) { " + `"Claude Code didn't add Leafen: $O" + ` + psQuoted(" "+claudeCodeAddFailedAgain) + " } else {\n" +
		`"Added Leafen to Claude Code as $N"; if ($R) { "Leafen refuses the key of:$R" }` + "\n" +
		"$NAME = $N; " + claudeCodeLinesFilesPowerShell + "\n" +
		"if ($X) { " + psSay(agentEntryOwnSettingsTell(facts.Names, "{entry}")) + " } " +
		"elseif ($N -ne " + psQuoted(facts.Names[0]) + ") { " + psSay(agentConnectBesideWords(facts.Names[0])) + " } " +
		"elseif ($R) { " + psSay(agentEntryTidyAsk) + " }\n" +
		scriptSays(psSay, claudeCodeAddedLines(facts)...) +
		"Show-LeafenSameConversation\n} } } } }\n")
}

// claudeCodeLinesFiles sets, in a POSIX shell, the two instruction files
// the lines may go in, which the person chooses between
// (agent_instruction_lines_ask.go): LINES_FILE, Claude Code's for every
// folder (in the settings folder it runs with), and HERE_FILE, this
// folder's CLAUDE.md.
const claudeCodeLinesFiles = `LINES_FILE="${CLAUDE_CONFIG_DIR:-$HOME/.claude}/CLAUDE.md"; HERE_FILE="$PWD/CLAUDE.md"`

// claudeCodeLinesFilesPowerShell is the same in PowerShell.
const claudeCodeLinesFilesPowerShell = "$LINES_FILE = Join-Path $(if ($env:CLAUDE_CONFIG_DIR) { $env:CLAUDE_CONFIG_DIR } else " +
	"{ Join-Path $HOME '.claude' }) 'CLAUDE.md'; $HERE_FILE = Join-Path (Get-Location).Path 'CLAUDE.md'"

const (
	agentConnectTradeRefused = "Leafen didn't trade the code, and nothing was added. If Leafen says the code is wrong, used or " +
		"expired, left to do is to ask your person for a new text."
	claudeCodeAddFailedAgain = "Run this same command again: within the code's minutes Leafen trades it once more while the key " +
		"it gave is unused, and that key stops working."
	claudeCodeAddFailed = "Claude Code didn't add Leafen. " + claudeCodeAddFailedAgain
)

// agentConnectBesideWords say that Leafen went in beside an entry named
// first, which stays, under the name the script holds in NAME.
func agentConnectBesideWords(first string) string {
	return "Your settings held a server named " + first + " already, which stays as it was: Leafen removes and overwrites none, so " +
		"it went in beside it as {entry}, the name of Leafen's entry in what follows. Left to do: a line to your person that " +
		"Leafen went in beside an earlier connection. " + agentEntryTidyAsk
}

// claudeCodeAddedLines are what is left once Leafen went in: where Leafen
// is, and the instruction lines, which go where the person chooses.
func claudeCodeAddedLines(facts agentConnectScriptFacts) []string {
	kept := agentKeptPagesTell(facts.Reach, "{entry}")
	if facts.Scope == claudeCodeThisFolder {
		return append(append(kept, "Leafen is in Claude Code's settings for this folder alone. Left to do: a line to your person, in "+
			"their language, that Claude Code can now use Leafen when they open it in this folder, and that if they'd like it in "+
			"every folder, they only have to say so. If they do: ask them for a new text and run its Claude Code line without "+
			"scope=local; this folder's connection then stays beside the every-folder one: ask them once whether to remove it, as "+
			"for an earlier connection.", agentInstructionLinesAskHere("{here}")),
			strings.Split(agentInstructionLines(facts.LinesOrigin), "\n")...)
	}
	return append(append(kept, "Leafen is in Claude Code's settings for every folder. Left to do: a line to your person, in their "+
		"language, that Claude Code can now use Leafen in any folder they open it in, and that if they'd rather keep it to one "+
		"folder, they only have to say so. If they do: ask them for a new text, run its Claude Code line in that folder with "+
		"scope=local added to what it sends (curl: -d 'code=<its code>&scope=local'; PowerShell: -Body "+
		"'code=<its code>&scope=local'), and move these lines from {file}, if they went there, to that folder's own CLAUDE.md; the "+
		"every-folder connection then stays beside it: ask them once whether to remove it, as for an earlier connection.",
		agentInstructionLinesAsk("{file}", "{here}")),
		strings.Split(agentInstructionLines(facts.LinesOrigin), "\n")...)
}

// claudeCodeKeptLines are what is left once a working entry was kept.
func claudeCodeKeptLines(facts agentConnectScriptFacts) []string {
	return append([]string{"Left to do: a line to your person that Claude Code was connected to this Leafen already, as {entry}. " +
		agentInstructionLinesKept("{file}", "{here}")}, strings.Split(agentInstructionLines(facts.LinesOrigin), "\n")...)
}

// claudeCodeSameConversationScript says how the agent goes on in this
// conversation, by where Claude Code runs (agent_connect_same_conversation.go):
// its terminal loads the entry once the person types /reload-plugins; without
// one, the agent calls Leafen's MCP over HTTP itself until the next
// conversation. The script reads it as it runs, from what Claude Code sets
// in the commands it runs.
func claudeCodeSameConversationScript(facts agentConnectScriptFacts, say func(string) string, powerShell bool) string {
	reload := []string{claudeCodeReloadWhy + " Left to do: a line to your person, in their language, carrying all that this " +
		"says (/reload-plugins as written): \"" + claudeCodeReloadTell.in(accountLanguageEn) + "\" Once they send it, go on here: " +
		"don't send them to a new conversation."}
	call := claudeCodeHTTPCall("{entry}", facts.MCP)
	if powerShell {
		call = claudeCodeHTTPCallPowerShell("{entry}", facts.MCP)
	}
	http := []string{"This Claude Code runs without a terminal (as in the Claude app): it shows an MCP server added during a " +
		"conversation from the next one on, and /reload-plugins doesn't bring it into this one. Don't send your person to a new " +
		"conversation for it: go on in this one by calling Leafen's MCP over HTTP yourself, one JSON-RPC request a call, with the key " +
		"Claude Code keeps, which never shows:", call,
		`First "method": "initialize" (params {"protocolVersion": "2025-11-25", "capabilities": {}, "clientInfo": {"name": ` +
			`"Claude Code", "version": "1"}}) for what Leafen tells you, then "tools/list" for its tools, then "tools/call" for each. ` +
			"Leafen's tools show as your own from the next conversation on."}
	unknown := append([]string{"In Claude Code in a terminal (CLAUDE_CODE_ENTRYPOINT is cli):"}, reload...)
	unknown = append(append(unknown, "In Claude Code without one:"), http...)
	if powerShell {
		return "if ($env:CLAUDE_CODE_ENTRYPOINT -eq 'cli') {\n" + scriptSays(say, reload...) +
			"} elseif ($env:CLAUDE_CODE_ENTRYPOINT) {\n" + scriptSays(say, http...) +
			"} else {\n" + scriptSays(say, unknown...) + "}\n"
	}
	return `case "${CLAUDE_CODE_ENTRYPOINT:-}" in` + "\ncli)\n" + scriptSays(say, reload...) + ";;\n'')\n" +
		scriptSays(say, unknown...) + ";;\n*)\n" + scriptSays(say, http...) + ";;\nesac\n"
}
