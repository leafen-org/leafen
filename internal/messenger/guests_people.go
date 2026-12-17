package messenger

import (
	"context"
	"slices"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/store"
)

// Whom a guest sees of a workspace's people, as Slack's guest roles have it:
// the members and apps of the channels and direct messages they are in —
// and whoever wrote in one, whose names what they read keeps (store.Seen).
// The people list and directory, a person's profile and presence, an
// address looked up, the names a search and a list go by, and the live
// line's word of someone's change all ask it here; anyone else sees the
// workspace's people whole.

// sight is whom a caller sees: everyone, or those a guest sees.
type sight struct {
	data *store.Store
	// guest is the guest's user, 0 for one who sees everyone.
	guest int64
}

// sightOf is whom a caller sees, by their role in the workspace the call is
// in, as guestCalling judges a guest: an app's bot, the messenger's own calls
// and another server's person see everyone; a person, and an app's token
// acting for them, by their role.
func sightOf(ctx context.Context, me caller) (sight, error) {
	if me.bot != "" || me.remote != "" || me.itself || me.outside || me.user.PK == 0 || me.data == nil {
		return sight{}, nil
	}
	role, err := me.data.RoleIn(ctx, me.workspace.ID, me.user.PK)
	if err != nil || !isGuest(role) {
		return sight{}, err
	}
	return sight{data: me.data, guest: me.user.PK}, nil
}

// keep are those of some people the caller sees, in their order.
func (s sight) keep(ctx context.Context, people []store.Person) ([]store.Person, error) {
	if s.guest == 0 || len(people) == 0 {
		return people, nil
	}
	pks := make([]int64, 0, len(people))
	for _, person := range people {
		pks = append(pks, person.PK)
	}
	seen, err := s.data.Seen(ctx, s.guest, pks)
	if err != nil {
		return nil, err
	}
	kept := make([]store.Person, 0, len(seen))
	for _, person := range people {
		if seen[person.PK] {
			kept = append(kept, person)
		}
	}
	return kept, nil
}

// sees says whether the caller sees one person.
func (s sight) sees(ctx context.Context, person int64) (bool, error) {
	if s.guest == 0 || person == s.guest {
		return true, nil
	}
	seen, err := s.data.Seen(ctx, s.guest, []int64{person})
	return seen[person], err
}

// keptFor are those of some people a caller sees.
func keptFor(ctx context.Context, me caller, people []store.Person) ([]store.Person, error) {
	seen, err := sightOf(ctx, me)
	if err != nil {
		return nil, err
	}
	return seen.keep(ctx, people)
}

// seesPerson says whether a caller sees one person.
func seesPerson(ctx context.Context, me caller, person int64) (bool, error) {
	seen, err := sightOf(ctx, me)
	if err != nil {
		return false, err
	}
	return seen.sees(ctx, person)
}

// sendPersonToOrg puts an event of one person's — their profile, role, Do
// Not Disturb or huddle changed — on the live line of the organization's
// people who see them (sendToOrg): its guests hear it only of whom they see.
func (w *web) sendPersonToOrg(ctx context.Context, me caller, person int64, event realtime.Event) {
	if _, named := event[placesKey]; !named {
		event[placesKey] = []string{me.workspace.ID}
	}
	accounts, err := me.data.OrgAccounts(ctx, me.workspace.Org)
	if err != nil {
		return
	}
	blind, err := me.data.GuestsNotSeeing(ctx, me.workspace.Org, person)
	if err != nil {
		return
	}
	accounts = slices.DeleteFunc(accounts, func(account string) bool { return slices.Contains(blind, account) })
	w.live.Send(accounts, event)
}
