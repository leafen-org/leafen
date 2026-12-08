//go:build (darwin && !ios) || windows

package main

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"leafen.org/leafen/internal/app"
)

// Fetching a new version for the updater (updater_switch.go): the file the
// list names, checked by size and SHA-256 and unpacked; on macOS then checked
// against the system's own checks of who made it (verifyPublisher,
// update_publisher_*.go).

// fetchVerified downloads a file and checks its size and SHA-256 against
// the list, telling `received` the bytes it has so far as they come.
func fetchVerified(ctx context.Context, client *http.Client, asset *app.DesktopAsset, path string, received func(int64)) error {
	download := *client
	download.Timeout = 30 * time.Minute
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, asset.URL, nil)
	if err != nil {
		return err
	}
	response, err := download.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("the new version didn't download (%d)", response.StatusCode)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	digest := sha256.New()
	written, err := io.Copy(io.MultiWriter(file, digest, &byteCount{report: received}), io.LimitReader(response.Body, min(asset.Size, updateMaxBytes)+1))
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if written != asset.Size || !strings.EqualFold(hex.EncodeToString(digest.Sum(nil)), asset.SHA256) {
		return errors.New("the new version's file isn't the one the list names")
	}
	return nil
}

// byteCount tells how many bytes have gone through it so far.
type byteCount struct {
	total  int64
	report func(int64)
}

func (count *byteCount) Write(chunk []byte) (int, error) {
	count.total += int64(len(chunk))
	if count.report != nil {
		count.report(count.total)
	}
	return len(chunk), nil
}

// unpackUpdate opens a downloaded zip into the new app: the macOS bundle or
// the Windows program folder, the zip's one top folder.
func unpackUpdate(download, into string) (string, error) {
	if err := os.MkdirAll(into, 0o700); err != nil {
		return "", err
	}
	archive, err := zip.OpenReader(download)
	if err != nil {
		return "", err
	}
	defer archive.Close()
	top := ""
	// Links are made last, so no file is written through one, and only to
	// places inside the app.
	type link struct{ path, target string }
	links := []link{}
	inside := filepath.Clean(into) + string(os.PathSeparator)
	for _, entry := range archive.File {
		// A zip names its folders with "/"; one made by an older Windows
		// tool with "\\".
		entryName := strings.ReplaceAll(entry.Name, "\\", "/")
		// The Finder's and ditto's zips keep file metadata beside the app.
		if strings.HasPrefix(entryName, "__MACOSX/") || strings.HasPrefix(filepath.Base(entryName), "._") {
			continue
		}
		name := filepath.Clean(filepath.FromSlash(entryName))
		if !filepath.IsLocal(name) {
			return "", errors.New("the new version's zip leaves its folder")
		}
		first := strings.Split(filepath.ToSlash(name), "/")[0]
		if top == "" {
			top = first
		} else if top != first {
			return "", errors.New("the new version's zip holds more than one app")
		}
		path := filepath.Join(into, name)
		if entry.FileInfo().IsDir() {
			if err := os.MkdirAll(path, 0o755); err != nil {
				return "", err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return "", err
		}
		if entry.Mode()&os.ModeSymlink != 0 {
			reader, err := entry.Open()
			if err != nil {
				return "", err
			}
			target, err := io.ReadAll(io.LimitReader(reader, 4096))
			reader.Close()
			if err != nil {
				return "", err
			}
			if filepath.IsAbs(string(target)) || !strings.HasPrefix(filepath.Join(filepath.Dir(path), string(target)), inside) {
				return "", errors.New("the new version's zip links outside its folder")
			}
			links = append(links, link{path: path, target: string(target)})
			continue
		}
		reader, err := entry.Open()
		if err != nil {
			return "", err
		}
		// Each file stays writable for its owner, so a later switch can move
		// or remove it: on Windows a file without that bit is read-only.
		file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, entry.Mode().Perm()|0o200)
		if err == nil {
			_, err = io.Copy(file, reader)
			if closeErr := file.Close(); err == nil {
				err = closeErr
			}
		}
		reader.Close()
		if err != nil {
			return "", err
		}
	}
	if top == "" {
		return "", errors.New("the new version's zip is empty")
	}
	for _, each := range links {
		if err := os.Symlink(each.target, each.path); err != nil {
			return "", err
		}
	}
	return filepath.Join(into, top), nil
}
