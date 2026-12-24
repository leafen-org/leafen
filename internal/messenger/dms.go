package messenger

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// clientDMs lists the person's direct and group direct messages for the DMs tab
// (client.dms, the messenger's own): the newest first, each with its newest
// message's first words, the ones with none last; limit (default 100, at most
// 200) and cursor page through them; query (ours) keeps to those a search finds
// by their people's names.
func (w *web) clientDMs(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	limit := 100
	if raw := arg(call, "limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = min(n, 200)
		}
	}
	after := store.DMCursor{}
	if cursor := arg(call, "cursor"); cursor != "" {
		if _, err := fmt.Sscanf(cursor, "%d-%d", &after.Latest, &after.Conversation); err != nil {
			return nil, slackapi.Refuse("invalid_cursor")
		}
	}
	// A search's (ours): those whose people it names (dms_found.go).
	page, next, err := []store.Channel(nil), store.DMCursor{}, error(nil)
	if text := strings.TrimSpace(arg(call, "query")); text != "" {
		page, next, err = w.foundDMs(ctx, me, text, after, limit)
	} else {
		page, next, err = me.data.DirectMessages(ctx, me.user.PK, me.workspace, after, limit)
	}
	if err != nil {
		return nil, err
	}
	var others, pks []int64
	for _, channel := range page {
		others = append(others, channel.Others...)
		pks = append(pks, channel.PK)
	}
	// One letter past those shown says the words go on.
	latest, err := me.data.LatestMessages(ctx, pks, previewLetters+1)
	if err != nil {
		return nil, err
	}
	newest := []store.Stored{}
	for _, message := range latest {
		others = append(others, message.User)
		newest = append(newest, message)
	}
	held, err := me.data.Held(ctx, newest)
	if err != nil {
		return nil, err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, others)
	if err != nil {
		return nil, err
	}
	listed := []clientDMWire{}
	for _, channel := range page {
		item := clientDMWire{Channel: conversationObject(me, channel, people)}
		if message, ok := latest[channel.PK]; ok && !message.Deleted {
			item.Latest = slackapi.Fields(previewRecord(message, people, me.workspace.ID))
			if holds, ok := held[message.ID]; ok {
				item.Held = &messageHeldWire{Kind: holds.Kind, Name: holds.Name, Count: holds.Count}
			}
		}
		listed = append(listed, item)
	}
	cursor := ""
	if next != (store.DMCursor{}) {
		cursor = fmt.Sprintf("%d-%d", next.Latest, next.Conversation)
	}
	return slackapi.Answer(clientDMsAnswer{Ims: listed, ResponseMetadata: conversationsCursorWire{NextCursor: cursor}}), nil
}

// previewLetters is how much of a message's words a list of conversations
// carries: more than the line it shows them on holds.
const previewLetters = 1000

// previewRecord is a message as a list of conversations shows it, on one
// line: who wrote it, what kind it is and its first words — none of its
// blocks, attachments or files, which could be any size, and which
// LatestMessages doesn't read.
func previewRecord(message store.Stored, people map[int64]store.Person, team string) messageWire {
	message.Blocks, message.Attachments = "", ""
	record := messageRecord(message, people, team)
	if text := cutTo(record.Text, previewLetters); len(text) < len(record.Text) {
		// A mention or a link cut in two isn't one: the words end before it.
		if open := strings.LastIndexByte(text, '<'); open > 0 && !strings.Contains(text[open:], ">") {
			text = text[:open]
		}
		record.Text = text
	}
	return record
}
