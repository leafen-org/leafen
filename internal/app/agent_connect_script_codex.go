package app

import (
	"slices"
	"strings"
)

// Codex's connect scripts (agent_connect_script.go), for a POSIX shell and
// for Windows PowerShell: each looks at the tables of Codex's config.toml at
// an address of this Leafen, whatever their names, its subtables read with
// it, and keeps one whose key Leafen still takes as the code's person;
// otherwise it trades the code for Leafen's table (the exchange's "answer":
// "codex") and appends it under the first name the file doesn't hold yet,
// the key in no output. PowerShell's appends it as UTF-8 without passing
// it through a program, and a config.toml that doesn't read trades nothing.

// codexConnectHead is what a Codex script says at its head.
func codexConnectHead(facts agentConnectScriptFacts) string {
	return agentScriptHead("#", slices.Concat([]string{"Leafen at " + facts.Origin + " connects Codex, for every folder, for the " +
		"person whose one-time code this is:",
		"- A table in Codex's config.toml at this Leafen whose key works already, as that person, is kept: nothing is traded.",
		"- Otherwise the code is traded for that person's key, and Leafen's table goes at the end of config.toml under a name it " +
			"doesn't hold yet (" + strings.Join(facts.Names, ", ") + "): nothing is removed or overwritten, and the key shows in no output."},
		agentKeptPagesHead(facts.Reach), []string{"- Then it says what is left to do."})...)
}

// codexHeldLine is the POSIX shell that checks each table of Codex's
// config.toml (F) at an address of the reach.
func codexHeldLine(reach agentEntryReach) string {
	if len(reach.Addresses) == 0 {
		return ""
	}
	return `for M in $(sed -n 's/^\[mcp_servers\.\([A-Za-z0-9_-]*\)\]$/\1/p' "$F" 2>/dev/null); do ` +
		`T="$(awk -v h="[mcp_servers.$M]" 'index($0, "[") == 1 { f = $0 == h || index($0, substr(h, 1, length(h) - 1) ".") == 1; next } f' "$F")"; ` +
		`A="$(printf '%s\n' "$T" | sed -n 's/^ *url *= *"\(.*\)" *$/\1/p')"; ` +
		agentEntryCheckLine(reach, `printf '%s\n' "$T" | sed -n 's/.*Authorization"\{0,1\} *= *"\([^"]*\)".*/Authorization: \1/p'`, "") +
		"done"
}

// psCodexHeldLine is the same in PowerShell, over config.toml's lines ($Q).
func psCodexHeldLine(reach agentEntryReach) string {
	if len(reach.Addresses) == 0 {
		return ""
	}
	return "$P = " + agentEntryPowerShellList(reach) + "; " +
		`foreach ($M in @($Q | ForEach-Object { if ($_ -match '^\[mcp_servers\.([A-Za-z0-9_-]*)\]$') { $Matches[1] } })) { ` +
		`$I = $false; $A = ''; $K = ''; foreach ($L in $Q) { if ($L.StartsWith('[')) { $I = ($L -eq "[mcp_servers.$M]") -or ` +
		`$L.StartsWith("[mcp_servers.$M.") } elseif ($I) { if ($L -match '^\s*url\s*=\s*"(.*)"\s*$') { $A = $Matches[1] }; ` +
		`if ($L -match 'Authorization"?\s*=\s*"([^"]*)"') { $K = $Matches[1] } } }; ` +
		psAgentEntryOurs(reach) + "if ($K -and $O) { " + psAgentEntryCheck(reach, "") + "} }"
}

// codexConnectScript is Codex's script for a POSIX shell.
func codexConnectScript(facts agentConnectScriptFacts) string {
	names := strings.Join(facts.Names, ", ")
	return agentScriptASCII(codexConnectHead(facts) + "{\n" +
		"same_conversation() {\n" + scriptSays(shSay, codexSameConversation(facts, false)...) + "}\n" +
		`F="${CODEX_HOME:-$HOME/.codex}/config.toml"; W=""; R=""; LINES_FILE="${CODEX_HOME:-$HOME/.codex}/AGENTS.md"; HERE_FILE="$PWD/AGENTS.md"` + "\n" +
		codexHeldLine(facts.Reach) + "\n" + codexMoveLine(facts.Reach) + "\n" +
		`if [ -n "$W" ]; then` + "\n" +
		shKeptCodeCall(facts.Code) + "\n" +
		`printf '%s\n' "Codex is connected to this Leafen already as $W, which works: nothing was traded, and the code stays unused"` + "\n" +
		`NAME="$W"` + "\n" +
		scriptSays(shSay, codexKeptLines(facts)...) +
		"same_conversation\nexit 0\nfi\n" +
		`for N in ` + strings.Join(facts.Names, " ") + ` ""; do [ -z "$N" ] || ! grep -qs "^\[mcp_servers\.$N\]" "$F" && break; done` + "\n" +
		`if [ -z "$N" ]; then` + "\n" +
		shSay("Codex has "+names+" already: nothing was traded. "+agentEntryTidyAsk) + "\nexit 1\nfi\n" +
		agentListNameComputer + `D=""` + "\n" +
		`E="$(` + shLeafenAnswer(shellQuoted(facts.Origin+apiRoot+mcpConnectionCodeExchangePath)+` -H 'Content-Type: application/json' `+
		`-d '{"code": "`+facts.Code+`", "name": "Codex'"`+agentListNameWordsEscaped+`"'", "answer": "codex"}'`) + `)" || {` + "\n" +
		shSay(agentConnectTradeRefused) + "\nexit 1\n}\n" +
		`mkdir -p "${F%/*}" && printf '\n[mcp_servers.%s]\n%s\n' "$N" "$E" >> "$F" || {` + "\n" + shSay(codexAddFailed) + "\nexit 1\n}\n" +
		`printf '%s\n' "Added Leafen to Codex as $N"; [ -z "$R" ] || printf '%s\n' "Leafen refuses the key of:$R"` + "\n" +
		`NAME="$N"` + "\n" +
		`if [ "$N" != ` + shellQuoted(facts.Names[0]) + ` ]; then` + "\n" + shSay(agentConnectBesideWords(facts.Names[0])) + "\n" +
		`elif [ -n "$R" ]; then` + "\n" + shSay(agentEntryTidyAsk) + "\nfi\n" +
		scriptSays(shSay, codexAddedLines(facts)...) +
		"same_conversation\n}\n")
}

// codexConnectScriptPowerShell is Codex's script for Windows PowerShell.
func codexConnectScriptPowerShell(facts agentConnectScriptFacts) string {
	names := strings.Join(facts.Names, ", ")
	quotedNames := []string{}
	for _, name := range facts.Names {
		quotedNames = append(quotedNames, psQuoted(name))
	}
	exchange := "Invoke-RestMethod -Method Post -Uri " + psQuoted(facts.Origin+apiRoot+mcpConnectionCodeExchangePath) + " " + psJSONBody +
		" -Body (" + psQuoted(`{"code": "`+facts.Code+`", "name": "`) + " + " + psListName("Codex", "") + " + " +
		psQuoted(`", "answer": "codex"}`) + ")"
	return agentScriptASCII(codexConnectHead(facts) +
		psStart + "\n" +
		"function Show-LeafenSameConversation {\n" + scriptSays(psSay, codexSameConversation(facts, true)...) + "}\n" +
		"$D = $env:CODEX_HOME; if (-not $D) { $D = Join-Path $HOME '.codex' }; $F = Join-Path $D 'config.toml'; $LINES_FILE = Join-Path $D 'AGENTS.md'; " +
		"$HERE_FILE = Join-Path (Get-Location).Path 'AGENTS.md'\n" +
		"$W = ''; $R = ''; $Q = @(); $Z = ''; try { if (Test-Path -LiteralPath $F) { $Q = @(Get-Content -LiteralPath $F -ErrorAction Stop) } } " +
		"catch { $Z = " + psReason + " }\n" +
		`if ($Z) { "Codex's config.toml doesn't read ($Z): nothing was traded, and the code stays unused" } else {` + "\n" +
		psCodexHeldLine(facts.Reach) + "\n" + psCodexMoveLine(facts.Reach) + "\n" +
		"if ($W) {\n" +
		psKeptCodeCall(facts.Code) + "\n" +
		`"Codex is connected to this Leafen already as $($W), which works: nothing was traded, and the code stays unused"` + "\n" +
		"$NAME = $W\n" +
		scriptSays(psSay, codexKeptLines(facts)...) +
		"Show-LeafenSameConversation\n} else {\n" +
		"$N = ''; foreach ($T in @(" + strings.Join(quotedNames, ", ") + `)) { if (-not ($Q | Where-Object { $_.StartsWith("[mcp_servers.$T]") })) { $N = $T; break } }` + "\n" +
		"if (-not $N) { " + psSay("Codex has "+names+" already: nothing was traded. "+agentEntryTidyAsk) + " } else {\n" +
		"$E = $null; try { $E = " + exchange + " } catch { " + psSay(agentConnectTradeRefused) + " + ' ' + " + psReason + " }\n" +
		"if ($E) {\n" +
		"$Y = $false; try { New-Item -ItemType Directory -Force -Path $D -ErrorAction Stop | Out-Null; " +
		`[IO.File]::AppendAllText($F, "$([char]10)[mcp_servers.$N]$([char]10)$E"); $Y = $true } ` +
		`catch { "Codex didn't add Leafen: " + ` + psReason + " + " + psQuoted(" "+claudeCodeAddFailedAgain) + " }\n" +
		"if ($Y) {\n" +
		`"Added Leafen to Codex as $N"; if ($R) { "Leafen refuses the key of:$R" }` + "\n" +
		"$NAME = $N\n" +
		"if ($N -ne " + psQuoted(facts.Names[0]) + ") { " + psSay(agentConnectBesideWords(facts.Names[0])) + " } " +
		"elseif ($R) { " + psSay(agentEntryTidyAsk) + " }\n" +
		scriptSays(psSay, codexAddedLines(facts)...) +
		"Show-LeafenSameConversation\n} } } } }\n")
}

const codexAddFailed = "Codex's config.toml didn't take Leafen's table. " + claudeCodeAddFailedAgain

// codexAddedLines are what is left once Leafen's table went in: where
// Leafen is, and the instruction lines, which go where the person chooses.
func codexAddedLines(facts agentConnectScriptFacts) []string {
	return append(append(agentKeptPagesTell(facts.Reach, "{entry}"), "Leafen is in Codex's settings for every folder. Left to do: a line to your person, in their language, "+
		"that Codex can now use Leafen in any folder, and that if they'd rather keep it to one folder, they only have to say so. "+
		"Codex adds a server for every folder, so then the lines go in that folder's own AGENTS.md alone, out of {file}, which "+
		"alone keeps Leafen to it.", agentInstructionLinesAsk("{file}", "{here}")),
		strings.Split(agentInstructionLines(facts.LinesOrigin), "\n")...)
}

// codexKeptLines are what is left once a working table was kept.
func codexKeptLines(facts agentConnectScriptFacts) []string {
	return append([]string{"Left to do: a line to your person that Codex was connected to this Leafen already, as {entry}. " +
		agentInstructionLinesKept("{file}", "{here}")}, strings.Split(agentInstructionLines(facts.LinesOrigin), "\n")...)
}

// codexSameConversation says how the agent goes on in this session: Codex
// loads its servers as a session starts, so it calls Leafen's MCP over
// HTTP itself, the header read from its config.toml and never shown.
func codexSameConversation(facts agentConnectScriptFacts, powerShell bool) []string {
	body := `'{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": {"name": "<tool>", "arguments": {...}}}'`
	call := `awk -v h='[mcp_servers.{entry}]' 'index($0, "[") == 1 { f = $0 == h; next } f' '{config}' | ` +
		`sed -n 's/.*Authorization"\{0,1\} *= *"\([^"]*\)".*/Authorization: \1/p' | curl -sS ` + shellQuoted(facts.MCP) +
		` -H @- -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' -d ` + body
	if powerShell {
		call = psStart + "try { $K = ''; $I = $false; foreach ($L in @(Get-Content -LiteralPath '{config}')) { if ($L.StartsWith('[')) " +
			"{ $I = ($L -eq '[mcp_servers.{entry}]') } elseif ($I -and $L -match 'Authorization\"?\\s*=\\s*\"([^\"]*)\"') { $K = $Matches[1] } }; " +
			"$B = [Text.Encoding]::UTF8.GetBytes(" + body + "); $V = Invoke-WebRequest -UseBasicParsing -Method Post -Uri " + psQuoted(facts.MCP) +
			" -Headers @{ Authorization = $K; Accept = 'application/json, text/event-stream' } " + psJSONBody + " -Body $B; " +
			"[Text.Encoding]::UTF8.GetString($V.RawContentStream.ToArray()) } catch { \"The call to Leafen's MCP failed: \" + " + psReason + " }"
	}
	return []string{"Codex loads an MCP server added to its config.toml from its next session on. Don't send your person to a new " +
		"session for it: go on in this one by calling Leafen's MCP over HTTP yourself, one JSON-RPC request a call, with the key in " +
		"the [mcp_servers.{entry}] table of {config}, which never shows:", call,
		`First "method": "initialize" (params {"protocolVersion": "2025-11-25", "capabilities": {}, "clientInfo": {"name": ` +
			`"Codex", "version": "1"}}) for what Leafen tells you, then "tools/list" for its tools, then "tools/call" for each.`}
}
