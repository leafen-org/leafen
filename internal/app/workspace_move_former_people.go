package app

import (
	"archive/zip"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"os"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A workspace names people who are in it no more: someone who left made its
// pages, wrote its comments, is mentioned and is held in its people values,
// and here their account still says who they are. The new server has no such
// account, so a move that sent only the workspace's people of today brought
// them as someone unknown. The move sends them too, not paired, and the new
// server keeps them by name as anyone not paired (workspace_import_archive_
// people.go).
//
// Who they are is read from what goes, its bundle and its pages' history:
// every account of this server named there that isn't one of the workspace's
// people. An account named nowhere in them isn't sent: the other server
// learns of no one the workspace doesn't already tell it of. The people it
// invited who aren't in yet are found there the same way
// (workspace_move_invitees.go).

// workspaceMoveAccountIDLength is how long an account's ID is; its letters
// are a to z and 0 to 9.
const workspaceMoveAccountIDLength = 15

// workspaceMoveInviteeIDLength is how long an invitee's is, a UUID.
const workspaceMoveInviteeIDLength = 36

// workspaceMoveNamed finds the accounts that what is written to it names. An
// ID reads verbatim in JSON and in a Ygo update alike, so it is looked for as
// it stands, wherever it is.
type workspaceMoveNamed struct {
	// accounts are this server's and those of the workspace's register of
	// invitees, the people sent anyway left out.
	accounts map[string]workspaceImportPerson
	found    map[string]bool
	tail     []byte
	window   []byte
}

func newWorkspaceMoveNamed(app core.App, workspaceID string, people []workspaceImportPerson) (*workspaceMoveNamed, error) {
	accounts := []struct {
		ID    string `db:"id"`
		Name  string `db:"name"`
		Email string `db:"email"`
	}{}
	// An app's own account is its installation's, which doesn't move.
	if err := app.DB().NewQuery(`SELECT [[user]].[[id]], [[user]].[[name]], lower(` + accountEmailSQL("user") + `) AS [[email]] FROM {{users}} [[user]]
		WHERE NOT ` + integrationAccountSQL("[[user]].[[id]]")).All(&accounts); err != nil {
		return nil, err
	}
	named := &workspaceMoveNamed{accounts: make(map[string]workspaceImportPerson, len(accounts)), found: map[string]bool{}}
	for _, account := range accounts {
		if len(account.ID) == workspaceMoveAccountIDLength {
			named.accounts[account.ID] = workspaceImportPerson{SourceID: account.ID, Name: account.Name, Email: account.Email, Former: true}
		}
	}
	invitees, err := workspaceMoveInviteesOf(app, workspaceID, people)
	if err != nil {
		return nil, err
	}
	for _, invitee := range invitees {
		named.accounts[invitee.SourceID] = invitee
	}
	for _, person := range people {
		delete(named.accounts, person.SourceID)
	}
	return named, nil
}

// people are the accounts found, by ID.
func (named *workspaceMoveNamed) people() []workspaceImportPerson {
	people := make([]workspaceImportPerson, 0, len(named.found))
	for id := range named.found {
		people = append(people, named.accounts[id])
	}
	slices.SortFunc(people, func(left, right workspaceImportPerson) int { return strings.Compare(left.SourceID, right.SourceID) })
	return people
}

// Write looks through the next part of one text; end is where that text ends.
func (named *workspaceMoveNamed) Write(part []byte) (int, error) {
	named.window = append(append(named.window[:0], named.tail...), part...)
	run := 0
	for at, letter := range named.window {
		if letter == '-' && at >= 8 {
			named.invitee(at - 8)
		}
		if letter < '0' || letter > '9' && letter < 'a' || letter > 'z' {
			run = 0
			continue
		}
		if run++; run < workspaceMoveAccountIDLength {
			continue
		}
		if account, known := named.accounts[string(named.window[at+1-workspaceMoveAccountIDLength:at+1])]; known {
			named.found[account.SourceID] = true
		}
	}
	named.tail = append(named.tail[:0], named.window[max(0, len(named.window)-workspaceMoveInviteeIDLength+1):]...)
	return len(part), nil
}

// invitee notes the invitee whose ID starts at from in the window, if one does.
func (named *workspaceMoveNamed) invitee(from int) {
	if from+workspaceMoveInviteeIDLength > len(named.window) || named.window[from+13] != '-' {
		return
	}
	if invitee, known := named.accounts[string(named.window[from:from+workspaceMoveInviteeIDLength])]; known {
		named.found[invitee.SourceID] = true
	}
}

func (named *workspaceMoveNamed) end() { named.tail = named.tail[:0] }

func (named *workspaceMoveNamed) text(value string) {
	_, _ = named.Write([]byte(value))
	named.end()
}

// workspaceMoveNamedHex looks through a bundle's lines: as they stand, and
// what a quoted run of hexadecimal says, which is how a line carries a page's
// text document.
type workspaceMoveNamedHex struct {
	lines, said *workspaceMoveNamed
	quoted      bool
	half        int
	decoded     []byte
}

func (hex *workspaceMoveNamedHex) Write(part []byte) (int, error) {
	_, _ = hex.lines.Write(part)
	hex.decoded = hex.decoded[:0]
	for _, letter := range part {
		digit := -1
		switch {
		case letter >= '0' && letter <= '9':
			digit = int(letter - '0')
		case letter >= 'a' && letter <= 'f':
			digit = int(letter-'a') + 10
		}
		switch {
		case digit < 0:
			if hex.quoted {
				_, _ = hex.said.Write(hex.decoded)
				hex.said.end()
				hex.decoded = hex.decoded[:0]
			}
			hex.quoted, hex.half = letter == '"', -1
		case hex.quoted && hex.half < 0:
			hex.half = digit
		case hex.quoted:
			hex.decoded = append(hex.decoded, byte(hex.half<<4|digit))
			hex.half = -1
		}
	}
	_, _ = hex.said.Write(hex.decoded)
	return len(part), nil
}

// bundle looks through the bundle a move sends.
func (named *workspaceMoveNamed) bundle(path string) error {
	if len(named.accounts) == 0 {
		return nil
	}
	archive, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer archive.Close()
	for _, entry := range archive.File {
		if entry.Name != workspaceExportEntitiesPath {
			continue
		}
		reader, err := entry.Open()
		if err != nil {
			return err
		}
		said := &workspaceMoveNamed{accounts: named.accounts, found: named.found}
		_, err = io.CopyBuffer(&workspaceMoveNamedHex{lines: named, said: said, half: -1}, struct{ io.Reader }{reader}, make([]byte, workspaceMoveBundleWindowBytes))
		named.end()
		if err := errors.Join(err, reader.Close()); err != nil {
			return err
		}
	}
	return nil
}

// history looks through the pages' history a move sends, a line at a time as
// the new server reads it.
func (named *workspaceMoveNamed) history(path string) error {
	if len(named.accounts) == 0 {
		return nil
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	for lines := newWorkspaceMoveHistoryReader(file, 0); ; {
		line, _, err := lines.next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := named.historyLine(line); err != nil {
			return err
		}
	}
}

func (named *workspaceMoveNamed) historyLine(line workspaceMoveHistoryLine) error {
	switch {
	case line.Version != nil:
		named.text(line.Version.ActorID)
	case line.Bookmark != nil:
		named.text(line.Bookmark.AuthorID)
	case line.BlockSpan != nil:
		named.text(line.BlockSpan.Content)
	case line.TextSpan != nil:
		named.text(line.TextSpan.RichText)
	case line.Checkpoint != nil:
		for _, column := range [][]byte{line.Checkpoint.PageJSON, line.Checkpoint.BlocksJSON, line.Checkpoint.StructuralState,
			line.Checkpoint.CollaborationState, line.Checkpoint.DatabasesJSON} {
			if err := named.kept(column); err != nil {
				return err
			}
		}
	case line.Event != nil:
		if err := named.kept(line.Event.Payload); err != nil {
			return err
		}
		if line.Event.Kind != pageHistoryEventGraph && line.Event.Kind != pageHistoryEventCollaboration {
			return nil
		}
		// A change's envelope keeps its update in base64, where no ID reads.
		content, done := pageHistoryContent(line.Event.Payload)
		defer done()
		envelope := struct {
			Update string `json:"update"`
		}{}
		// An update alone, from before envelopes, was looked through above.
		if json.NewDecoder(content).Decode(&envelope) != nil {
			return nil
		}
		_, err := io.Copy(named, base64.NewDecoder(base64.StdEncoding, strings.NewReader(envelope.Update)))
		named.end()
		return err
	}
	return nil
}

// kept looks through a column as history keeps it, as it is unpacked.
func (named *workspaceMoveNamed) kept(stored []byte) error {
	content, done := pageHistoryContent(stored)
	defer done()
	_, err := io.Copy(named, content)
	named.end()
	return err
}
