package app

import (
	"archive/zip"
	"bufio"
	"errors"
	"io"
)

// What the sending server reads back of the bundle it made — its pages for
// the history it sends, the files its history needs beside them — it reads
// a line at a time as it comes, keeping only what it asks of the line and
// reading past the rest. A page's text document comes on one line, its state
// in hexadecimal, tens of MB for a page edited and emptied many times: read
// whole, as each line was up to 256 MB, the sending server held that line
// once to list the bundle's pages and again to find their files.

// workspaceMoveBundleWindowBytes is how much of a bundle's entry is read
// from the file at once.
const workspaceMoveBundleWindowBytes = 64 << 10

// eachWorkspaceMoveBundleLine has read take each line of a bundle's entry
// as JSON (workspace_move_history_read.go), and says whether the bundle has
// the entry.
func eachWorkspaceMoveBundleLine(bundlePath, entryName string, read func(*workspaceMoveHistoryReader) error) (bool, error) {
	archive, err := zip.OpenReader(bundlePath)
	if err != nil {
		return false, err
	}
	defer archive.Close()
	for _, entry := range archive.File {
		if entry.Name != entryName {
			continue
		}
		reader, err := entry.Open()
		if err != nil {
			return true, err
		}
		defer reader.Close()
		lines := &workspaceMoveHistoryReader{reader: bufio.NewReaderSize(reader, workspaceMoveBundleWindowBytes)}
		for {
			lines.start = lines.at
			next, err := lines.reader.Peek(1)
			if errors.Is(err, io.EOF) {
				return true, nil
			}
			if err != nil {
				return true, err
			}
			if next[0] == '\n' {
				_, _ = lines.byte()
				continue
			}
			if err := read(lines); err != nil {
				return true, err
			}
			if sign, err := lines.sign(); errors.Is(err, io.EOF) {
				return true, nil
			} else if err != nil || sign != '\n' {
				return true, errors.Join(errWorkspaceMoveHistoryLine, err)
			}
		}
	}
	return false, nil
}

// member reads the member key of the JSON object next, as json.Unmarshal
// reads it, past the rest of the object; a null or any other value leaves
// into as it was.
func (lines *workspaceMoveHistoryReader) member(key string, into any) error {
	if null, err := lines.null(); null || err != nil {
		return err
	}
	sign, err := lines.sign()
	if err != nil {
		return errors.Join(errWorkspaceMoveHistoryLine, err)
	}
	_ = lines.back()
	if sign != '{' {
		return lines.skip(nil)
	}
	return lines.object(func(name string) error {
		if name == key {
			return lines.value(into)
		}
		return lines.skip(nil)
	})
}
