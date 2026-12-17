package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
)

// An installed app of the platform reads a file's bytes as the person it is
// used by (account.Apps' File) the way it makes any request as them
// (person_app_calls.go): under the connection they let it act by, held to
// what they let it use, their key's grade and their organizations' key
// policy, on the one route that hands a file out — the pages' GET
// /files/{id}, which judges the read as it judges theirs: a file of a page
// they can read, not in the trash or being deleted, and none an organization
// keeps from being downloaded. Where the file's organization turned the app
// off in its pages, the app reads none of it there either. The bytes go on
// as the route sends them, a picture or a film never held whole, so a
// file of any size reads where a call's answer stops at 1 MiB.

// errorCodePlatformAppOff answers an app's read of a file its organization
// turned the app off for.
const errorCodePlatformAppOff = "LEAFEN_PLATFORM_APP_OFF"

// personAppFileHeaders are what the answer says of the bytes that go on
// with them: their type, length, name, range and version, and how they may
// be shown.
var personAppFileHeaders = []string{"Accept-Ranges", "Cache-Control", "Content-Disposition", "Content-Length", "Content-Range",
	"Content-Security-Policy", "Content-Type", "ETag", "Last-Modified", "X-Content-Type-Options"}

// fileForPersonApp reads a file's bytes as an app's person.
func fileForPersonApp(ctx context.Context, app core.App, call account.AppCall) (account.AppFile, error) {
	address, err := url.ParseRequestURI(call.Target)
	if err != nil || address.Host != "" || !account.PlainPath(address) || call.Method != http.MethodGet {
		return account.AppFile{}, account.ErrAppNoService
	}
	fileID, found := strings.CutPrefix(address.Path, apiRoot+"/files/")
	if !found || fileID == "" || strings.Contains(fileID, "/") {
		return account.AppFile{}, account.ErrAppNoService
	}
	key, err := personAppCallKey(ctx, app, call, account.AppPages)
	if err != nil {
		return account.AppFile{}, err
	}
	off, err := personAppFileOff(ctx, app, call.App.ID, call.Person.UserID, fileID)
	if err != nil {
		return account.AppFile{}, err
	}
	if off {
		body, _ := json.Marshal(map[string]any{"error": map[string]string{"code": errorCodePlatformAppOff,
			"message": "The organization this file is in turned this app off in its pages."}})
		return account.AppFile{Status: http.StatusForbidden, Header: http.Header{"Content-Type": {"application/json; charset=utf-8"}},
			Body: io.NopCloser(strings.NewReader(string(body)))}, nil
	}
	return streamPersonAppRequest(ctx, app, key, call)
}

// personAppFileOff says the file is in an organization that turned the app
// off in its pages, for a person who can read it there: one they can't read
// is no file to them, which its route answers.
func personAppFileOff(ctx context.Context, app core.App, appID, userID, fileID string) (bool, error) {
	record, err := loadAccessWorkspaceFile(app, fileID)
	if isPermissionDenied(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	organizationID, err := workspaceOrganizationOf(app, record.GetString("workspace"))
	if err != nil || organizationID == "" {
		return false, err
	}
	off, err := platformAppOff(ctx, app, appID, organizationID)
	if err != nil || !off {
		return false, err
	}
	if _, _, err := authorizeWorkspaceFile(app, userID, fileID, permissionWorkspaceRead); isPermissionDenied(err) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	return true, nil
}

// streamPersonAppRequest runs an app's read through the server's router as
// servePersonAppRequest does, and hands its answer on as the route writes
// it: once the route says its status, the bytes go on through a pipe that
// holds none of them. The read ends when its reader closes the body, or
// when ctx ends.
func streamPersonAppRequest(ctx context.Context, app core.App, key userKeyAuthority, call account.AppCall) (account.AppFile, error) {
	routes, _, err := nativeOperationRuntime()
	if err != nil {
		return account.AppFile{}, err
	}
	reader, writer := io.Pipe()
	base, stop := context.WithCancel(withServerInnerRequest(context.WithValue(context.Background(), userKeyInternalContextKey{}, key)))
	// A route waiting on a reader that went is let go as well as stopped.
	unwatch := context.AfterFunc(ctx, func() { stop(); reader.CloseWithError(ctx.Err()) })
	ended := func() { unwatch(); stop(); reader.CloseWithError(context.Canceled) }
	if call.For != nil {
		base = withRequestOrigins(base, call.For)
	}
	base, _ = withPersonAppAsking(base, "")
	request, err := newInnerRequest(base, call.Method, call.Target, nil)
	if err != nil {
		ended()
		return account.AppFile{}, err
	}
	request.RemoteAddr = "127.0.0.1:0"
	for _, name := range personAppCallHeaders {
		if values := call.Header.Values(name); len(values) > 0 {
			request.Header[name] = values
		}
	}
	answer := &personAppFileAnswer{header: http.Header{}, ready: make(chan struct{}), pipe: writer}
	go func() {
		// Nothing a route does here stops the server: a failure is the
		// read's, cut where it came.
		defer func() {
			if recovered := recover(); recovered != nil {
				app.Logger().Error("an app's file read failed", "path", request.URL.Path, "error", recovered)
				answer.WriteHeader(http.StatusInternalServerError)
				writer.CloseWithError(fmt.Errorf("the file's read stopped: %v", recovered))
			}
		}()
		routes.ServeHTTP(answer, request)
		// A route that wrote nothing answered 200 with no bytes.
		answer.WriteHeader(http.StatusOK)
		writer.CloseWithError(base.Err())
	}()
	select {
	case <-answer.ready:
	case <-ctx.Done():
		ended()
		return account.AppFile{}, ctx.Err()
	}
	return account.AppFile{Status: answer.status, Header: answer.sent, Body: &personAppFileBody{reader: reader, end: ended}}, nil
}

// personAppFileAnswer is a route's answer to an app's read, its bytes going
// on as they come.
type personAppFileAnswer struct {
	header http.Header
	once   sync.Once
	// ready closes once status and sent, the headers that go on, are said.
	ready  chan struct{}
	status int
	sent   http.Header
	pipe   *io.PipeWriter
}

func (answer *personAppFileAnswer) Header() http.Header { return answer.header }

func (answer *personAppFileAnswer) WriteHeader(status int) {
	answer.once.Do(func() {
		answer.status, answer.sent = status, http.Header{}
		for _, name := range personAppFileHeaders {
			if values := answer.header.Values(name); len(values) > 0 {
				answer.sent[name] = append([]string(nil), values...)
			}
		}
		close(answer.ready)
	})
}

// Write hands the bytes on, waiting while the reader is behind; once it
// closed the body every write fails, and the route stops there.
func (answer *personAppFileAnswer) Write(data []byte) (int, error) {
	answer.WriteHeader(http.StatusOK)
	return answer.pipe.Write(data)
}

// personAppFileBody is the bytes an app reads; closing it ends the route's
// read.
type personAppFileBody struct {
	reader *io.PipeReader
	end    func()
	closed sync.Once
}

func (body *personAppFileBody) Read(data []byte) (int, error) { return body.reader.Read(data) }

func (body *personAppFileBody) Close() error {
	body.closed.Do(body.end)
	return nil
}
