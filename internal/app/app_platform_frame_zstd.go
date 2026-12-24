//go:build !leafen_noapps

package app

import (
	"bytes"
	"io"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/appframe"
	"leafen.org/leafen/internal/keptzstd"
)

// A package may keep a large file zstd-compressed beside the name it is read
// at (internal/keptzstd): the Office Editor keeps its engines' WebAssembly so.
// The frame answers that name from it — the bytes kept to a browser that
// unpacks zstd, else unpacked, gzipped where the browser takes gzip: from the
// copy kept of it once there is one (app_platform_frame_gzip.go), till then
// as they go. The list of the version's sizes (app_platform_frame_sizes.go)
// names the kept file, which no frame reads by its own name.

// findAppKeptFile is the file a version keeps compressed for path, with the
// type of the file it stands for; sql.ErrNoRows where there is none.
func findAppKeptFile(app core.App, packageHash, path string) (storedAppPackageFile, bool, error) {
	file, err := findAppPackageFile(app, packageHash, path+keptzstd.Ending)
	if err != nil {
		return file, false, err
	}
	file.ContentType = appContentType(path)
	return file, true, nil
}

// sendAppFrameKept sends a kept file as the file it stands for, the frame's
// headers already set.
func sendAppFrameKept(event *core.RequestEvent, file storedAppPackageFile, filePath string) error {
	open := func() (io.ReadCloser, error) {
		if file.inRow() {
			return io.NopCloser(bytes.NewReader(file.Data)), nil
		}
		fsys, reader, err := openAppPackageFile(event.App, file)
		if err != nil {
			return nil, err
		}
		return keptReader{reader, func() { _ = fsys.Close() }}, nil
	}
	head, err := open()
	if err != nil {
		return event.NoContent(failedStatus(event, http.StatusInternalServerError, errorCodeAppPlatformFailed, err))
	}
	unpacked, err := keptzstd.UnpackedSize(head)
	_ = head.Close()
	if err != nil {
		return event.NoContent(failedStatus(event, http.StatusInternalServerError, errorCodeAppPlatformFailed, err))
	}
	w, request := event.Response, event.Request
	keptzstd.Serve(w, request, keptzstd.Kept{Open: open, Size: file.Size, Unpacked: unpacked}, file.ContentType, func(kept keptzstd.Kept) bool {
		if !appframe.GzipWanted(w, request, file.ContentType, filePath) {
			return false
		}
		if !file.inRow() {
			if sent, asPlain, err := sendAppFrameGzipCopy(event, file.SHA256); sent || asPlain {
				if err != nil {
					panic(http.ErrAbortHandler)
				}
				return sent
			}
			queueAppFrameGzip(event.App, file, kept.Unpacked)
		}
		body, err := kept.Unpacking()
		if err != nil {
			return false
		}
		defer body.Close()
		if err := sendFrameGzipping(w, request, body); err != nil {
			// The status line went out: what stops short ends as a broken answer.
			panic(http.ErrAbortHandler)
		}
		return true
	})
	return nil
}

// keptReader closes the file storage it reads from with itself.
type keptReader struct {
	io.ReadCloser
	done func()
}

func (reader keptReader) Close() error {
	err := reader.ReadCloser.Close()
	reader.done()
	return err
}
