package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A move's code that a server waits with — a workspace's
// (workspace_move_in.go) or a whole server's (server_move_in.go) — is open
// for the hour after it was made, and the hour holds through a start of the
// server within it. Held in memory alone, the code was gone after any start,
// an update the move itself asks for (the new server older than the old one)
// among them, and the person on the old server had a new one made and handed
// to them again. So a waiting code is kept beside the receiving places (the
// data folder's backups folder, which no backup or replica carries), sealed
// under the key the server seals its other stored secrets with, as an
// invitation's code is (invitation_codes_at_rest.go), and taken up again as
// the server starts, its hour the same. It goes as before: handed over, taken
// back, made anew or past its hour. With the key lost it goes too, and a new
// one is made.

// keptMoveCodeNote is a waiting code as kept: sealed, and whose it is.
type keptMoveCodeNote struct {
	Sealed  string `json:"sealed"`
	OwnerID string `json:"ownerId,omitempty"`
}

// keptMoveCode is a waiting code taken up again.
type keptMoveCode struct {
	code    serverMoveCode
	encoded string
	ownerID string
}

const keptMoveCodeEnding = ".code.json"

func keptMoveCodesFolder(app core.App) string {
	return filepath.Join(app.DataDir(), core.LocalBackupsDirName, serverMoveInDir)
}

// keepMoveCode keeps a waiting code under name.
func keepMoveCode(app core.App, name, encoded, ownerID string) error {
	sealed, err := encryptAdministratorSetting(app, cipherMoveCode, encoded)
	if err != nil {
		return err
	}
	content, err := json.Marshal(keptMoveCodeNote{Sealed: sealed, OwnerID: ownerID})
	if err != nil {
		return err
	}
	return writeFileDurably(keptMoveCodesFolder(app), name+keptMoveCodeEnding, content)
}

// forgetMoveCode lets go of the code kept under name.
func forgetMoveCode(app core.App, name string) {
	_ = os.Remove(filepath.Join(keptMoveCodesFolder(app), name+keptMoveCodeEnding))
}

// keptMoveCodes are the codes kept under names that start with namePrefix
// and still in their hour, by name. One past its hour, or that no longer
// opens, is let go of, gone given its place's ID where it reads.
func keptMoveCodes(app core.App, namePrefix, codePrefix string, now time.Time, gone func(id string)) map[string]keptMoveCode {
	kept := map[string]keptMoveCode{}
	folder := keptMoveCodesFolder(app)
	entries, err := os.ReadDir(folder)
	if err != nil {
		return kept
	}
	for _, entry := range entries {
		name, note := strings.CutSuffix(entry.Name(), keptMoveCodeEnding)
		if !note || entry.IsDir() || !strings.HasPrefix(name, namePrefix) {
			continue
		}
		path := filepath.Join(folder, entry.Name())
		read := keptMoveCodeNote{}
		content, err := os.ReadFile(path)
		if err != nil || json.Unmarshal(content, &read) != nil {
			_ = os.Remove(path)
			continue
		}
		encoded, err := decryptAdministratorSetting(app, read.Sealed)
		code, codeErr := decodeMoveCode(codePrefix, encoded, now)
		if err != nil || codeErr != nil {
			if gone != nil && err == nil && serverMoveIDPattern.MatchString(code.ID) {
				gone(code.ID)
			}
			_ = os.Remove(path)
			continue
		}
		kept[name] = keptMoveCode{code: code, encoded: encoded, ownerID: read.OwnerID}
	}
	return kept
}
