package app

import (
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A form's respondent is kept to a bounded number of acts — files sent,
// places searched, answers sent — counted as the server counts any request
// (requestLimitHolders): who is signed in as themself; on the web the
// address, but behind a hidden address (requestAddressHidden), the
// browser there, all its browsers together at requestLimitHiddenShare times
// as many, and the people a proxy names past a container's gateway or a
// loopback with them (requestLimitShare). Before, a form counted its web
// respondents by the bare address:
// behind such an address every visitor shared one count, and a few people
// sending some photos each refused the next visitor's files (2026-12-05).

// formPaceKeys is whom one act counts against: its own count and, behind a
// hidden address, that address's shared one.
type formPaceKeys struct {
	own    string
	shared string
}

// formWebRespondentKeys counts a web respondent of the form scope names.
func formWebRespondentKeys(event *core.RequestEvent, scope string) formPaceKeys {
	keys := formPaceKeys{own: scope + "\x00" + requestLimitClient(event)}
	if share := requestLimitShare(event.Request); share != "" {
		keys.shared = scope + "\x00address:" + share
	}
	return keys
}

// paceKeys is the respondent a form's sends are counted for: who is signed
// in, or the web respondent (formWebRespondentKeys).
func (grant formFileGrant) paceKeys(event *core.RequestEvent) formPaceKeys {
	if grant.principalID != "" {
		return formPaceKeys{own: grant.link.ID + "\x00" + grant.principalID}
	}
	return formWebRespondentKeys(event, grant.link.ID)
}

// formRespondentPace keeps each respondent to `per` acts in a sliding window.
type formRespondentPace struct {
	mu     sync.Mutex
	per    int
	window time.Duration
	acts   map[string][]time.Time
}

func newFormRespondentPace(per int, window time.Duration) *formRespondentPace {
	return &formRespondentPace{per: per, window: window, acts: map[string][]time.Time{}}
}

// admit counts one act for keys at now, or says it is one too many: for its
// own count, or for its hidden address's.
func (pace *formRespondentPace) admit(keys formPaceKeys, now time.Time) bool {
	pace.mu.Lock()
	defer pace.mu.Unlock()
	own := pace.recent(keys.own, now)
	if len(own) >= pace.per {
		return false
	}
	if keys.shared != "" {
		shared := pace.recent(keys.shared, now)
		if len(shared) >= pace.per*requestLimitHiddenShare {
			return false
		}
		pace.acts[keys.shared] = append(shared, now)
	}
	pace.acts[keys.own] = append(own, now)
	if len(pace.acts) > 4096 {
		for other, times := range pace.acts {
			if len(times) == 0 || now.Sub(times[len(times)-1]) >= pace.window {
				delete(pace.acts, other)
			}
		}
	}
	return true
}

// recent is a key's acts within the window, kept as its count.
func (pace *formRespondentPace) recent(key string, now time.Time) []time.Time {
	kept := pace.acts[key][:0]
	for _, at := range pace.acts[key] {
		if now.Sub(at) < pace.window {
			kept = append(kept, at)
		}
	}
	pace.acts[key] = kept
	return kept
}
