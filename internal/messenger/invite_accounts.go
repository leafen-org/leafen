package messenger

import (
	"context"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
)

// "Add from this server's accounts", where Slack's invite window offers
// "Add from Google Workspace" and a new workspace's step "Add from Google
// Contacts": the people an inviter picks from are those with an account on
// this server — as the server's directory lets the inviter find them, the
// one rule of whom a person finds that the drive's share dialog and the
// other services keep — and the people of the inviter's other workspaces,
// whom the messenger shows them anyway. Each picked comes into the invite
// field as an address. Nothing outside the server is asked.

// ServerPerson is someone of the server as the server's directory lets a
// person find them: their account's ID, name, the address they are
// written to at ("" for one none of whose addresses is shared) and the path
// their picture answers at ("" for none).
type ServerPerson struct {
	ID, Name, Email, Photo string
}

// ServerPeople finds, for the account viewer, the people of the server a
// word of whose name or one of whose shared addresses starts with text —
// anyone, with no text —, at most most of them.
type ServerPeople func(ctx context.Context, viewer, text string, most int) ([]ServerPerson, error)

// UseServerPeople hands the messenger the server's directory; until it
// does, only the people of one's other workspaces are offered.
func (service *Service) UseServerPeople(find ServerPeople) {
	service.mu.Lock()
	defer service.mu.Unlock()
	service.serverPeople = find
}

func (service *Service) findServerPeople() ServerPeople {
	service.mu.RLock()
	defer service.mu.RUnlock()
	return service.serverPeople
}

// mostServerPeople is how many people one look offers.
const mostServerPeople = 50

// invitesAccounts are the people an inviter may add from the server, by
// name, each with whether they are already one of the workspace's — those
// can't be picked.
func (w *web) invitesAccounts(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, _, err := w.inviter(ctx, call)
	if err != nil {
		return nil, err
	}
	text := strings.ToLower(strings.TrimSpace(arg(call, "query")))
	members, err := me.data.People(ctx, me.workspace)
	if err != nil {
		return nil, err
	}
	// Those already here, by account and by address, as an invitation
	// finds them (invitesSend).
	here, hereAt := map[string]bool{}, map[string]bool{}
	for _, person := range members {
		if person.Role == "" || person.Invited {
			continue
		}
		if person.AccountID != "" {
			here[person.AccountID] = true
		}
		if person.Profile.Email != "" {
			hereAt[strings.ToLower(person.Profile.Email)] = true
		}
	}
	found := []ServerPerson{}
	seen := map[string]bool{me.account.UserID: true}
	keep := func(one ServerPerson) {
		if one.Email != "" && !seen[one.ID] && len(found) < mostServerPeople {
			seen[one.ID] = true
			found = append(found, one)
		}
	}
	if find := w.service.findServerPeople(); find != nil {
		people, err := find(ctx, me.account.UserID, text, mostServerPeople+1)
		if err != nil {
			return nil, err
		}
		for _, one := range people {
			keep(one)
		}
	}
	everyone, err := w.everyoneOf(ctx, me, "")
	if err != nil {
		return nil, err
	}
	for _, person := range everyone {
		if person.Kind == "bot" || person.AccountID == "" || person.Invited || person.Deactivated || !startsWord(text, person.Name(), person.RealName, person.Profile.Email) {
			continue
		}
		keep(ServerPerson{ID: person.AccountID, Name: person.Name(), Email: person.Profile.Email, Photo: photoURL(person.Profile)})
	}
	slices.SortStableFunc(found, func(a, b ServerPerson) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	people := []map[string]any{}
	for _, one := range found {
		people = append(people, map[string]any{"id": one.ID, "name": one.Name, "email": one.Email, "image": one.Photo,
			"is_member": here[one.ID] || hereAt[strings.ToLower(one.Email)]})
	}
	return slackapi.Result{"people": people}, nil
}

// startsWord says whether a word of one of the names, or an address, starts
// with text — always, with none.
func startsWord(text string, words ...string) bool {
	if text == "" {
		return true
	}
	return slices.ContainsFunc(words, func(word string) bool {
		word = strings.ToLower(word)
		return strings.HasPrefix(word, text) || strings.Contains(word, " "+text)
	})
}
