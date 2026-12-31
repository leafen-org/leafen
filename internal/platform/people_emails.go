package platform

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/appengine"
	"leafen.org/leafen/internal/outbound"
)

// People's email addresses, for an app that works with a service outside which
// knows people by them — a calendar's —, and never has one of Leafen's: an app
// knows people by name and ID. It gives the addresses it has from there and is
// told whose they are here (leafen_people_by_email), and it has Leafen write
// the addresses of those its person chose into what it sends there (a relay's
// "people", internal/outbound/people.go). Both go by whom the person the run
// is for finds here, as the drive's share dialog does; one they don't find is
// answered as one who isn't there. Each is a part of the manifest of its own,
// which the administrator reads before the app is installed.

// peoplePart is what an app asks of the people here (the manifest's people).
type peoplePart struct {
	// ByEmail lets it ask whose an email address it has is.
	ByEmail bool `json:"byEmail,omitzero"`
}

const (
	// peopleByEmail is the host function, and emailsDoor the part of the
	// manifest that names where people's addresses may go (doors.go).
	peopleByEmail = "leafen_people_by_email"
	emailsDoor    = "network.emails"
	// mostEmails is how many addresses one call asks of, and longestEmail
	// how long one is.
	mostEmails, longestEmail = 100, 320
	// mostSentTo is how many people's addresses one call outside carries.
	mostSentTo = 100
)

// checkEmails holds network.emails to the relay's own addresses, each a whole
// one: the administrator reads where people's addresses go.
func (manifest Manifest) checkEmails() error {
	network, seen := partOf(manifest.Network), map[string]bool{}
	for _, address := range network.Emails {
		key, named := outbound.SettingName(address)
		switch {
		case seen[address]:
			return fmt.Errorf("network.emails lists %q twice", address)
		case !slices.ContainsFunc(network.Relay, func(entry relayEntry) bool { return entry.URL == address }):
			return fmt.Errorf("network.emails lists %q, which isn't an address of network.relay as written there", address)
		case strings.Contains(address, "://*."):
			return fmt.Errorf("network.emails lists %q: people's addresses go to a whole address, not to any site under a domain", address)
		case named && manifest.setting(key).Type == settingAddresses:
			return fmt.Errorf("network.emails lists %q: people's addresses don't go to a list of addresses", address)
		}
		seen[address] = true
	}
	return nil
}

// emailsAsked is what a worker sends leafen_people_by_email.
type emailsAsked struct {
	Emails []string `json:"emails"`
}

// byEmail is leafen_people_by_email for a run: of the addresses it gives,
// those of people its person finds, with their IDs. Any other is left out:
// that an account has it is the server's to keep, and neither the answer nor
// how long it took says so.
func (service *Service) byEmail(run performance) appengine.HostFunc {
	return func(ctx context.Context, payload []byte) ([]byte, error) {
		asked, began := emailsAsked{}, time.Now()
		switch {
		case json.Unmarshal(payload, &asked) != nil:
			return nil, saysNo(reasonRequest, `%s takes {"emails": ["…"]}`, peopleByEmail)
		case len(asked.Emails) > mostEmails || slices.ContainsFunc(asked.Emails, func(email string) bool { return len(email) > longestEmail }):
			return nil, saysNo(reasonSize, "%s takes at most %d addresses, each of at most %d bytes", peopleByEmail, mostEmails, longestEmail)
		case run.kind() != runOfPerson:
			return nil, errForAPerson
		}
		if wait := emailsLooked.admit(run.app.manifest.ID, run.person.UserID, asked.Emails, appNow()); wait > 0 {
			no := saysNo(reasonTooMany, "The app asked whose an address is of too many different ones today: keep the IDs it was told.")
			no.RetryAfter = int(wait/time.Second) + 1
			return nil, no
		}
		defer evenly(ctx, began)
		sight, err := service.finds(ctx, run.person.UserID)
		if err != nil {
			return nil, err
		}
		found, err := sight.ByAddress(ctx, asked.Emails...)
		if err != nil {
			return nil, err
		}
		people := make(map[string]string, len(found))
		for email, person := range found {
			people[email] = person.ID
		}
		return json.Marshal(map[string]any{"people": people})
	}
}

// errForAPerson is the no to a run that is for no one: whom it finds is no one's to say.
var errForAPerson = saysNo(reasonRequest, "Only a run for a person goes by people's email addresses: by whom that person finds here.")

// emailsFor are the addresses of people a call of a run's names, for Leafen to
// write into what it sends. They are the ones its person is shown elsewhere;
// one of them its person doesn't find, or is shown no address of, and nothing
// is sent, said alike whichever it was.
func (service *Service) emailsFor(run performance) func(context.Context, []string) (map[string]string, error) {
	return func(ctx context.Context, ids []string) (map[string]string, error) {
		if len(ids) > mostSentTo {
			return nil, saysNo(reasonSize, "One call carries the email addresses of at most %d people.", mostSentTo)
		}
		if run.kind() != runOfPerson {
			return nil, errForAPerson
		}
		began := time.Now()
		sight, err := service.finds(ctx, run.person.UserID)
		if err != nil {
			return nil, err
		}
		found, err := sight.ByID(ctx, ids...)
		if err != nil {
			return nil, err
		}
		emails, unknown := make(map[string]string, len(ids)), []string{}
		for _, id := range ids {
			if emails[id] = found[id].Email; emails[id] == "" {
				unknown = append(unknown, id)
			}
		}
		if len(unknown) > 0 {
			evenly(ctx, began)
			return nil, saysNo(reasonNotFound, "Nothing was sent: the person this is for finds no one here, or no email address of theirs, by %s.", strings.Join(unknown, ", "))
		}
		return emails, nil
	}
}

// evenStep is what an answer's time is rounded up to (evenly).
const evenStep = 100 * time.Millisecond

// evenly waits until a whole number of steps passed since began: an answer of
// someone kept from its person's sight then comes no later than one of no one.
func evenly(ctx context.Context, began time.Time) {
	wait := time.NewTimer(evenStep - time.Since(began)%evenStep)
	defer wait.Stop()
	select {
	case <-wait.C:
	case <-ctx.Done():
	}
}

// How many different addresses a day an app may ask of: for one person, for
// all of them together, and all apps together for one person. An app that
// keeps what it was told asks of each once; one that guesses at addresses to
// learn whose they are comes to an end.
const (
	emailsDay       = 24 * time.Hour
	emailsEach      = 1_000
	emailsOfApp     = 10_000
	emailsForPerson = 2_000
)

// emailCounts are the addresses asked of today, by whom, kept in memory as
// what they come to under a key that goes with the server's run.
type emailCounts struct {
	mu    sync.Mutex
	key   [32]byte
	began time.Time
	asked map[[2]string]map[[16]byte]bool
	// apps and people are how many there are of an app's and for a person.
	apps, people map[string]int
}

var emailsLooked = func() *emailCounts {
	counts := &emailCounts{}
	_, _ = rand.Read(counts.key[:])
	return counts
}()

// admit counts addresses asked of now, and answers how long none more may be
// asked of, 0 where these may.
func (counts *emailCounts) admit(app, person string, emails []string, now time.Time) time.Duration {
	counts.mu.Lock()
	defer counts.mu.Unlock()
	if since := now.Sub(counts.began); counts.asked == nil || since >= emailsDay || since < 0 {
		counts.began, counts.asked, counts.apps, counts.people = now, map[[2]string]map[[16]byte]bool{}, map[string]int{}, map[string]int{}
	}
	by := [2]string{app, person}
	before, news := counts.asked[by], map[[16]byte]bool{}
	for _, email := range emails {
		sum := sha256.Sum256(append(counts.key[:], strings.ToLower(strings.TrimSpace(email))...))
		if held := [16]byte(sum[:16]); !before[held] {
			news[held] = true
		}
	}
	if len(news) == 0 {
		return 0
	}
	if len(before)+len(news) > emailsEach || counts.apps[app]+len(news) > emailsOfApp || counts.people[person]+len(news) > emailsForPerson {
		return emailsDay - now.Sub(counts.began)
	}
	if before == nil {
		before = map[[16]byte]bool{}
		counts.asked[by] = before
	}
	for held := range news {
		before[held] = true
	}
	counts.apps[app] += len(news)
	counts.people[person] += len(news)
	return 0
}
