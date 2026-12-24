package messenger

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/richtext"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Drafts, the messenger's own methods: drafts.create, drafts.update,
// drafts.delete and drafts.list, a draft's place its destinations (one
// conversation, and a thread in it), its words rich text blocks, and beside them
// files (files_waiting.go) and messages it forwards (forwards.go). A message sent
// from a place lets the draft there go; the person's other devices hear of each
// change on the live line.
func (w *web) registerDrafts(api *slackapi.API) {
	api.Handle(draftsListMethod, reading(w.draftsList))
	api.Handle(draftsCreateMethod, changing(w.draftsCreate))
	api.Handle(draftsUpdateMethod, changing(w.draftsUpdate))
	api.Handle(draftsDeleteMethod, changing(w.draftsDelete))
	api.Handle(chatSentMessagesListMethod, reading(w.sentList))
}

// sentPlaces is how many places a page of chat.sentMessages.list answers
// when not asked for another number, and the most it answers.
const sentPlaces, sentPlacesMost = 50, 200

// sentCursor writes where the next page of the "sent" list starts.
func sentCursor(at store.SentCursor) string {
	if at.TS == 0 {
		return ""
	}
	return fmt.Sprintf("s%d.%d.%d", at.TS, at.Conversation, at.Thread)
}

// sentList answers the caller's own newest messages, one a conversation or
// thread, a page at a time to the last (cursor and limit, as the Web API's
// lists).
func (w *web) sentList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	limit := sentPlaces
	if text := arg(call, "limit"); text != "" {
		if n, err := strconv.Atoi(text); err == nil && n > 0 {
			limit = min(n, sentPlacesMost)
		}
	}
	var after store.SentCursor
	if text := arg(call, "cursor"); text != "" {
		if _, err := fmt.Sscanf(text, "s%d.%d.%d", &after.TS, &after.Conversation, &after.Thread); err != nil || after.TS <= 0 {
			return nil, slackapi.Refuse("invalid_cursor")
		}
	}
	sent, next, err := me.data.Sent(ctx, me.user.PK, after, limit)
	if err != nil {
		return nil, err
	}
	channels := map[int64]string{}
	list := []map[string]any{}
	people := map[int64]store.Person{me.user.PK: {PK: me.user.PK, ID: me.user.ID}}
	for _, message := range sent {
		id, ok := channels[message.Conversation]
		if !ok {
			channel, err := me.data.ChannelByPK(ctx, me.user.PK, message.Conversation)
			if err != nil {
				continue
			}
			id = channel.ID
			channels[message.Conversation] = id
		}
		object := messageRecord(message, people, me.workspace.ID)
		object.Channel = id
		list = append(list, slackapi.Fields(object))
	}
	return slackapi.Answer(chatSentMessagesListAnswer{Messages: list, HasMore: next.TS != 0, ResponseMetadata: conversationsCursorWire{NextCursor: sentCursor(next)}}), nil
}

// draftID is a draft's ID: Dr and thirteen letters and digits.
func draftID() (string, error) { return ids.Named("Dr", 13) }

func (w *web) draftObject(ctx context.Context, me caller, draft store.Draft, shown bool) (draftWire, error) {
	destination := draftDestinationWire{ChannelID: draft.ChannelID}
	if draft.ThreadTS != 0 {
		destination.ThreadTS = store.TS(draft.ThreadTS)
	}
	object := draftWire{
		ID: draft.ID, UserID: me.user.ID, TeamID: me.workspace.ID, Text: draft.Text,
		LastUpdatedTS: store.TS(draft.UpdatedAt), Destinations: []draftDestinationWire{destination}, Blocks: json.RawMessage("[]"),
	}
	files, err := w.draftWaiting(ctx, me, draft.Files, shown)
	if err != nil {
		return object, err
	}
	object.Files = files
	if object.Forwards, err = w.forwardsWaiting(ctx, me, draft.Forwards, shown); err != nil {
		return object, err
	}
	// Words kept as text alone (an agent's draft, words put back) come as
	// the rich text they say, so a box holds them as it holds its own.
	if blocks := cmp.Or(draft.Blocks, richtext.FromTextBlocks(draft.Text)); blocks != "" {
		object.Blocks = json.RawMessage(blocks)
	}
	return object, nil
}

// draftWords reads a draft's blocks and its text (their words when not
// given).
func draftWords(call *slackapi.Call) (text, blocks string, err error) {
	blocks, _, err = blocksArg(call)
	if err != nil {
		return "", "", err
	}
	text, _ = call.Args["text"].(string)
	if strings.TrimSpace(text) == "" && blocks != "" {
		text = richtext.Words(blocks)
	}
	return text, blocks, nil
}

func (w *web) draftsList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	drafts, err := me.data.Drafts(ctx, me.user.PK)
	if err != nil {
		return nil, err
	}
	list := []draftWire{}
	for _, draft := range drafts {
		object, err := w.draftObject(ctx, me, draft, showsFiles(call))
		if err != nil {
			return nil, err
		}
		// One left with files alone, all of them gone since, holds nothing; a
		// message to forward that is gone still says so.
		if strings.TrimSpace(draft.Text) == "" && len(object.Files) == 0 && len(object.Forwards) == 0 {
			continue
		}
		list = append(list, object)
	}
	return slackapi.Answer(draftsListAnswer{Drafts: list}), nil
}

func (w *web) draftsCreate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	var destinations []struct {
		ChannelID string `json:"channel_id"`
		ThreadTS  string `json:"thread_ts"`
	}
	if json.Unmarshal([]byte(arg(call, "destinations")), &destinations) != nil || len(destinations) != 1 {
		return nil, slackapi.Refuse("invalid_destinations")
	}
	channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, destinations[0].ChannelID)
	if errors.Is(err, store.ErrNotFound) || (err == nil && !channel.IsMember) {
		return nil, slackapi.Refuse("channel_not_found")
	} else if err != nil {
		return nil, err
	}
	var thread int64
	if destinations[0].ThreadTS != "" {
		var ok bool
		if thread, ok = store.ParseTS(destinations[0].ThreadTS); !ok {
			return nil, slackapi.Refuse("invalid_destinations")
		}
	}
	text, blocks, err := draftWords(call)
	if err != nil {
		return nil, err
	}
	files, err := draftFiles(call)
	if err != nil {
		return nil, err
	}
	forwards, says, err := w.forwardsArg(ctx, me, call)
	if err != nil {
		return nil, err
	}
	id, err := draftID()
	if err != nil {
		return nil, err
	}
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		if err := unchangedDraft(writer, call, me.user.PK, channel.PK, thread); err != nil {
			return err
		}
		// Words moved here from elsewhere — a scheduled message, one taken
		// back — join what was left here; the box's own saving is the same
		// draft going on.
		join := flag(call, "join")
		if join {
			id, err = writer.JoinDraft(id, me.user.PK, channel.PK, thread, text, blocks, files, w.now())
		} else {
			id, err = writer.SaveDraft(id, me.user.PK, channel.PK, thread, text, blocks, files, w.now())
		}
		if err != nil || !says {
			return err
		}
		return writer.DraftForwards(id, forwards, join)
	})
	if err != nil {
		return nil, err
	}
	return w.answerDraft(ctx, me, id, showsFiles(call))
}

// unchangedDraft refuses to put words in place of a draft that changed since
// the caller knew it (draft_changed), where they say when it last changed as
// they knew it (last_updated_ts, "0" for no draft there): two devices of one
// person writing at a place at once, or one that was cut off, write nothing
// over unseen — the screens read what is there and save the two together.
func unchangedDraft(writer *store.Writer, call *slackapi.Call, user, conversation, thread int64) error {
	known := arg(call, "last_updated_ts")
	if known == "" {
		return nil
	}
	at, err := writer.DraftUpdatedAt(user, conversation, thread)
	if err != nil {
		return err
	}
	if at != 0 && store.TS(at) != known {
		return slackapi.Refuse("draft_changed")
	}
	return nil
}

func (w *web) draftsUpdate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	text, blocks, err := draftWords(call)
	if err != nil {
		return nil, err
	}
	files, err := draftFiles(call)
	if err != nil {
		return nil, err
	}
	forwards, says, err := w.forwardsArg(ctx, me, call)
	if err != nil {
		return nil, err
	}
	id := arg(call, "draft_id")
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.UpdateDraft(id, me.user.PK, text, blocks, files, w.now()); err != nil || !says {
			return err
		}
		return writer.DraftForwards(id, forwards, false)
	})
	if errors.Is(err, store.ErrNotFound) {
		return nil, slackapi.Refuse("draft_not_found")
	} else if err != nil {
		return nil, err
	}
	return w.answerDraft(ctx, me, id, showsFiles(call))
}

func (w *web) draftsDelete(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	id := arg(call, "draft_id")
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		// An emptied box's draft goes as the box knew it; asked for by itself, whatever it holds.
		if known := arg(call, "last_updated_ts"); known != "" {
			if at, err := writer.DraftUpdated(me.user.PK, id); err != nil {
				return err
			} else if store.TS(at) != known {
				return slackapi.Refuse("draft_changed")
			}
		}
		return writer.DeleteDraft(id, me.user.PK, w.now())
	})
	if errors.Is(err, store.ErrNotFound) {
		return nil, slackapi.Refuse("draft_not_found")
	} else if err != nil {
		return nil, err
	}
	w.live.Send([]string{me.account.UserID}, draftDeleted(id))
	return slackapi.Result{}, nil
}

// answerDraft answers a saved draft and tells the person's devices.
func (w *web) answerDraft(ctx context.Context, me caller, id string, shown bool) (slackapi.Result, error) {
	draft, err := me.data.Draft(ctx, me.user.PK, id)
	if err != nil {
		return nil, err
	}
	object, err := w.draftObject(ctx, me, draft, shown)
	if err != nil {
		return nil, err
	}
	w.live.Send([]string{me.account.UserID}, realtime.Event(slackapi.Fields(draftUpdateEventWire{Type: draftUpdateEvent, Draft: object})))
	return slackapi.Answer(draftAnswer{Draft: object}), nil
}

// draftDeleted is the live line's word that a draft went.
func draftDeleted(id string) realtime.Event {
	return realtime.Event(slackapi.Fields(draftDeleteEventWire{Type: draftDeleteEvent, DraftID: id}))
}
