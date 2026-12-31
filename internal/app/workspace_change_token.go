package app

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
)

var errWorkspaceRefreshTokenInvalid = errors.New(errorCodeWorkspaceChangeProbeInvalid)

type workspaceRefreshTokenPayload struct {
	FormatVersion int                     `json:"formatVersion"`
	Snapshot      workspaceChangeSnapshot `json:"snapshot"`
	// DataEpoch is the history of the server's data the list was read in, ""
	// in a token sealed before 1.0.2.
	DataEpoch string `json:"dataEpoch,omitempty"`
}

// listedSnapshotOf is the workspace's change state a list read with token
// was read at, false for a token that isn't the person's of this workspace,
// or that is of another history of the server's data: a restored server
// counts its changes on from the backup's, so as many made after it as had
// been before would read as nothing changed.
func listedSnapshotOf(app core.App, user *core.Record, workspaceID, token string) (workspaceChangeSnapshot, bool) {
	payload, err := openWorkspaceRefreshToken(user, token)
	if err != nil || payload.Snapshot.WorkspaceID != workspaceID || payload.Snapshot.PrincipalID != user.Id ||
		payload.DataEpoch != "" && payload.DataEpoch != currentDataEpoch(app) {
		return workspaceChangeSnapshot{}, false
	}
	return payload.Snapshot, true
}

func sealWorkspaceRefreshToken(app core.App, user *core.Record, snapshot workspaceChangeSnapshot) (string, error) {
	data, err := json.Marshal(workspaceRefreshTokenPayload{
		FormatVersion: workspaceRefreshTokenFormatVersion,
		Snapshot:      snapshot,
		DataEpoch:     currentDataEpoch(app),
	})
	if err != nil {
		return "", err
	}
	key, err := workspaceRefreshTokenKey(user)
	if err != nil {
		return "", err
	}
	cipher, err := security.Encrypt(data, key)
	if err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString([]byte(cipher))
	if len(token) < 64 || len(token) > maxWorkspaceRefreshTokenBytes {
		return "", errWorkspaceRefreshTokenInvalid
	}
	return token, nil
}

func openWorkspaceRefreshToken(user *core.Record, token string) (workspaceRefreshTokenPayload, error) {
	if len(token) < 64 || len(token) > maxWorkspaceRefreshTokenBytes {
		return workspaceRefreshTokenPayload{}, errWorkspaceRefreshTokenInvalid
	}
	cipher, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return workspaceRefreshTokenPayload{}, errWorkspaceRefreshTokenInvalid
	}
	decodedCipher, err := base64.StdEncoding.DecodeString(string(cipher))
	if err != nil || len(decodedCipher) < 29 {
		return workspaceRefreshTokenPayload{}, errWorkspaceRefreshTokenInvalid
	}
	key, err := workspaceRefreshTokenKey(user)
	if err != nil {
		return workspaceRefreshTokenPayload{}, err
	}
	data, err := security.Decrypt(string(cipher), key)
	if err != nil {
		return workspaceRefreshTokenPayload{}, errWorkspaceRefreshTokenInvalid
	}
	payload := workspaceRefreshTokenPayload{}
	if json.Unmarshal(data, &payload) != nil || payload.FormatVersion != workspaceRefreshTokenFormatVersion ||
		!validWorkspaceChangeSnapshot(payload.Snapshot) {
		return workspaceRefreshTokenPayload{}, errWorkspaceRefreshTokenInvalid
	}
	return payload, nil
}

func workspaceRefreshTokenKey(user *core.Record) (string, error) {
	if user == nil || !user.Collection().IsAuth() {
		return "", errWorkspaceRefreshTokenInvalid
	}
	material := user.TokenKey() + user.Collection().AuthToken.Secret
	if material == "" {
		return "", core.ErrMissingSigningKey
	}
	digest := sha256.Sum256([]byte("leafen-workspace-change-catchup-v1\x00" + material))
	return string(digest[:]), nil
}
