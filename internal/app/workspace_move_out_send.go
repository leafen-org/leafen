package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The sending steps of a workspace's move (workspace_move_out.go): making
// its bundle and sending its pages' history, each through the new server's
// side of the move. Waiting for the new server to bring it in is
// workspace_move_await.go.

// sendHistoryTo sends the history of the pages a bundle carries to a path of
// the move and gives its SHA-256; "" from a server that doesn't take
// history, which keeps the history its import writes. The accounts the
// history names are noted in named.
func (out *workspaceMoveOut) sendHistoryTo(
	ctx context.Context, code serverMoveCode, origin, path, workspaceID, bundlePath string, named *workspaceMoveNamed,
) (string, error) {
	written := bundlePath + ".history.ndjson"
	defer os.Remove(written)
	sum, size, err := writeWorkspaceMoveHistory(out.app, workspaceID, bundlePath, written)
	if err != nil {
		return "", errors.Join(errors.New("couldn't write the pages' history"), err)
	}
	if size == 0 {
		// No page has history to send: the move goes without.
		return "", nil
	}
	if err := named.history(written); err != nil {
		return "", errors.Join(errors.New("couldn't read the pages' history back"), err)
	}
	file, err := os.Open(written)
	if err != nil {
		return "", err
	}
	defer file.Close()
	response, err := workspaceMoveAsk(ctx, code, origin, http.MethodPut, path, file, "application/x-ndjson", 6*time.Hour)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		out.app.Logger().Warn("workspace move: the new server doesn't take history; it stays here", "workspaceId", workspaceID)
		return "", nil
	}
	sent := struct {
		SHA256 string `json:"sha256"`
		Bytes  int64  `json:"bytes"`
	}{}
	if response.StatusCode != http.StatusOK || json.NewDecoder(response.Body).Decode(&sent) != nil || sent.SHA256 != sum || sent.Bytes != size {
		return "", workspaceMoveError(response)
	}
	return sum, nil
}

// export makes a workspace's bundle as Settings › Export makes one, as
// actor, and waits for it. Beside the pages the actor opens, it carries the
// private pages of the people the move pairs (carried, by their IDs here),
// each to go to their account there. Such a bundle goes only from server to
// server: the actor neither sees it nor downloads it as an export of theirs
// (workspaceExportResponse), as they don't open those pages here.
func (out *workspaceMoveOut) export(ctx context.Context, actorID, workspaceID string, carried []string) (string, error) {
	app := out.app
	options, valid := normalizeWorkspaceExportOptions(workspaceExportFormatNativeArchive, map[string]bool{"includeFiles": true})
	if !valid {
		return "", errors.New("no options for a bundle")
	}
	result := workspaceExportAdmissionResult{}
	err := app.RunInTransaction(func(txApp core.App) error {
		var err error
		result, err = admitWorkspaceExportInTransaction(txApp, workspaceExportAdmissionInput{
			ActorID: actorID, WorkspaceID: workspaceID, Format: workspaceExportFormatNativeArchive,
			Scope: workspaceExportScope{Kind: workspaceExportScopeWorkspace}, Options: options, CarriedPrivateOf: carried,
			RequestID: func(revision string) string {
				return workspaceMoveBundleRequest(txApp, actorID, workspaceID, "workspace-move:"+revision+workspaceMoveCarriedKey(carried))
			},
		})
		return err
	})
	if err != nil || result.IdentityReused {
		return "", errors.Join(errors.New("couldn't start the bundle"), err)
	}
	out.jobs.notify()
	deadline := time.Now().Add(workspaceMoveExportWait)
	for time.Now().Before(deadline) {
		job, err := loadStoredJob(app, result.JobID, actorID)
		if err != nil {
			return "", err
		}
		switch job.Status {
		case workspaceExportStatusCompleted:
			return result.JobID, nil
		case workspaceExportStatusFailed, workspaceExportStatusCancelled:
			return "", errors.New("the bundle failed: " + job.ErrorCode)
		}
		if !waitUnlessStopped(ctx, workspaceMovePoll) {
			return "", ctx.Err()
		}
	}
	return "", errors.New("the bundle took too long")
}

// workspaceMoveBundleRequest is the request a move asks for its bundle
// under, first for a revision of the workspace and the people whose pages
// it carries. A move tried again takes the bundle of that request, being
// made or made — but not one that failed or was cancelled, or whose file is
// gone, which a move tried again would meet at once till the workspace
// changed: it makes the bundle anew under the next request.
func workspaceMoveBundleRequest(app core.App, actorID, workspaceID, first string) string {
	request := first
	for again := 1; ; again++ {
		job, err := loadStoredJobByRequest(app, actorID, request)
		// dropped read: none there or unread, the request goes as it is: its admission reads it again and answers a read that failed
		if err != nil || workspaceMoveBundleUsable(app, job, actorID, workspaceID) {
			return request
		}
		request = first + ":again-" + strconv.Itoa(again)
	}
}

// workspaceMoveBundleUsable says whether a move's bundle asked for before
// can still be sent: one being made, or made whose file opens.
func workspaceMoveBundleUsable(app core.App, job storedJob, actorID, workspaceID string) bool {
	payload := workspaceExportJobPayload{}
	if job.ID != "" && (json.Unmarshal([]byte(job.PayloadJSON), &payload) != nil ||
		payload.Taken == nil && (payload.InventoryCursor != "" || job.Status == workspaceExportStatusCompleted)) {
		// Made, or begun, by a version whose bundles could lack lines of a long body.
		return false
	}
	switch job.Status {
	case workspaceExportStatusFailed, workspaceExportStatusCancelled, durableJobStatusCanceled:
		return false
	case workspaceExportStatusCompleted:
		_, file, err := openWorkspaceExportArtifact(app, job.ID, actorID, workspaceID)
		if err != nil {
			return false
		}
		_ = file.Close()
	}
	return true
}

// workspaceMoveCarriedKey tells apart the bundles of one workspace's
// revision by whose private pages they carry, so a move tried again with
// other pairs makes its own.
func workspaceMoveCarriedKey(carried []string) string {
	if len(carried) == 0 {
		return ""
	}
	sorted := append([]string(nil), carried...)
	sort.Strings(sorted)
	sum := sha256.Sum256([]byte(strings.Join(sorted, "\x00")))
	return ":" + hex.EncodeToString(sum[:8])
}

// workspaceMoveAsk calls the new server's side of the move.
func workspaceMoveAsk(ctx context.Context, code serverMoveCode, origin, method, path string, payload any, contentType string,
	timeout time.Duration) (*http.Response, error) {
	var reader io.Reader
	var length int64 = -1
	switch body := payload.(type) {
	case nil:
	case io.Reader:
		reader = body
		if sized, ok := body.(interface{ Stat() (os.FileInfo, error) }); ok {
			if info, err := sized.Stat(); err == nil {
				length = info.Size()
			}
		}
	default:
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader, length, contentType = bytes.NewReader(raw), int64(len(raw)), "application/json"
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	request, err := http.NewRequestWithContext(ctx, method, origin+apiRoot+"/workspace-move/in/"+code.ID+path, reader)
	if err != nil {
		cancel()
		return nil, err
	}
	if length >= 0 {
		request.ContentLength = length
	}
	request.SetBasicAuth(code.ID, code.Secret)
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(request)
	if err != nil {
		cancel()
		return nil, err
	}
	body := response.Body
	response.Body = struct {
		io.Reader
		io.Closer
	}{body, closerFunc(func() error { defer cancel(); return body.Close() })}
	return response, nil
}
