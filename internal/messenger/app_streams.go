package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/blockkit"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A message an app writes as it thinks, as Slack's chat.startStream,
// appendStream and stopStream: it is there from its first words, each
// addition reaches its readers as it comes, and the whole is kept.

// streamed is a message being written.
type streamed struct {
	app     string
	channel store.Channel
	thread  int64
	// plan has the tasks told in one block, under its title.
	plan  bool
	title string
	parts []map[string]any
	// kept is when the message was last written down.
	kept time.Time
	size int
}

const (
	// keepStream is how often a message being written is written down.
	keepStream = time.Second
	// maxStream is the most one may come to, in letters.
	maxStream = 200_000
)

func streamKey(channel store.Channel, ts int64) string { return channel.ID + "/" + store.TS(ts) }

// blocks are the message's blocks as it stands, and text its words.
func (s *streamed) blocks() (blocks []map[string]any, text string) {
	tasks, words := []map[string]any{}, []string{}
	at := -1
	for _, part := range s.parts {
		switch {
		case part["type"] == "task_card" && s.plan:
			if at < 0 {
				at = len(blocks)
				blocks = append(blocks, nil)
			}
			tasks = append(tasks, part)
			continue
		case part["type"] == "markdown":
			words = append(words, part["text"].(string))
		}
		blocks = append(blocks, part)
	}
	if at >= 0 {
		blocks[at] = map[string]any{"type": "plan", "title": s.title, "tasks": tasks}
	}
	return blocks, strings.Join(words, "\n")
}

// add puts what came after what is there: words go on from the last words,
// and a task takes the place of its earlier self. It answers whether words
// alone were added, and how long those they follow were.
func (s *streamed) add(markdown string, chunks []map[string]any) (more bool, after int, err error) {
	// Refused, the message stays as it was.
	was := *s
	was.parts = slices.Clone(s.parts)
	defer func() {
		if err != nil {
			*s = was
		}
	}()
	more, after, err = s.put(markdown, chunks)
	if err != nil {
		return false, 0, err
	}
	// The whole message keeps the limits any message has: so many blocks,
	// so many tasks in a plan.
	blocks, _ := s.blocks()
	if len(blocks) > blockkit.MostInMessage {
		return false, 0, slackapi.Refuse("invalid_blocks")
	}
	for _, block := range blocks {
		if tasks, _ := block["tasks"].([]map[string]any); len(tasks) > blockkit.MostTasks {
			return false, 0, slackapi.Refuse("invalid_blocks")
		}
	}
	return more, after, nil
}

func (s *streamed) put(markdown string, chunks []map[string]any) (more bool, after int, err error) {
	if markdown != "" {
		chunks = append([]map[string]any{{"type": "markdown_text", "text": markdown}}, chunks...)
	}
	more = len(chunks) > 0
	for i, chunk := range chunks {
		switch chunk["type"] {
		case "markdown_text":
			words, _ := chunk["text"].(string)
			if s.size += utf8.RuneCountInString(words); s.size > maxStream {
				return false, 0, slackapi.Refuse("msg_too_long")
			}
			last := len(s.parts) - 1
			if last < 0 || s.parts[last]["type"] != "markdown" {
				s.parts = append(s.parts, map[string]any{"type": "markdown", "text": words})
				more = false
				continue
			}
			had := s.parts[last]["text"].(string)
			if i == 0 {
				after = len(utf16.Encode([]rune(had)))
			}
			s.parts[last] = map[string]any{"type": "markdown", "text": had + words}
		case "task_update":
			more = false
			card, err := taskCard(chunk)
			if err != nil {
				return false, 0, err
			}
			for _, name := range []string{"details", "output"} {
				if words, ok := chunk[name].(string); ok {
					if s.size += utf8.RuneCountInString(words); s.size > maxStream {
						return false, 0, slackapi.Refuse("msg_too_long")
					}
				}
			}
			at := slices.IndexFunc(s.parts, func(part map[string]any) bool {
				return part["type"] == "task_card" && part["task_id"] == card["task_id"]
			})
			if at < 0 {
				s.parts = append(s.parts, card)
				continue
			}
			// What an update doesn't say stays as it was said.
			for name, value := range s.parts[at] {
				if _, said := card[name]; !said {
					card[name] = value
				}
			}
			s.parts[at] = card
		case "plan_update":
			more = false
			s.title, _ = chunk["title"].(string)
		case "blocks":
			more = false
			list, _ := json.Marshal(chunk["blocks"])
			given, _, err := blocksOf(string(list))
			if err != nil {
				return false, 0, err
			}
			var blocks []map[string]any
			_ = json.Unmarshal([]byte(given), &blocks)
			s.parts = append(s.parts, blocks...)
		default:
			return false, 0, slackapi.Refuse("invalid_chunks")
		}
	}
	return more, after, nil
}

// taskCard is a task as a message shows it: what it is, how far it has come
// and what came of it.
func taskCard(chunk map[string]any) (map[string]any, error) {
	id, _ := chunk["id"].(string)
	title, _ := chunk["title"].(string)
	status, _ := chunk["status"].(string)
	if status == "" {
		status = "pending"
	}
	if id == "" || !slices.Contains([]string{"pending", "in_progress", "complete", "error"}, status) {
		return nil, slackapi.Refuse("invalid_chunks")
	}
	card := map[string]any{"type": "task_card", "task_id": id, "status": status}
	if title != "" {
		card["title"] = title
	}
	for _, name := range []string{"details", "output"} {
		if words, ok := chunk[name].(string); ok && words != "" {
			card[name] = richWords(words)
		} else if rich, ok := chunk[name].(map[string]any); ok {
			card[name] = rich
		}
	}
	if sources, ok := chunk["sources"].([]any); ok {
		card["sources"] = sources
	}
	return card, nil
}

// richWords are plain words as rich text.
func richWords(words string) map[string]any {
	return map[string]any{"type": "rich_text", "elements": []any{map[string]any{"type": "rich_text_section", "elements": []any{map[string]any{"type": "text", "text": words}}}}}
}

// markdownArg is the Markdown a call gives, as it is: a piece of a message
// may begin or end with a space.
func markdownArg(call *slackapi.Call) string {
	words, _ := call.Args["markdown_text"].(string)
	return words
}

// chunksArg are the pieces a call adds.
func chunksArg(call *slackapi.Call) ([]map[string]any, error) {
	var chunks []map[string]any
	if given, err := structured(call, "chunks", &chunks); err != nil || given && len(chunks) > 100 {
		return nil, slackapi.Refuse("invalid_chunks")
	}
	return chunks, nil
}

func (w *web) chatStartStream(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := appMe(call)
	if err != nil {
		return nil, err
	}
	channel, err := w.placeToPost(ctx, me, call)
	if err != nil {
		return nil, err
	}
	if err := w.mayPost(ctx, me, channel, arg(call, "thread_ts") != "", false, ""); err != nil {
		return nil, err
	}
	// A message is written piece by piece only where it is kept.
	if _, elsewhere := w.hostElsewhere(ctx, me.data, channel); elsewhere {
		return nil, slackapi.Refuse("channel_kept_elsewhere")
	}
	thread, ok := store.ParseTS(arg(call, "thread_ts"))
	if !ok {
		return nil, slackapi.Refuse("invalid_thread_ts")
	}
	if channel.Kind != "im" && arg(call, "recipient_user_id") == "" {
		return nil, slackapi.Refuse("missing_recipient_user_id")
	}
	one := &streamed{app: me.app, channel: channel, thread: thread, plan: arg(call, "task_display_mode") == "plan", kept: w.now()}
	chunks, err := chunksArg(call)
	if err != nil {
		return nil, err
	}
	if _, _, err := one.add(markdownArg(call), chunks); err != nil {
		return nil, err
	}
	metadata, err := saidByApp(ctx, me, call)
	if err != nil {
		return nil, err
	}
	blocks, text := one.blocks()
	drawn, err := json.Marshal(append([]map[string]any{}, blocks...))
	if err != nil {
		return nil, err
	}
	var ts int64
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		ts, err = writer.Post(store.Message{Conversation: channel.PK, User: me.user.PK, Bot: me.bot, Text: text, Blocks: string(drawn), Metadata: streaming(metadata, "in_progress"), ThreadTS: thread, At: w.now()})
		if err != nil {
			return err
		}
		return writer.OpenStream(channel.PK, ts, me.workspace.ID, w.now())
	}); errors.Is(err, store.ErrNoThread) {
		return nil, slackapi.Refuse("thread_not_found")
	} else if err != nil {
		return nil, err
	}
	w.apps.mu.Lock()
	w.apps.streams[streamKey(channel, ts)] = one
	w.apps.mu.Unlock()
	w.statusOver(ctx, me, channel, thread)
	w.streamSession(ctx, me, channel, thread, "processing")
	posted, err := me.data.Message(ctx, channel.PK, ts)
	if err != nil {
		return nil, err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{me.user.PK})
	if err != nil {
		return nil, err
	}
	// Its readers have it now; they are told of it once it is whole.
	if accounts, err := me.data.MemberAccounts(ctx, channel.PK); err == nil {
		event := realtime.Event(messageObject(posted, people, me.workspace.ID))
		event["channel"], event["channel_type"], event["event_ts"] = channel.ID, channelType(channel.Kind), event["ts"]
		w.live.Send(accounts, event)
	}
	return slackapi.Result{"channel": channel.ID, "ts": store.TS(ts)}, nil
}

// streaming is a message's metadata saying how far its writing has come.
func streaming(metadata, state string) string {
	kept := map[string]string{}
	if metadata != "" {
		_ = json.Unmarshal([]byte(metadata), &kept)
	}
	kept["streaming_state"] = state
	raw, _ := json.Marshal(kept)
	return string(raw)
}

// stream is the message a call goes on with: one its app began and hasn't
// finished. One begun before the server started anew goes on from what was
// written down.
func (w *web) stream(ctx context.Context, call *slackapi.Call) (caller, *streamed, store.Stored, error) {
	me, err := appMe(call)
	if err != nil {
		return me, nil, store.Stored{}, err
	}
	channel, message, err := w.message(ctx, me, call, "ts")
	if err != nil {
		return me, nil, message, err
	}
	if message.Bot != me.bot || me.bot == "" {
		return me, nil, message, slackapi.Refuse("message_not_owned_by_app")
	}
	key := streamKey(channel, message.TS)
	w.apps.mu.Lock()
	defer w.apps.mu.Unlock()
	if one := w.apps.streams[key]; one != nil {
		return me, one, message, nil
	}
	var said map[string]string
	if message.Metadata == "" || json.Unmarshal([]byte(message.Metadata), &said) != nil || said["streaming_state"] != "in_progress" {
		return me, nil, message, slackapi.Refuse("message_not_in_streaming_state")
	}
	one, err := w.streamKept(ctx, me.data, channel, message)
	if err != nil {
		return me, nil, message, err
	}
	one.app = me.app
	w.apps.streams[key] = one
	return me, one, message, nil
}

func (w *web) chatAppendStream(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, one, message, err := w.stream(ctx, call)
	if err != nil {
		return nil, err
	}
	chunks, err := chunksArg(call)
	if err != nil {
		return nil, err
	}
	words := markdownArg(call)
	if words == "" && len(chunks) == 0 {
		return nil, slackapi.Refuse("no_text")
	}
	w.apps.mu.Lock()
	more, after, err := one.add(words, chunks)
	keep := err == nil && (!more || w.now().Sub(one.kept) >= keepStream)
	if keep {
		one.kept = w.now()
	}
	blocks, text := one.blocks()
	drawn, _ := json.Marshal(blocks)
	w.apps.mu.Unlock()
	if err != nil {
		return nil, err
	}
	answer := slackapi.Result{"channel": one.channel.ID, "ts": store.TS(message.TS)}
	if keep {
		// Written down, it is said whole: whoever came to it in between
		// reads on from there.
		return answer, w.keepStreamed(ctx, me, one, message, text, string(drawn), message.Metadata, false)
	}
	// Between, the piece is kept as it came, before it is answered: a server
	// started anew goes on from it.
	piece, _ := json.Marshal(streamPiece{Markdown: words, Chunks: chunks})
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		return writer.AddStreamPiece(one.channel.PK, message.TS, string(piece), w.now())
	}); err != nil {
		return nil, err
	}
	added := words
	for _, chunk := range chunks {
		word, _ := chunk["text"].(string)
		added += word
	}
	if accounts, err := me.data.MemberAccounts(ctx, one.channel.PK); err == nil {
		w.live.Send(accounts, realtime.Event{"type": "message_stream", "channel": one.channel.ID, "ts": store.TS(message.TS), "thread_ts": store.TS(one.thread), "block": len(blocks) - 1, "from": after, "text": added})
	}
	return answer, nil
}

// keepStreamed writes down a message being written, and says it whole to
// its readers; done, it is no longer open.
func (w *web) keepStreamed(ctx context.Context, me caller, one *streamed, before store.Stored, text, blocks, metadata string, done bool) error {
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.SetSaid(one.channel.PK, before.TS, text, blocks, metadata); err != nil {
			return err
		}
		if done {
			return writer.CloseStream(one.channel.PK, before.TS)
		}
		return writer.KeptStream(one.channel.PK, before.TS, w.now())
	}); err != nil {
		return err
	}
	after, err := me.data.Message(ctx, one.channel.PK, before.TS)
	if err == nil {
		w.announceChanged(ctx, me, one.channel, before, after)
	}
	return err
}

func (w *web) chatStopStream(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, one, message, err := w.stream(ctx, call)
	if err != nil {
		return nil, err
	}
	chunks, err := chunksArg(call)
	if err != nil {
		return nil, err
	}
	last, given, err := blocksArg(call)
	if err != nil {
		return nil, err
	}
	event, err := saidByApp(ctx, me, call)
	if err != nil {
		return nil, err
	}
	w.apps.mu.Lock()
	_, _, err = one.add(markdownArg(call), chunks)
	if given && err == nil {
		var blocks []map[string]any
		_ = json.Unmarshal([]byte(last), &blocks)
		one.parts = append(one.parts, blocks...)
	}
	blocks, text := one.blocks()
	if err == nil {
		delete(w.apps.streams, streamKey(one.channel, message.TS))
	}
	w.apps.mu.Unlock()
	if err != nil {
		return nil, err
	}
	drawn, err := json.Marshal(append([]map[string]any{}, blocks...))
	if err != nil {
		return nil, err
	}
	if text == "" {
		text = wordsOf(string(drawn))
	}
	metadata := message.Metadata
	if event != "" {
		var kept, more map[string]string
		_ = json.Unmarshal([]byte(metadata), &kept)
		_ = json.Unmarshal([]byte(event), &more)
		if kept == nil {
			kept = map[string]string{}
		}
		kept["event"] = more["event"]
		raw, _ := json.Marshal(kept)
		metadata = string(raw)
	}
	if err := w.keepStreamed(ctx, me, one, message, text, string(drawn), streaming(metadata, "completed"), true); err != nil {
		return nil, err
	}
	after, err := me.data.Message(ctx, one.channel.PK, message.TS)
	if err != nil {
		return nil, err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{me.user.PK})
	if err != nil {
		return nil, err
	}
	object := messageObject(after, people, me.workspace.ID)
	w.messagePosted(ctx, me, one.channel, object)
	w.streamSession(ctx, me, one.channel, one.thread, "active")
	return slackapi.Result{"channel": one.channel.ID, "ts": store.TS(message.TS), "message": object}, nil
}
