package app

import (
	"database/sql"
	"errors"
	"strings"
	"unicode"

	"github.com/google/uuid"
)

// What a line names that its file doesn't hold keeps its name as it comes in
// (docs/bundle.md): here it is no copy's, and in a workspace in use it can be
// that of a real database, which a button that came in would then change, put
// away or add to as whoever pressed it. So what a step works on is one of the
// file's own or nothing here: another's is given a name nobody has, and the step
// finds it as it does a database since deleted. A shared part names nothing
// beside itself at all, so there this holds of its links and copies too.

// broughtActsOn are a step's fields that name what it works on by their name
// alone, beside those of the kinds of an archive's lines.
var broughtActsOn = map[string]bool{"rowIds": true, "sourceBlockId": true, "templateId": true, "containerId": true}

// broughtOutsideName is what a line may call something its file doesn't hold.
func broughtOutsideName(db workspaceImportArchiveQueryer, name string, acts bool) (string, error) {
	var shut, share bool
	var of string
	err := db.QueryRow(`SELECT shut, share, import FROM brought_gate WHERE id = 1`).Scan(&shut, &share, &of)
	if errors.Is(err, sql.ErrNoRows) {
		return name, nil
	}
	if err != nil {
		return "", workspaceImportStorageErrorAt(err, "archive-gate")
	}
	if name == "" || !share && !(shut && acts) {
		return name, nil
	}
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte("workspace-import-archive\x00outside\x00"+of+"\x00"+name)).String(), nil
}

// workspaceImportArchiveActionReference remaps what a button's or an
// automation's step works on, or a link a block makes.
func workspaceImportArchiveActionReference(db workspaceImportArchiveQueryer, kinds []string, name string, action bool) (string, error) {
	for _, kind := range kinds {
		var target string
		err := db.QueryRow(`SELECT target_id FROM mappings WHERE source_id = ? AND kind = ?`, name, kind).Scan(&target)
		if err == nil {
			return target, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return "", workspaceImportStorageError(err)
		}
	}
	return broughtOutsideName(db, name, action)
}

// broughtAddress is an address as the page that shows it reads it: without the
// spaces around it, which a browser's own trimming takes to be more than Go's.
func broughtAddress(address string) string {
	return strings.TrimFunc(address, func(letter rune) bool {
		return letter == '\uFEFF' || letter != '\u0085' && unicode.IsSpace(letter)
	})
}
