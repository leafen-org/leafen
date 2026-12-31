package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An export is made in one turn of the one runner every export, import and
// copy on the server waits for. What makes it looks, now and then, whether
// anyone still wants it: one canceled stops there, its file thrown away, and
// the next job begins; one the server stops in goes on at the next start,
// from its first page. Its pages look between blocks and rows
// (workspace_export_drawing.go), and its file, whatever its format, at each
// piece written to it and read back: a file of a gigabyte in it, and an
// archive's lines, were gone through to their end before.

// workspaceExportWantedLook is how often an export being made looks at its job.
const workspaceExportWantedLook = 250 * time.Millisecond

// errWorkspaceExportLetGo ends the making of an export nobody waits for any
// more: canceled, or deleted with its workspace.
var errWorkspaceExportLetGo = errors.New("the export is no longer wanted")

// workspaceExportWanted asks for one export; without an app no one stops it.
type workspaceExportWanted struct {
	ctx    context.Context
	app    core.App
	jobID  string
	looked time.Time
	// err is why it stopped, kept: what was made is not to be used.
	err error
}

// wanted is why the export stopped, or stops now.
func (asked *workspaceExportWanted) wanted() error {
	if asked.err == nil {
		asked.look()
	}
	return asked.err
}

// look asks whether the server is stopping or the export was let go of.
func (asked *workspaceExportWanted) look() {
	if asked.app == nil || time.Since(asked.looked) < workspaceExportWantedLook {
		return
	}
	asked.looked = time.Now()
	if asked.err = asked.ctx.Err(); asked.err != nil {
		return
	}
	status := ""
	err := asked.app.DB().NewQuery(`SELECT [[status]] FROM {{leafen_jobs}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": asked.jobID}).Row(&status)
	if errors.Is(err, sql.ErrNoRows) || err == nil && status != durableJobStatusQueued {
		asked.err = errWorkspaceExportLetGo
	}
	// dropped read: unread, the export goes on, and the next look asks again
}

// workspaceExportWantedFile is a file of an export still wanted: what is
// written to it or read from it stops where the export does.
type workspaceExportWantedFile struct {
	*workspaceExportWanted
	file *os.File
}

func (made workspaceExportWantedFile) Write(data []byte) (int, error) {
	if err := made.wanted(); err != nil {
		return 0, err
	}
	return made.file.Write(data)
}

func (made workspaceExportWantedFile) Read(data []byte) (int, error) {
	if err := made.wanted(); err != nil {
		return 0, err
	}
	return made.file.Read(data)
}

// fileSHA256 is a file's SHA-256 and size, read while the export is wanted.
func (asked *workspaceExportWanted) fileSHA256(path string) (string, int64, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer file.Close()
	hasher := sha256.New()
	bytes, err := io.Copy(hasher, workspaceExportWantedFile{asked, file})
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(hasher.Sum(nil)), bytes, nil
}
