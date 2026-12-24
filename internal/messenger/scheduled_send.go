package messenger

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// mayWait refuses what couldn't be said were its time now, as it is
// scheduled, and leaves in it as words the calls that couldn't be made: by the
// same rules that look it over when its time comes.
func (w *web) mayWait(ctx context.Context, me caller, channel store.Channel, said *saying) error {
	_, err := w.maySay(ctx, me, channel, said)
	return err
}

// underway are the scheduled messages on their way, and those that couldn't
// go — a channel's host out of reach — with when each is tried again and
// since when it couldn't go: one that can't go keeps none of the schedule
// behind it waiting, and goes back to its person after a while (triedFor).
// A host out of reach is tried again with one of its messages, the rest
// waiting on how that goes rather than each tried in vain.
type underway struct {
	mu    sync.Mutex
	going map[string]time.Time
	since map[string]time.Time
	away  map[string]time.Time
}

// reach says whether one of a host's may go now: any, but for a host out
// of reach, which one is tried at a time to see whether it is back.
func (way *underway) reach(host string, now time.Time) bool {
	way.mu.Lock()
	defer way.mu.Unlock()
	until, away := way.away[host]
	if away && now.Before(until) {
		return false
	}
	if away {
		way.away[host] = now.Add(time.Hour)
	}
	return true
}

// reached notes whether a host took one of its messages.
func (way *underway) reached(host string, took bool, now time.Time) {
	way.mu.Lock()
	defer way.mu.Unlock()
	if way.away == nil {
		way.away = map[string]time.Time{}
	}
	if took {
		delete(way.away, host)
		return
	}
	way.away[host] = now.Add(againIn)
}

// begin says one may go now, and keeps it from going twice.
func (way *underway) begin(id string, now time.Time) bool {
	way.mu.Lock()
	defer way.mu.Unlock()
	if until, going := way.going[id]; going && now.Before(until) {
		return false
	}
	if way.going == nil {
		way.going, way.since = map[string]time.Time{}, map[string]time.Time{}
	}
	way.going[id] = now.Add(time.Hour)
	return true
}

// later are those not to be tried now: on their way, or waiting to be
// tried again.
func (way *underway) later(now time.Time) []string {
	way.mu.Lock()
	defer way.mu.Unlock()
	ids := []string{}
	for id, until := range way.going {
		switch {
		case now.Before(until):
			ids = append(ids, id)
		case now.Sub(until) > triedFor:
			// Not due again for that long: deleted, or sent from elsewhere.
			delete(way.going, id)
			delete(way.since, id)
		}
	}
	return ids
}

// end lets one go that went; one that couldn't waits to be tried again, and
// it says true once that has gone on for as long as one is tried.
func (way *underway) end(id string, went bool, now time.Time) (givenUp bool) {
	way.mu.Lock()
	defer way.mu.Unlock()
	if went {
		delete(way.going, id)
		delete(way.since, id)
		return false
	}
	since, before := way.since[id]
	if !before {
		since, way.since[id] = now, now
	}
	way.going[id] = now.Add(againIn)
	return now.Sub(since) >= triedFor
}

// leave lets one go that isn't on its way any more, whatever came of it.
func (way *underway) leave(id string) {
	way.mu.Lock()
	defer way.mu.Unlock()
	delete(way.going, id)
}

// againIn is how long a scheduled message that couldn't go — its channel's
// host out of reach — waits to be tried again, and triedFor how long it is
// tried before its words go back to its person as a draft where it was to
// go, as one refused does.
const (
	againIn  = time.Minute
	triedFor = time.Hour
)

// sendDue says the scheduled messages whose time has come, each once, as
// whoever scheduled it.
func (w *web) sendDue(ctx context.Context) {
	data := w.service.Data()
	if data == nil {
		return
	}
	due, err := data.Due(ctx, w.now(), w.sending.later(w.now()))
	if err != nil {
		return
	}
	for _, item := range due {
		if !w.sending.begin(item.ID, w.now()) {
			continue
		}
		channel, err := data.ChannelByPK(ctx, item.User, item.Conversation)
		if err != nil {
			w.scheduledTried(ctx, data, item, false)
			continue
		}
		host, elsewhere := w.hostElsewhere(ctx, data, channel)
		if !elsewhere {
			w.scheduledTried(ctx, data, item, w.sendScheduled(ctx, data, channel, item, false))
			continue
		}
		if !w.sending.reach(host.ID, w.now()) {
			w.scheduledTried(ctx, data, item, false)
			continue
		}
		// What another server keeps goes on its own, its waits all with an
		// end, so a server out of reach keeps none of the rest waiting.
		guard.Go("scheduled message to another server", func() {
			went := w.sendScheduled(ctx, data, channel, item, true)
			w.sending.reached(host.ID, went, w.now())
			w.scheduledTried(ctx, data, item, went)
		})
	}
}

// scheduledTried notes how a scheduled message's try went: one tried for
// long enough goes back to its person as a draft.
func (w *web) scheduledTried(ctx context.Context, data *store.Store, item store.Scheduled, went bool) {
	if w.sending.end(item.ID, went, w.now()) && w.backToDraft(ctx, data, item, "remote_unreachable") {
		w.sending.end(item.ID, true, w.now())
	}
}

var errNotWaiting = errors.New("messenger: a scheduled message that waits no more")

// sendScheduled says one, by the rules as they are now: refused, its words
// go back to its person's draft. It is false for one to try again. One for
// another server goes under an ID of its own, the same however often it is
// tried, so the host says it once even when its answer was lost.
func (w *web) sendScheduled(ctx context.Context, data *store.Store, channel store.Channel, item store.Scheduled, elsewhere bool) bool {
	gone := func() bool {
		return data.Write(ctx, func(writer *store.Writer) error { return writer.Sent(item.ID, 0) }) == nil
	}
	// Someone who left the channel sends nothing there, nor does one
	// deactivated.
	if !channel.IsMember {
		return gone()
	}
	if channel.Archived {
		return w.backToDraft(ctx, data, item, "is_archived")
	}
	me, here, err := w.asScheduled(ctx, data, channel, item.User)
	if err != nil {
		return false
	}
	if !here {
		return gone()
	}
	_, err = w.sayScheduled(ctx, me, channel, item, elsewhere)
	var refusal *slackapi.Error
	switch {
	case err == nil || errors.Is(err, errNotWaiting):
		return true
	case asRefusal(err, &refusal) && (refusal.Code == "message_deleted" || refusal.Code == "no_text"):
		// Said before, its answer lost, and deleted there since; or nothing is
		// left of it to say.
		return gone()
	case asRefusal(err, &refusal) && refusal.Code != "remote_unreachable":
		return w.backToDraft(ctx, data, item, refusal.Code)
	}
	return false
}

// sayScheduled says a scheduled message as whoever scheduled it, with the files
// it still goes with, and lets it wait no more. One whose files were all
// deleted since, or are no longer its writer's to read, and that says nothing
// beside them has nothing to say (no_text).
func (w *web) sayScheduled(ctx context.Context, me caller, channel store.Channel, item store.Scheduled, elsewhere bool) (store.Stored, error) {
	files, text, blocks, err := w.scheduledGoes(ctx, me, item)
	if err != nil {
		return store.Stored{}, err
	}
	if len(files) == 0 && strings.TrimSpace(text) == "" && item.Attachments == "" {
		return store.Stored{}, slackapi.Refuse("no_text")
	}
	said := saying{text: text, blocks: blocks, attachments: item.Attachments, thread: item.ThreadTS, broadcast: item.Broadcast, files: files}
	if len(files) > 0 {
		said.marks = store.MarkFile
		if err := w.mayCarry(ctx, me, channel); err != nil {
			return store.Stored{}, err
		}
	}
	if elsewhere {
		said.client, said.once = scheduledClient(item.ID), true
	}
	posted, _, err := w.say(ctx, me, channel, said, func(writer *store.Writer, ts int64) error {
		if waiting, err := writer.Waiting(item.ID); err != nil || !waiting {
			return errors.Join(err, errNotWaiting)
		}
		for _, file := range files {
			if err := writer.ShareFile(file.PK, channel.PK, ts, me.user.PK, w.now()); err != nil {
				return err
			}
		}
		if err := noteForwards(writer, item.Forwards, me, w); err != nil {
			return err
		}
		if err := writer.ReadOwn(item.Conversation, item.User, ownThread(item.ThreadTS, item.Broadcast), ts); err != nil {
			return err
		}
		return writer.Sent(item.ID, ts)
	})
	if err != nil {
		return store.Stored{}, err
	}
	w.followSaid(ctx, me, channel, posted, false)
	for _, file := range files {
		w.tellFileShared(ctx, me, channel, file.ID, me.user.ID)
	}
	return posted, nil
}

// sendScheduledNow is the messenger's own chat.sendScheduledMessage: one of the
// caller's scheduled messages said at once, whole as it waits, its files and
// what it forwards with it. Refused, it waits on for its time.
func (w *web) sendScheduledNow(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return nil, err
	}
	if !channel.IsMember {
		return nil, slackapi.Refuse("not_in_channel")
	}
	if channel.Archived {
		return nil, slackapi.Refuse("is_archived")
	}
	item, err := w.stillScheduled(ctx, me, channel, arg(call, "scheduled_message_id"))
	if err != nil {
		return nil, err
	}
	// One whose time has come is on its way already.
	if !w.sending.begin(item.ID, w.now()) {
		return nil, slackapi.Refuse("already_sent")
	}
	defer w.sending.leave(item.ID)
	_, elsewhere := w.hostElsewhere(ctx, me.data, channel)
	if _, err := w.sayScheduled(ctx, me, channel, item, elsewhere); errors.Is(err, errNotWaiting) {
		return nil, slackapi.Refuse("already_sent")
	} else if err != nil {
		return nil, err
	}
	return slackapi.Result{}, nil
}

// stillScheduled is one of the caller's messages waiting to go to a
// conversation, by its ID.
func (w *web) stillScheduled(ctx context.Context, me caller, channel store.Channel, id string) (store.Scheduled, error) {
	waiting, err := me.data.ScheduledBy(ctx, me.user.PK, channel.PK)
	if err != nil {
		return store.Scheduled{}, err
	}
	for _, item := range waiting {
		if item.ID == id {
			return item, nil
		}
	}
	return store.Scheduled{}, slackapi.Refuse("invalid_scheduled_message_id")
}

// scheduledClient is the ID a scheduled message goes to another server
// under, as a person's screen gives one, the same every time it is tried.
func scheduledClient(id string) string {
	sum := sha256.Sum256([]byte("scheduled:" + id))
	hexed := hex.EncodeToString(sum[:16])
	return hexed[:8] + "-" + hexed[8:12] + "-" + hexed[12:16] + "-" + hexed[16:20] + "-" + hexed[20:]
}

// asScheduled is whoever scheduled a message, as they would say it
// themselves now; false for one who can say nothing any more.
func (w *web) asScheduled(ctx context.Context, data *store.Store, channel store.Channel, user int64) (caller, bool, error) {
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		return caller{}, false, err
	}
	for _, workspace := range workspaces {
		if workspace.Org != channel.Org || len(channel.Workspaces) > 0 && !channel.OrgWide && !slices.Contains(channel.Workspaces, workspace.ID) {
			continue
		}
		people, err := data.PeopleByPK(ctx, workspace, []int64{user})
		if err != nil {
			return caller{}, false, err
		}
		if person := people[user]; person.Here() && !person.Deactivated {
			me := caller{data: data, user: store.User{PK: person.PK, ID: person.ID}, workspace: workspace, workspaces: workspaces}
			me.account.UserID, me.account.Name, me.account.Email = person.AccountID, person.RealName, person.Profile.Email
			return me, true, nil
		}
	}
	return caller{}, false, nil
}

// backToDraft gives a scheduled message that can't be said — its thread is
// gone, a rule keeps it — back to its person as a draft where it was to go,
// with whatever they left there, so its words, its files and what it forwards
// aren't lost and it isn't tried again.
func (w *web) backToDraft(ctx context.Context, data *store.Store, item store.Scheduled, why string) bool {
	id, err := draftID()
	if err != nil {
		return false
	}
	thread := item.ThreadTS
	if why == "thread_not_found" {
		thread = 0
	}
	files := ""
	if len(item.Files) > 0 {
		waiting := make([]waitingFile, len(item.Files))
		for at, file := range item.Files {
			waiting[at] = w.waitingOf(ctx, item.User, file, false)
		}
		if files, err = keptWaiting(waiting); err != nil {
			return false
		}
	}
	if err := data.Write(ctx, func(writer *store.Writer) error {
		waiting, err := writer.Waiting(item.ID)
		if err != nil || !waiting {
			return err
		}
		if id, err = writer.JoinDraft(id, item.User, item.Conversation, thread, item.Text, item.Blocks, files, w.now()); err != nil {
			return err
		}
		if err := writer.DraftForwards(id, item.Forwards, true); err != nil {
			return err
		}
		return writer.Sent(item.ID, 0)
	}); err != nil {
		return false
	}
	// Their screens read their drafts again.
	if accounts, err := data.AccountsOf(ctx, []int64{item.User}); err == nil {
		w.live.Send([]string{accounts[item.User]}, realtime.Event(slackapi.Fields(draftsChangedEventWire{Type: draftsChangedEvent})))
	}
	return true
}
