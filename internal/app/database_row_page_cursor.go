package app

import (
	"encoding/base64"
	"encoding/json"
	"strings"
)

// A row page's body is read a window at a time, each after the block the
// window before ended on, which its cursor names (loadDatabaseRowPageBodyWindow).

type databaseRowPageCursor struct {
	PrincipalID               string `json:"principalId"`
	RowID                     string `json:"rowId"`
	ContainerSnapshotRevision int    `json:"containerSnapshotRevision"`
	AuthorityRevision         int    `json:"authorityRevision"`
	BodySnapshotRevision      int    `json:"bodySnapshotRevision"`
	// After is the last block the window before read.
	After databaseRowPageBlockPlace `json:"after"`
	// SortKey is that block as cursors given before After carried it: its
	// parent, place and ID joined with ':'.
	SortKey string `json:"sortKey,omitempty"`
	Limit   int    `json:"limit"`
}

// databaseRowPageBlockPlace is where a block stands in a body's order: its
// parent, its place among the parent's blocks and its ID, each kept on its
// own. Any of them may hold a ':' — a page an agent wrote keeps its blocks at
// places such as "import:00000049" when it is moved into a database, and a
// copy's blocks are named by its row's ID and their own ("row:block") — so
// the three joined in one text can't be told apart again.
type databaseRowPageBlockPlace struct {
	ParentID string `json:"parentId"`
	Position string `json:"position"`
	ID       string `json:"id"`
}

func encodeDatabaseRowPageCursor(cursor databaseRowPageCursor) (string, error) {
	encoded, err := json.Marshal(cursor)
	if err != nil || len(encoded) > databaseRowPageCursorBytes {
		return "", errDatabaseRowPageCursorInvalid
	}
	return base64.RawURLEncoding.EncodeToString(encoded), nil
}

func decodeDatabaseRowPageCursor(raw, principalID, rowID string, limit int) (databaseRowPageCursor, error) {
	if strings.TrimSpace(raw) == "" {
		return databaseRowPageCursor{
			PrincipalID: principalID, RowID: rowID, Limit: limit,
		}, nil
	}
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil || len(decoded) == 0 || len(decoded) > databaseRowPageCursorBytes {
		return databaseRowPageCursor{}, errDatabaseRowPageCursorInvalid
	}
	cursor := databaseRowPageCursor{}
	if json.Unmarshal(decoded, &cursor) != nil {
		return databaseRowPageCursor{}, errDatabaseRowPageCursorInvalid
	}
	// One given before a cursor kept the three apart, where they can be told apart.
	if parts := strings.Split(cursor.SortKey, ":"); cursor.After.ID == "" && len(parts) == 3 {
		cursor.After = databaseRowPageBlockPlace{ParentID: parts[0], Position: parts[1], ID: parts[2]}
	}
	if cursor.PrincipalID != principalID || cursor.RowID != rowID || cursor.After.ID == "" ||
		cursor.ContainerSnapshotRevision < 0 || cursor.AuthorityRevision < 1 ||
		cursor.BodySnapshotRevision < 0 {
		return databaseRowPageCursor{}, errDatabaseRowPageCursorInvalid
	}
	if cursor.Limit != limit {
		return databaseRowPageCursor{}, refuse(errDatabaseRowPageCursorInvalid, "%s", queryCursorLimitProblem(cursor.Limit, limit))
	}
	return cursor, nil
}
