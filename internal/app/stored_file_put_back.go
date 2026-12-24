package app

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
)

// putStoredFileBack has write make a stored file of the data folder again,
// at its path there, unless one is there by now. It is there once it is
// whole, or not at all: written beside its place under the name the storage
// gives a file it is still writing (replicaFileWriting).
func putStoredFileBack(app core.App, path string, bytes int64, write func(io.Writer) error) error {
	if err := requireStoredFileRoom(app, bytes); err != nil {
		return err
	}
	target := filepath.Join(app.DataDir(), filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	partial := fmt.Sprintf("%s.%s.tmp", target, security.RandomStringWithAlphabet(16, "0123456789abcdef"))
	defer os.Remove(partial)
	output, err := os.OpenFile(partial, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if err := write(output); err != nil {
		return errors.Join(err, output.Close())
	}
	if err := errors.Join(output.Sync(), output.Close()); err != nil {
		return err
	}
	if _, err := os.Lstat(target); err == nil {
		return nil
	}
	return os.Rename(partial, target)
}
