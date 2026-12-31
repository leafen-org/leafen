package outbound

import (
	"sync"
	"time"
)

// Why a call to a webhook was refused. The administrator alone is told it:
// whoever called is answered one way, whatever it was.
const (
	// HookUnmade is a call to an address no secret is made for.
	HookUnmade = "unmade"
	// HookUnread is one to an address whose secret this server can't open.
	HookUnread = "unread"
	// HookUnsigned carries no secret, or no signature with its time.
	HookUnsigned = "unsigned"
	// HookWrong carries another's.
	HookWrong = "wrong"
	// HookLate was signed longer from now than a signed call may be (HookWindow).
	HookLate = "late"
	// HookLimited carried the secret, past what the webhook takes in a minute.
	HookLimited = "limited"
)

// HookAt is an address of a webhook's on a day: whose the webhook is, its key,
// the organization the address is for ("" for the webhook's own), and the day
// as "2006-01-02".
type HookAt struct{ Owner, Hook, For, Day string }

// HookRefused is how many calls an address refused on a day, and when and why
// the last of them.
type HookRefused struct {
	Count int
	Last  time.Time
	Why   string
}

// HookRefusals counts the calls webhooks refuse. Whoever knows an address may
// call it as often as they like, so a refusal writes nothing: it is counted
// here, and what was counted is kept together now and then (Keep), on one line
// for each address and day. Only an address an app declares is counted, so the
// lines are as few as those, whatever is sent to them.
type HookRefusals struct {
	mu     sync.Mutex
	unkept map[HookAt]HookRefused
	keep   func(map[HookAt]HookRefused) error
}

// NewHookRefusals counts refusals, and has keep add what was counted to what is kept.
func NewHookRefusals(keep func(map[HookAt]HookRefused) error) *HookRefusals {
	return &HookRefusals{unkept: map[HookAt]HookRefused{}, keep: keep}
}

// HookDay is the day a moment is counted on.
func HookDay(now time.Time) string { return now.UTC().Format(time.DateOnly) }

// HookDays are the first and the last of the days a webhook's refusals are told
// for, as many as what it took is kept (HookKeep): a day before them is over,
// and one after them was written by a clock since put back.
func HookDays(now time.Time) (first, last string) {
	return HookDay(now.Add(24*time.Hour - HookKeep)), HookDay(now)
}

// Refused counts a call.
func (refusals *HookRefusals) Refused(owner, hook, organization, why string, now time.Time) {
	refusals.mu.Lock()
	defer refusals.mu.Unlock()
	refusals.add(HookAt{owner, hook, organization, HookDay(now)}, HookRefused{1, now, why})
}

func (refusals *HookRefusals) add(at HookAt, more HookRefused) {
	held := refusals.unkept[at]
	if more.Last.Before(held.Last) {
		more.Last, more.Why = held.Last, held.Why
	}
	more.Count += held.Count
	refusals.unkept[at] = more
}

// Keep has what was counted kept: at a turn of the server's every half minute
// or so, before an administrator reads it, and as the server stops. What
// couldn't be stays counted, for the next time.
func (refusals *HookRefusals) Keep() error {
	refusals.mu.Lock()
	counted := refusals.unkept
	refusals.unkept = map[HookAt]HookRefused{}
	refusals.mu.Unlock()
	if len(counted) == 0 {
		return nil
	}
	err := refusals.keep(counted)
	if err != nil {
		refusals.mu.Lock()
		for at, held := range counted {
			refusals.add(at, held)
		}
		refusals.mu.Unlock()
	}
	return err
}
