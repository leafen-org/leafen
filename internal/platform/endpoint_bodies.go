package platform

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"leafen.org/leafen/internal/appengine"
	"leafen.org/leafen/internal/datafiles"
)

// Large bodies through an app's endpoints, as a page plugin's go through
// files, never into the worker whole: a body past a megabyte — or any body
// of a method the endpoint names in fileBodies, a file server's uploads — is
// kept as a file for the run, up to 32 MB, and the action is told bodyFile
// {size} in place of body. It reads the file in parts with leafen_body_read
// {offset, length}, up to a megabyte a call, keeping what it needs where it
// keeps things, and the file goes as the run ends. 32 MB — the server's own
// limit of a request's body — is what a run reads within its time
// (timeoutSeconds, a minute at most): a page plugin keeps a
// larger body as a file in its organization's workspace, which an app on
// the platform reaches once it has a workspace of its own there.

const (
	endpointFileBytes = 32 << 20
	bodyReadBytes     = 1 << 20
	// bodiesFolder holds the bodies of the runs under way, the platform's own
	// in the data folder's scratch folder, which no backup or replica carries.
	bodiesFolder = "endpoint-bodies"
)

var errBodyTooLarge = errors.New("the body is larger than an endpoint takes")

// keptBody is a request's body kept for its run.
type keptBody struct {
	path string
	size int64
}

// keepBody writes a body to a file of its own: first, what was read of it,
// then the rest of the request.
func (service *Service) keepBody(first []byte, rest io.Reader) (*keptBody, error) {
	folder := datafiles.Scratch(service.folder, bodiesFolder)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return nil, err
	}
	sweepBodies(folder)
	file, err := os.CreateTemp(folder, "body-*")
	if err != nil {
		return nil, err
	}
	kept := &keptBody{path: file.Name()}
	written, err := io.Copy(file, io.LimitReader(io.MultiReader(bytes.NewReader(first), rest), endpointFileBytes+1))
	if closed := file.Close(); err == nil {
		err = closed
	}
	if err == nil && written > endpointFileBytes {
		err = errBodyTooLarge
	}
	if err != nil {
		kept.drop()
		return nil, err
	}
	kept.size = written
	return kept, nil
}

// drop removes the body's file.
func (kept *keptBody) drop() {
	_ = os.Remove(kept.path)
}

// read is leafen_body_read {offset, length} for the run the body came with:
// {data} in base64, up to a megabyte, and whether the file ends there.
func (kept *keptBody) read() appengine.HostFunc {
	return func(_ context.Context, payload []byte) ([]byte, error) {
		asked := struct {
			Offset int64 `json:"offset"`
			Length int64 `json:"length"`
		}{}
		if err := json.Unmarshal(payload, &asked); err != nil || asked.Offset < 0 || asked.Length < 0 {
			return nil, saysNo(reasonRequest, `leafen_body_read takes {"offset", "length"}`)
		}
		length := min(asked.Length, bodyReadBytes, max(kept.size-asked.Offset, 0))
		data := make([]byte, length)
		if length > 0 {
			file, err := os.Open(kept.path)
			if err != nil {
				return nil, err
			}
			defer file.Close()
			if _, err := file.ReadAt(data, asked.Offset); err != nil && !errors.Is(err, io.EOF) {
				return nil, err
			}
		}
		return json.Marshal(map[string]any{"data": base64.StdEncoding.EncodeToString(data), "end": asked.Offset+length >= kept.size})
	}
}

// noBody is leafen_body_read in a run that came with no body file.
func noBody(context.Context, []byte) ([]byte, error) {
	return nil, saysNo(reasonRequest, "leafen_body_read is for an endpoint's run told bodyFile")
}

// dropBodiesBeside removes the folder bodies were kept in before, beside the
// data, where backups and the replica carried them: what a server stopped
// mid-run left there. Nothing keeps a body there now.
func dropBodiesBeside(dataDir string) {
	_ = os.RemoveAll(filepath.Join(dataDir, bodiesFolder))
}

// sweepBodies removes the files of runs a stopped server left, a day on.
func sweepBodies(folder string) {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if info, err := entry.Info(); err == nil && time.Since(info.ModTime()) > 24*time.Hour {
			_ = os.Remove(filepath.Join(folder, entry.Name()))
		}
	}
}
