package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// What a draft, a scheduled message or a message being sent forwards beside
// its words (forwards, the messenger's own): messages, each named by its
// conversation and its time, and never by what it says — the server reads it,
// as whoever writes. A draft's are read each time it is, and once more as it is
// sent: edited since, the message forwarded goes as it is now; deleted, or in a
// conversation its writer may no longer read, it isn't sent, and nothing else
// is either (forwarded_message_not_found), so it never drops out unsaid. A
// scheduled message keeps what it forwards as it was when it was scheduled.

// mostForwards is how many messages one forwards at most.
const mostForwards = 10

// forwardsArg reads the messages a call forwards (forwards); given is false
// where it doesn't say, which leaves those there are. An app writing as itself
// or with a token of its own forwards none: what it may post is not what it may
// read.
func (w *web) forwardsArg(ctx context.Context, me caller, call *slackapi.Call) (messages []store.MessageAt, given bool, err error) {
	named := []waitingForwardWire{}
	if given, err = structured(call, "forwards", &named); err != nil || !given {
		return nil, false, err
	}
	if len(named) > mostForwards {
		return nil, true, slackapi.Refuse("too_many_forwards")
	}
	if len(named) > 0 && (call.Token != nil || me.app != "") {
		return nil, true, slackapi.Refuse("not_allowed_token_type")
	}
	for _, one := range named {
		ts, ok := store.ParseTS(one.TS)
		pk, err := me.data.ConversationPK(ctx, one.ChannelID)
		if errors.Is(err, store.ErrNotFound) || err == nil && !ok {
			return nil, true, slackapi.Refuse("forwarded_message_not_found")
		}
		if err != nil {
			return nil, true, err
		}
		message := store.MessageAt{Conversation: pk, ChannelID: one.ChannelID, TS: ts}
		if !slices.Contains(messages, message) {
			messages = append(messages, message)
		}
	}
	return messages, true, nil
}

// original is a message as whoever forwards it reads it now, and the
// conversation it is in: channel_not_found where they don't read that,
// message_not_found where the message isn't there any more.
func (w *web) original(ctx context.Context, me caller, channel, at string) (store.Channel, store.Stored, error) {
	source, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, channel)
	if errors.Is(err, store.ErrNotFound) || err == nil && !source.IsMember && source.Kind != "public" {
		return source, store.Stored{}, slackapi.Refuse("channel_not_found")
	} else if err != nil {
		return source, store.Stored{}, err
	}
	ts, ok := store.ParseTS(at)
	if !ok {
		return source, store.Stored{}, slackapi.Refuse("message_not_found")
	}
	original, err := me.data.Message(ctx, source.PK, ts)
	if errors.Is(err, store.ErrNotFound) || err == nil && original.Deleted {
		return source, original, slackapi.Refuse("message_not_found")
	}
	return source, original, err
}

// forwardCard is a message to forward as the card it goes as, read now by
// whoever forwards it (original).
func (w *web) forwardCard(ctx context.Context, me caller, message store.MessageAt) (map[string]any, error) {
	source, original, err := w.original(ctx, me, message.ChannelID, store.TS(message.TS))
	if err != nil {
		return nil, err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{original.User})
	if err != nil {
		return nil, err
	}
	return shareAttachment(original, source, people[original.User], me.workspace.ID), nil
}

// forwardCards are the cards of the messages something forwards, as it keeps
// them, "" for none — each as it is now, but for those kept already (kept, in
// the order of keptAt), which stay as they were. One that can't be forwarded any
// more refuses them all (forwarded_message_not_found).
func (w *web) forwardCards(ctx context.Context, me caller, messages, keptAt []store.MessageAt, kept string) (string, error) {
	if len(messages) == 0 {
		return "", nil
	}
	had := []json.RawMessage{}
	if kept != "" {
		if err := json.Unmarshal([]byte(kept), &had); err != nil {
			return "", err
		}
	}
	cards := []any{}
	for _, message := range messages {
		if at := slices.Index(keptAt, message); at >= 0 && at < len(had) {
			cards = append(cards, had[at])
			continue
		}
		card, err := w.forwardCard(ctx, me, message)
		if isRefusal(err) {
			return "", slackapi.Refuse("forwarded_message_not_found")
		} else if err != nil {
			return "", err
		}
		cards = append(cards, card)
	}
	raw, err := json.Marshal(cards)
	return string(raw), err
}

// forwardsWaiting are the messages a draft forwards as its writer reads them
// now: each with its card, or that it is gone — deleted since, or no longer
// theirs to read. An app with a token of its own is told where they stand
// alone (shown).
func (w *web) forwardsWaiting(ctx context.Context, me caller, messages []store.MessageAt, shown bool) ([]waitingForwardWire, error) {
	var waiting []waitingForwardWire
	for _, message := range messages {
		one := waitingForwardWire{ChannelID: message.ChannelID, TS: store.TS(message.TS)}
		if shown {
			card, err := w.forwardCard(ctx, me, message)
			if err != nil && !isRefusal(err) {
				return nil, err
			}
			if one.Gone = err != nil; !one.Gone {
				one.Attachments = []map[string]any{card}
			}
		}
		waiting = append(waiting, one)
	}
	return waiting, nil
}

// forwardsScheduled are the messages a scheduled message forwards, each with
// its card as it goes.
func forwardsScheduled(item store.Scheduled) []waitingForwardWire {
	cards := []map[string]any{}
	if len(item.Forwards) == 0 || json.Unmarshal([]byte(item.Attachments), &cards) != nil {
		return nil
	}
	waiting := make([]waitingForwardWire, len(item.Forwards))
	for at, message := range item.Forwards {
		waiting[at] = waitingForwardWire{ChannelID: message.ChannelID, TS: store.TS(message.TS)}
		if at < len(cards) {
			waiting[at].Attachments = []map[string]any{cards[at]}
		}
	}
	return waiting
}

// noteForwards counts each message forwarded among those its people shared.
func noteForwards(writer *store.Writer, messages []store.MessageAt, me caller, w *web) error {
	for _, message := range messages {
		if err := writer.NoteShare(message.Conversation, message.TS, me.user.PK, w.now()); err != nil {
			return err
		}
	}
	return nil
}

// along is what a message goes with beside its words: messages it forwards
// (forwards) and, with those, files (files).
type along struct {
	forwards []store.MessageAt
	files    []store.File
	picked   map[string]store.File
}

// takeAlong reads what a call sends beside its words and puts it in what is to
// be said: the messages it forwards as they are now, and the files, its writer's own from
// then on whether or not the message goes.
func (w *web) takeAlong(ctx context.Context, me caller, channel store.Channel, call *slackapi.Call, said *saying) (along, error) {
	taken := along{}
	var err error
	if taken.forwards, _, err = w.forwardsArg(ctx, me, call); err != nil {
		return taken, err
	}
	if len(taken.forwards) == 0 {
		if strings.TrimSpace(said.text) == "" && said.blocks == "" && said.attachments == "" {
			return taken, slackapi.Refuse("no_text")
		}
		return taken, nil
	}
	if said.attachments, err = w.forwardCards(ctx, me, taken.forwards, nil, ""); err != nil {
		return taken, err
	}
	wanted, err := uploadsWanted(call)
	if err != nil || len(wanted) == 0 {
		return taken, err
	}
	if err := w.mayCarry(ctx, me, channel); err != nil {
		return taken, err
	}
	if taken.picked, err = w.pickedFiles(ctx, me, wanted); err != nil {
		return taken, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) (err error) {
		taken.files, err = completeUploads(ctx, writer, me, wanted, taken.picked, w.now())
		return err
	}); err != nil {
		return taken, err
	}
	said.marks, said.files = store.MarkFile, taken.files
	return taken, nil
}

// shareAlong puts what went with a message where it stands, in the write that
// keeps it.
func (w *web) shareAlong(writer *store.Writer, me caller, channel store.Channel, ts int64, taken along) error {
	for _, file := range taken.files {
		if err := writer.ShareFile(file.PK, channel.PK, ts, me.user.PK, w.now()); err != nil {
			return err
		}
	}
	return noteForwards(writer, taken.forwards, me, w)
}

// tellAlong tells of the files that went with a message once it stands.
func (w *web) tellAlong(ctx context.Context, me caller, channel store.Channel, taken along) {
	for _, file := range taken.files {
		w.tellFileMade(me, file, taken.picked)
		w.tellFileShared(ctx, me, channel, file.ID, me.user.ID)
	}
}
