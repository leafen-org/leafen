package app

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The connection text gives each agent that runs commands one short line
// (the text had come to 36 lines, with a command of more
// than 1,500 characters for each shell inside, which a first-time reader
// took for a remote instruction): the line asks this route for the script
// it runs, made here for its one-time code, and runs it —
//
//	curl -sSf '<origin>/api/leafen/v1/mcp/connect/claude-code.sh' -d 'code=lcc_…' | sh
//	irm -Method Post '<origin>/api/leafen/v1/mcp/connect/claude-code.ps1' -Body 'code=lcc_…' | iex
//
// — and the same line without `| sh` or `| iex` prints the script, which
// says at its head what it does. Each script does what the text's commands
// did (web/src/lib/agentConnection.ts before this): it keeps a connection
// to this Leafen the agent holds that works already, as the code's person,
// and trades nothing; otherwise it trades the code for that person's key and
// hands Leafen's entry straight to the agent's own settings, for every folder
// (Claude Code with scope=local: this folder alone), under a name they don't
// hold yet, beside what is there — nothing removed or overwritten, the key in
// no output. Then it says what is left to do: the lines for the agent's
// instruction file, how it goes on in the same conversation, an earlier
// connection to ask about. Making a script trades nothing: the code stays
// for the exchange (mcp_connection_codes.go), and a used one within its
// minutes still gets its script, which trades again while the key it gave
// was never used (mcp_connection_retrade.go). A code that doesn't work gets
// a script that says so, since the line's curl -f shows no answer it fails.
//
// other.txt is the same for another agent, as steps it carries out itself.

const agentConnectScriptPath = "/mcp/connect/{script}"

// agentConnectScriptInput is what a script's request sends, as a form
// (curl -d, PowerShell's -Body) or JSON.
type agentConnectScriptInput struct {
	Code  string `json:"code" form:"code"`
	Scope string `json:"scope" form:"scope"`
}

// agentConnectScriptFacts are what a script is made of.
type agentConnectScriptFacts struct {
	// Origin is the address the script was asked for at, which its
	// requests go to; MCP is Leafen's MCP there.
	Origin, MCP string
	// LinesOrigin is the address the instruction lines name (agentFacingOrigin).
	LinesOrigin string
	Code        string
	// Scope is Claude Code's settings the entry goes in: user (every folder) or local.
	Scope string
	Names []string
	Reach agentEntryReach
}

// agentConnectScripts are the scripts by the name the route takes.
var agentConnectScripts = map[string]func(agentConnectScriptFacts) string{
	"claude-code.sh":  claudeCodeConnectScript,
	"claude-code.ps1": claudeCodeConnectScriptPowerShell,
	"codex.sh":        codexConnectScript,
	"codex.ps1":       codexConnectScriptPowerShell,
	"other.txt":       otherAgentConnectSteps,
}

func registerAgentConnectScriptRoute(event *core.ServeEvent) {
	event.Router.POST(apiRoot+agentConnectScriptPath, serveAgentConnectScript).Bind(requestBodyLimit(8 << 10))
}

// serveAgentConnectScript answers the script for the code the request sends.
func serveAgentConnectScript(event *core.RequestEvent) error {
	name := event.Request.PathValue("script")
	script, known := agentConnectScripts[name]
	if !known {
		// The operation is there; the script it was asked for isn't, which the
		// answer's target names.
		return apiError(event, http.StatusNotFound, errorCodeConnectScriptNotFound, "Connect script not found: this server's are "+
			"claude-code.sh, claude-code.ps1, codex.sh, codex.ps1 and other.txt.")
	}
	var input agentConnectScriptInput
	if err := event.BindBody(&input); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeMCPConnectionCodeInvalid, "This connection code is wrong, used or expired.")
	}
	code := strings.TrimSpace(input.Code)
	if code == "" {
		return refuseMissingInput(event, errorCodeMCPConnectionCodeInvalid, "code", "the connection code your person's screen gave you.")
	}
	scope := claudeCodeEveryFolder
	switch input.Scope {
	case "", claudeCodeEveryFolder:
	case claudeCodeThisFolder:
		scope = claudeCodeThisFolder
	default:
		return apiError(event, http.StatusBadRequest, errorCodeMCPConnectionInvalid, "scope is user (every folder) or local (this folder).")
	}
	origin, err := requestArrivalOrigin(event.Request)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeMCPConnectionFailed, "Couldn't make the connect script.", err)
	}
	event.Response.Header().Set("Cache-Control", "no-store")
	event.Response.Header().Set("Pragma", "no-cache")
	owner, given, err := agentConnectScriptOwner(event.App, code)
	if errors.Is(err, errMCPConnectionCodeInvalid) {
		return event.Blob(http.StatusOK, "text/plain; charset=utf-8", []byte(agentConnectScriptRefused(name)))
	}
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeMCPConnectionFailed, "Couldn't make the connect script.", err)
	}
	facts := agentConnectScriptFacts{
		Origin: origin, MCP: origin + nativeMCPPath, LinesOrigin: agentFacingOrigin(origin), Code: code, Scope: scope,
		Names: agentEntryNamesHere(event.App, owner),
	}
	facts.Reach = agentEntryReachKept(agentEntryReachAt(agentEntryReachHere(event.App, owner, origin), facts.Names, origin), owner, given)
	return event.Blob(http.StatusOK, "text/plain; charset=utf-8", []byte(script(facts)))
}

// agentConnectScriptOwner is the person whose unexpired code it is, used or
// not — the exchange decides whether it trades again —, and what it gives.
func agentConnectScriptOwner(app core.App, code string) (string, connectionGiven, error) {
	if !validMCPConnectionCode(code) {
		return "", connectionGiven{}, errMCPConnectionCodeInvalid
	}
	var owner, gives string
	err := app.DB().NewQuery(`SELECT [[owner_id]], [[workspace_ids]] FROM {{leafen_mcp_connection_codes}}
		WHERE [[code_hash]] = {:codeHash} AND [[expires_at]] > {:now}`).
		Bind(dbx.Params{"codeHash": mcpTokenHash(code), "now": time.Now().UnixMilli()}).Row(&owner, &gives)
	if errors.Is(err, sql.ErrNoRows) {
		return "", connectionGiven{}, errMCPConnectionCodeInvalid
	}
	if err != nil {
		return "", connectionGiven{}, err
	}
	given, err := connectionGivenOf(gives)
	return owner, given, err
}

// agentConnectScriptRefusedWords say why a code gets no script.
const agentConnectScriptRefusedWords = "Leafen: this connection code is wrong or past its ten minutes, and nothing was traded. " +
	"Left to do: ask your person for a new text."

// agentConnectScriptRefused is the script for a code that doesn't work: it
// says so, and a POSIX shell's ends in failure. PowerShell's says it with
// Write-Output, not as a quoted string alone: Windows PowerShell 5.1's
// Invoke-RestMethod reads an answer it can read as JSON as JSON, whatever
// its type, and took the quotes off such a string, leaving words iex ran as
// a command (2026-11-28, the Windows test machine).
func agentConnectScriptRefused(name string) string {
	switch {
	case strings.HasSuffix(name, ".ps1"):
		return "Write-Output " + psQuoted(agentConnectScriptRefusedWords) + "\n"
	case strings.HasSuffix(name, ".sh"):
		return "printf '%s\\n' " + shellQuoted(agentConnectScriptRefusedWords) + " >&2; exit 1\n"
	}
	return agentConnectScriptRefusedWords + "\n"
}

// The names a line the script prints takes from the script's own variables
// as it prints: {entry} the entry Leafen is under, {file} the agent's
// user-wide instruction file, {here} the instruction file of the folder it
// runs in, {config} Codex's config.toml.
var agentConnectScriptVariables = map[string]string{"{entry}": "NAME", "{file}": "LINES_FILE", "{here}": "HERE_FILE", "{config}": "F"}

// agentScriptPieces splits text at those names: the words between, and
// the variable after each but the last.
func agentScriptPieces(text string) ([]string, []string) {
	words, variables := []string{}, []string{}
	for {
		at, found := -1, ""
		for name := range agentConnectScriptVariables {
			if index := strings.Index(text, name); index >= 0 && (at < 0 || index < at) {
				at, found = index, name
			}
		}
		if at < 0 {
			return append(words, text), variables
		}
		words = append(words, text[:at])
		variables = append(variables, agentConnectScriptVariables[found])
		text = text[at+len(found):]
	}
}

// shSay is a POSIX shell's line that prints text.
func shSay(text string) string {
	words, variables := agentScriptPieces(text)
	line := ""
	for at, word := range words {
		if word != "" {
			line += shellQuoted(word)
		}
		if at < len(variables) {
			line += `"$` + variables[at] + `"`
		}
	}
	if line == "" {
		line = "''"
	}
	return "printf '%s\\n' " + line
}

// psSay is PowerShell's line that prints text.
func psSay(text string) string {
	words, variables := agentScriptPieces(text)
	parts := []string{}
	for at, word := range words {
		if word != "" || len(words) == 1 {
			parts = append(parts, psQuoted(word))
		}
		if at < len(variables) {
			parts = append(parts, "$"+variables[at])
		}
	}
	return "(" + strings.Join(parts, " + ") + ")"
}

// scriptSays is each line said as a shell prints it.
func scriptSays(say func(string) string, lines ...string) string {
	out := ""
	for _, line := range lines {
		out += say(line) + "\n"
	}
	return out
}
