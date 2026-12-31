package app

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
)

// Who could open what goes from the old server as a file of lines, as the
// pages' history does, not in the move's last request: a workspace's shares
// and page roles grow with its pages, and the request has a size it takes
// (2026-12-03: 50,000 shares passed it, and the move stopped at its end,
// said only to have failed). The new server keeps the file beside the bundle, and
// its import's job keeps only where the file is, how far it is read, and
// the public pages to offer again; the limits go in with the pages
// (applyWorkspaceMovePageLimits) and the shares in turns after
// (applyWorkspaceMoveAccessTurn), a window of the file each. An older
// server's request that carries them inline is written to such a file too.
// The lines come in the order they go in: the imports' records, what the
// workspace's things are named by (workspace_move_identities.go), what each
// person set for themselves (workspace_move_own_settings.go), groups, then the people's
// settings — restricted members, owners, teamspace settings — teamspace
// places, page roles, unlinked sharing, property rules, shares, who left
// with rows open to them, what page rules open, the page rules (workspace_move_rules_out.go), what
// people wait for an answer to (workspace_move_requests.go), links, sites and forms.

const (
	workspaceMoveAccessLineBytes  = 64 << 20
	workspaceMoveAccessTurnShares = 2000
	workspaceMoveAccessTurnBytes  = 32 << 20
)

// workspaceMoveAccessFile is where the lines are, and how far the shares'
// turns have read them.
type workspaceMoveAccessFile struct {
	StorageKey string `json:"storageKey,omitempty"`
	SHA256     string `json:"sha256"`
	Bytes      int64  `json:"bytes"`
	Offset     int64  `json:"offset,omitzero"`
}

// workspaceMoveAccessLine is one line of the file: one of these.
type workspaceMoveAccessLine struct {
	// Import is an ended import's record, and ImportItems files of the batch
	// it names (workspace_move_imports.go).
	Import            *workspaceMoveImport            `json:"import,omitempty"`
	ImportItems       *workspaceMoveImport            `json:"importItems,omitempty"`
	Identities        []workspaceMoveIdentity         `json:"identities,omitempty"`
	OwnSettings       *workspaceMoveOwnSettings       `json:"ownSettings,omitempty"`
	Group             *workspaceMoveGroup             `json:"group,omitempty"`
	Restricted        string                          `json:"restricted,omitempty"`
	Owner             string                          `json:"owner,omitempty"`
	TeamspaceSettings *workspaceMoveTeamspaceSettings `json:"teamspaceSettings,omitempty"`
	Teamspace         *workspaceMoveTeamspaceMember   `json:"teamspace,omitempty"`
	PageRole          *workspaceMovePlaceRoles        `json:"pageRole,omitempty"`
	Unlink            string                          `json:"unlink,omitempty"`
	Property          *workspaceMovePropertyAccess    `json:"property,omitempty"`
	Permission        *workspaceMovePermission        `json:"permission,omitempty"`
	LeftPerson        *workspaceMoveLeftPerson        `json:"leftPerson,omitempty"`
	RuleShare         *workspaceMoveRuleShare         `json:"ruleShare,omitempty"`
	PageRule          *workspaceMovePageRule          `json:"pageRule,omitempty"`
	Link              *workspaceMoveLink              `json:"link,omitempty"`
	Site              *workspaceMoveSite              `json:"site,omitempty"`
	Form              *workspaceMoveForm              `json:"form,omitempty"`
}

// eachWorkspaceMoveAccessLine gives the lines of what a move carries from
// the byte from on — a file's, or an older job's lists in the same order —
// each with the offset after it, until yield says to stop.
func eachWorkspaceMoveAccessLine(dataDir string, access *workspaceMoveAccess, from int64,
	yield func(line workspaceMoveAccessLine, next int64) (bool, error)) error {
	if access.File == nil {
		return access.eachListed(func(line workspaceMoveAccessLine) (bool, error) { return yield(line, 0) })
	}
	key := access.File.StorageKey
	if key == "" || filepath.Base(key) != key {
		return workspaceImportStateErrorAt("move-access-key")
	}
	file, err := os.Open(filepath.Join(dataDir, workspaceImportDirectory, key))
	if err != nil {
		return workspaceImportStorageError(err)
	}
	defer file.Close()
	if _, err := file.Seek(from, io.SeekStart); err != nil {
		return workspaceImportStorageError(err)
	}
	reader, offset := bufio.NewReaderSize(file, 1<<20), from
	for {
		raw, err := readWorkspaceMoveAccessLine(reader)
		if errors.Is(err, io.EOF) && len(raw) == 0 {
			return nil
		}
		if err != nil {
			return err
		}
		offset += int64(len(raw))
		line := workspaceMoveAccessLine{}
		if json.Unmarshal(raw, &line) != nil {
			return workspaceImportInvalid("a line of who could open what in the moved workspace isn't one Leafen reads")
		}
		if more, err := yield(line, offset); err != nil || !more {
			return err
		}
	}
}

func readWorkspaceMoveAccessLine(reader *bufio.Reader) ([]byte, error) {
	var line []byte
	for {
		part, err := reader.ReadSlice('\n')
		line = append(line, part...)
		if len(line) > workspaceMoveAccessLineBytes {
			return nil, workspaceImportInvalid("a line of who could open what in the moved workspace is too long")
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if err != nil && len(line) > 0 && errors.Is(err, io.EOF) {
			return nil, workspaceImportInvalid("who could open what in the moved workspace doesn't end with a line")
		}
		return line, err
	}
}

// eachListed gives the lists an older job keeps, or an older server sent,
// as the file's lines.
func (access *workspaceMoveAccess) eachListed(yield func(workspaceMoveAccessLine) (bool, error)) error {
	lines := []workspaceMoveAccessLine{}
	for index := range access.Groups {
		lines = append(lines, workspaceMoveAccessLine{Group: &access.Groups[index]})
	}
	for _, user := range access.Restricted {
		lines = append(lines, workspaceMoveAccessLine{Restricted: user})
	}
	for _, user := range access.Owners {
		lines = append(lines, workspaceMoveAccessLine{Owner: user})
	}
	if access.TeamspaceSettings != nil {
		lines = append(lines, workspaceMoveAccessLine{TeamspaceSettings: access.TeamspaceSettings})
	}
	for index := range access.Teamspaces {
		lines = append(lines, workspaceMoveAccessLine{Teamspace: &access.Teamspaces[index]})
	}
	for index := range access.PageRoles {
		lines = append(lines, workspaceMoveAccessLine{PageRole: &access.PageRoles[index]})
	}
	for _, page := range access.Unlinks {
		lines = append(lines, workspaceMoveAccessLine{Unlink: page})
	}
	for index := range access.PropertyAccess {
		lines = append(lines, workspaceMoveAccessLine{Property: &access.PropertyAccess[index]})
	}
	for index := range access.Permissions {
		lines = append(lines, workspaceMoveAccessLine{Permission: &access.Permissions[index]})
	}
	for index := range access.Links {
		lines = append(lines, workspaceMoveAccessLine{Link: &access.Links[index]})
	}
	for index := range access.Sites {
		lines = append(lines, workspaceMoveAccessLine{Site: &access.Sites[index]})
	}
	for index := range access.Forms {
		lines = append(lines, workspaceMoveAccessLine{Form: &access.Forms[index]})
	}
	for _, line := range lines {
		if more, err := yield(line); err != nil || !more {
			return err
		}
	}
	return nil
}

// writeWorkspaceMoveAccessListed writes an older server's lists as the file.
func writeWorkspaceMoveAccessListed(path string, access *workspaceMoveAccess) (string, int64, error) {
	return writeWorkspaceMoveAccessFile(path, func(write func(workspaceMoveAccessLine) error) error {
		return access.eachListed(func(line workspaceMoveAccessLine) (bool, error) { return true, write(line) })
	})
}
