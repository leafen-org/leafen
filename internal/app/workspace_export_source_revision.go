package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// workspaceExportSourceRevision names a workspace's content as it stands, for
// the same export asked for twice to be one, and counts its items.
func workspaceExportSourceRevision(app core.App, authorization workspaceAuthorization) (string, int, error) {
	revision, total, err := workspaceExportRevision(app, authorization.WorkspaceID)
	if err != nil {
		return "", 0, err
	}
	digest := sha256.Sum256([]byte(
		authorization.WorkspaceID + "\x00" + authorization.OwnerID + "\x00" +
			authorization.Workspace.GetString("name") + "\x00" + authorization.Workspace.GetString("updated") + "\x00" +
			jsonNumber64(revision) + "\x00" + jsonNumber(total),
	))
	return hex.EncodeToString(digest[:]), total, nil
}

func jsonNumber(value int) string {
	encoded, _ := json.Marshal(value)
	return string(encoded)
}

func jsonNumber64(value int64) string {
	encoded, _ := json.Marshal(value)
	return string(encoded)
}
