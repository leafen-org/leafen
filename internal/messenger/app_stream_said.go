package messenger

// A message an app writes piece by piece is said as any other is: what
// looks over a message before it is kept (maySay) looks this one over from
// its first words, and again as it stands with each piece — before the
// piece reaches anyone —, so no rule on what is said here is gone round by
// saying it a little at a time.

import (
	"context"
	"encoding/json"
	"slices"
	"sync"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// streamTurn has the calls that go on with one message take turns; over
// says it goes on no more.
type streamTurn struct {
	sync.Mutex
	over bool
}

// with is the message as it would stand with what a call adds: the message
// itself stays as it is until that is taken (streamStands).
func (s *streamed) with() *streamed {
	next := *s
	next.parts = slices.Clone(s.parts)
	return &next
}

// streamStands has a message being written stand as it does with what a call
// added, now that it is kept.
func (w *web) streamStands(one, next *streamed) {
	w.apps.mu.Lock()
	*one = *next
	w.apps.mu.Unlock()
}

// streamSays looks over a message being written as it stands with what is
// added to it: the channel's rules, a call its app may not make there, which
// refuses the piece, then the rules on what must not leak. A rule that only
// tells of what it finds tells once a message.
func (w *web) streamSays(ctx context.Context, me caller, one *streamed, text, blocks string) (caught, error) {
	if err := w.mayPost(ctx, me, one.channel, one.thread != 0, false); err != nil {
		return caught{}, err
	}
	said := saying{text: text, blocks: blocks}
	if err := w.uncalled(ctx, me, one.channel, &said); err != nil {
		return caught{}, err
	} else if said.text != text || said.blocks != blocks {
		return caught{}, slackapi.Refuse("restricted_action")
	}
	seen, err := w.looked(ctx, me, one.channel, saying{text: text, blocks: blocks})
	if err != nil {
		return caught{}, err
	}
	seen.alerts = slices.DeleteFunc(seen.alerts, func(alert store.DLPAlert) bool { return alert.Action != "tombstone" && one.told[alert.Rule] })
	return seen, nil
}

// streamBegins leaves the calls an app may not make as words in what a message
// it writes piece by piece begins with, as any message has them: the pieces
// after it are looked over with it (streamSays).
func (w *web) streamBegins(ctx context.Context, me caller, one *streamed) error {
	left := w.callsLeft(ctx, me, one.channel)
	for _, part := range one.parts {
		left.blocks(part)
	}
	return left.err
}

// heard notes the rules that told of the message.
func (s *streamed) heard(seen caught) {
	for _, alert := range seen.alerts {
		if s.told == nil {
			s.told = map[string]bool{}
		}
		s.told[alert.Rule] = true
	}
}

// startHidden says a message a rule hides from its first words: it stands
// hidden, whole, and nothing is added to it.
func (w *web) startHidden(ctx context.Context, me caller, channel store.Channel, said saying, metadata string) (slackapi.Result, error) {
	said.metadata = streaming(metadata, "completed")
	stands, _, err := w.say(ctx, me, channel, said, nil)
	if err != nil {
		return nil, err
	}
	w.statusOver(ctx, me, channel, said.thread)
	return slackapi.Result{"channel": channel.ID, "ts": store.TS(stands.TS)}, nil
}

// keepStreamed writes down a message being written, and says it whole to
// its readers; done, it is no longer open. One a rule hides is done as it
// stands, hidden, the rule's alert keeping what it was.
func (w *web) keepStreamed(ctx context.Context, me caller, one *streamed, before store.Stored, text, blocks, metadata string, seen caught, done bool) error {
	if seen.hidden {
		seen.keeping(before.Attachments, streaming(metadata, "completed"))
		text, blocks, metadata, done = "", "", hiddenSaid, true
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.SetSaid(one.channel.PK, before.TS, text, blocks, metadata); err != nil {
			return err
		}
		if seen.hidden {
			if err := writer.SetAttachments(one.channel.PK, before.TS, ""); err != nil {
				return err
			}
		}
		if err := seen.note(writer, before.TS); err != nil {
			return err
		}
		if done {
			return writer.CloseStream(one.channel.PK, before.TS)
		}
		return writer.KeptStream(one.channel.PK, before.TS, w.now())
	}); err != nil {
		return err
	}
	if done {
		w.apps.mu.Lock()
		one.turn.over = true
		delete(w.apps.streams, streamKey(one.channel, before.TS))
		w.apps.mu.Unlock()
	}
	after, err := me.data.Message(ctx, one.channel.PK, before.TS)
	if err == nil {
		w.announceChanged(ctx, me, one.channel, before, after)
	}
	w.tellCaught(ctx, me, seen)
	return err
}

// streamDone tells a message written piece by piece is whole: it is news
// now, and its thread's session waits again.
func (w *web) streamDone(ctx context.Context, me caller, one *streamed, ts int64) (map[string]any, error) {
	after, err := me.data.Message(ctx, one.channel.PK, ts)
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
	return object, nil
}

// addPiece keeps a piece as it came, with the alerts of what it brought,
// before it is answered: a server started anew goes on from it.
func (w *web) addPiece(ctx context.Context, me caller, one *streamed, ts int64, piece streamPiece, seen caught) error {
	raw, err := json.Marshal(piece)
	if err != nil {
		return err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := seen.note(writer, ts); err != nil {
			return err
		}
		return writer.AddStreamPiece(one.channel.PK, ts, string(raw), w.now())
	}); err != nil {
		return err
	}
	w.tellCaught(ctx, me, seen)
	return nil
}
