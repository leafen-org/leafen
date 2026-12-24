package messenger

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/richtext"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// What someone says in a channel another server keeps is sent to that
// server (message.post) with its words, blocks and cards, and the files that
// go with it; the host says it there as any message of its channel's, by its
// own rules, and this server writes it at once too, as it stands there.

// sentJSON is a message's blocks or attachments as they are sent: the JSON
// they are, or nothing.
func sentJSON(raw string) any {
	if raw == "" {
		return nil
	}
	return json.RawMessage(raw)
}

// nameAndPicture are what an app's message may go by instead of its bot's
// own name and picture.
var nameAndPicture = []string{"username", "icon_emoji", "icon_url"}

// sayElsewhere has a channel's host say something, and keeps it here as it
// stands there; it is the message's time.
func (w *web) sayElsewhere(ctx context.Context, me caller, host store.RemoteServer, channel store.Channel, said saying, seen caught, also func(*store.Writer, int64) error) (int64, error) {
	// What a rule here hides isn't sent to stand hidden there.
	if seen.hidden {
		return 0, w.refuseCaught(ctx, me, seen)
	}
	who := speaker{pk: me.user.PK, id: me.user.ID, name: w.callerName(ctx, me), bot: me.bot != ""}
	if said.author.PK != 0 {
		who = speaker{pk: said.author.PK, id: said.author.ID, bot: true}
		if people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{said.author.PK}); err == nil {
			who.name = people[said.author.PK].Name()
		}
	}
	job := map[string]any{"text": said.text, "blocks": sentJSON(said.blocks), "reply_broadcast": said.broadcast, "subtype": said.subtype}
	// One sent again under the ID it went under before — its answer lost on
	// the way, a scheduled one tried again — is said there once.
	if said.once {
		job["client_msg_id"] = said.client
	}
	// A workflow's message says which, its buttons going on with its run here.
	if strings.HasPrefix(said.bot, "Wf") {
		job["workflow"] = said.bot
	}
	if said.thread != 0 {
		job["thread_ts"] = store.TS(said.thread)
	}
	if said.plain {
		job["unfurl_links"] = false
	}
	if said.metadata != "" {
		kept := map[string]string{}
		_ = json.Unmarshal([]byte(said.metadata), &kept)
		goes := map[string]string{"via": kept["via"]}
		for _, field := range nameAndPicture {
			goes[field] = kept[field]
		}
		job["as"] = goes
	}
	files := []map[string]any{}
	for _, file := range said.files {
		id, err := w.carry(ctx, me, host, channel, who, file)
		if err != nil {
			return 0, err
		}
		files = append(files, map[string]any{"id": id, "title": file.Title})
	}
	job["files"] = files
	cards, originals, err := w.carryOriginals(ctx, me, host, channel, who, said.attachments)
	if err != nil {
		return 0, err
	}
	job["attachments"], job["originals"] = sentJSON(cards), originals
	answer, err := w.forwardAs(ctx, me, host, channel, who, "message.post", job)
	if err != nil {
		return 0, err
	}
	ts, ok := store.ParseTS(mcpArg(answer, "ts"))
	if !ok {
		return 0, slackapi.Refuse("remote_unreachable")
	}
	if answer["hidden"] == true {
		said.text, said.blocks, said.attachments, said.metadata = "", "", "", hiddenSaid
	}
	message := said.message(me, channel)
	// Its host said it once; here it stands as it stands there.
	message.At, message.Exact, message.Come, message.Once = time.UnixMicro(ts), true, true, false
	return ts, me.data.Write(ctx, func(writer *store.Writer) error {
		// Its host may have told it before it answered.
		if !writer.HasMessage(channel.PK, ts) {
			if _, err := writer.Post(message); err != nil {
				return err
			}
		}
		if err := seen.note(writer, ts); err != nil {
			return err
		}
		if also != nil {
			if err := also(writer, ts); err != nil && !errors.Is(err, errNotWaiting) {
				return err
			}
		}
		return writer.ShareOriginals(said.attachments, channel.PK, ts, said.by(me), w.now())
	})
}

// carryOriginals takes the files of the messages a message forwards — those
// its sender reads (say) — to the host it goes to: its cards naming them by
// their IDs there, and those IDs.
func (w *web) carryOriginals(ctx context.Context, me caller, host store.RemoteServer, channel store.Channel, who speaker, attachments string) (string, []string, error) {
	originals := []string{}
	var cards []map[string]any
	if attachments == "" || json.Unmarshal([]byte(attachments), &cards) != nil {
		return "", originals, nil
	}
	var over func(cards []map[string]any) error
	over = func(cards []map[string]any) error {
		for _, card := range cards {
			goes := []any{}
			for _, one := range objects(card["files"]) {
				file, err := me.data.FileByID(ctx, mcpArg(one, "id"))
				if err != nil || file.Deleted || file.Org != me.workspace.Org {
					continue
				}
				id, err := w.carry(ctx, me, host, channel, who, file)
				if err != nil {
					return err
				}
				one["id"] = id
				originals, goes = append(originals, id), append(goes, one)
			}
			if card["files"] != nil {
				card["files"] = goes
			}
			if err := over(objects(card["attachments"])); err != nil {
				return err
			}
		}
		return nil
	}
	if err := over(cards); err != nil {
		return "", nil, err
	}
	raw, err := json.Marshal(cards)
	return string(raw), originals, err
}

// objects are the objects of a JSON list, as they are in it: one changed
// changes there.
func objects(value any) []map[string]any {
	list, _ := value.([]any)
	found := []map[string]any{}
	for _, one := range list {
		if object, ok := one.(map[string]any); ok {
			found = append(found, object)
		}
	}
	return found
}

// carry takes a file kept here — or by another server for a channel here —
// to a channel's host, as an upload of whoever sends it; it is its ID there.
func (w *web) carry(ctx context.Context, me caller, host store.RemoteServer, channel store.Channel, who speaker, file store.File) (string, error) {
	if file.StoredKey != "" {
		if err := w.mayLeave(ctx, me, channel, sayingFile{key: file.StoredKey, name: file.Name, mimetype: file.Mimetype, size: file.Size}); err != nil {
			return "", err
		}
	}
	bytes, size, err := w.bytesOf(ctx, me.data, file)
	if err != nil {
		return "", err
	}
	defer bytes.Close()
	return w.upload(ctx, me, host, channel, who, file.Name, size, bytes)
}

// upload puts a file's bytes at a channel's host, as someone in the channel,
// and is its ID there: a host that takes the bytes and never answers is
// waited for no longer than a server is for as much (askWait, askPace).
func (w *web) upload(ctx context.Context, me caller, host store.RemoteServer, channel store.Channel, who speaker, name string, size int64, bytes io.Reader) (string, error) {
	return w.uploadTo(ctx, me.data, host, size, bytes, func(ctx context.Context) (map[string]any, error) {
		return w.forwardAs(ctx, me, host, channel, who, "file.upload", map[string]any{"filename": name, "length": strconv.FormatInt(size, 10)})
	})
}

// uploadTo puts a file's bytes where a server answers they go (ask), and is
// the file's ID there.
func (w *web) uploadTo(ctx context.Context, data *store.Store, host store.RemoteServer, size int64, bytes io.Reader,
	ask func(context.Context) (map[string]any, error)) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, askWait+time.Duration(size/askPace)*time.Second)
	defer cancel()
	answer, err := ask(ctx)
	if err != nil {
		return "", err
	}
	// Only a path on the host's own address.
	place := mcpArg(answer, "upload_url")
	if !strings.HasPrefix(place, "/") || strings.HasPrefix(place, "//") {
		return "", slackapi.Refuse("remote_unreachable")
	}
	put, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSuffix(host.Address, strings.TrimSuffix(Prefix, "/"))+place, io.NopCloser(bytes))
	if err != nil {
		return "", slackapi.Refuse("remote_unreachable")
	}
	put.ContentLength = size
	answered, err := w.clientFor(ctx, data, host.Address).Do(put)
	if err != nil {
		return "", slackapi.Refuse("remote_unreachable")
	}
	answered.Body.Close()
	if answered.StatusCode != http.StatusOK {
		return "", slackapi.Refuse("remote_unreachable")
	}
	return mcpArg(answer, "file_id"), nil
}

// takePost is a message of another server's person in a channel kept here:
// said as any of its messages, by the same rules.
func (w *web) takePost(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var asked struct {
		Text        string            `json:"text"`
		Blocks      json.RawMessage   `json:"blocks"`
		Attachments []map[string]any  `json:"attachments"`
		ThreadTS    string            `json:"thread_ts"`
		Broadcast   bool              `json:"reply_broadcast"`
		Subtype     string            `json:"subtype"`
		As          map[string]string `json:"as"`
		Files       []struct{ ID, Title string }
		Originals   []string
		User        struct{ Bot bool }
		Workflow    string
		ClientMsgID string `json:"client_msg_id"`
		// Unfurl false: its links unfold into no cards, as its sender's rule.
		Unfurl *bool `json:"unfurl_links"`
	}
	me, channel, _, err := w.sharedFrom(ctx, data, key, body, &asked)
	if err != nil {
		return nil, err
	}
	said := saying{text: asked.Text, broadcast: asked.Broadcast}
	if said.blocks, err = sharedBlocks(asked.Blocks); err != nil {
		return nil, err
	}
	originals := map[string]bool{}
	for _, id := range asked.Originals {
		originals[id] = true
	}
	said.attachments, said.brought = sharedCards(asked.Attachments, func(id string) bool { return originals[id] }, theirAuthor(ctx, data, me.remote)), true
	if strings.TrimSpace(said.text) == "" && said.blocks == "" && said.attachments == "" && len(asked.Files) == 0 {
		return nil, slackapi.Refuse("no_text")
	}
	if asked.ThreadTS != "" {
		var ok bool
		if said.thread, ok = store.ParseTS(asked.ThreadTS); !ok {
			return nil, slackapi.Refuse("thread_not_found")
		}
	}
	if asked.Subtype == "me_message" {
		said.subtype = "me_message"
	}
	if asked.User.Bot {
		said.metadata = remoteBot(asked.As)
		if theirWorkflow(ctx, data, asked.Workflow) {
			said.author, said.bot = me.user, asked.Workflow
		}
	} else if via := store.RemoteName(asked.As["via"]); via != "" {
		raw, _ := json.Marshal(map[string]string{"via": via})
		said.metadata = string(raw)
	}
	if len(asked.Files)+len(asked.Originals) > mostFiles {
		return nil, slackapi.Refuse("too_many_files")
	}
	if len(asked.Files) > 0 {
		said.marks = store.MarkFile
	}
	if said.client, said.once = asked.ClientMsgID, sentOnceID(asked.ClientMsgID); said.once {
		if answer, err := w.takenAlready(ctx, data, me, channel, said.client); answer != nil || err != nil {
			return answer, err
		}
	}
	posted, _, err := w.say(ctx, me, channel, said, func(writer *store.Writer, ts int64) error {
		take := func(id, title string) (store.File, error) {
			upload, err := data.Upload(ctx, id)
			if err != nil {
				return store.File{}, slackapi.Refuse("file_not_found")
			}
			mimetype, filetype := fileKind(upload.Filename)
			return writer.CompleteUpload(id, me.user.PK, channel.Org, title, mimetype, filetype, w.now())
		}
		for _, one := range asked.Files {
			file, err := take(one.ID, one.Title)
			if err == nil {
				err = writer.ShareFile(file.PK, channel.PK, ts, me.user.PK, w.now())
			}
			if err != nil {
				return err
			}
		}
		for id := range originals {
			if _, err := take(id, ""); err != nil {
				return err
			}
		}
		return nil
	})
	if errors.Is(err, store.ErrSentAlready) {
		return w.takenAlready(ctx, data, me, channel, said.client)
	}
	if err != nil {
		return nil, err
	}
	if asked.Unfurl == nil || *asked.Unfurl {
		w.unfurlTheirs(me, channel, posted, false)
	}
	return map[string]any{"ts": store.TS(posted.TS), "hidden": posted.Metadata == hiddenSaid}, nil
}

// unfurlTheirs reads the links of what another server's person said or
// changed in a channel kept here: the channel's host alone reads them, and
// every copy is sent the cards with the change. What an app installed on
// their server wrote for them has it go out to no address, as here.
func (w *web) unfurlTheirs(me caller, channel store.Channel, message store.Stored, edited bool) {
	kept := map[string]string{}
	_ = json.Unmarshal([]byte(message.Metadata), &kept)
	if kept["via"] == "" {
		w.unfurlLater(me, channel, message.TS, message.Text, message.Blocks, edited)
	}
}

// remoteBot is what is kept of a message another server's app wrote: that an
// app did, and the name and picture it goes by.
func remoteBot(as map[string]string) string {
	kept := map[string]string{"remote_bot": "1"}
	for _, field := range nameAndPicture {
		if word := as[field]; word != "" && len(word) <= 2000 && (field != "icon_url" || richtext.Opens(word)) {
			kept[field] = word
		}
	}
	raw, _ := json.Marshal(kept)
	return string(raw)
}

// sharedBlocks are a message's blocks as another server sends them, read as
// an app's are.
func sharedBlocks(raw json.RawMessage) (string, error) {
	if len(raw) == 0 || string(raw) == "null" || string(raw) == "[]" {
		return "", nil
	}
	blocks, _, err := blocksOf(string(raw))
	return blocks, err
}
