package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An export holds what who asked for it reads: a person, or a key of theirs
// with its scope, which an archive's buttons and automations follow
// (settings_sending_steps.go). A workspace move's bundle holds everything, for
// the server it goes to alone.

// moves is whether the export is a workspace move's bundle, which goes only
// from server to server.
func (payload workspaceExportJobPayload) moves() bool {
	return payload.Moves || len(payload.CarriedPrivateOf) > 0
}

// widerExportRefusal is why a key can't take an archive made for a wider one,
// or for its person: it may hold what a step sends and where, which the key
// doesn't read. "" for one it can; every other format names no step.
func widerExportRefusal(app core.App, job storedJob) (string, error) {
	scope, keyed := keyScopeOfApp(app)
	if !keyed || scope >= userKeyScopeStructure {
		return "", nil
	}
	payload := workspaceExportJobPayload{}
	if err := json.Unmarshal([]byte(job.PayloadJSON), &payload); err != nil {
		return "", err
	}
	made, forKey := parseUserKeyScope(payload.KeyScope)
	archive := payload.Format == workspaceExportFormatNativeArchive || payload.Format == workspaceExportFormatPageNativeArchive
	if !archive || forKey && made <= scope {
		return "", nil
	}
	return "This archive holds the settings of buttons and automations, which a key needs the " + userKeyScopeNames[userKeyScopeStructure] +
		" scope to read; this key reaches " + userKeyScopeNames[scope] + ". Export with this key: that archive leaves them out.", nil
}
