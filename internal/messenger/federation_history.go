package messenger

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A copy of a shared channel has all that was said in it, threads too: as
// it is made — or shared again, or approved — it asks its host for it a page
// at a time, newest first (channel.history), from where it got to if this
// server stopped on the way. What the host tells meanwhile waits for the
// page being put in, so nothing falls between the two.

const (
	// wholePage is how many messages a page holds at most, and pageBytes
	// about how much: one page never outgrows a request.
	wholePage = 200
	pageBytes = 4 << 20
)

// takeHistory gives a server a channel is shared with a page of what was
// said in it before a time, or one message of it (ts).
func (w *web) takeHistory(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var asked struct {
		Before string `json:"before"`
		TS     string `json:"ts"`
	}
	channel, server, shared, err := w.sharedWith(ctx, data, key, body, &asked)
	if err != nil {
		return nil, err
	}
	if !shared {
		return nil, slackapi.Refuse("channel_not_found")
	}
	var page, parents []store.Stored
	more := false
	if ts, ok := store.ParseTS(asked.TS); ok {
		one, err := data.Message(ctx, channel.PK, ts)
		if err != nil {
			return nil, found(err, "message_not_found")
		}
		page = []store.Stored{one}
	} else {
		before, _ := store.ParseTS(asked.Before)
		if page, parents, more, err = data.Whole(ctx, channel.PK, before, wholePage); err != nil {
			return nil, err
		}
	}
	workspace := store.Workspace{ID: firstWorkspace(channel), Org: channel.Org}
	people, err := data.PeopleByPK(ctx, workspace, append(usersOf(page), usersOf(parents)...))
	if err != nil {
		return nil, err
	}
	pins, err := w.marksOf(ctx, caller{data: data, workspace: workspace}, channel)
	if err != nil {
		return nil, err
	}
	told := func(message store.Stored) map[string]any {
		record := messageRecord(message, people, workspace.ID)
		w.filesOn(ctx, message, &record, people)
		pins.mark(&record, message.TS)
		return slackapi.Fields(record)
	}
	messages, held, next := []map[string]any{}, 0, ""
	for at, message := range page {
		object := told(message)
		raw, err := json.Marshal(object)
		if err != nil {
			return nil, err
		}
		if held += len(raw); at > 0 && held > pageBytes {
			more = true
			break
		}
		messages = append(messages, object)
		next = store.TS(message.TS)
	}
	for _, message := range parents {
		messages = append(messages, told(message))
	}
	for at, object := range messages {
		if messages[at], err = w.federation.named(ctx, server, object); err != nil {
			return nil, err
		}
	}
	if !more {
		next = ""
	}
	ids := make([]string, 0, len(people))
	for _, person := range people {
		ids = append(ids, person.ID)
	}
	for _, object := range messages {
		if by := mcpArg(object, "inviter"); by != "" && !slices.Contains(ids, by) {
			ids = append(ids, by)
		}
	}
	names, err := data.NamesOf(ctx, ids)
	if err != nil {
		return nil, err
	}
	theirs, err := data.TheirIDs(ctx, server)
	if err != nil {
		return nil, err
	}
	own, err := data.OwnIDs(ctx, server)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(map[string]any{"event": messages, "names": names})
	if err != nil {
		return nil, err
	}
	_, answer := asTheirs(string(raw), theirs, own)
	return map[string]any{"messages": answer["event"], "names": answer["names"], "yours": answer["yours"], "next": next}, nil
}

// historyPage is a page of a channel's messages as its host gives it.
type historyPage struct {
	Messages []map[string]any  `json:"messages"`
	Names    map[string]string `json:"names"`
	Yours    []string          `json:"yours"`
	Next     string            `json:"next"`
}

// askHistory asks a copy's host for messages of it, and has the host speak
// of those in them: read once, as a page, holding its room while it is put
// in.
func (w *web) askHistory(ctx context.Context, host *hostSays, job map[string]any) (historyPage, error) {
	page := historyPage{}
	job["channel"] = host.channel.ID
	err := w.federateInto(ctx, host.data, host.server.Address, "channel.history", job, &page)
	if errors.Is(err, errAnswerShape) {
		return historyPage{}, slackapi.Refuse("invalid_arguments")
	} else if err != nil {
		return historyPage{}, err
	}
	host.names, host.yours = page.Names, page.Yours
	return page, nil
}

// bringParent has the message a thread hangs from come into a copy that
// hasn't got it; one its host has no more leaves a place for its answers.
func (w *web) bringParent(ctx context.Context, me caller, host hostSays, ts int64) error {
	page, err := w.askHistory(ctx, &host, map[string]any{"ts": store.TS(ts)})
	refusal := (*slackapi.Error)(nil)
	if err != nil && !(asRefusal(err, &refusal) && refusal.Code == "message_not_found") {
		return err
	}
	if _, err := w.bring(ctx, me, host, page.Messages); err != nil {
		return err
	}
	return me.data.Write(ctx, func(writer *store.Writer) error { return writer.SettleOldThreads(host.channel.PK, []int64{ts}) })
}

// bring puts messages of before in a copy, with their reactions, files and
// pins, where they aren't there yet — one there that says something else
// now says it —; it is how many came.
func (w *web) bring(ctx context.Context, me caller, host hostSays, messages []map[string]any) (int, error) {
	kept, pk := []hostMessage{}, host.channel.PK
	threads := map[int64]bool{}
	for at, object := range messages {
		// Each is let go of as it is taken: what the host said is held once.
		messages[at] = nil
		one, ok := host.message(ctx, object)
		if !ok {
			continue
		}
		kept = append(kept, one)
		if one.ThreadTS != 0 {
			threads[one.ThreadTS] = true
		}
		if mcpArg(object, "thread_ts") == store.TS(one.ts) {
			threads[one.ts] = true
		}
	}
	came, newest := 0, int64(0)
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		came, newest = 0, 0
		for _, one := range kept {
			fresh, err := writer.Old(store.Old{Conversation: pk, TS: one.ts, ThreadTS: one.ThreadTS, User: one.User, Subtype: one.Subtype, Text: one.Text, Blocks: one.Blocks,
				Attachments: one.Attachments, Metadata: one.Metadata, Broadcast: one.Broadcast, EditedTS: one.edited, EditedBy: one.User, Reactions: one.reactions})
			if err != nil {
				return err
			}
			if fresh {
				came, newest = came+1, max(newest, one.ts)
			}
			if one.pinned {
				if err := writer.Pin(pk, one.ts, one.pinner, w.now()); err != nil && !errors.Is(err, store.ErrExists) {
					return err
				}
			}
		}
		settled := make([]int64, 0, len(threads))
		for thread := range threads {
			settled = append(settled, thread)
		}
		if err := writer.SettleOldThreads(pk, settled); err != nil {
			return err
		}
		return writer.SettleOld(pk, newest)
	}); err != nil {
		return 0, err
	}
	for _, one := range kept {
		if len(one.files) > 0 {
			w.keepHostFiles(ctx, me.data, pk, one.ts, one.User, host.channel.Org, host.server.ID, one.files)
		}
		if err := w.recall(ctx, me, host, one); err != nil {
			return came, err
		}
	}
	return came, nil
}

// recall has a message a copy had already say what its host's says now:
// one of the host's people, changed while the channel wasn't shared.
func (w *web) recall(ctx context.Context, me caller, host hostSays, one hostMessage) error {
	here, err := me.data.Message(ctx, one.Conversation, one.ts)
	if err != nil || here.Deleted || here.Text == one.Text || here.User != one.User {
		return err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{here.User})
	if err != nil || people[here.User].Kind != "remote" {
		return err
	}
	return me.data.Write(ctx, func(writer *store.Writer) error {
		if _, err := writer.EditBlocks(one.Conversation, one.ts, one.Text, &one.Blocks, one.User, w.now()); err != nil {
			return err
		}
		return writer.SetAttachments(one.Conversation, one.ts, one.Attachments)
	})
}

// fill has a copy's messages of before come, one asking a copy, until they
// all have.
func (f *federation) fill(conversation int64) {
	f.mu.Lock()
	running := f.filling[conversation]
	f.filling[conversation] = true
	f.mu.Unlock()
	if running {
		return
	}
	guard.Go("shared channel's messages of before", func() {
		defer func() {
			f.mu.Lock()
			delete(f.filling, conversation)
			f.mu.Unlock()
		}()
		wait := time.Second
		for {
			more, err := f.fillPage(f.web.loops.ctx(), conversation)
			switch {
			case err != nil:
				if !f.rests(wait) {
					return
				}
				wait = min(wait*2, 5*time.Minute)
			case !more:
				return
			default:
				wait = time.Second
			}
		}
	})
}

// fillPage asks a copy's host for the next page of it and puts it in; false
// once there is none.
func (f *federation) fillPage(ctx context.Context, conversation int64) (bool, error) {
	w := f.web
	data := w.service.Data()
	if data == nil {
		return false, errNotOpen
	}
	defer f.hold(conversation)()
	// The page holds its room until it is put in: one host's large pages
	// come a few at a time, however many copies fill.
	ctx, done := usingAnswers(ctx)
	defer done()
	before, filling, err := data.FilledTo(ctx, conversation)
	if err != nil || !filling {
		return false, err
	}
	through := func(to int64) error {
		return data.Write(ctx, func(writer *store.Writer) error { return writer.Filled(conversation, to) })
	}
	server, err := data.HostOf(ctx, conversation)
	if err != nil {
		return false, err
	}
	host, err := w.hostOf(ctx, data, conversation, server)
	if err != nil {
		return false, err
	}
	if host.channel.Archived {
		return false, through(0)
	}
	job := map[string]any{}
	if before != 0 {
		job["before"] = store.TS(before)
	}
	page, err := w.askHistory(ctx, &host, job)
	refusal := (*slackapi.Error)(nil)
	if asRefusal(err, &refusal) && !anotherTime[refusal.Code] && refusal.Code != "internal_error" {
		guard.Failed("shared channel's messages of before refused by "+server, err)
		return false, through(0)
	}
	if err != nil {
		return false, err
	}
	me := caller{data: data, workspace: store.Workspace{ID: firstWorkspace(host.channel), Org: host.channel.Org}}
	came, err := w.bring(ctx, me, host, page.Messages)
	if err != nil {
		return false, err
	}
	// Only ever on from where it was, whatever the host says.
	next, ok := store.ParseTS(page.Next)
	if !ok || before != 0 && next >= before {
		next = 0
	}
	if err := through(next); err != nil {
		return false, err
	}
	// Screens open on it hear as the first came and as the last did.
	if came > 0 && (before == 0 || next == 0) {
		w.tellHistoryChanged(ctx, data, conversation)
	}
	return next != 0, nil
}
