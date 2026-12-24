package messenger

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Files an app keeps elsewhere (files.remote.*): the app tells of one by its ID
// there, its title and its address, shares it in channels as a message of its
// own, and the reader goes to it there. Its picture is the one the app sends;
// the server fetches nothing.

// mostPreview is the most a remote file's picture holds.
const mostPreview = 1 << 20

func (w *web) registerRemoteFiles(api *slackapi.API) {
	telling := changing(w.remoteTold)
	telling.MaxBody = mostPreview + 64<<10
	api.Handle(filesRemoteAddMethod, telling)
	api.Handle(filesRemoteUpdateMethod, telling)
	api.Handle(filesRemoteInfoMethod, reading(w.remoteInfo))
	api.Handle(filesRemoteListMethod, reading(w.remoteList))
	api.Handle(filesRemoteRemoveMethod, changing(w.remoteGone))
	api.Handle(filesRemoteShareMethod, changing(w.remoteShared))
}

// remoteObject says of a file kept elsewhere where that is.
func (w *web) remoteObject(ctx context.Context, file store.File, object *fileWire) {
	if file.App == "" {
		return
	}
	outside, previewed := true, false
	object.Mode, object.IsExternal, object.ExternalType, object.AppID = "external", &outside, "app", file.App
	object.ExternalID, object.ExternalURL, object.URLPrivate = &file.External, &file.URL, &file.URL
	object.FileAccess, object.HasRichPreview = "visible", &previewed
	object.URLPrivateDownload, object.Thumb360 = nil, nil
	if file.ThumbKey != "" {
		until := w.now().Add(linkLife).Truncate(time.Hour).Add(time.Hour).Unix()
		if sig, err := w.sign(ctx, "thumb:"+file.ID, until); err == nil {
			picture := fmt.Sprintf("%sfiles/%s/thumb.jpg?thumb=1&exp=%d&sig=%s", Prefix, file.ID, until, sig)
			previewed, object.Thumb360 = true, &picture
		}
	}
}

// remoteTeller is the app's bot a call of files.remote's comes from.
func (w *web) remoteTeller(ctx context.Context, call *slackapi.Call) (caller, error) {
	me, err := w.people.member(ctx, call)
	if err == nil && me.bot == "" {
		err = slackapi.Refuse("not_allowed_token_type")
	}
	return me, err
}

// remoteReader is the app a call that reads or shares its files comes from:
// its bot, or a person by its token.
func (w *web) remoteReader(ctx context.Context, call *slackapi.Call) (caller, error) {
	me, err := w.people.member(ctx, call)
	if err == nil && me.app == "" {
		err = slackapi.Refuse("not_allowed_token_type")
	}
	return me, err
}

// remoteFile is the app's file a call names: by its ID (file) or the app's
// own for it (external_id).
func (w *web) remoteFile(ctx context.Context, me caller, call *slackapi.Call) (store.File, error) {
	id, external := arg(call, "file"), arg(call, "external_id")
	if (id == "") == (external == "") {
		return store.File{}, slackapi.Refuse("invalid_arguments")
	}
	if external != "" {
		file, err := me.data.RemoteFile(ctx, me.app, external)
		return file, found(err, "file_not_found")
	}
	file, err := me.data.FileByID(ctx, id)
	if err == nil && (file.Deleted || file.App != me.app) {
		err = store.ErrNotFound
	}
	return file, found(err, "file_not_found")
}

// remoteTold is an app telling of a file, or more of one it told of.
func (w *web) remoteTold(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.remoteTeller(ctx, call)
	if err != nil {
		return nil, err
	}
	file := store.File{App: me.app, External: arg(call, "external_id"), User: me.user.PK, Org: me.workspace.Org}
	if call.Method == filesRemoteUpdateMethod {
		if file, err = w.remoteFile(ctx, me, call); err != nil {
			return nil, err
		}
	} else if file.ID, err = ids.New(ids.File); err != nil {
		return nil, err
	}
	for name, kept := range map[string]*string{"title": &file.Title, "external_url": &file.URL, "filetype": &file.Filetype} {
		if given := strings.TrimSpace(arg(call, name)); given != "" {
			*kept = given
		}
	}
	at, err := url.Parse(file.URL)
	if file.External == "" || file.Title == "" || utf8.RuneCountInString(file.Title) > 255 || len(file.External) > 255 || len(file.URL) > 4096 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if err != nil || at.Scheme != "https" && at.Scheme != "http" || at.Host == "" {
		return nil, slackapi.Refuse("invalid_external_url")
	}
	key, err := w.remotePicture(ctx, call)
	if err != nil {
		return nil, err
	}
	if key != "" {
		file.ThumbKey = key
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		file, err = writer.KeepRemote(file, arg(call, "indexable_file_contents"), w.now())
		return err
	}); err != nil {
		return nil, err
	}
	return w.remoteResult(ctx, me, file)
}

// remotePicture keeps the picture an app sent with a file it tells of.
func (w *web) remotePicture(ctx context.Context, call *slackapi.Call) (string, error) {
	if call.Request == nil || call.Request.MultipartForm == nil || len(call.Request.MultipartForm.File["preview_image"]) == 0 {
		return "", nil
	}
	sent := call.Request.MultipartForm.File["preview_image"][0]
	if sent.Size > mostPreview {
		return "", slackapi.Refuse("bad_image")
	}
	picture, err := sent.Open()
	if err != nil {
		return "", err
	}
	defer picture.Close()
	w.service.mu.RLock()
	area := w.service.files
	w.service.mu.RUnlock()
	if area == nil {
		return "", slackapi.Refuse("service_unavailable")
	}
	stored, err := area.Put(ctx, picture, sent.Size)
	return stored.Key, err
}

func (w *web) remoteResult(ctx context.Context, me caller, file store.File) (slackapi.Result, error) {
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{file.User})
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(fileAnswer{File: w.fileRecord(ctx, file, people)}), nil
}

func (w *web) remoteInfo(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.remoteReader(ctx, call)
	if err != nil {
		return nil, err
	}
	file, err := w.remoteFile(ctx, me, call)
	if err != nil {
		return nil, err
	}
	return w.remoteResult(ctx, me, file)
}

func (w *web) remoteList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.remoteReader(ctx, call)
	if err != nil {
		return nil, err
	}
	channel := store.Channel{}
	if arg(call, "channel") != "" {
		if channel, err = w.conversation(ctx, me, call); err != nil {
			return nil, err
		}
	}
	times := [2]int64{}
	for at, name := range []string{"ts_from", "ts_to"} {
		if text := arg(call, name); text != "" {
			seconds, err := strconv.ParseFloat(text, 64)
			if err != nil {
				return nil, slackapi.Refuse("invalid_arguments")
			}
			times[at] = int64(seconds)
		}
	}
	after, _ := strconv.Atoi(arg(call, "cursor"))
	limit, err := number(call, "limit", 100)
	if err != nil || limit < 1 || limit > 1000 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	files, err := me.data.RemoteFiles(ctx, me.app, channel.PK, times[0], times[1], max(0, after), limit+1)
	if err != nil {
		return nil, err
	}
	next := ""
	if len(files) > limit {
		files, next = files[:limit], strconv.Itoa(max(0, after)+limit)
	}
	objects := []fileWire{}
	for _, file := range files {
		objects = append(objects, w.fileRecord(ctx, file, map[int64]store.Person{me.user.PK: {PK: me.user.PK, ID: me.user.ID}}))
	}
	return slackapi.Answer(filesRemoteAnswer{Files: objects, ResponseMetadata: conversationsCursorWire{NextCursor: next}}), nil
}

// remoteGone is an app taking back what it told of a file, from every
// message it was shared on.
func (w *web) remoteGone(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.remoteTeller(ctx, call)
	if err != nil {
		return nil, err
	}
	file, err := w.remoteFile(ctx, me, call)
	if err != nil {
		return nil, err
	}
	return slackapi.Result{}, w.deleteFile(ctx, me, file)
}

// remoteShared shares an app's file in channels, each a message of its
// bot's.
func (w *web) remoteShared(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.remoteReader(ctx, call)
	if err != nil {
		return nil, err
	}
	file, err := w.remoteFile(ctx, me, call)
	if err != nil {
		return nil, err
	}
	names, err := names(call, "channels")
	if err != nil {
		return nil, err
	}
	if len(names) == 0 || len(names) > 100 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	channels := []store.Channel{}
	for _, named := range names {
		call.Args["channel"] = named
		channel, err := w.conversation(ctx, me, call)
		if err == nil && channel.Archived {
			err = slackapi.Refuse("is_archived")
		} else if err == nil && !channel.IsMember {
			err = slackapi.Refuse("not_in_channel")
		}
		if err == nil {
			err = w.mayPost(ctx, me, channel, false, false)
		}
		// A file that stays with its own service is known to this server's
		// apps alone.
		if _, elsewhere := w.hostElsewhere(ctx, me.data, channel); err == nil && elsewhere {
			err = slackapi.Refuse("channel_kept_elsewhere")
		}
		if err != nil {
			return nil, err
		}
		channels = append(channels, channel)
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{me.user.PK})
	if err != nil {
		return nil, err
	}
	for _, channel := range channels {
		var ts int64
		if err := me.data.Write(ctx, func(writer *store.Writer) error {
			if ts, err = writer.Post(store.Message{Conversation: channel.PK, User: me.user.PK, Bot: me.bot, Marks: store.MarkFile, At: w.now()}); err != nil {
				return err
			}
			return writer.ShareFile(file.PK, channel.PK, ts, me.user.PK, w.now())
		}); err != nil {
			return nil, err
		}
		posted, err := me.data.Message(ctx, channel.PK, ts)
		if err != nil {
			return nil, err
		}
		w.sendMessage(ctx, me, channel, w.messageWithFiles(ctx, posted, people, me.workspace.ID))
		w.tellFileShared(ctx, me, channel, file.ID, me.user.ID)
	}
	return w.remoteResult(ctx, me, file)
}
