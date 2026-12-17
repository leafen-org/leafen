package messenger

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// mayWait refuses what couldn't be said were its time now, as it is
// scheduled: by the same rules that look it over when its time comes.
func (w *web) mayWait(ctx context.Context, me caller, channel store.Channel, said saying) error {
	_, err := w.maySay(ctx, me, channel, said)
	return err
}

// underway are the scheduled messages on their way to another server, and
// when one it couldn't reach is tried again: an unreachable server keeps
// the others of the schedule waiting no moment.
type underway struct {
	mu    sync.Mutex
	going map[string]time.Time
}

// begin says one may go now, and keeps it from going twice.
func (way *underway) begin(id string, now time.Time) bool {
	way.mu.Lock()
	defer way.mu.Unlock()
	if until, going := way.going[id]; going && now.Before(until) {
		return false
	}
	if way.going == nil {
		way.going = map[string]time.Time{}
	}
	way.going[id] = now.Add(time.Hour)
	return true
}

// end lets one go, or has it wait until it is tried again.
func (way *underway) end(id string, again time.Time) {
	way.mu.Lock()
	defer way.mu.Unlock()
	if again.IsZero() {
		delete(way.going, id)
		return
	}
	way.going[id] = again
}

// againIn is how long a message its channel's host couldn't take waits to be
// sent again.
const againIn = time.Minute

// sendDue says the scheduled messages whose time has come, each once, as
// whoever scheduled it.
func (w *web) sendDue(ctx context.Context) {
	data := w.service.Data()
	if data == nil {
		return
	}
	due, err := data.Due(ctx, w.now())
	if err != nil {
		return
	}
	for _, item := range due {
		channel, err := data.ChannelByPK(ctx, item.User, item.Conversation)
		if err != nil {
			continue
		}
		if _, elsewhere := w.hostElsewhere(ctx, data, channel); !elsewhere {
			w.sendScheduled(ctx, data, channel, item)
			continue
		}
		if w.sending.begin(item.ID, w.now()) {
			guard.Go("scheduled message to another server", func() {
				again := time.Time{}
				if !w.sendScheduled(context.Background(), data, channel, item) {
					again = w.now().Add(againIn)
				}
				w.sending.end(item.ID, again)
			})
		}
	}
}

var errNotWaiting = errors.New("messenger: a scheduled message that waits no more")

// sendScheduled says one, by the rules as they are now: refused, its words
// go back to its person's draft. It is false for one to try again.
func (w *web) sendScheduled(ctx context.Context, data *store.Store, channel store.Channel, item store.Scheduled) bool {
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
	said := saying{text: item.Text, blocks: item.Blocks, attachments: item.Attachments, thread: item.ThreadTS, broadcast: item.Broadcast}
	_, _, err = w.say(ctx, me, channel, said, func(writer *store.Writer, ts int64) error {
		if waiting, err := writer.Waiting(item.ID); err != nil || !waiting {
			return errors.Join(err, errNotWaiting)
		}
		if err := writer.ReadOwn(item.Conversation, item.User, ownThread(item.ThreadTS, item.Broadcast), ts); err != nil {
			return err
		}
		return writer.Sent(item.ID, ts)
	})
	var refusal *slackapi.Error
	switch {
	case err == nil || errors.Is(err, errNotWaiting):
		return true
	case asRefusal(err, &refusal) && refusal.Code != "remote_unreachable":
		return w.backToDraft(ctx, data, item, refusal.Code)
	}
	return false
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
			me := caller{data: data, user: store.User{PK: person.PK, ID: person.ID}, workspace: workspace}
			me.account.UserID, me.account.Name, me.account.Email = person.AccountID, person.RealName, person.Profile.Email
			return me, true, nil
		}
	}
	return caller{}, false, nil
}

// backToDraft gives a scheduled message that can't be said — its thread is
// gone, a rule keeps it — back to its person as a draft where it was to go,
// with whatever they left there, so its words aren't lost and it isn't
// tried again.
func (w *web) backToDraft(ctx context.Context, data *store.Store, item store.Scheduled, why string) bool {
	id, err := draftID()
	if err != nil {
		return false
	}
	thread := item.ThreadTS
	if why == "thread_not_found" {
		thread = 0
	}
	if err := data.Write(ctx, func(writer *store.Writer) error {
		waiting, err := writer.Waiting(item.ID)
		if err != nil || !waiting {
			return err
		}
		if id, err = writer.JoinDraft(id, item.User, item.Conversation, thread, item.Text, item.Blocks, w.now()); err != nil {
			return err
		}
		return writer.Sent(item.ID, 0)
	}); err != nil {
		return false
	}
	// Their screens read their drafts again.
	if accounts, err := data.AccountsOf(ctx, []int64{item.User}); err == nil {
		w.live.Send([]string{accounts[item.User]}, realtime.Event{"type": "drafts_changed"})
	}
	return true
}
