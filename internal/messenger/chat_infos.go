package messenger

import (
	"context"
	"encoding/json"

	"leafen.org/leafen/internal/messenger/richtext"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A message's link put in a message is drawn as the message it names, for each
// who reads it as they may read that one (chat.infos): nothing of what a link
// names is kept with the link, so a private channel's words reach nobody in
// another conversation who doesn't read them there. Whoever wrote the link may
// take its card away; the link keeps that about itself (card: false).

// chatInfos are messages by where and when each is, as the caller reads them
// now — the messenger's own, for its screens.
func (w *web) chatInfos(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	asked := []struct {
		Channel string `json:"channel"`
		TS      string `json:"ts"`
	}{}
	if given, err := structured(call, "messages", &asked); err != nil {
		return nil, err
	} else if !given || len(asked) == 0 || len(asked) > mostAsked {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	infos := make([]chatInfoWire, 0, len(asked))
	for _, one := range asked {
		info := chatInfoWire{Channel: one.Channel, TS: one.TS}
		source, message, err := w.original(ctx, me, one.Channel, one.TS)
		if err != nil && !isRefusal(err) {
			return nil, err
		}
		// One it may not read and one that isn't there are told alike.
		if err == nil && readable(me, source) {
			records, err := w.messageRecords(ctx, me, source, []store.Stored{message})
			if err != nil {
				return nil, err
			}
			if len(records) == 1 {
				info.Message, info.IsPrivate = &records[0], source.Kind != "public"
				if source.Kind == "public" || source.Kind == "private" {
					info.ChannelName = source.Name
				}
			}
		}
		infos = append(infos, info)
	}
	return slackapi.Answer(chatInfosAnswer{Messages: infos}), nil
}

// takeCardAway keeps of a message's own link that it has no card (link), for
// whoever wrote it: its words are as they were, and it isn't edited by it.
func (w *web) takeCardAway(ctx context.Context, me caller, channel store.Channel, message store.Stored, link string) error {
	blocks := message.Blocks
	if blocks == "" {
		blocks = richtext.FromTextBlocks(message.Text)
	}
	var list []any
	if json.Unmarshal([]byte(blocks), &list) != nil || !cardless(list, link) {
		return slackapi.Refuse("attachment_not_found")
	}
	kept, err := json.Marshal(list)
	if err != nil {
		return err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		return writer.SetBlocks(channel.PK, message.TS, string(kept))
	}); err != nil {
		return err
	}
	if after, err := me.data.Message(ctx, channel.PK, message.TS); err == nil {
		w.announceChanged(ctx, me, channel, message, after)
	}
	return nil
}

// cardless marks every link to an address within rich text as one without a
// card, and says whether there was one.
func cardless(node any, link string) bool {
	found := false
	switch value := node.(type) {
	case []any:
		for _, one := range value {
			found = cardless(one, link) || found
		}
	case map[string]any:
		if value["type"] == "link" && value["url"] == link {
			value["card"] = false
			return true
		}
		found = cardless(value["elements"], link)
	}
	return found
}
