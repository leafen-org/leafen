package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Every read of the key Claude Code keeps for one of its entries goes
// through this one rule, in Leafen's program and in the lines it gives for a
// POSIX shell and for Windows PowerShell alike. `claude mcp get <name>` prints
// an entry's Authorization header as it keeps it in some releases (2.1.332),
// and hides it in others: the Claude Code inside the Claude app (2.1.353)
// prints "Authorization: [REDACTED]". Taken for the key, that word went out
// as the header: `leafen mcp call` and `leafen mcp secret` were refused,
// the HTTP line an agent without Leafen's tools calls Leafen's MCP with
// carried no key, and the check of a connection Claude Code holds already
// found none working — so Leafen went in beside a connection that worked and
// named it refused. So the header `claude mcp get` says counts only when it
// is a key Leafen gives (Bearer, then lmc_ and 43 letters), whatever another
// release prints in its place; otherwise it comes from Claude Code's own
// settings file (.claude.json in CLAUDE_CONFIG_DIR, else the home folder) —
// the entry of that name at the address `claude mcp get` said, in the
// settings its Scope line names: the file's mcpServers for every folder, or
// the folder's own under projects (Claude Code keeps them under the
// repository's top folder, and a git worktree's under the repository it
// belongs to). Where neither holds it, no header is sent: a held entry is
// neither kept nor named refused, and a call says to connect again. The key
// shows in no output on any road.

// claudeCodeKeyPattern is the Authorization header Leafen gives an agent.
var claudeCodeKeyPattern = regexp.MustCompile(`^Bearer lmc_[A-Za-z0-9_-]{43}$`)

// claudeCodeKeyHeader says whether header is one Leafen gives Claude Code.
func claudeCodeKeyHeader(header string) bool {
	return claudeCodeKeyPattern.MatchString(header)
}

// claudeCodeGot is what `claude mcp get` said of an entry: its address, the
// Authorization header as it printed it, and its settings' scope, in lower
// case (user, local, project).
type claudeCodeGot struct{ URL, Header, Scope string }

func readClaudeCodeMCPGet(said string) claudeCodeGot {
	got := claudeCodeGot{}
	for _, line := range strings.Split(said, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "URL:") && got.URL == "":
			got.URL = strings.TrimSpace(strings.TrimPrefix(line, "URL:"))
		case strings.HasPrefix(line, "Authorization:") && got.Header == "":
			got.Header = strings.TrimSpace(strings.TrimPrefix(line, "Authorization:"))
		case strings.HasPrefix(line, "Scope:") && got.Scope == "":
			scope, _, _ := strings.Cut(strings.TrimSpace(strings.TrimPrefix(line, "Scope:")), " ")
			got.Scope = strings.ToLower(scope)
		}
	}
	return got
}

// claudeCodeEntryHeader is the Authorization header Claude Code keeps for
// its entry name, by what `claude mcp get` said of it here; "" when it can't
// be read.
func claudeCodeEntryHeader(got claudeCodeGot, name string) string {
	if claudeCodeKeyHeader(got.Header) {
		return got.Header
	}
	return claudeCodeSettingsHeader(got.Scope, name, got.URL)
}

// claudeCodeSettingsFile is Claude Code's own settings file.
func claudeCodeSettingsFile() string {
	folder := strings.TrimSpace(os.Getenv("CLAUDE_CONFIG_DIR"))
	if folder == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		folder = home
	}
	return filepath.Join(folder, ".claude.json")
}

// claudeCodeSettingsHeader reads the header of the entry name at address
// from Claude Code's settings file, in scope's settings for this folder.
func claudeCodeSettingsHeader(scope, name, address string) string {
	if scope != claudeCodeEveryFolder && scope != claudeCodeThisFolder {
		return ""
	}
	read, err := os.ReadFile(claudeCodeSettingsFile())
	if err != nil {
		return ""
	}
	settings := struct {
		MCPServers map[string]json.RawMessage `json:"mcpServers"`
		Projects   map[string]json.RawMessage `json:"projects"`
	}{}
	if json.Unmarshal(read, &settings) != nil {
		return ""
	}
	if scope == claudeCodeEveryFolder {
		return claudeCodeServerHeader(settings.MCPServers[name], address)
	}
	here, repository := claudeCodeProjectHere()
	best, header := -1, ""
	for project, raw := range settings.Projects {
		rank := claudeCodeProjectRank(project, here, repository)
		if rank <= best {
			continue
		}
		held := struct {
			MCPServers map[string]json.RawMessage `json:"mcpServers"`
		}{}
		if json.Unmarshal(raw, &held) != nil {
			continue
		}
		if found := claudeCodeServerHeader(held.MCPServers[name], address); found != "" {
			best, header = rank, found
		}
	}
	return header
}

// claudeCodeServerHeader is the key header of one entry of the settings
// file, when it is at address.
func claudeCodeServerHeader(raw json.RawMessage, address string) string {
	server := struct {
		URL     string         `json:"url"`
		Headers map[string]any `json:"headers"`
	}{}
	if len(raw) == 0 || json.Unmarshal(raw, &server) != nil ||
		strings.TrimRight(server.URL, "/") != strings.TrimRight(strings.TrimSpace(address), "/") {
		return ""
	}
	for field, value := range server.Headers {
		if header, text := value.(string); text && strings.EqualFold(field, "Authorization") && claudeCodeKeyHeader(header) {
			return header
		}
	}
	return ""
}

// claudeCodeProjectHere is this folder as Claude Code's settings name
// projects (claudeCodePathKey), its links followed, and, in a git worktree,
// the repository it belongs to ("" elsewhere).
func claudeCodeProjectHere() (string, string) {
	here, err := os.Getwd()
	if err != nil {
		return "", ""
	}
	if real, err := filepath.EvalSymlinks(here); err == nil {
		here = real
	}
	repository := ""
	for folder := here; ; {
		if info, err := os.Stat(filepath.Join(folder, ".git")); err == nil {
			if !info.IsDir() {
				repository = claudeCodeWorktreeRepository(filepath.Join(folder, ".git"))
			}
			break
		}
		parent := filepath.Dir(folder)
		if parent == folder {
			break
		}
		folder = parent
	}
	return claudeCodePathKey(here), repository
}

// claudeCodeWorktreeOf reads a worktree's repository from its .git file:
// "gitdir: <repository>/.git/worktrees/<name>".
var claudeCodeWorktreeOf = regexp.MustCompile(`^gitdir:\s*(.*)[\\/]\.git[\\/]worktrees[\\/][^\\/]+\s*$`)

func claudeCodeWorktreeRepository(file string) string {
	read, err := os.ReadFile(file)
	if err != nil {
		return ""
	}
	first, _, _ := strings.Cut(string(read), "\n")
	found := claudeCodeWorktreeOf.FindStringSubmatch(strings.TrimSpace(first))
	if found == nil || !filepath.IsAbs(found[1]) {
		return ""
	}
	return claudeCodePathKey(found[1])
}

// claudeCodeProjectRank ranks a project of the settings file for this
// folder: the worktree's repository first, then the longest of this folder
// and the folders above it; -1 for another folder.
func claudeCodeProjectRank(project, here, repository string) int {
	project = claudeCodePathKey(project)
	switch {
	case repository != "" && project == repository:
		return 1 << 20
	case strings.HasPrefix(here+"/", project+"/"):
		return len(project)
	}
	return -1
}

// claudeCodePathKey writes a folder the one way the settings file's
// projects and this folder are compared in: forward slashes, lower case, a
// drive as Git's shell writes it (/c/…), no slash at the end.
func claudeCodePathKey(path string) string {
	path = strings.ToLower(strings.ReplaceAll(path, `\`, "/"))
	if len(path) >= 3 && path[1] == ':' && path[2] == '/' && path[0] >= 'a' && path[0] <= 'z' {
		path = "/" + path[:1] + path[2:]
	}
	return strings.TrimRight(path, "/")
}

// claudeCodeSettingsAwk is claudeCodeSettingsHeader for a POSIX shell, in
// awk, which every one has: it walks the settings file's JSON a record
// between commas at a time (so a file kept on one line reads as fast) and
// prints "Authorization: <header>" for the entry n at u in scope s (the
// Scope word `claude mcp get` printed), this folder in LEAFEN_FOLDER and a
// worktree's repository in LEAFEN_REPO; it ends 1 when it found none.
const claudeCodeSettingsAwk = `function norm(p) { gsub(/\\\\/, "/", p); gsub(/\\/, "/", p); p = tolower(p); ` +
	`if (p ~ /^[a-z]:\//) p = "/" substr(p, 1, 1) substr(p, 3); sub(/\/+$/, "", p); return p } ` +
	`BEGIN { RS = ","; d = norm(ENVIRON["LEAFEN_FOLDER"]) "/"; e = norm(ENVIRON["LEAFEN_REPO"]); sub(/[ \t\r]+$/, "", u); sub(/\/+$/, "", u); ` +
	`s = tolower(s); o = (s == "user") ? 0 : ((s == "local") ? 2 : -1); best = -1; if (o < 0) exit } ` +
	`{ t = r $0; r = ""; while (t != "") { if (match(t, /^[ \t\r\n]+/)) { t = substr(t, RLENGTH + 1); continue } c = substr(t, 1, 1); ` +
	`if (c == "\"") { if (!match(t, /^"([^"\\]|\\.)*"/)) { r = t ","; break } v = substr(t, 2, RLENGTH - 2); t = substr(t, RLENGTH + 1); ` +
	`if (w) { k[l] = v; continue } if (k[1] != (o ? "projects" : "mcpServers") || (o && k[3] != "mcpServers") || k[2 + o] != n) continue; ` +
	`p = o ? k[2] : ""; if (l == 3 + o && k[3 + o] == "url") { sub(/\/+$/, "", v); a[p] = v } ` +
	`if (l == 4 + o && k[3 + o] == "headers" && tolower(k[4 + o]) == "authorization") h[p] = v; continue } t = substr(t, 2); ` +
	`if (c == "{") { k[++l] = ""; b[l] = 1; w = 1 } else if (c == "[") { k[++l] = ""; b[l] = 0; w = 0 } ` +
	`else if (c == "}" || c == "]") { l--; w = 0 } else if (c == ":") w = 0; else if (match(t, /^[^ \t\r\n:{}\[\]"]*/)) t = substr(t, RLENGTH + 1) } ` +
	`if (r == "") w = b[l] } ` +
	`END { for (p in h) { q = norm(p); g = (o == 0) ? 0 : ((e != "" && q == e) ? 1048576 : ((index(d, q "/") == 1) ? length(q) : -1)); ` +
	`if (a[p] == u && h[p] ~ /^Bearer lmc_[A-Za-z0-9_-]+$/ && length(h[p]) == 54 && g > best) { best = g; x = h[p] } } ` +
	`if (best < 0) exit 1; print "Authorization: " x }`

// shClaudeCodeHeader prints, in a POSIX shell, the Authorization header of
// Claude Code's entry "$M" at "$A", which `claude mcp get` said in "$G":
// that one when it is a key Leafen gives, else the settings file's; it ends
// non-zero when it found none.
const shClaudeCodeHeader = `{ printf '%s\n' "$G" | sed -n 's/^[[:space:]]*\(Authorization: Bearer lmc_[A-Za-z0-9_-]\{43\}\)[[:space:]]*$/\1/p' | grep . || ` +
	`{ LP="$(pwd -P)"; LD="$LP"; until [ -e "$LD/.git" ] || [ -z "$LD" ]; do LD="${LD%/*}"; done; ` +
	`LEAFEN_FOLDER="$LP" LEAFEN_REPO="$(sed -n 's|^gitdir: *\(.*\)/\.git/worktrees/[^/]*$|\1|p' "$LD/.git" 2>/dev/null)" ` +
	`awk -v s="$(printf '%s\n' "$G" | sed -n 's/^[[:space:]]*Scope: *\([A-Za-z]*\).*/\1/p')" -v n="$M" -v u="$A" '` + claudeCodeSettingsAwk +
	`' "${CLAUDE_CONFIG_DIR:-$HOME}/.claude.json" 2>/dev/null; }; }`

// psClaudeCodeKey is the same in PowerShell: Get-LeafenKey <name> <address>
// <what claude mcp get said> gives the header's value, "" when none is found.
const psClaudeCodeKey = `function Get-LeafenKey($EntryName, $EntryURL, $Said) { ` +
	`if ($Said -cmatch '(?m)^\s*Authorization:\s*(Bearer lmc_[A-Za-z0-9_-]{43})\s*$') { return $Matches[1] }; ` +
	`if ($Said -match '(?m)^\s*Scope:\s*(User|Local)\s') { $Kind = $Matches[1] } else { return '' }; ` +
	`$Norm = { param($Path) $Path = "$Path".Replace('\', '/').ToLower(); if ($Path -match '^([a-z]):/(.*)$') { $Path = '/' + $Matches[1] + '/' + $Matches[2] }; $Path.TrimEnd('/') }; ` +
	`try { $Settings = [IO.File]::ReadAllText((Join-Path $(if ($env:CLAUDE_CONFIG_DIR) { $env:CLAUDE_CONFIG_DIR } else { $HOME }) '.claude.json')) | ConvertFrom-Json; ` +
	`$Held = @(); if ($Kind -eq 'User') { $Held = @(@{ Rank = 0; Entry = $Settings.mcpServers.$EntryName }) } else { ` +
	`$Here = (Get-Location).ProviderPath; $Folder = & $Norm $Here; $Repository = ''; $Top = $Here; ` +
	`while ($Top -and -not (Test-Path -LiteralPath (Join-Path $Top '.git'))) { $Top = Split-Path -Parent $Top }; ` +
	`if ($Top -and (Test-Path -LiteralPath (Join-Path $Top '.git') -PathType Leaf) -and ((Get-Content -LiteralPath (Join-Path $Top '.git') -TotalCount 1) -match '^gitdir:\s*(.*)[\\/]\.git[\\/]worktrees[\\/][^\\/]+\s*$')) { $Repository = & $Norm $Matches[1] }; ` +
	`foreach ($Project in @($Settings.projects.PSObject.Properties)) { $Key = & $Norm $Project.Name; ` +
	`$Rank = if ($Repository -and $Key -eq $Repository) { 1048576 } elseif ("$Folder/".StartsWith("$Key/", [StringComparison]::Ordinal)) { $Key.Length } else { -1 }; ` +
	`if ($Rank -ge 0) { $Held += @{ Rank = $Rank; Entry = $Project.Value.mcpServers.$EntryName } } } }; ` +
	`$Best = -1; $Found = ''; foreach ($One in $Held) { $Entry = $One.Entry; ` +
	`if ($Entry -and $One.Rank -gt $Best -and "$($Entry.url)".TrimEnd('/') -eq "$EntryURL".Trim().TrimEnd('/') -and "$($Entry.headers.Authorization)" -cmatch '^Bearer lmc_[A-Za-z0-9_-]{43}$') { ` +
	`$Best = $One.Rank; $Found = "$($Entry.headers.Authorization)" } }; return $Found } catch { return '' } }; `
