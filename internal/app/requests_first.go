package app

import (
	"context"
	"io"
	"io/fs"
	"time"
)

// Work in the background that takes the processors and the disk for long
// without the write connection — the built-in apps a new server installs as
// it starts, over a hundred megabytes of files fingerprinted and stored
// while its setup screen is open — steps aside for people's requests: before
// each of its files, and each requestYieldPiece of one, it waits while a
// request is worked on (one that holds a turn, request_admission.go) or a
// person's edit is under way (write_lane.go), at most writeLaneYieldMax at a
// time, so it keeps going on a server that is never idle; and while the
// first setup's claim is under way, until it is answered
// (write_lane_first_setup.go). On a slow computer the install took the
// processor and the disk from the setup screen's first reads after its
// claim: 1 to 9 s each while it ran (2026-12-14, Windows without a graphics
// card).

// requestYieldPiece is how much of a file is read between two steps aside.
const requestYieldPiece = 1 << 20

// requestsWorkedOn is how many requests hold a turn now.
func requestsWorkedOn() int {
	return len(requestAdmissionSlots) + len(requestAdmissionSearches)
}

// yieldToRequests waits while the first setup's claim is under way, and
// then while a request is worked on or a person's edit is under way: until
// none is, ctx ends, or writeLaneYieldMax.
func yieldToRequests(ctx context.Context) {
	firstSetup.wait(ctx)
	busy := func() bool { return requestsWorkedOn() > 0 || peopleWriting.Load() > 0 }
	if !busy() {
		return
	}
	deadline := time.Now().Add(writeLaneYieldMax)
	ticker := time.NewTicker(writeLaneYieldPoll)
	defer ticker.Stop()
	for busy() && time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// requestYieldingFS reads source's files stepping aside for people's
// requests (yieldToRequests) before each file it opens and each
// requestYieldPiece read of one. Once ctx ends — the server is stopping — it
// opens and reads nothing more, so work that goes through many files stops
// at the one it is on.
type requestYieldingFS struct {
	ctx    context.Context
	source fs.FS
}

func (yielding requestYieldingFS) Open(name string) (fs.File, error) {
	yieldToRequests(yielding.ctx)
	if err := yielding.ctx.Err(); err != nil {
		return nil, &fs.PathError{Op: "open", Path: name, Err: err}
	}
	file, err := yielding.source.Open(name)
	if err != nil {
		return nil, err
	}
	reading := &requestYieldingFile{File: file, ctx: yielding.ctx}
	// One read from its start again (keepAppPackageFiles) seeks as its source's does.
	if seeker, ok := file.(io.Seeker); ok {
		return &requestYieldingSeekableFile{requestYieldingFile: reading, seeker: seeker}, nil
	}
	return reading, nil
}

func (yielding requestYieldingFS) Stat(name string) (fs.FileInfo, error) {
	return fs.Stat(yielding.source, name)
}

func (yielding requestYieldingFS) ReadDir(name string) ([]fs.DirEntry, error) {
	return fs.ReadDir(yielding.source, name)
}

type requestYieldingFile struct {
	fs.File
	ctx  context.Context
	read int
}

func (file *requestYieldingFile) Read(p []byte) (int, error) {
	if file.read >= requestYieldPiece {
		yieldToRequests(file.ctx)
		file.read = 0
	}
	if err := file.ctx.Err(); err != nil {
		return 0, err
	}
	if len(p) > requestYieldPiece {
		p = p[:requestYieldPiece]
	}
	n, err := file.File.Read(p)
	file.read += n
	return n, err
}

type requestYieldingSeekableFile struct {
	*requestYieldingFile
	seeker io.Seeker
}

func (file *requestYieldingSeekableFile) Seek(offset int64, whence int) (int64, error) {
	return file.seeker.Seek(offset, whence)
}
