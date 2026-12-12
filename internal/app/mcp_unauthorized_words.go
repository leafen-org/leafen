package app

import (
	"encoding/json"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"golang.org/x/text/language"
	"golang.org/x/text/language/display"
)

// A call no connection's key admits hears why by whether it carried one: one
// that carried none, that it carries none — not that its key no longer works
// (2026-12-02: an agent that had sent none read "this key or login no longer
// works" and took its access for taken away), one that carried a credential
// of Leafen's for another door, what it is (leafen_credential_kinds.go), one
// whose key its organizations' key policy refuses, the policy's reason
// (mcpKeyPolicyRefusal) — and each how to connect again; one whose person
// their organization's login rule holds, that, refused rather than unknown,
// as it works again unchanged (account_sign_in_rule_keys.go). The screens it names the person, whom the
// call doesn't name, are in English and in the server's language beside
// them (mcpScreenUnnamed).

// writeMCPUnauthorized refuses a call no connection's key admits.
func writeMCPUnauthorized(app core.App, response http.ResponseWriter, request *http.Request) {
	// A key its person's organization's login rule holds works again as it is
	// once its person does what the rule asks: no new sign-in to start.
	if keyHeldBySignInRule(app, bearerToken(request)) {
		response.Header().Del("WWW-Authenticate")
		response.Header().Set("Content-Type", "application/json")
		response.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(response).Encode(map[string]any{"jsonrpc": "2.0", "id": nil, "error": map[string]any{
			"code": -32001, "message": errorCodeAccountFirstStepsRequired + ": this key is held: " + signInRuleKeyRefusal +
				" Left to do: a line to your person saying so.",
		}})
		return
	}
	why := "this key or login no longer works. To connect again without the person opening Leafen, POST "
	token := bearerToken(request)
	if token == "" {
		why = "this call carries no key. Send the key this connection was given, as Authorization: Bearer <key> (an MCP client " +
			"sends it from where its settings keep it); without one, connect: POST "
	} else if kind := leafenCredentialKindOf(app, token); kind == leafenCredentialLogin || kind == leafenCredentialNotionToken {
		why = "this call's token is " + kind.use() + "; this MCP takes a connection's key. To connect without the person opening Leafen, POST "
	} else if refusal := mcpKeyPolicyRefusal(app, token); refusal != "" {
		why = "this key no longer works: " + refusal + " " + keyPolicyRefusalNext(refusal) + " To connect again without the person " +
			"opening Leafen, POST "
	}
	response.Header().Set("Content-Type", "application/json")
	response.WriteHeader(http.StatusUnauthorized)
	_ = json.NewEncoder(response).Encode(map[string]any{"jsonrpc": "2.0", "id": nil, "error": map[string]any{
		"code": -32001,
		"message": errorCodeMCPUnauthorized + ": " + why + apiRoot + mcpDeviceConnectionPath + " on this server with " +
			"{\"name\": \"<your program's name>\"} and do what it says; or ask the person to connect you in Leafen: " +
			mcpScreenUnnamed(app, "connectAgent") + " in the workspace menu, or " + mcpScreenUnnamed(app, "settings", "features", "agents") + ".",
	}})
}

// mcpScreenUnnamed names a screen for a person a call doesn't name: in
// English, and in the server's language beside it where that is another
// Leafen names its screens in — Korean where the server has none chosen, as
// mcpScreen gives them.
func mcpScreenUnnamed(app core.App, names ...string) string {
	code := serverLanguageCode(app)
	switch {
	case code == accountLanguageEn:
		return mcpScreen(accountLanguageEn, names...)
	case code == "" || code == accountLanguageKo || mcpScreenNames[code] == nil:
		return mcpScreen("", names...)
	}
	name := code
	if tag, err := language.Parse(code); err == nil {
		name = display.English.Tags().Name(tag)
	}
	return mcpScreen(accountLanguageEn, names...) + " (" + mcpScreen(code, names...) + " on a " + name + " screen)"
}
