package app

import (
	"context"
	"io"
	"os"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"golang.org/x/net/webdav"
)

// What a move sends to the server it goes to — a workspace's bundle, its
// pages' history, the files only that history names, who could open what,
// or, for a whole server, its backup's files over WebDAV — can be gigabytes.
// Each is read once, straight from its sender (readBodyOnce), not through
// the copy the router keeps of a body to read it again, and written a window
// at a time, each window given to the disk as it is written
// (pacedSpoolWriter): in a small container, a body copied whole and then
// kept whole stands in its memory as pages still to be written.

// workspaceMoveInBody is a workspace move's body, read once, as far as the
// largest a move takes and one byte more to tell it went past.
func workspaceMoveInBody(event *core.RequestEvent) io.Reader {
	readBodyOnce(event)
	return io.LimitReader(event.Request.Body, workspaceMoveBundleBytes+1)
}

// serverMoveInFolder is a server move's receiving folder: each file the old
// server puts in it is written a window at a time.
type serverMoveInFolder struct {
	webdav.Dir
}

func (folder serverMoveInFolder) OpenFile(ctx context.Context, name string, flag int, perm os.FileMode) (webdav.File, error) {
	opened, err := folder.Dir.OpenFile(ctx, name, flag, perm)
	if err != nil || flag&os.O_TRUNC == 0 {
		return opened, err
	}
	file, ok := opened.(*os.File)
	if !ok {
		return opened, nil
	}
	return serverMoveInFile{File: opened, spool: &pacedSpoolWriter{file: file}}, nil
}

// serverMoveInFile is a file put in a server move's folder, written from its
// start. It holds the file as webdav.File, not *os.File, whose ReadFrom
// would have a copy into it write past its spool.
type serverMoveInFile struct {
	webdav.File
	spool *pacedSpoolWriter
}

func (file serverMoveInFile) Write(data []byte) (int, error) {
	return file.spool.Write(data)
}
