package directory

import (
	"context"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/directory/store"
)

// Whom a person finds of the organization, asked in the ways the services ask:
// by the beginning of a word, by ID, by address, a page at a time, and the
// company's groups the same. Each goes by one Sight (visible.go).

// List is the people they find, by address, most of them after one a list
// before ended at (Person.After), "" from the first.
func (sight Sight) List(ctx context.Context, after string, most int) ([]Person, error) {
	if !sight.ListsProfiles() {
		return nil, nil
	}
	found, err := sight.read(ctx, sight.wanted(account.AccountsWanted{After: after}), most, sight.lists)
	if err != nil {
		return nil, err
	}
	return sight.people(ctx, found)
}

// Find is the people they find by the beginning of a word of their name, or
// of an address they are found by — for a field that completes as they type
// —, or anyone with no text.
func (sight Sight) Find(ctx context.Context, text string, most int) ([]Person, error) {
	text = strings.ToLower(strings.TrimSpace(text))
	if sight.off {
		return nil, nil
	}
	found, err := sight.read(ctx, sight.wanted(account.AccountsWanted{Find: text}), most, func(each account.Account) bool {
		if !sight.lists(each) {
			return false
		}
		// Not by an address that isn't shared.
		seen := sight.see(each)
		return strings.Contains(" "+strings.ToLower(each.Name), " "+text) ||
			slices.ContainsFunc(append([]string{seen.Email}, seen.Addresses...), func(address string) bool {
				return strings.HasPrefix(strings.ToLower(address), text)
			})
	})
	if err != nil {
		return nil, err
	}
	return sight.people(ctx, found)
}

// ByID are those of the people IDs name whom they find, by ID. One they
// don't find is left out, as one who isn't there.
func (sight Sight) ByID(ctx context.Context, ids ...string) (map[string]Person, error) {
	return sight.named(ctx, ids)
}

func (sight Sight) named(ctx context.Context, ids []string) (map[string]Person, error) {
	seen := map[string]Person{}
	ids = slices.Compact(slices.Sorted(slices.Values(ids)))
	found := []account.Account{}
	if slices.Contains(ids, sight.viewer) {
		// Themselves, whatever the settings say.
		own, err := sight.read(ctx, account.AccountsWanted{IDs: []string{sight.viewer}}, 1, func(account.Account) bool { return true })
		if err != nil {
			return nil, err
		}
		found = append(found, own...)
		ids = slices.DeleteFunc(ids, func(id string) bool { return id == sight.viewer })
	}
	if !sight.off {
		for some := range slices.Chunk(ids, account.MostAccounts) {
			others, err := sight.read(ctx, sight.wanted(account.AccountsWanted{IDs: some}), len(some), sight.finds)
			if err != nil {
				return nil, err
			}
			found = append(found, others...)
		}
	}
	people, err := sight.people(ctx, found)
	for _, person := range people {
		seen[person.ID] = person
	}
	return seen, err
}

// ByAddress are the people of addresses, by the address as it was given:
// only an address the server has proven theirs, that the administrator
// shares, of someone they find. Any other is left out, as one nobody has:
// that it has an account is the server's to keep.
func (sight Sight) ByAddress(ctx context.Context, addresses ...string) (map[string]Person, error) {
	seen, ids := map[string]Person{}, map[string]string{}
	lookup := sight.directory.server().AccountByEmail
	if lookup == nil {
		return seen, nil
	}
	for _, address := range addresses {
		id, found, err := lookup(ctx, strings.TrimSpace(address))
		if err != nil {
			return nil, err
		}
		if found && (!sight.off || id == sight.viewer) {
			ids[address] = id
		}
	}
	wanted := []string{}
	for _, id := range ids {
		wanted = append(wanted, id)
	}
	people, err := sight.named(ctx, wanted)
	if err != nil {
		return nil, err
	}
	for address, id := range ids {
		person, found := people[id]
		if found && slices.ContainsFunc(append([]string{person.Email}, person.Addresses...), func(shared string) bool {
			return strings.EqualFold(shared, strings.TrimSpace(address))
		}) {
			seen[address] = person
		}
	}
	return seen, nil
}

// Birthdays are the people they find who show the organization their
// birthday, with it.
func (sight Sight) Birthdays(ctx context.Context) ([]Person, error) {
	if sight.off {
		return nil, nil
	}
	data, err := sight.directory.file()
	if err != nil {
		return nil, err
	}
	shown, err := data.ProfilesWith(ctx, string(FieldBirthday), string(Colleagues))
	if err != nil {
		return nil, err
	}
	ids := []string{}
	for _, field := range shown {
		guest, err := sight.directory.isGuest(ctx, sight.current, field.Person)
		if err != nil {
			return nil, err
		}
		if !guest {
			ids = append(ids, field.Person)
		}
	}
	found, err := sight.named(ctx, ids)
	if err != nil {
		return nil, err
	}
	people := []Person{}
	for _, id := range ids {
		if person, sees := found[id]; sees && person.Profile.Birthday != (Birthday{}) {
			people = append(people, person)
		}
	}
	return people, nil
}

// Group is one of the company's groups as a person finds it.
type Group struct {
	ID, Name string
	// Members is how many people are in it.
	Members int
}

// Groups are the groups they find: those the beginning of a word of whose
// name is text, or all with none, most of them by name.
func (sight Sight) Groups(ctx context.Context, text string, most int) ([]Group, error) {
	text = strings.ToLower(strings.TrimSpace(text))
	return sight.groupsWhere(ctx, most, func(group Group) bool {
		return text == "" || strings.Contains(" "+strings.ToLower(group.Name), " "+text)
	})
}

// GroupsByID are those of the groups IDs name that they find, by name. One
// they don't find is left out, as one that isn't there.
func (sight Sight) GroupsByID(ctx context.Context, ids ...string) ([]Group, error) {
	return sight.groupsWhere(ctx, len(ids), func(group Group) bool { return slices.Contains(ids, group.ID) })
}

// groupsWhere are the groups they find that keep holds for, most of them by name.
func (sight Sight) groupsWhere(ctx context.Context, most int, keep func(Group) bool) ([]Group, error) {
	read := sight.directory.server().CompanyGroups
	if sight.off || read == nil || most <= 0 {
		return nil, nil
	}
	all, err := read(ctx)
	if err != nil {
		return nil, err
	}
	found := []Group{}
	for _, each := range all {
		if len(found) == most {
			break
		}
		if group := (Group{ID: each.ID, Name: each.Name, Members: each.Members}); sight.findsGroup(group.ID) && keep(group) {
			found = append(found, group)
		}
	}
	return found, nil
}

func (sight Sight) findsGroup(id string) bool {
	return !sight.off && sight.types.Flag("googleGroups") && !sight.current.hidden[store.Hidden{Kind: store.HiddenGroup, ID: id}] &&
		(!sight.custom || slices.Contains(sight.groups, id))
}

// Members are the people in a group they find, as they see them, most of
// them after one (Person.After); none of a group they don't find. People
// hidden from them are left out: what is sent to a group goes to all of it
// by Directory.Members.
func (sight Sight) Members(ctx context.Context, group, after string, most int) ([]Person, error) {
	if !sight.findsGroup(group) {
		return nil, nil
	}
	found, err := sight.read(ctx, account.AccountsWanted{Groups: []string{group}, After: after}, most, sight.finds)
	if err != nil {
		return nil, err
	}
	return sight.people(ctx, found)
}

// Members are all the people in one of the company's groups who may act,
// with the address of each: whom a service sends to what a person sent to
// the group. It is for a service's own work: what it shows a person of them
// is Sight's Members.
func (directory *Directory) Members(ctx context.Context, group string) ([]account.Account, error) {
	accounts := directory.server().Accounts
	if accounts == nil {
		return nil, nil
	}
	members, wanted := []account.Account{}, account.AccountsWanted{Groups: []string{group}, Most: account.MostAccounts}
	for {
		page, err := accounts(ctx, wanted)
		if err != nil {
			return nil, err
		}
		for _, each := range page {
			if !each.Suspended {
				members = append(members, each)
			}
		}
		if len(page) < wanted.Most {
			return members, nil
		}
		wanted.After = page[len(page)-1].After()
	}
}
