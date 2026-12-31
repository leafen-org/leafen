package app

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The old server's side of who could open what (workspace_move_access_lines.go):
// it reads the rows a window at a time and writes them as lines.

const workspaceMoveAccessReadBatch = 1000

// sendAccessTo writes and sends who could open what, what is kept of the
// carried people's imports (workspace_move_imports.go), what the workspace's
// things are named by (workspace_move_identities.go) and what each person
// set for themselves (workspace_move_own_settings.go), and gives what the
// move's last request names of it: the file's digest, or, to a server that
// takes no such file, the lists themselves.
func (out *workspaceMoveOut) sendAccessTo(ctx context.Context, code serverMoveCode, origin, workspaceID, bundlePath string,
	carried []string) (*workspaceMoveAccess, error) {
	written := bundlePath + ".access.ndjson"
	defer os.Remove(written)
	sum, size, err := writeWorkspaceMoveAccessFile(written, func(write func(workspaceMoveAccessLine) error) error {
		if err := writeWorkspaceMoveImports(out.app, workspaceID, carried, write); err != nil {
			return err
		}
		if err := writeWorkspaceMoveIdentities(out.app, workspaceID, write); err != nil {
			return err
		}
		if err := writeWorkspaceMoveOwnSettings(out.app, workspaceID, write); err != nil {
			return err
		}
		return writeWorkspaceMoveAccessLines(out.app, workspaceID, write)
	})
	if err != nil {
		return nil, errors.Join(errors.New("couldn't write who could open what"), err)
	}
	if size == 0 {
		return &workspaceMoveAccess{}, nil
	}
	file, err := os.Open(written)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	response, err := workspaceMoveAsk(ctx, code, origin, http.MethodPut, "/access", file, "application/x-ndjson", 6*time.Hour)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		access, err := collectWorkspaceMoveAccess(out.app, workspaceID)
		return &access, err
	}
	sent := workspaceMoveAccessFile{}
	if response.StatusCode != http.StatusOK || json.NewDecoder(response.Body).Decode(&sent) != nil || sent.SHA256 != sum || sent.Bytes != size {
		return nil, workspaceMoveError(response)
	}
	return &workspaceMoveAccess{File: &workspaceMoveAccessFile{SHA256: sum, Bytes: size}}, nil
}

// writeWorkspaceMoveAccessFile writes the lines produce gives to path and
// gives their SHA-256 and size.
func writeWorkspaceMoveAccessFile(path string, produce func(write func(workspaceMoveAccessLine) error) error) (string, int64, error) {
	temporary := path + ".tmp"
	file, err := os.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return "", 0, err
	}
	defer os.Remove(temporary)
	digest := sha256.New()
	counted := &countingWriter{writer: io.MultiWriter(file, digest)}
	buffered := bufio.NewWriterSize(counted, 1<<20)
	err = produce(func(line workspaceMoveAccessLine) error {
		encoded, err := json.Marshal(line)
		if err == nil {
			_, err = buffered.Write(append(encoded, '\n'))
		}
		return err
	})
	if err == nil {
		err = buffered.Flush()
	}
	if err == nil {
		err = file.Sync()
	}
	if err = errors.Join(err, file.Close()); err != nil {
		return "", 0, err
	}
	if err := os.Rename(temporary, path); err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(digest.Sum(nil)), counted.written, nil
}

// writeWorkspaceMoveAccessLines reads, on the old server, what the move
// carries of who could open what, in the file's order: the many rows a
// window at a time by their key, the few at once.
func writeWorkspaceMoveAccessLines(app core.App, workspaceID string, write func(workspaceMoveAccessLine) error) error {
	people := workspaceMoveAccess{}
	if err := collectWorkspaceMoveGroups(app, workspaceID, &people); err != nil {
		return err
	}
	for index := range people.Groups {
		if err := write(workspaceMoveAccessLine{Group: &people.Groups[index]}); err != nil {
			return err
		}
	}
	for _, user := range people.Restricted {
		if err := write(workspaceMoveAccessLine{Restricted: user}); err != nil {
			return err
		}
	}
	for _, user := range people.Owners {
		if err := write(workspaceMoveAccessLine{Owner: user}); err != nil {
			return err
		}
	}
	if people.TeamspaceSettings != nil {
		if err := write(workspaceMoveAccessLine{TeamspaceSettings: people.TeamspaceSettings}); err != nil {
			return err
		}
	}
	params := dbx.Params{"workspace": workspaceID, "limit": workspaceMoveAccessReadBatch}
	if err := eachWorkspaceMoveAccessWindow(app, `
		SELECT [[id]] AS key, [[teamspace_id]] AS teamspace_id, [[principal_id]] AS user_id,
			CASE WHEN [[principal_type]] = 'group' THEN 'group' ELSE '' END AS principal_type, [[role]] AS role, [[page_role]] AS page_role
		FROM {{leafen_teamspace_members}}
		WHERE [[workspace_id]] = {:workspace} AND [[principal_type]] IN ('user','group') AND [[deleted_at]] = 0 AND [[id]] > {:after}
		ORDER BY [[id]] LIMIT {:limit}`, params, func(row *workspaceMoveAccessRow[workspaceMoveTeamspaceMember]) error {
		return write(workspaceMoveAccessLine{Teamspace: &row.Row})
	}); err != nil {
		return err
	}
	if err := eachWorkspaceMoveAccessWindow(app, `
		SELECT r.[[page_id]] AS key, r.[[page_id]] AS page_id, r.[[teamspace_id]] AS teamspace_id, r.[[owner_role]] AS owner_role,
			r.[[member_role]] AS member_role, r.[[open_role]] AS open_role, r.[[private_owner_id]] != '' AS private_owner
		FROM {{leafen_page_teamspace_roles}} r JOIN {{leafen_pages}} g ON g.[[id]] = r.[[page_id]]
		WHERE r.[[workspace_id]] = {:workspace} AND g.[[workspace]] = {:workspace}
			AND (r.[[private_owner_id]] = '' OR r.[[private_owner_id]] = g.[[private_owner_id]]) AND r.[[page_id]] > {:after}
		ORDER BY r.[[page_id]] LIMIT {:limit}`, params, func(row *workspaceMoveAccessRow[workspaceMovePlaceRoles]) error {
		return write(workspaceMoveAccessLine{PageRole: &row.Row})
	}); err != nil {
		return err
	}
	if err := eachWorkspaceMoveAccessWindow(app, `
		SELECT u.[[page_id]] AS key FROM {{leafen_page_share_unlinks}} u JOIN {{leafen_pages}} g ON g.[[id]] = u.[[page_id]]
		WHERE u.[[workspace_id]] = {:workspace} AND g.[[workspace]] = {:workspace} AND u.[[page_id]] > {:after}
		ORDER BY u.[[page_id]] LIMIT {:limit}`, params, func(row *workspaceMoveAccessRow[struct{}]) error {
		return write(workspaceMoveAccessLine{Unlink: row.Key})
	}); err != nil {
		return err
	}
	rules := workspaceMoveAccess{}
	if err := collectWorkspaceMovePropertyAccess(app, workspaceID, &rules); err != nil {
		return err
	}
	for index := range rules.PropertyAccess {
		if err := write(workspaceMoveAccessLine{Property: &rules.PropertyAccess[index]}); err != nil {
			return err
		}
	}
	if err := eachWorkspaceMoveAccessWindow(app, `
		SELECT p.[[id]] AS key, p.[[page_id]] AS page_id, p.[[principal_type]] AS principal_type, p.[[principal_id]] AS principal_id, p.[[role]] AS role, p.[[makes_pages]] AS makes_pages
		FROM {{leafen_page_permissions}} p JOIN {{leafen_pages}} g ON g.[[id]] = p.[[page_id]]
		WHERE p.[[workspace_id]] = {:workspace} AND g.[[workspace]] = {:workspace}
			AND p.[[principal_type]] IN ('user','email','group','workspace') AND p.[[rule_id]] = '' AND p.[[id]] > {:after}
		ORDER BY p.[[id]] LIMIT {:limit}`, params, func(row *workspaceMoveAccessRow[workspaceMovePermission]) error {
		return write(workspaceMoveAccessLine{Permission: &row.Row})
	}); err != nil {
		return err
	}
	if err := writeWorkspaceMoveRules(app, workspaceID, write); err != nil {
		return err
	}
	if err := writeWorkspaceMoveRequests(app, workspaceID, write); err != nil {
		return err
	}
	public := workspaceMoveAccess{}
	if err := collectWorkspaceMovePublicPages(app, workspaceID, &public); err != nil {
		return err
	}
	for index := range public.Links {
		if err := write(workspaceMoveAccessLine{Link: &public.Links[index]}); err != nil {
			return err
		}
	}
	for index := range public.Sites {
		if err := write(workspaceMoveAccessLine{Site: &public.Sites[index]}); err != nil {
			return err
		}
	}
	for index := range public.Forms {
		if err := write(workspaceMoveAccessLine{Form: &public.Forms[index]}); err != nil {
			return err
		}
	}
	return nil
}

// workspaceMoveAccessRow is a row of one of the windows: its key, and the
// columns of the kind the window reads.
type workspaceMoveAccessRow[T any] struct {
	Key string `db:"key"`
	Row T      `db:"-"`
}

// eachWorkspaceMoveAccessWindow reads a query a window at a time, each after
// the last key the one before gave, its rows read into the kind each takes.
func eachWorkspaceMoveAccessWindow[T any](app core.App, query string, params dbx.Params, each func(*workspaceMoveAccessRow[T]) error) error {
	for after := ""; ; {
		window := dbx.Params{"after": after}
		for name, value := range params {
			window[name] = value
		}
		rows, err := app.DB().NewQuery(query).Bind(window).Rows()
		if err != nil {
			return err
		}
		read, last := 0, ""
		for rows.Next() {
			row := workspaceMoveAccessRow[T]{}
			keyed := struct {
				Key string `db:"key"`
			}{}
			if err := rows.ScanStruct(&row.Row); err != nil {
				_ = rows.Close()
				return err
			}
			if err := rows.ScanStruct(&keyed); err != nil {
				_ = rows.Close()
				return err
			}
			row.Key, last = keyed.Key, keyed.Key
			read++
			if err := each(&row); err != nil {
				_ = rows.Close()
				return err
			}
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return err
		}
		if read < workspaceMoveAccessReadBatch {
			return nil
		}
		after = last
	}
}
