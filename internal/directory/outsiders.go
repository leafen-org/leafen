package directory

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"leafen.org/leafen/internal/account"
)

// Who is from outside the company is the server's to say, from all it knows
// of an account (account.Account.Guest), and an administrator's word here
// stands before it: one they put in a unit, the top one too, goes by that
// unit (held.guest). What they said is the family's word to the server in
// turn (Standings), and so is whom an invitation brought (Visitor), so every
// service answers alike.

// saidKept is how long what the server said of an account is gone by. Its
// word takes a read of its records, and a list asks of the same few people
// over and over; one it wasn't asked of yet is always asked.
const saidKept = 2 * time.Second

// saidMost is how many accounts' are held at most, before all are let go.
const saidMost = 20_000

// said is what the server said of accounts, for a moment.
type said struct {
	mutex sync.Mutex
	of    map[string]saidOf
}

type saidOf struct {
	outside bool
	at      time.Time
}

func (said *said) hear(now time.Time, accounts ...account.Account) {
	said.mutex.Lock()
	defer said.mutex.Unlock()
	if said.of == nil || len(said.of)+len(accounts) > saidMost {
		said.of = map[string]saidOf{}
	}
	for _, each := range accounts {
		said.of[each.UserID] = saidOf{outside: each.Guest, at: now}
	}
}

// forget lets go of all that was said: what the family tells the server of
// someone has changed.
func (said *said) forget() {
	said.mutex.Lock()
	defer said.mutex.Unlock()
	said.of = nil
}

func (said *said) recall(now time.Time, person string) (outside, known bool) {
	said.mutex.Lock()
	defer said.mutex.Unlock()
	one, known := said.of[person]
	return one.outside, known && now.Sub(one.at) < saidKept
}

// outside says whether the server takes a person for a guest, who is in no
// unit an administrator put them in.
func (directory *Directory) outside(ctx context.Context, current *held, person string) (bool, error) {
	outside, err := directory.outsiders(ctx, current, []string{person})
	return outside[person], err
}

// outsiders are outside's word of each of some people, the server asked of
// those it isn't known of a page at a time.
func (directory *Directory) outsiders(ctx context.Context, current *held, people []string) (map[string]bool, error) {
	outside, read, now := map[string]bool{}, directory.server().Accounts, time.Now()
	var asked []string
	for _, person := range people {
		if _, placed := current.people[person]; placed || person == "" {
			continue
		}
		if read == nil {
			outside[person] = current.visitors[person]
		} else if said, known := directory.said.recall(now, person); known {
			outside[person] = said
		} else {
			asked = append(asked, person)
		}
	}
	for some := range slices.Chunk(asked, account.MostAccounts) {
		found, err := read(ctx, account.AccountsWanted{IDs: some, Most: len(some)})
		if err != nil {
			return nil, err
		}
		for _, each := range found {
			outside[each.UserID] = each.Guest
		}
		for _, person := range some {
			if _, there := outside[person]; !there {
				// One whose account goes, or none: no one of the company's.
				outside[person] = false
				found = append(found, account.Account{UserID: person})
			}
		}
		directory.said.hear(now, found...)
	}
	return outside, nil
}

// Standings is how the server's accounts stand in the family's organization
// (app.Service's Standings), as its administrators said: whom they put among
// the guests is one, whom they put in any other unit is the organization's.
// Of the others, one an invitation brought is a guest; of who only opened a
// service it says nothing.
func (directory *Directory) Standings() account.Standings {
	return account.Standings{
		Of: func(ctx context.Context, people []string) (map[string]account.Standing, error) {
			current, err := directory.now(ctx)
			if err != nil {
				return nil, err
			}
			standings := map[string]account.Standing{}
			for _, person := range people {
				if _, placed := current.people[person]; !placed {
					if current.visitors[person] {
						standings[person] = account.StandsAsGuest
					}
					continue
				}
				standings[person] = account.StandsAsMember
				if current.guest(person, false) {
					standings[person] = account.StandsAsGuest
				}
			}
			return standings, nil
		},
		Version: func(ctx context.Context) (string, error) {
			current, err := directory.now(ctx)
			if err != nil {
				return "", err
			}
			return fmt.Sprint(current.organization.Changes), nil
		},
	}
}
