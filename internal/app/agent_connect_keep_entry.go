package app

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Every way an agent connects asks its person with its key's life — until
// a day, or with no expiry — and an agent that holds a working connection to
// this Leafen keeps it rather than take another key. The kept key takes the
// life the person said yes to, as a key made then would have it, sooner or
// with no end, and the answer says how its end changed
// (holdKeptKeyToCodeLife): a connection text's code and an agent's request
// allowed on the person's screen (device_code) by POST
// /mcp/connections/current/code, sent with the kept key
// (mcp_connection_kept_code.go); `leafen connect` by the kept entry's header
// on its standard input with --approved --keep-entry — the one line it
// gives where Claude Code isn't (claudeCodePipe, as with Leafen in Docker),
// and another program told to by its check (agentConnectNext) — or, for
// Claude Code where the command runs, by itself (holdAgentEntryToLife).
// Before, the one line and another program kept the entry with the end it
// had while the question had said another (2026-12-08: "no expiry" asked,
// a year's key kept).

// agentKeepEntryFlags are the flags the command takes to keep an entry.
const agentKeepEntryFlags = " --approved --keep-entry"

// agentKeepEntryNext says how another program holds an entry it keeps to
// the life its person said yes to, run as the command it was given.
func agentKeepEntryNext() string {
	return ", holding its key to the life your person said yes to: run this same command with" + agentKeepEntryFlags + ", that " +
		"header — the whole \"Authorization: Bearer …\" line — on its standard input and never printed (as printf '%s\\n' \"<the " +
		"header>\" | <the command> sends it), which makes nothing new and says how its key's end changed,"
}

// agentKeepDeviceNext says the same for an agent whose request its person
// allowed on their screen: the kept key, sent with the request's
// device_code to its own connection's code route.
func agentKeepDeviceNext() string {
	return `, holding its key to the life your person chose: POST its origin + ` + apiRoot + mcpOwnCodePath + ` with that header ` +
		`and JSON {"device_code": "<device_code>"}, which makes nothing and says how its key's end changed,`
}

// keepAgentEntry keeps the connection whose header comes on in, rather than
// make one: one of the plan's person that reaches all their workspaces and
// that Leafen takes, its key held to the life the plan's question said (a
// year where --expires-in chose none).
func keepAgentEntry(out io.Writer, in io.Reader, app core.App, plan agentConnectPlan, asJSON bool) error {
	line, err := bufio.NewReader(io.LimitReader(in, 4096)).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	header := strings.TrimSpace(line)
	if cut, found := strings.CutPrefix(header, "Authorization:"); found {
		header = strings.TrimSpace(cut)
	}
	token, bearer := strings.CutPrefix(header, "Bearer ")
	key, found, err := findUserKeyBy(app, "token_hash", mcpTokenHash(strings.TrimSpace(token)), "")
	if err != nil {
		return err
	}
	if !bearer || !found || key.OwnerID != plan.OwnerID || !key.AllWorkspaces {
		return errors.New("Leafen doesn't take the key that came on standard input as this connection would be — the account's, in all " +
			"its workspaces —, so nothing was kept: run this same command with --approved alone for a new key")
	}
	if refusal, err := ownMCPConnectionPolicyRefusal(app, key); err != nil {
		return err
	} else if refusal != "" {
		return fmt.Errorf("nothing was kept: %s Run this same command with --approved alone for a new key", refusal)
	}
	ends, endless, err := holdEntryToLife(app, key.ConnectionID, plan.Lifetime)
	if err != nil {
		return err
	}
	message := "Kept the connection whose key came on standard input in place of a new one: nothing new was made." +
		keptKeyLifeWords(ends, endless, "this connection")
	if asJSON {
		answer := map[string]any{"status": "kept", "connectionId": key.ConnectionID, "message": message}
		if ends > 0 {
			answer["expiresAt"] = ends
		}
		return json.NewEncoder(out).Encode(answer)
	}
	_, err = fmt.Fprintln(out, message)
	return err
}
