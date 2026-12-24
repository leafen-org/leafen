package messenger

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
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
	if err != nil || file.Deleted || file.Hidden || area == nil || !sharedWith(ctx, data, file, "S"+strings.ToUpper(fingerprint(key))) {
		http.NotFound(response, request)
		return
	}
	if file.StoredKey == "" {
		// One in a third server's canvas or list at the top of a channel kept
		// here is passed on from there.
		if holders, err := data.MetElsewhere(ctx, file.PK); err != nil || len(holders) == 0 {
			http.NotFound(response, request)
			return
		}
		w.serveHostFile(response, request, file)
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

// forwardFiles shares files in a channel kept elsewhere: each one's bytes go
// to the host's own upload address, and the host shares them, as the person;
// they come back here as the host's files. comment is what is said with them,
// as it was looked over here.
func (w *web) forwardFiles(ctx context.Context, me caller, host store.RemoteServer, channel store.Channel, files []uploadWanted, comment string,
	call *slackapi.Call) (slackapi.Result, error) {
	who := speaker{pk: me.user.PK, id: me.user.ID, name: w.callerName(ctx, me), bot: me.bot != ""}
	going, sent := []putFile{}, []map[string]any{}
	// All of them are looked over before any goes.
	for _, one := range files {
		put, err := w.putFile(ctx, me, one)
		if err == nil {
			err = w.mayGo(ctx, me, channel, put)
		}
		if err != nil {
			return nil, err
		}
		going = append(going, put)
	}
	for _, put := range going {
		bytes, err := put.open()
		if err != nil {
			return nil, err
		}
		id, err := w.upload(ctx, me, host, channel, who, put.name, put.size, bytes)
		bytes.Close()
		if err != nil {
			return nil, err
		}
		sent = append(sent, map[string]any{"id": id, "title": put.title})
	}
	done, err := w.forward(ctx, me, host, channel, "file.complete", map[string]any{"files": sent, "initial_comment": comment,
		"thread_ts": arg(call, "thread_ts"), "reply_broadcast": flag(call, "reply_broadcast")})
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
		// To the conversation too; a server that doesn't know it keeps the reply to its thread.
		Broadcast bool `json:"reply_broadcast"`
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
		args["thread_ts"], args["reply_broadcast"] = asked.ThreadTS, asked.Broadcast
	}
	return w.filesCompleteUpload(ctx, &slackapi.Call{Args: args, As: me, Authed: true})
}
