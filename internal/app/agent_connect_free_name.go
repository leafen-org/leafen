package app

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"

	"leafen.org/leafen/internal/commandline"
)

// The name Leafen's entry goes into Claude Code under, the same rule in
// Leafen's own program, in the shell and PowerShell lines a connection text
// or a code's answer gives, and in the connection text's scripts: the first
// of the names (agentEntryNames) Claude Code holds no server under in any
// settings it reads in the folder (`claude mcp get` finds one by name in the
// folder's own, the project's and every folder's alike). An entry kept to
// one folder goes in that folder's own settings, which Claude Code reads
// first there, so when every name is held, it takes the last of them (the
// one with the person's name) that the folder's own settings don't hold:
// the entry of that name for every folder stays as it was and is used in
// every other folder, while this folder uses its own. Every name held in the
// settings the entry goes in is an error, before anything is made.

// freeClaudeCodeEntryName is that name for an entry in scope, run in folder,
// with the names taken before it and whether it goes in under a name held in
// other settings than its own.
func freeClaudeCodeEntryName(program, folder, scope string, names []string) (string, []string, bool, error) {
	said := map[string]string{}
	for at, name := range names {
		ctx, cancel := context.WithTimeout(context.Background(), claudeCodeCommandWait)
		command := exec.CommandContext(ctx, program, "mcp", "get", name)
		command.Dir = folder
		commandline.NoConsoleWindow(command)
		output, err := command.Output()
		timedOut := ctx.Err() != nil
		cancel()
		var exit *exec.ExitError
		switch {
		case err == nil:
			said[name] = string(output)
			continue
		case errors.As(err, &exit) && !timedOut:
			return name, names[:at], false, nil
		}
		return "", nil, false, fmt.Errorf("Claude Code didn't say whether it holds a server named %s (%s); nothing was connected", name, err)
	}
	if scope != claudeCodeEveryFolder {
		for _, name := range backwardNames(names) {
			if readClaudeCodeMCPGet(said[name]).Scope != scope {
				return name, names, true, nil
			}
		}
	}
	return "", nil, false, fmt.Errorf("Claude Code holds servers named %s already, and Leafen removes or overwrites none of them: nothing "+
		"was connected. Don't remove one on your own: which of them goes is your person's to decide. %s Then run this again",
		strings.Join(names, ", "), agentEntryTidyAsk)
}

// claudeCodeFreeNameLine is that rule in a POSIX shell, run with Claude
// Code's program in C and the scope in S: the name in N ("" when every one
// is held), and X set when it is held in other settings than S's.
func claudeCodeFreeNameLine(names []string) string {
	return `X=""; for N in ` + strings.Join(names, " ") + ` ""; do [ -z "$N" ] || ! "$C" mcp get "$N" >/dev/null 2>&1 && break; done; ` +
		`[ -n "$N" ] || [ "$S" = user ] || for N in ` + strings.Join(backwardNames(names), " ") + ` ""; ` +
		`do [ -z "$N" ] || ! "$C" mcp get "$N" 2>/dev/null | grep -qi "^ *Scope: $S " && { X="${N:+1}"; break; }; done; `
}

// psClaudeCodeFreeNameLine is claudeCodeFreeNameLine for PowerShell, with
// $C, $S, $N and $X.
func psClaudeCodeFreeNameLine(names []string) string {
	quoted, backward := []string{}, []string{}
	for _, name := range names {
		quoted = append(quoted, psQuoted(name))
	}
	for _, name := range backwardNames(names) {
		backward = append(backward, psQuoted(name))
	}
	return "$N = ''; $X = ''; foreach ($T in @(" + strings.Join(quoted, ", ") + ")) { & $C mcp get $T *> $null; " +
		"if ($LASTEXITCODE -ne 0) { $N = $T; break } }; if (-not $N -and $S -ne 'user') { foreach ($T in @(" + strings.Join(backward, ", ") +
		")) { $Y = (& $C mcp get $T 2>$null) -join [char]10; if ($Y -notmatch \"(?mi)^\\s*Scope:\\s*$S \") { $N = $T; $X = '1'; break } } }; "
}

// agentEntryOwnSettingsTell is what the agent does once Leafen's entry
// for this folder went in under a name held in other settings (named):
// says so, and asks about an earlier one that no longer serves.
func agentEntryOwnSettingsTell(names []string, name string) string {
	return "Claude Code's settings beyond this folder's own (for every folder, or this project's) held servers named " +
		strings.Join(names, " and ") + " already, which stay as they were — Leafen never removes or overwrites one — so Leafen went " +
		"in under " + name + " in this folder's own settings, which Claude Code reads first here: this folder uses it, and every other " +
		"folder the one of that name it used before. Left to do: a line to your person that Leafen went in beside an earlier " +
		"connection. " + agentEntryTidyAsk
}

// backwardNames are names from the last to the first.
func backwardNames(names []string) []string {
	backward := slices.Clone(names)
	slices.Reverse(backward)
	return backward
}
