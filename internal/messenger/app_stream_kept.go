package messenger

// A message an app writes piece by piece, as it is kept: each piece written
// down as it comes, so a server started anew goes on from all of them; and
// one its app leaves waiting ended as it stands.

import (
	"context"
	"encoding/json"
	"time"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/store"
)

// streamKept is a message being written as it was written down, with the
// pieces kept since: what a server started anew goes on from.
func (w *web) streamKept(ctx context.Context, data *store.Store, channel store.Channel, message store.Stored) (*streamed, error) {
	one := &streamed{channel: channel, thread: message.ThreadTS, kept: w.now(), size: utf8.RuneCountInString(message.Text), turn: &streamTurn{}}
	var err error
	if one.told, err = data.DLPRulesOn(ctx, channel.PK, message.TS); err != nil {
		return nil, err
	}
	var blocks []map[string]any
	_ = json.Unmarshal([]byte(message.Blocks), &blocks)
	for _, block := range blocks {
		if block["type"] != "plan" {
			one.parts = append(one.parts, block)
			continue
		}
		// A plan is its tasks, each a part again.
		one.plan = true
		one.title, _ = block["title"].(string)
		tasks, _ := block["tasks"].([]any)
		for _, task := range tasks {
			if card, ok := task.(map[string]any); ok {
				one.parts = append(one.parts, card)
			}
		}
	}
	pieces, err := data.StreamPieces(ctx, channel.PK, message.TS)
	if err != nil {
		return nil, err
	}
	for _, raw := range pieces {
		var piece streamPiece
		if json.Unmarshal([]byte(raw), &piece) == nil {
			_, _, _ = one.add(piece.Markdown, piece.Chunks)
		}
	}
	return one, nil
}

// streamPiece is a piece of a message as it came, kept until the whole is
// written down with it.
type streamPiece struct {
	Markdown string           `json:"markdown,omitempty"`
	Chunks   []map[string]any `json:"chunks,omitempty"`
}

// streamWaits is how long a message being written waits for its next
// piece before it is taken as done: its app stopped without saying so.
const streamWaits = 5 * time.Minute

// closeStale ends the messages being written that no piece came to for
// streamWaits, as they stand, and lets them go.
func (w *web) closeStale(ctx context.Context) {
	data := w.service.Data()
	if data == nil {
		return
	}
	stale, err := data.StaleStreams(ctx, w.now().Add(-streamWaits), 50)
	if err != nil {
		return
	}
	for _, open := range stale {
		message, err := data.Message(ctx, open.Conversation, open.TS)
		if err != nil {
			_ = data.Write(ctx, func(writer *store.Writer) error { return writer.CloseStream(open.Conversation, open.TS) })
			continue
		}
		me, err := w.callerOf(ctx, data, open.Workspace, message.User)
		if err != nil {
			me = caller{data: data, itself: true}
		}
		channel, err := data.ChannelByPK(ctx, message.User, open.Conversation)
		if err != nil {
			channel = store.Channel{PK: open.Conversation}
		}
		w.apps.mu.Lock()
		delete(w.apps.streams, streamKey(channel, open.TS))
		w.apps.mu.Unlock()
		one, err := w.streamKept(ctx, data, channel, message)
		if err != nil {
			continue
		}
		blocks, text := one.blocks()
		drawn, _ := json.Marshal(append([]map[string]any{}, blocks...))
		if text == "" {
			text = wordsOf(string(drawn))
		}
		if me.workspace.ID == "" {
			_ = data.Write(ctx, func(writer *store.Writer) error {
				if err := writer.SetSaid(open.Conversation, open.TS, text, string(drawn), streaming(message.Metadata, "completed")); err != nil {
					return err
				}
				return writer.CloseStream(open.Conversation, open.TS)
			})
			continue
		}
		_ = w.keepStreamed(ctx, me, one, message, text, string(drawn), streaming(message.Metadata, "completed"), caught{}, true)
	}
}
