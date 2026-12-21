package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"leafen.org/leafen/internal/filenames"
	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A file coming in: its address (files.getUploadURLExternal), its bytes
// there, and the file made and shared (files.completeUploadExternal).

func (w *web) filesGetUploadURL(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	// A file is named by the end of a path it is given by, as Slack's is, and
	// keeps what shows of that name by the rule every file name is kept by
	// (filenames.Kept): a name of nothing that shows names nothing.
	name := filenames.Kept(filenames.Base(arg(call, "filename")))
	if name == "" || utf8.RuneCountInString(name) > 255 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	length, err := strconv.ParseInt(arg(call, "length"), 10, 64)
	if err != nil || length < 0 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	// A file of nothing, as Slack's: its length is missing.
	if length == 0 {
		return nil, slackapi.Refuse("missing_argument")
	}
	// One larger than the most a file may hold is refused by Slack's name for it.
	if length > maxFileSize {
		return nil, slackapi.Refuse("file_upload_size_restricted")
	}
	alt, err := altArg(arg(call, "alt_txt"))
	if err != nil {
		return nil, err
	}
	id, err := ids.New(ids.File)
	if err != nil {
		return nil, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.StartUpload(id, me.user.PK, name, length, w.now()); err != nil || alt == "" {
			return err
		}
		return writer.SetUploadAlt(id, alt)
	}); err != nil {
		return nil, err
	}
	until := w.now().Add(time.Hour).Unix()
	sig, err := w.sign(ctx, "upload:"+id, until)
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"upload_url": fmt.Sprintf("%supload/%s?exp=%d&sig=%s", Prefix, id, until, sig), "file_id": id}, nil
}

// serveUpload takes an upload's bytes at its signed address: raw, or a
// form's "file", exactly as many as its length said.
func (w *web) serveUpload(response http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	id := request.PathValue("id")
	plain := func(status int, words string) {
		response.Header().Set("Content-Type", "text/plain; charset=utf-8")
		response.WriteHeader(status)
		_, _ = io.WriteString(response, words)
	}
	if request.Method != http.MethodPost && request.Method != http.MethodPut {
		plain(http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	data := w.service.Data()
	w.service.mu.RLock()
	area := w.service.files
	w.service.mu.RUnlock()
	if data == nil || area == nil {
		plain(http.StatusServiceUnavailable, "service_unavailable")
		return
	}
	if !w.signedOK(ctx, "upload:"+id, request.URL.Query()) {
		plain(http.StatusForbidden, "invalid_signature")
		return
	}
	upload, err := data.Upload(ctx, id)
	if err != nil || upload.StoredKey != "" {
		plain(http.StatusNotFound, "upload_not_found")
		return
	}
	body := io.Reader(http.MaxBytesReader(response, request.Body, upload.Length+64<<10))
	if media, params, err := mime.ParseMediaType(request.Header.Get("Content-Type")); err == nil && media == "multipart/form-data" {
		// A part's header is read whatever control byte its file's name holds.
		reader := multipart.NewReader(filenames.ReadableParts(body, params["boundary"]), params["boundary"])
		for {
			part, err := reader.NextPart()
			if err != nil {
				plain(http.StatusBadRequest, "no_file_data")
				return
			}
			// Slack's own libraries call it "body", others "file".
			if part.FormName() == "file" || part.FormName() == "body" || part.FileName() != "" {
				body = part
				break
			}
		}
	}
	stored, err := area.Put(ctx, body, upload.Length)
	if err != nil {
		plain(http.StatusBadRequest, "upload_failed")
		return
	}
	kept := false
	if err := data.Write(ctx, func(writer *store.Writer) error {
		kept, err = writer.Uploaded(id, stored.Key)
		return err
	}); err != nil || !kept {
		_ = area.Delete(context.WithoutCancel(ctx), stored.Key)
		plain(http.StatusConflict, "upload_failed")
		return
	}
	plain(http.StatusOK, fmt.Sprintf("OK - %d", stored.Size))
}

// fileKinds are what a file's name says it is: its mimetype and Slack's
// short type.
func fileKind(name string) (string, string) {
	extension := strings.ToLower(strings.TrimPrefix(path.Ext(name), "."))
	mimetype := mediaTypes[extension]
	if mimetype == "" {
		mimetype = mime.TypeByExtension("." + extension)
	}
	if semicolon := strings.IndexByte(mimetype, ';'); semicolon >= 0 {
		mimetype = mimetype[:semicolon]
	}
	if mimetype == "" {
		mimetype = "application/octet-stream"
	}
	filetype := extension
	switch {
	case extension == "":
		filetype = "binary"
	case extension == "txt":
		filetype = "text"
	case extension == "jpeg":
		filetype = "jpg"
	}
	return mimetype, filetype
}

func (w *web) filesCompleteUpload(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	var wanted []struct {
		ID    string `json:"id"`
		Title string `json:"title"`
		// Alt is what a picture shows, in words, as its file details give it
		// on the way (alt_txt — the upload's own stays without it).
		Alt *string `json:"alt_txt"`
		// Media and Thumb come with a clip recorded in the messenger.
		Media *clipMedia `json:"media"`
		Thumb string     `json:"thumb"`
	}
	raw, _ := call.Args["files"].(string)
	if raw == "" {
		if list, ok := call.Args["files"]; ok {
			encoded, _ := json.Marshal(list)
			raw = string(encoded)
		}
	}
	if err := json.Unmarshal([]byte(raw), &wanted); err != nil || len(wanted) == 0 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if len(wanted) > mostFiles {
		return nil, slackapi.Refuse("too_many_files")
	}
	var channel store.Channel
	shared := arg(call, "channel_id") != ""
	thread := int64(0)
	if shared {
		call.Args["channel"] = arg(call, "channel_id")
		if channel, err = w.conversation(ctx, me, call); err != nil {
			return nil, err
		}
		if channel.Archived {
			return nil, slackapi.Refuse("is_archived")
		}
		if !channel.IsMember {
			return nil, slackapi.Refuse("not_in_channel")
		}
		if channel.ExtShared {
			if err := w.refuseAcross(ctx, me, me.workspace.ID, "files"); err != nil {
				return nil, err
			}
		}
		if text := arg(call, "thread_ts"); text != "" {
			var ok bool
			if thread, ok = store.ParseTS(text); !ok {
				return nil, slackapi.Refuse("invalid_thread_ts")
			}
		}
	}
	blocks, _, err := blocksArg(call)
	if err != nil {
		return nil, err
	}
	// The words that come with them are said as any.
	said, seen := saying{text: arg(call, "initial_comment"), blocks: blocks, marks: store.MarkFile, thread: thread}, caught{}
	if shared {
		// Sent again by a person's own screen that lost the answer, as any message is (postAs).
		said.client = arg(call, "client_msg_id")
		if said.once = said.client != "" && me.app == "" && call.Person.App.ID == ""; said.once {
			if answer, err := w.saidAlready(ctx, me, channel, said.client, false); answer != nil || err != nil {
				return answer, err
			}
		}
		if seen, err = w.maySay(ctx, me, channel, &said); err != nil {
			return nil, err
		}
		// A channel kept by another server takes files through it.
		if host, elsewhere := w.hostElsewhere(ctx, me.data, channel); elsewhere {
			if seen.hidden {
				return nil, w.refuseCaught(ctx, me, seen)
			}
			sent := []map[string]any{}
			for _, one := range wanted {
				sent = append(sent, map[string]any{"id": one.ID, "title": one.Title})
			}
			answer, err := w.forwardFiles(ctx, me, host, channel, sent, call)
			if err != nil {
				return nil, err
			}
			return answer, w.noteCaught(ctx, me, seen, 0)
		}
		seen.over(&said)
	}
	now := w.now()
	files := []store.File{}
	var ts int64
	dropped := ""
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		for _, one := range wanted {
			upload, err := me.data.Upload(ctx, one.ID)
			if err != nil {
				return slackapi.Refuse("file_not_found")
			}
			mimetype, filetype := fileKind(upload.Filename)
			file, err := writer.CompleteUpload(one.ID, me.user.PK, me.workspace.Org, filenames.Kept(one.Title), mimetype, filetype, now)
			if errors.Is(err, store.ErrNotFound) {
				return slackapi.Refuse("file_not_found")
			}
			if errors.Is(err, store.ErrNotUploaded) {
				return slackapi.Refuse("file_upload_not_complete")
			}
			if err != nil {
				return err
			}
			if one.Media != nil {
				if err := keepClip(writer, &file, *one.Media, one.Thumb); err != nil {
					return err
				}
			}
			if one.Alt != nil {
				if file.Alt, err = altArg(*one.Alt); err != nil {
					return err
				}
				if err := writer.SetFileAlt(file.PK, file.Alt); err != nil {
					return err
				}
			}
			files = append(files, file)
		}
		if !shared {
			return nil
		}
		message := said.message(me, channel)
		message.At, message.Bot = now, ""
		var err error
		if ts, err = writer.Post(message); err != nil {
			return err
		}
		if err := seen.note(writer, ts); err != nil {
			return err
		}
		for _, file := range files {
			if err := writer.ShareFile(file.PK, channel.PK, ts, me.user.PK, now); err != nil {
				return err
			}
		}
		// What was sent from a place was its draft, as on Slack.
		if dropped, err = writer.DropDraftAt(me.user.PK, channel.PK, thread, now); err != nil {
			return err
		}
		return writer.ReadOwn(channel.PK, me.user.PK, thread, ts)
	})
	if errors.Is(err, store.ErrNoThread) {
		return nil, slackapi.Refuse("thread_not_found")
	}
	if errors.Is(err, store.ErrSentAlready) {
		return w.saidAlready(ctx, me, channel, said.client, false)
	}
	if err != nil {
		return nil, err
	}
	if dropped != "" {
		w.live.Send([]string{me.account.UserID}, draftDeleted(dropped))
	}
	people := map[int64]store.Person{me.user.PK: {PK: me.user.PK, ID: me.user.ID}}
	objects := []map[string]any{}
	// The message as it stands, for the person's screen that gave it its ID.
	var stands any
	for _, file := range files {
		objects = append(objects, w.fileObject(ctx, file, people))
		// Told to its uploader alone, as Slack's: an app hears it by their
		// token, or as the bot that uploaded it, where it was uploaded.
		w.live.Send([]string{me.account.UserID}, realtime.Event{"type": "file_created", "file_id": file.ID, "file": map[string]any{"id": file.ID},
			"user_id": me.user.ID, "event_ts": store.TS(w.now().UnixMicro()), selfKey: me.user.ID, placesKey: []string{me.workspace.ID}})
	}
	if shared {
		posted, err := me.data.Message(ctx, channel.PK, ts)
		if err != nil {
			return nil, err
		}
		message := w.messageWithFiles(ctx, posted, people, me.workspace.ID)
		w.sendMessage(ctx, me, channel, message)
		if said.once {
			stands = message
		}
		for _, file := range files {
			w.tellFileShared(ctx, me, channel, file.ID, me.user.ID)
		}
		w.tellCaught(ctx, me, seen)
	}
	answer := slackapi.Result{"files": objects}
	if stands != nil {
		answer["message"] = stands
	}
	return answer, nil
}
