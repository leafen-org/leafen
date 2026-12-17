package outbound

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

// SecretName is how a secret is named: UPPER_CASE, as {{secret:NAME}} writes it.
var SecretName = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,63}$`)

// CheckEntry says what is wrong with a relay entry as a manifest gives it,
// before anyone approves it: nothing for one that is right. An address is
// https (http only on the private network), names no user, query or
// fragment, reaches no place apps may never reach, and starts its host
// with "*." only over a public domain of two names or more; each secret it
// carries is named UPPER_CASE.
func CheckEntry(entry Entry) []string {
	problems := []string{}
	add := func(format string, values ...any) { problems = append(problems, fmt.Sprintf(format, values...)) }
	parsed, err := url.Parse(entry.URL)
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" ||
		parsed.Scheme != "https" && !(parsed.Scheme == "http" && entry.PrivateNetwork) {
		add("network.relay %q must be an https address (http only on the private network)", entry.URL)
	} else if reason := UnreachableHost(parsed.Hostname()); reason != "" {
		add("network.relay %q reaches %s, which apps may never reach, even on the private network", entry.URL, reason)
	} else if host := parsed.Hostname(); strings.Contains(host, "*") {
		// Only a whole first name, over a domain of two names or more: "*.example.com".
		domain, wildcard := strings.CutPrefix(host, "*.")
		if !wildcard || strings.Contains(domain, "*") || strings.Count(domain, ".") < 1 || entry.PrivateNetwork {
			add("network.relay %q may start its host with \"*.\" only, over a public domain of two names or more", entry.URL)
		}
	}
	for _, secret := range entry.Secrets {
		if !SecretName.MatchString(secret) {
			add("network.relay %q secret %q must be UPPER_CASE", entry.URL, secret)
		}
	}
	return problems
}

// Limits count an app's calls through the relay: at most so many a minute
// for each app and person, and so many at once for each app (docs/apps.md:
// 120 a minute, 8 at once).
type Limits struct {
	mu                    sync.Mutex
	windows               map[string]*window
	running               map[string]int
	perMinute, concurrent int
}

type window struct {
	started time.Time
	count   int
}

// NewLimits makes the counts, perMinute for each app and person, concurrent for each app.
func NewLimits(perMinute, concurrent int) *Limits {
	return &Limits{windows: map[string]*window{}, running: map[string]int{}, perMinute: perMinute, concurrent: concurrent}
}

// Admit counts a call against the app's and person's minute and the app's
// calls under way; the returned release ends the call.
func (limits *Limits) Admit(app, person string, now time.Time) (func(), bool) {
	limits.mu.Lock()
	defer limits.mu.Unlock()
	key := app + "\x00" + person
	current := limits.windows[key]
	if current == nil || now.Sub(current.started) >= time.Minute {
		current = &window{started: now}
		limits.windows[key] = current
	}
	if current.count >= limits.perMinute || limits.running[app] >= limits.concurrent {
		return nil, false
	}
	current.count++
	limits.running[app]++
	if len(limits.windows) > 10000 {
		for name, stale := range limits.windows {
			if now.Sub(stale.started) >= time.Minute {
				delete(limits.windows, name)
			}
		}
	}
	return func() {
		limits.mu.Lock()
		limits.running[app]--
		if limits.running[app] <= 0 {
			delete(limits.running, app)
		}
		limits.mu.Unlock()
	}, true
}
