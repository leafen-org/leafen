package app

import (
	"strings"

	"leafen.org/leafen/internal/countwords"
)

// The pieces the connect scripts (agent_connect_script.go) share.

// agentScriptHead is a script's head: what it does, as comments.
func agentScriptHead(comment string, lines ...string) string {
	head := ""
	for _, line := range lines {
		head += comment + " " + line + "\n"
	}
	return head
}

// agentKeptPagesHead says, in a script's head, that its key is kept to the
// pages the person chose; none for every page.
func agentKeptPagesHead(reach agentEntryReach) []string {
	if reach.Pages == 0 {
		return nil
	}
	return []string{"- That key reaches only the " + countwords.Of(reach.Pages, "page", "pages") + " the person chose, and the pages under them."}
}

// agentKeptPagesTell is what the agent hears once it is connected with such
// a key, the entry it is under named entry: an earlier connection it holds
// reaches what it did, so it works with this one, and its person says
// whether the other stays.
func agentKeptPagesTell(reach agentEntryReach, entry string) []string {
	if reach.Pages == 0 {
		return nil
	}
	return []string{"Your person kept " + entry + " to the " + countwords.Of(reach.Pages, "page", "pages") + " they chose and the pages under " +
		"them: it reaches nothing else in Leafen, and they change that in Leafen's settings. If your settings hold another " +
		"connection to this Leafen, that one still reaches what it did: work in Leafen with " + entry + ". Left to do: a line to " +
		"your person that the other is there, asking once whether to remove it."}
}

// agentScriptASCII keeps a script to plain ASCII: Windows PowerShell 5.1
// may read an answer's bytes in the computer's own code page, where a
// UTF-8 letter can turn into a quote that ends a string, and a console in
// another code page (Git Bash on a Korean Windows) prints none of it as
// written. Leafen's words here use the typewriter marks.
var agentScriptASCII = strings.NewReplacer("…", "...", "’", "'", "‘", "'", "“", `"`, "”", `"`, "—", "-", "·", "-").Replace

// agentListNameWordsEscaped add this computer's name (U) and a folder's (D)
// to a JSON string inside a POSIX shell's double quotes, the dot between as
// JSON's \u00b7, so the script stays ASCII (agentListNameWords).
const agentListNameWordsEscaped = `${U:+ \u00b7 $U}${D:+ \u00b7 $D}`

// psListName is the name a connection is listed under, as a JSON string's
// words in PowerShell: program, this computer and, where folder (a
// PowerShell condition) holds, the folder it runs in, the dots between as
// \u00b7 (agentListNamePowerShell).
func psListName(program, folder string) string {
	parts := psQuoted(program) + ", ([Environment]::MachineName -replace '[^A-Za-z0-9_-]', '')"
	if folder != "" {
		parts += ", $(if (" + folder + ") { (Split-Path -Leaf (Get-Location).Path) -replace '[^A-Za-z0-9._-]', '' })"
	}
	return "((@(" + parts + `) | Where-Object { $_ }) -join ' \u00b7 ')`
}

// A connection the agent holds already, kept in place of the code
// (mcp_connection_kept_code.go): the script sends the code with that
// connection's own header, which never shows, to its address ($A), and
// prints Leafen's answer, which says what it has now; the code stays unused.
// In a POSIX shell K holds the whole "Authorization: …" line, in
// PowerShell its value alone.

// shKeptCodeCall is that call in a POSIX shell.
func shKeptCodeCall(code string) string {
	return shKeptCall(`{"code": "` + code + `"}`)
}

// shKeptCall is that call with its JSON body: a code, or an agent's
// request its person allowed ({"device_code": …}).
func shKeptCall(body string) string {
	return `printf '%s\n' "$K" | curl -sS -X POST "${A%` + nativeMCPPath + `}` + apiRoot + mcpOwnCodePath + `" -H @- ` +
		`-H 'Content-Type: application/json' -d '` + body + `'; echo`
}

// psKeptCodeCall is that call in PowerShell, $W naming the entry kept. In
// its double-quoted words $W goes as $($W) before a colon: PowerShell reads
// "$W:" as a variable with a scope or drive ($env:PATH), and the whole line
// failed to parse (2026-11-25).
func psKeptCodeCall(code string) string {
	return psKeptCall(`{"code": "`+code+`"}`, "the code")
}

// psKeptCall is psKeptCodeCall with its JSON body, what the body names said
// where Leafen doesn't take it.
func psKeptCall(body, what string) string {
	return "try { (Invoke-RestMethod -Method Post -Uri (($A -replace " + psQuoted(nativeMCPPath+"$") + ", '') + " +
		psQuoted(apiRoot+mcpOwnCodePath) + ") -Headers @{ Authorization = $K } " + psJSONBody + " -Body " +
		psQuoted(body) + `).message } catch { "Leafen didn't take ` + what + ` for $($W): " + ` + psReason + " }"
}

// agentEntryShellPatterns are the reach's addresses as a POSIX shell's
// case patterns.
func agentEntryShellPatterns(reach agentEntryReach) string {
	patterns := []string{}
	for _, address := range reach.Addresses {
		patterns = append(patterns, shellQuoted(address))
	}
	return strings.Join(patterns, "|")
}

// agentEntryPowerShellList is the reach's addresses as a PowerShell array.
func agentEntryPowerShellList(reach agentEntryReach) string {
	quoted := []string{}
	for _, address := range reach.Addresses {
		quoted = append(quoted, psQuoted(address))
	}
	return "@(" + strings.Join(quoted, ", ") + ")"
}

// shLeafenAnswer is a POSIX shell call to Leafen, curl given its arguments,
// that prints the answer's body when Leafen took the request and otherwise
// says on the error output what Leafen answered — its status, and its code
// and words, which never hold a key — failing. Called with curl -f, a
// refused code showed only "curl: (22) … error: 400", and an agent couldn't
// tell a wrong code from a used or an expired one (2026-11-29). Its case
// patterns open with "(", as a command substitution reads them in every shell.
func shLeafenAnswer(arguments string) string {
	return `LEAFEN_ANSWER="$(curl -sS ` + arguments + ` -w ':leafen-status:%{http_code}')"; ` +
		`case "${LEAFEN_ANSWER##*:leafen-status:}" in (2??) printf '%s' "${LEAFEN_ANSWER%:leafen-status:*}";; ` +
		`(*) printf '%s\n' "Leafen answered ${LEAFEN_ANSWER##*:leafen-status:}: ${LEAFEN_ANSWER%:leafen-status:*}" >&2; false;; esac`
}
