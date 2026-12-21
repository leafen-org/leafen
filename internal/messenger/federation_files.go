package messenger

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"leafen.org/leafen/internal/filenames"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/servedfiles"
)

// A shared channel's files stay with the server that keeps them: a copy
// keeps each as a file brought over by the same ID, marked as its host's
// ("leafen-host:<server>/<file>"), and opening it fetches its bytes from the
// host, signed, which gives them only to a server a channel it is on is
// shared with.

const hostFilePrefix = "leafen-host:"

// serveHostFile answers a host's file a copy here keeps: its bytes, fetched
// from the host.
func (w *web) serveHostFile(response http.ResponseWriter, request *http.Request, file store.File) {
	data := w.service.Data()
	server, id, _ := strings.Cut(strings.TrimPrefix(file.URL, hostFilePrefix), "/")
	known, err := data.RemoteServerByID(request.Context(), server)
	if err != nil {
		http.NotFound(response, request)
		return
	}
	// Nothing is asked of a host while either address is read on the way: the reader is told why, with the one step.
	if code := w.plainWith(known.Address); code != "" {
		plainServed(response, code)
		return
	}
	bytes := &hostBytes{ask: func(from int64) (*http.Response, error) {
		asked, err := w.signedRequest(request.Context(), data, http.MethodGet, known.Address, "files/"+id, nil)
		if err != nil {
			return nil, err
		}
		if from > 0 {
			asked.Header.Set("Range", fmt.Sprintf("bytes=%d-", from))
		}
		return w.clientFor(request.Context(), data, known.Address).Do(asked)
	}}
	defer bytes.Close()
	var plain hostSaidPlain
	switch err := bytes.begin(); {
	case errors.Is(err, store.ErrNotFound):
		http.NotFound(response, request)
		return
	case errors.As(err, &plain):
		plainServed(response, plain.code)
		return
	case err != nil:
		http.Error(response, "remote_unreachable", http.StatusBadGateway)
		return
	}
	// What it is and whether it opens here or is only saved is this
	// server's to say, as of any file: its host's word for it, which anyone
	// there chose, is no more than a name's ending.
	response.Header().Set("Cache-Control", "private, max-age=3600")
	if err := servedfiles.ServeByAddress(response, request, servedfiles.File{Name: filenames.Kept(file.Name), Type: file.Mimetype}, request.URL.Query().Get("download") != "", bytes); err != nil {
		response.Header().Del("Cache-Control")
		http.Error(response, "remote_unreachable", http.StatusBadGateway)
	}
}

// serveFederatedFile gives another server a file of a channel shared with it.
func (w *web) serveFederatedFile(response http.ResponseWriter, request *http.Request) {
	if w.plainWith("") == plainHere {
		http.Error(response, plainHere, http.StatusForbidden)
		return
	}
	held := w.requestsRooms.hold("")
	_, from, key, err := w.verify(request, held, strangerBody, nil)
	held.letGo()
	if err != nil {
		http.Error(response, "invalid_signature", http.StatusUnauthorized)
		return
	}
	if w.plainWith(from) != "" {
		http.Error(response, plainThere, http.StatusForbidden)
		return
	}
	ctx := request.Context()
	data := w.service.Data()
	w.service.mu.RLock()
	area := w.service.files
	w.service.mu.RUnlock()
	file, err := data.FileByID(ctx, request.PathValue("id"))
	if err != nil || file.Deleted || file.Hidden || file.StoredKey == "" || area == nil {
		http.NotFound(response, request)
		return
	}
	server := "S" + strings.ToUpper(fingerprint(key))
	shares, err := data.FileShares(ctx, file.PK)
	if err != nil {
		http.NotFound(response, request)
		return
	}
	shared := false
	for _, share := range shares {
		if servers, err := data.SharedServers(ctx, share.Conversation); err == nil && slices.ContainsFunc(servers, func(one store.RemoteServer) bool { return one.ID == server }) {
			shared = true
		}
	}
	if !shared {
		http.NotFound(response, request)
		return
	}
	bytes, err := area.Open(ctx, file.StoredKey)
	if err != nil {
		http.NotFound(response, request)
		return
	}
	defer bytes.Close()
	_ = servedfiles.ServeByAddress(response, request, servedfiles.File{Name: filenames.Kept(file.Name), Type: file.Mimetype, Modified: bytes.ModTime()}, false, bytes)
}

// forwardFiles shares uploaded files in a channel kept elsewhere: each one's
// bytes go to the host's own upload address, and the host shares them, as
// the person; they come back here as the host's files.
func (w *web) forwardFiles(ctx context.Context, me caller, host store.RemoteServer, channel store.Channel, files []map[string]any, call *slackapi.Call) (slackapi.Result, error) {
	w.service.mu.RLock()
	area := w.service.files
	w.service.mu.RUnlock()
	if area == nil {
		return nil, slackapi.Refuse("service_unavailable")
	}
	who := speaker{pk: me.user.PK, id: me.user.ID, name: w.callerName(ctx, me), bot: me.bot != ""}
	uploads, sent := []store.Upload{}, []map[string]any{}
	// All of them are looked over before any goes.
	for _, one := range files {
		upload, err := me.data.Upload(ctx, mcpArg(one, "id"))
		if err != nil || upload.User != me.user.PK || upload.StoredKey == "" {
			return nil, slackapi.Refuse("file_not_found")
		}
		mimetype, _ := fileKind(upload.Filename)
		if err := w.mayLeave(ctx, me, channel, sayingFile{key: upload.StoredKey, name: upload.Filename, mimetype: mimetype, size: upload.Length}); err != nil {
			return nil, err
		}
		uploads = append(uploads, upload)
	}
	for at, one := range files {
		upload := uploads[at]
		bytes, err := area.Open(ctx, upload.StoredKey)
		if err != nil {
			return nil, slackapi.Refuse("file_not_found")
		}
		id, err := w.upload(ctx, me, host, channel, who, upload.Filename, upload.Length, bytes)
		bytes.Close()
		if err != nil {
			return nil, err
		}
		sent = append(sent, map[string]any{"id": id, "title": cmpOr(mcpArg(one, "title"), upload.Filename)})
	}
	done, err := w.forward(ctx, me, host, channel, "file.complete", map[string]any{"files": sent, "initial_comment": arg(call, "initial_comment"),
		"thread_ts": arg(call, "thread_ts")})
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"files": done["files"]}, nil
}

// takeUpload gives another server's person an upload address here.
func (w *web) takeUpload(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var asked struct {
		Filename string `json:"filename"`
		Length   string `json:"length"`
	}
	me, _, _, err := w.sharedFrom(ctx, data, key, body, &asked)
	if err != nil {
		return nil, err
	}
	return w.filesGetUploadURL(ctx, &slackapi.Call{Args: map[string]any{"filename": asked.Filename, "length": asked.Length}, As: me, Authed: true})
}

// takeFiles shares another server's person's uploads in a channel kept here.
func (w *web) takeFiles(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var asked struct {
		Files    []map[string]any `json:"files"`
		Comment  string           `json:"initial_comment"`
		ThreadTS string           `json:"thread_ts"`
	}
	me, channel, _, err := w.sharedFrom(ctx, data, key, body, &asked)
	if err != nil {
		return nil, err
	}
	files, _ := json.Marshal(asked.Files)
	args := map[string]any{"files": string(files), "channel_id": channel.ID}
	if asked.Comment != "" {
		args["initial_comment"] = asked.Comment
	}
	if asked.ThreadTS != "" {
		args["thread_ts"] = asked.ThreadTS
	}
	return w.filesCompleteUpload(ctx, &slackapi.Call{Args: args, As: me, Authed: true})
}
