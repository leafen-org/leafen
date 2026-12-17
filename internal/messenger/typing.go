package messenger

import (
	"context"
	"slices"
	"sync"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Typing, as Slack's: a person's client says on the live line that they are
// typing in a conversation (or a thread of it), and its other people hear
// user_typing — at most once every few seconds for one person there.

const (
	// typingEvery is how often one person's typing in one place is told.
	typingEvery = 3 * time.Second
	// typingPlaces is in how many places at once: their windows.
	typingPlaces = 4
)

// typingTold is where each person's typing was told lately, a few places
// each, by whom they are.
type typingTold struct {
	mu    sync.Mutex
	last  map[string][]typedIn
	swept time.Time
}

type typedIn struct {
	channel string
	thread  int64
	at      time.Time
}

// heardTyping tells a conversation's other people that someone types there.
// What a client says is looked at before anything is kept of it or done for
// it: a place is an ID and a time, and one person is told of in a few places
// every few seconds, however many their client names.
func (w *web) heardTyping(person account.Identity, event realtime.Event) {
	if event["type"] != "typing" {
		return
	}
	channelID, _ := event["channel"].(string)
	said, _ := event["thread_ts"].(string)
	thread, isTime := store.ParseTS(said)
	if !store.RemoteIDOK(channelID) || said != "" && !isTime || !w.typingDue(person.UserID, channelID, thread) {
		return
	}
	// Told apart from the line's reading, which goes on meanwhile.
	guard.Go("typing told", func() { w.tellTyping(person, channelID, thread) })
}

func (w *web) tellTyping(person account.Identity, channelID string, thread int64) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	call := &slackapi.Call{Person: person, Authed: true, Args: map[string]any{"channel": channelID}}
	me, err := w.people.member(ctx, call)
	if err != nil {
		return
	}
	channel, err := w.conversation(ctx, me, call)
	if err != nil || !channel.IsMember || channel.Archived {
		return
	}
	accounts, err := me.data.MemberAccounts(ctx, channel.PK)
	if err != nil {
		return
	}
	others := slices.DeleteFunc(accounts, func(one string) bool { return one == person.UserID })
	told := realtime.Event{"type": "user_typing", "channel": channel.ID, "user": me.user.ID}
	if thread != 0 {
		told["thread_ts"] = store.TS(thread)
	}
	w.live.Send(others, told)
}

// typingDue says whether a person's typing in a place is told now: at most
// once in typingEvery there, and in no more than typingPlaces.
func (w *web) typingDue(person, channel string, thread int64) bool {
	now := w.now()
	w.typing.mu.Lock()
	defer w.typing.mu.Unlock()
	if w.typing.last == nil {
		w.typing.last = map[string][]typedIn{}
	}
	if now.Sub(w.typing.swept) > time.Minute {
		w.typing.swept = now
		for one, places := range w.typing.last {
			if now.Sub(places[len(places)-1].at) > time.Minute {
				delete(w.typing.last, one)
			}
		}
	}
	places := slices.DeleteFunc(w.typing.last[person], func(one typedIn) bool { return now.Sub(one.at) >= typingEvery })
	if len(places) >= typingPlaces || slices.ContainsFunc(places, func(one typedIn) bool { return one.channel == channel && one.thread == thread }) {
		w.typing.last[person] = places
		return false
	}
	w.typing.last[person] = append(places, typedIn{channel, thread, now})
	return true
}
