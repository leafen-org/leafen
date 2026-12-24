package messenger

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A message changed: what its writer — or its app, by chat.update or where
// it answers a press — puts in place of what it said.

// edit is what a change puts in a message: its words, and its blocks, its
// cards (as they are given: a message's own links' previews and what it
// forwards stay with it), its metadata and its files, nil for those that stay.
type edit struct {
	text                          string
	blocks, attachments, metadata *string
	files                         *fileChange
}

// editArg reads what a call changes a message to, as Slack's chat.update:
// blocks given replace the message's, an empty list takes them away, and
// words given without any take them away too, as those are what is shown
// then; cards given replace the message's, an empty list takes them away,
// and none given keeps them; its files too. Cards, blocks or files given alone
// leave its words, and one with files may say nothing beside them. A change of
// the whole message keeps nothing that isn't given.
func editArg(call *slackapi.Call, message store.Stored, whole bool) (edit, error) {
	if whole {
		message = store.Stored{}
	}
	changed := edit{text: textArg(call)}
	blocks, given, err := blocksArg(call)
	if err != nil {
		return changed, err
	}
	cards, carded, err := attachmentsArg(call)
	if err != nil {
		return changed, err
	}
	if markdown := markdownArg(call); strings.TrimSpace(markdown) != "" {
		if changed.text != "" || blocks != "" {
			return changed, slackapi.Refuse("markdown_text_conflict")
		}
		if blocks, given, err = markdownBlocks(markdown); err != nil {
			return changed, err
		}
	}
	wanted, filed, err := fileArg(call)
	if err != nil {
		return changed, err
	}
	filled := len(message.Files) > 0
	if filed {
		filled, changed.files = len(wanted) > 0, filesBetween(message.Files, wanted)
	}
	worded := strings.TrimSpace(changed.text) != ""
	if given || worded || whole {
		changed.blocks = &blocks
	}
	if carded || whole {
		changed.attachments = &cards
	}
	switch {
	case worded:
	case blocks != "":
		changed.text = wordsOf(blocks)
	case given && filled:
	case filed && !given && (filled || strings.TrimSpace(message.Text) != ""):
		changed.text = message.Text
	case !carded || cards == "" && strings.TrimSpace(message.Text) == "" && (given || message.Blocks == ""):
		return changed, slackapi.Refuse("no_text")
	default:
		changed.text = message.Text
	}
	if utf8.RuneCountInString(changed.text) > maxText {
		return changed, slackapi.Refuse("msg_too_long")
	}
	return changed, nil
}

// cardsWith are a message's cards with an app's put in place of those an
// app gave it: what it forwards and its links' previews, which the
// messenger keeps there itself, stay.
func cardsWith(before, given string) string {
	var cards []map[string]any
	if given != "" && json.Unmarshal([]byte(given), &cards) != nil {
		return before
	}
	var had, forwards, previews []map[string]any
	_ = json.Unmarshal([]byte(before), &had)
	for _, one := range had {
		if _, preview := one["from_url"]; preview {
			previews = append(previews, one)
		} else if one["is_share"] == true || one["is_msg_unfurl"] == true {
			forwards = append(forwards, one)
		}
	}
	if cards = append(forwards, cards...); len(cards) == 0 {
		return withUnfurls("", previews)
	}
	kept, err := json.Marshal(cards)
	if err != nil {
		return before
	}
	return withUnfurls(string(kept), previews)
}

// editElsewhere has the server that keeps a channel change a message of
// someone here in it. What a rule here hides isn't sent to stand hidden
// there.
func (w *web) editElsewhere(ctx context.Context, me caller, host store.RemoteServer, channel store.Channel, message store.Stored, call *slackapi.Call) (slackapi.Result, error) {
	changed, err := editArg(call, message, false)
	if err != nil {
		return nil, err
	}
	if changed, err = w.uncalledEdit(ctx, me, channel, changed); err != nil {
		return nil, err
	}
	seen, err := w.looked(ctx, me, channel, changed.said())
	if err != nil {
		return nil, err
	}
	if seen.hidden {
		return nil, w.refuseCaught(ctx, me, seen)
	}
	job := map[string]any{"ts": store.TS(message.TS), "text": changed.text}
	if changed.files.changes() {
		if err := w.refuseAcross(ctx, me, me.workspace.ID, "files"); err != nil && len(changed.files.come) > 0 {
			return nil, err
		}
		if job["files"], job["files_gone"], err = w.carryChange(ctx, me, host, channel, changed.files); err != nil {
			return nil, err
		}
	}
	if changed.blocks != nil {
		job["blocks"] = sentJSON(*changed.blocks)
	} else {
		job["blocks"] = sentJSON(message.Blocks)
	}
	// A list, empty too, replaces the cards; none keeps them, as a server
	// from before this does.
	if changed.attachments != nil {
		job["attachments"] = json.RawMessage(cmpOr(*changed.attachments, "[]"))
	}
	if _, err := w.forward(ctx, me, host, channel, "message.update", job); err != nil {
		return nil, err
	}
	if err := w.noteCaught(ctx, me, seen, message.TS); err != nil {
		return nil, err
	}
	return slackapi.Answer(chatUpdateAnswer{Channel: channel.ID, TS: store.TS(message.TS), Text: changed.text}), nil
}

// takeChange is another server's person changing or deleting their message.
func (w *web) takeChange(remove bool) federationOp {
	return func(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
		var asked struct {
			TS          string            `json:"ts"`
			Text        string            `json:"text"`
			Blocks      json.RawMessage   `json:"blocks"`
			Attachments *[]map[string]any `json:"attachments"`
			Files       []fileGoing       `json:"files"`
			FilesGone   []string          `json:"files_gone"`
		}
		me, channel, user, err := w.sharedFrom(ctx, data, key, body, &asked)
		if err != nil {
			return nil, err
		}
		ts, ok := store.ParseTS(asked.TS)
		if !ok {
			return nil, slackapi.Refuse("message_not_found")
		}
		message, err := data.Message(ctx, channel.PK, ts)
		if err != nil {
			return nil, found(err, "message_not_found")
		}
		if message.User != user.PK {
			return nil, slackapi.Refuse("cant_update_message")
		}
		if remove {
			return map[string]any{}, w.deleteMessage(ctx, me, channel, message)
		}
		blocks, err := sharedBlocks(asked.Blocks)
		if err != nil {
			return nil, err
		}
		// A workflow's message whose button was pressed there is drawn anew,
		// as the rules on leaks let it.
		files, err := takenChange(message.Files, asked.Files, asked.FilesGone)
		if err != nil {
			return nil, err
		}
		if strings.HasPrefix(message.Bot, "Wf") && asked.Text == message.Text && asked.Attachments == nil && !files.changes() {
			if seen, err := w.looked(ctx, me, channel, saying{text: asked.Text, blocks: blocks}); err == nil && !seen.hidden {
				return map[string]any{}, w.redrawn(ctx, me, channel, message.TS, blocks)
			}
		}
		changed := edit{text: asked.Text, blocks: &blocks, files: files}
		if asked.Attachments != nil {
			// What a card says is forwarded, and its files, came with the
			// message itself and stay with it (cardsWith).
			for _, card := range *asked.Attachments {
				ownCard(card)
			}
			cards := sharedCards(*asked.Attachments, func(string) bool { return false }, theirAuthor(ctx, data, me.remote))
			changed.attachments = &cards
		}
		if strings.TrimSpace(asked.Text) == "" && blocks == "" && message.Attachments == "" && (changed.attachments == nil || *changed.attachments == "") &&
			len(message.Files)+len(files.come)-len(files.gone) == 0 {
			return nil, slackapi.Refuse("no_text")
		}
		if tooLong(asked.Text) {
			return nil, slackapi.Refuse("msg_too_long")
		}
		_, edited, err := w.putEdit(ctx, me, channel, message, changed)
		if err == nil {
			w.unfurlTheirs(me, channel, edited, true)
		}
		return map[string]any{}, err
	}
}

// said is what a change says anew, for the rules on what must not leak.
func (changed edit) said() saying {
	said := saying{text: changed.text}
	if changed.blocks != nil {
		said.blocks = *changed.blocks
	}
	if changed.attachments != nil {
		said.attachments = *changed.attachments
	}
	return said
}

// editMessage puts what a call says in a message in place of its own, or of
// the whole of it.
func (w *web) editMessage(ctx context.Context, me caller, channel store.Channel, message store.Stored, call *slackapi.Call, whole bool) (slackapi.Result, error) {
	changed, err := editArg(call, message, whole)
	if err != nil {
		return nil, err
	}
	// An app's metadata given replaces the message's, an empty one ({})
	// removes it, and none keeps it, as Slack's chat.update.
	if me.app != "" {
		event, given, err := metadataArg(call)
		if err != nil {
			return nil, err
		}
		if given {
			metadata := withEvent(message.Metadata, event)
			changed.metadata = &metadata
		}
	}
	object, edited, err := w.putEdit(ctx, me, channel, message, changed)
	if err != nil {
		return nil, err
	}
	if call.Person.App.ID == "" {
		w.unfurlLater(me, channel, message.TS, edited.Text, edited.Blocks, true)
	}
	// A thread's parent says to its editor what it says to its reader.
	marked := []messageWire{object}
	if err := w.threadsMarked(ctx, me, channel, marked); err != nil {
		return nil, err
	}
	marked[0].goesOut(me.app != "")
	// The answer says its time once, beside it.
	said := slackapi.Fields(marked[0])
	delete(said, "ts")
	// Its words as they stand: a call it may not make there left as words.
	return slackapi.Answer(chatUpdateAnswer{Channel: channel.ID, TS: store.TS(message.TS), Text: edited.Text, Message: said}), nil
}

// putEdit puts a change in a message, looked over as a new one is — a call
// its writer may not make there left as words too (uncalled) —, and tells
// its people; it is the message as it is told and as it stands.
func (w *web) putEdit(ctx context.Context, me caller, channel store.Channel, message store.Stored, changed edit) (messageWire, store.Stored, error) {
	changed, err := w.uncalledEdit(ctx, me, channel, changed)
	if err != nil {
		return messageWire{}, store.Stored{}, err
	}
	if err := w.mayTake(ctx, me, channel, changed.files); err != nil {
		return messageWire{}, store.Stored{}, err
	}
	seen, err := w.looked(ctx, me, channel, changed.said())
	if err != nil {
		return messageWire{}, store.Stored{}, err
	}
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		if _, err := writer.EditBlocks(channel.PK, message.TS, changed.text, changed.blocks, me.user.PK, w.now()); err != nil {
			return err
		}
		if err := changed.files.put(ctx, writer, me, channel.PK, message.TS, w.now()); err != nil {
			return err
		}
		// The cards as they are now: a link's preview may have come since
		// the message was read.
		now, err := me.data.Message(ctx, channel.PK, message.TS)
		if err != nil {
			return err
		}
		cards, metadata := now.Attachments, message.Metadata
		if changed.attachments != nil {
			cards = cardsWith(cards, *changed.attachments)
		}
		if changed.metadata != nil {
			metadata = *changed.metadata
		}
		if seen.hidden {
			// What stays beside the new words is kept with them, to be put
			// back whole.
			seen.keeping(cards, metadata)
			if err := writer.SetSaid(channel.PK, message.TS, "", "", hiddenSaid); err != nil {
				return err
			}
			cards = ""
		} else if changed.metadata != nil {
			if err := writer.SetMetadata(channel.PK, message.TS, metadata); err != nil {
				return err
			}
		}
		if cards != now.Attachments {
			if err := writer.SetAttachments(channel.PK, message.TS, cards); err != nil {
				return err
			}
		}
		return seen.note(writer, message.TS)
	})
	if errors.Is(err, store.ErrFileKept) {
		return messageWire{}, store.Stored{}, slackapi.Refuse("file_kept")
	}
	if err != nil {
		return messageWire{}, store.Stored{}, err
	}
	w.tellCaught(ctx, me, seen)
	object, edited, err := w.messageEdited(ctx, me, channel, message)
	if err == nil {
		w.tellFiles(ctx, me, channel, changed.files)
	}
	return object, edited, err
}

// messageEdited tells whoever sees a message that it says something else
// now, and returns it as it stands.
func (w *web) messageEdited(ctx context.Context, me caller, channel store.Channel, message store.Stored) (messageWire, store.Stored, error) {
	edited, err := me.data.Message(ctx, channel.PK, message.TS)
	if err != nil {
		return messageWire{}, store.Stored{}, err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, usersOf([]store.Stored{edited, message}))
	if err != nil {
		return messageWire{}, store.Stored{}, err
	}
	record := messageRecord(edited, people, me.workspace.ID)
	if editor, ok := people[me.user.PK]; ok {
		record.Edited = &messageEditedWire{User: editor.ID, TS: store.TS(edited.EditedTS)}
	}
	before := messageRecord(message, people, me.workspace.ID)
	w.filesChanged(ctx, edited, message, &record, &before, people)
	if accounts, err := me.data.MemberAccounts(ctx, channel.PK); err == nil {
		w.live.Send(accounts, messageChanged(channel, record, &before, store.TS(edited.EditedTS)))
	}
	w.tellMetadata(ctx, me, channel, slackapi.Fields(record), slackapi.Fields(before))
	return record, edited, nil
}
