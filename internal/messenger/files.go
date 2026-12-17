package messenger

import (
	"context"
	"errors"
	"io"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Files, as Slack's Web API takes them now: files.getUploadURLExternal
// gives an address for a file's bytes (its name and length said first),
// the bytes go there by POST (raw, or a form's "file"), and
// files.completeUploadExternal makes them files — shared in a conversation
// as one message with its first words, in a thread too, when it names one.
// files.info and files.delete read and delete one. A file's bytes are read
// at an address signed for a while (url_private), the messenger's own
// screens loading it as a picture; what isn't a picture a browser shows
// safely comes as a download.

// UploadMost is the most an upload's request may carry: a file of the
// largest size and the form around it. The server's own limit on a request's
// body must let it through (its routes' body limits).
const UploadMost = maxFileSize + 64<<10

// maxFileSize is the most a file may hold, as Slack's.
const maxFileSize = 1 << 30

// linkLife is how long a file's signed address opens it.
const linkLife = 6 * time.Hour

func (w *web) registerFiles(api *slackapi.API) {
	api.Handle("files.getUploadURLExternal", changing(w.filesGetUploadURL))
	api.Handle("files.completeUploadExternal", changing(w.filesCompleteUpload))
	api.Handle("files.edit", changing(w.filesEdit))
	api.Handle("files.info", reading(w.filesInfo))
	api.Handle("files.delete", changing(w.filesDelete))
	api.Handle("files.list", reading(w.filesList))
	api.Handle("files.addresses", reading(w.filesAddresses))
	api.Handle("conversations.links", reading(w.conversationsLinks))
	w.registerRemoteFiles(api)
}

// fileObject writes a file as Slack's Web API does.
// tellFileShared tells those who read a conversation a file was shared
// there, as Slack's file_shared.
func (w *web) tellFileShared(ctx context.Context, me caller, channel store.Channel, file, by string) {
	w.tellChannel(ctx, me, channel, realtime.Event{"type": "file_shared", "channel_id": channel.ID, "file_id": file, "user_id": by,
		"file": map[string]any{"id": file}, "event_ts": store.TS(w.now().UnixMicro())})
}

func (w *web) fileObject(ctx context.Context, file store.File, people map[int64]store.Person) map[string]any {
	object := map[string]any{"id": file.ID, "created": file.CreatedAt, "timestamp": file.CreatedAt}
	if file.Deleted {
		object["mode"] = "tombstone"
		return object
	}
	object["name"] = file.Name
	object["title"] = file.Title
	if file.Alt != "" {
		object["alt_txt"] = file.Alt
	}
	object["mimetype"] = file.Mimetype
	object["filetype"] = file.Filetype
	object["pretty_type"] = strings.ToUpper(file.Filetype)
	object["size"] = file.Size
	object["mode"] = "hosted"
	object["is_external"] = false
	object["url_private"] = w.fileLink(ctx, file, false)
	object["url_private_download"] = w.fileLink(ctx, file, true)
	if strings.HasPrefix(file.Mimetype, "image/") {
		object["thumb_360"] = object["url_private"]
	}
	w.clipObject(ctx, file, object)
	w.remoteObject(ctx, file, object)
	w.publicObject(ctx, file, object)
	if stillOnSlack(file) {
		// Its bytes are still to come from Slack (a bridged channel's, an
		// import's): it has no address of its own until they come, and
		// shows by its name meanwhile — what can't come stays a name.
		delete(object, "url_private")
		delete(object, "url_private_download")
		delete(object, "thumb_360")
	}
	if file.Given() {
		// A canvas is opened in its room and a list by its methods: neither
		// has bytes to read.
		object["mode"], object["pretty_type"] = "quip", "Canvas"
		if file.Filetype == store.ListFiletype {
			object["mode"], object["pretty_type"] = "list", "List"
		}
		delete(object, "url_private")
		delete(object, "url_private_download")
	}
	if person, ok := people[file.User]; ok {
		object["user"] = person.ID
	}
	return object
}

// filesOn puts a message's files on its record.
func (w *web) filesOn(ctx context.Context, message store.Stored, object *messageWire, people map[int64]store.Person) {
	if len(message.Files) == 0 || message.Deleted {
		return
	}
	object.Files = make([]map[string]any, 0, len(message.Files))
	for _, file := range message.Files {
		object.Files = append(object.Files, w.fileObject(ctx, file, people))
	}
	no := false
	object.Upload, object.DisplayAsBot = true, &no
	// A person's message with files is Slack's file_share (the store keeps
	// it a plain message, which its people edit and answer as any).
	if object.Subtype == "" {
		object.Subtype = "file_share"
	}
}

// messageWithFiles is a message's object (messageObject) with its files.
func (w *web) messageWithFiles(ctx context.Context, message store.Stored, people map[int64]store.Person, team string) map[string]any {
	record := messageRecord(message, people, team)
	w.filesOn(ctx, message, &record, people)
	return slackapi.Fields(record)
}

// file is the file a call names (file), as its caller may read it: theirs,
// or on a message in a conversation they may read.
func (w *web) file(ctx context.Context, me caller, call *slackapi.Call) (store.File, error) {
	return fileFor(ctx, me, me.user.PK, arg(call, "file"))
}

// fileFor is a file as a person or a bot (reader) of the caller's
// organization may read it now, by its ID, which anyone may come to know:
// the one rule of every way by which a file goes on from its ID —
// file_not_found for one that was deleted or that they may not read.
func fileFor(ctx context.Context, me caller, reader int64, id string) (store.File, error) {
	file, err := me.data.FileByID(ctx, id)
	if err == nil && (file.Deleted || file.Org != me.workspace.Org) {
		err = store.ErrNotFound
	}
	if err != nil {
		return file, found(err, "file_not_found")
	}
	may, err := me.data.MayReadFile(ctx, reader, file)
	if err == nil && !may {
		err = slackapi.Refuse("file_not_found")
	}
	return file, err
}

func (w *web) filesInfo(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	file, err := w.file(ctx, me, call)
	if err != nil {
		return nil, err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{file.User})
	if err != nil {
		return nil, err
	}
	object, err := w.wholeFile(ctx, me, file, people)
	if err != nil {
		return nil, err
	}
	if flag(call, "content") {
		if err := w.fileText(ctx, me, call, file, object); err != nil {
			return nil, err
		}
	}
	if flag(call, "pages") {
		w.filePages(ctx, me, file, object)
	}
	// Slack's answer has its comments — the older kind, which no file here
	// has — and a cursor beside it.
	return slackapi.Result{"file": object, "comments": []any{}, "response_metadata": map[string]any{"next_cursor": ""}}, nil
}

// fileTextMost is the most of a file's words one answer holds, in bytes.
const fileTextMost = 64 << 10

// fileText puts a file's words on its object, when they are words: some of
// them from where the call says (content_from, in bytes), and where the
// rest begins (content_next). What agents read a file by; the names are
// ours.
func (w *web) fileText(ctx context.Context, me caller, call *slackapi.Call, file store.File, object map[string]any) error {
	if file.Given() || file.App != "" && !strings.HasPrefix(file.URL, hostFilePrefix) {
		return nil
	}
	from, _ := strconv.ParseInt(arg(call, "content_from"), 10, 64)
	if from < 0 || from > file.Size {
		return slackapi.Refuse("invalid_arguments")
	}
	bytes, _, err := w.bytesOf(ctx, me.data, file)
	if err != nil {
		return err
	}
	defer bytes.Close()
	if _, err := io.CopyN(io.Discard, bytes, from); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	read, err := io.ReadAll(io.LimitReader(bytes, fileTextMost+1))
	if err != nil {
		return err
	}
	if len(read) > fileTextMost {
		// Cut between two characters.
		cut := fileTextMost
		for cut > fileTextMost-utf8.UTFMax && !utf8.RuneStart(read[cut]) {
			cut--
		}
		read = read[:cut]
		object["content_next"] = from + int64(cut)
	}
	if !utf8.Valid(read) || slices.Contains(read, 0) {
		delete(object, "content_next")
		return nil
	}
	object["content"] = string(read)
	return nil
}

// filesAddresses answers files' addresses anew, for a screen left open
// longer than those it has open them: of the files named (files, at most a
// hundred), those the caller still reads. The name is ours.
func (w *web) filesAddresses(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	wanted, err := names(call, "files")
	if err != nil {
		return nil, err
	}
	if len(wanted) == 0 || len(wanted) > 100 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	addresses := map[string]any{}
	for _, id := range wanted {
		file, err := fileFor(ctx, me, me.user.PK, id)
		if refusal := (&slackapi.Error{}); errors.As(err, &refusal) {
			continue
		} else if err != nil {
			return nil, err
		}
		object := w.fileObject(ctx, file, nil)
		address := map[string]any{}
		for _, field := range []string{"url_private", "url_private_download", "thumb_video"} {
			if object[field] != nil {
				address[field] = object[field]
			}
		}
		addresses[id] = address
	}
	return slackapi.Result{"files": addresses}, nil
}

func (w *web) filesDelete(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	file, err := w.file(ctx, me, call)
	if err != nil {
		return nil, err
	}
	if file.User != me.user.PK {
		return nil, slackapi.Refuse("cant_delete_file")
	}
	return slackapi.Result{}, w.deleteFile(ctx, me, file)
}

// deleteFile deletes a file for everyone: whoever it reached hears it went.
// Its bytes are the server's to let go of, once nothing holds them and no
// backup is reading them (its clean-up of the large-file folder).
func (w *web) deleteFile(ctx context.Context, me caller, file store.File) error {
	given := file.Given()
	accounts := map[string]bool{}
	if given {
		reached, err := me.data.FileAccounts(ctx, file.PK)
		if err != nil {
			return err
		}
		for _, account := range reached {
			accounts[account] = true
		}
	}
	// Kept by a hold or a rule, a canvas is kept as it is now.
	if file.Filetype == store.CanvasFiletype && !w.canvases.server.FlushRoom(ctx, file.ID) {
		return errors.New("messenger: a canvas's changes aren't kept yet")
	}
	// The apps of where it reached hear someone deleted it (Slack tells its
	// workspace), read before what it reached is gone with it; let go of by
	// the rules that keep files, no app hears of it, as Slack's.
	gone := realtime.Event{"type": "file_deleted", "file_id": file.ID}
	if me.user.PK != 0 {
		w.placeFileEvent(ctx, me.data, file, me.workspace.ID, nil, gone)
	}
	var shares []store.FileShare
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		var err error
		shares, err = writer.DeleteFile(file.PK, w.now())
		return err
	}); err != nil {
		return err
	}
	if given {
		w.canvases.close(file.ID)
	}
	// Everyone it reached hears it went, as Slack's file_deleted.
	seen := map[int64]bool{}
	for _, share := range shares {
		if seen[share.Conversation] {
			continue
		}
		seen[share.Conversation] = true
		if members, err := me.data.MemberAccounts(ctx, share.Conversation); err == nil {
			for _, account := range members {
				accounts[account] = true
			}
		}
	}
	gone["event_ts"] = store.TS(w.now().UnixMicro())
	w.live.SendWatching(file.ID, w.live.Watchers(file.ID), gone)
	w.live.Send(slices.Collect(maps.Keys(accounts)), gone)
	return nil
}

// stillOnSlack says a file's bytes are on Slack still, not here: one of a
// message brought from Slack (a bridge's, an import's) before they came, or
// that never could.
func stillOnSlack(file store.File) bool {
	address, err := url.Parse(file.URL)
	return file.App == "" && file.StoredKey == "" && err == nil && slackHost(address)
}
