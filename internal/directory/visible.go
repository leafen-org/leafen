package directory

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/directory/store"
)

// Whom a person finds of the organization is decided here alone, for every
// service of the family: the drive's share dialog, the contacts' directory
// and cards, mail's recipients, the calendar's guests. The administrator
// decides it by the directory's own settings, and by whom they hide; people out
// of their account's use are found by no one.

// The directory's own settings, by the Policy API's names where it has one
// (resourceTypes), else in their shape.
const (
	// contactSharing holds for the whole organization: whether people find
	// each other at all, by which addresses, and what the contacts' page
	// lists.
	contactSharing = "directory.contact_sharing"
	// visibility is whom a unit's people find: everyone, a custom
	// directory, or no one.
	visibility = "directory.visibility"
	// resourceTypes is whether a unit's people find the company's groups and
	// the outside contacts the organization shares.
	resourceTypes = "directory.workspace_resource_type_visibility"
	// profileEditing is which fields of their profile a unit's people write.
	profileEditing = "directory.profile_editing"
)

// The words of contactSharing and visibility.
const (
	allAddresses     = "ALL_ADDRESSES"
	otherAddresses   = "SECONDARY_ADDRESSES_ONLY"
	primaryAddress   = "PRIMARY_ADDRESS_ONLY"
	primaryDomain    = "PRIMARY_DOMAIN_ONLY"
	profilesAndOther = "PROFILES_AND_SHARED_CONTACTS"
	profilesOnly     = "PROFILES_ONLY"
	sharedOnly       = "SHARED_CONTACTS_ONLY"
	visibleAll       = "ALL_USERS"
	visibleCustom    = "CUSTOM_DIRECTORY"
	visibleNone      = "NO_USERS"
)

func (directory *Directory) ownSettings() []Setting {
	// Until an administrator says otherwise, people change these alone.
	editing := Values{}
	for _, field := range Fields() {
		editing[field.allows()] = slices.Contains([]Field{FieldPronunciation, FieldBirthday, FieldWorkLocation}, field)
	}
	return []Setting{
		{Type: contactSharing, TopOnly: true, Defaults: Values{"enableContactSharing": true, "sharedAddresses": allAddresses, "listedContacts": profilesOnly},
			Words: map[string][]string{"sharedAddresses": {allAddresses, otherAddresses, primaryAddress, primaryDomain},
				"listedContacts": {profilesAndOther, profilesOnly, sharedOnly}}},
		{Type: visibility, UnitsOnly: true, Defaults: Values{"visibility": visibleAll, "customDirectory": ""},
			Words: map[string][]string{"visibility": {visibleAll, visibleCustom, visibleNone}},
			Check: func(values Values) error {
				if values.Word("visibility") != visibleCustom {
					return nil
				}
				current := directory.held.Load()
				if current == nil {
					return errNotOpen
				}
				if _, found := current.customDirectory(values.Word("customDirectory")); !found {
					return Invalid{"customDirectory takes the ID of a custom directory."}
				}
				return nil
			}},
		{Type: resourceTypes, Defaults: Values{"googleGroups": true, "domainSharedContacts": true}},
		{Type: profileEditing, Defaults: editing},
		guestSettings(),
		logAddressesSetting(),
	}
}

// Person is a person of the organization as someone who finds them sees
// them: their account, by the addresses the administrator shares, their
// place in the company, and what they show of themselves.
type Person struct {
	// ID is their account's.
	ID, Name string
	// Email is the address they are written to at, "" for one none of whose
	// addresses is shared; Addresses are the others shared, each proven
	// theirs. Proven is false while Email is one they only claimed
	// (account.Account.Proven): it is shown with them, but what someone else
	// keeps by that address isn't theirs — joining the two goes by ByAddress
	// alone.
	Email     string
	Proven    bool
	Addresses []string
	// Photo is the path their picture answers at, "" for none.
	Photo string
	// Unit is the ID of the org unit they are in.
	Unit  string
	Place account.Place
	// Profile holds only what they show the organization.
	Profile Profile

	after string
}

// After is where a list that goes on from this person starts.
func (person Person) After() string { return person.after }

// Sight is whom one person finds of the organization, at the moment
// Visible was asked. They always find themselves.
type Sight struct {
	directory *Directory
	viewer    string
	current   *held
	// off is for one who finds no one; groups, when there are some, are the
	// groups of the custom directory whose people they find.
	off    bool
	custom bool
	// outside is for a guest, no part of the organization.
	outside   bool
	groups    []string
	addresses string
	listed    string
	// types are what else they find (resourceTypes).
	types Values
}

// Visible is whom a person finds of the organization.
func (directory *Directory) Visible(ctx context.Context, viewer string) (Sight, error) {
	current, err := directory.now(ctx)
	if err != nil {
		return Sight{}, err
	}
	shared := current.goesBy("", contactSharing)
	seen, _, err := directory.goesFor(ctx, current, viewer, visibility)
	if err != nil {
		return Sight{}, err
	}
	types, _, err := directory.goesFor(ctx, current, viewer, resourceTypes)
	if err != nil {
		return Sight{}, err
	}
	outside, err := directory.isGuest(ctx, current, viewer)
	if err != nil {
		return Sight{}, err
	}
	sight := Sight{directory: directory, viewer: viewer, current: current, outside: outside, addresses: shared.Word("sharedAddresses"),
		listed: shared.Word("listedContacts"), types: types}
	switch {
	case !shared.Flag("enableContactSharing") || seen.Word("visibility") == visibleNone || outside && current.guests == "":
		sight.off = true
	case seen.Word("visibility") == visibleCustom:
		custom, _ := current.customDirectory(seen.Word("customDirectory"))
		sight.custom, sight.groups = true, custom.Groups
		sight.off = len(custom.Groups) == 0
	}
	return sight, nil
}

// VisibleToApps is whom an installed app finds in what it does by itself, for
// no one: everyone people here find, but those an administrator hid, and no one
// where people don't find each other. What it does for a person goes by that
// person's own Visible.
func (directory *Directory) VisibleToApps(ctx context.Context) (Sight, error) {
	current, err := directory.now(ctx)
	if err != nil {
		return Sight{}, err
	}
	shared := current.goesBy("", contactSharing)
	return Sight{directory: directory, current: current, off: !shared.Flag("enableContactSharing"),
		addresses: shared.Word("sharedAddresses"), listed: shared.Word("listedContacts")}, nil
}

// Finding says whether people here find each other at all.
func (directory *Directory) Finding(ctx context.Context) (bool, error) {
	sight, err := directory.VisibleToApps(ctx)
	return err == nil && sight.On(), err
}

// On says whether they find anyone but themselves: one who doesn't sees no
// directory at all, and delegates nothing to a colleague.
func (sight Sight) On() bool { return !sight.off }

// FindsEveryone says whether they find all of the people here, but any an administrator hid.
func (sight Sight) FindsEveryone() bool { return !sight.off && !sight.custom && !sight.outside }

// ListsProfiles and ListsSharedContacts say what the contacts' page lists
// of the organization: its people, and the outside contacts its
// administrators share. Finding by name or address goes by neither.
func (sight Sight) ListsProfiles() bool { return !sight.off && sight.listed != sharedOnly }

// ListsSharedContacts is for the outside contacts the organization shares.
func (sight Sight) ListsSharedContacts() bool {
	return sight.FindsSharedContacts() && sight.listed != profilesOnly
}

// FindsSharedContacts says whether they find, by name or address, the
// outside contacts the organization shares.
func (sight Sight) FindsSharedContacts() bool {
	return !sight.off && sight.types.Flag("domainSharedContacts")
}

// Version changes whenever what a person finds might have: people, their
// places, units, profiles and groups, and the settings they are found by.
// It is the same for everyone, and says nothing else.
func (directory *Directory) Version(ctx context.Context) (string, error) {
	current, err := directory.now(ctx)
	if err != nil {
		return "", err
	}
	version := fmt.Sprint(current.organization.Changes)
	if read := directory.server().AccountsVersion; read != nil {
		accounts, err := read(ctx)
		if err != nil {
			return "", err
		}
		version += "-" + accounts
	}
	return version, nil
}

// wanted narrows what is read of the accounts to whom they find.
func (sight Sight) wanted(wanted account.AccountsWanted) account.AccountsWanted {
	if sight.custom {
		wanted.Groups = sight.groups
	}
	return wanted
}

// finds says whether they find an account read by wanted.
func (sight Sight) finds(found account.Account) bool {
	return !found.Suspended && !sight.current.hidden[store.Hidden{Kind: store.HiddenPerson, ID: found.UserID}]
}

// see is an account as they see it, without its profile.
func (sight Sight) see(found account.Account) Person {
	person := Person{ID: found.UserID, Name: found.Name, Photo: found.Photo, Unit: sight.current.unitOf(found.UserID, found.Guest), Place: found.Place, after: found.After()}
	shared := []string{}
	_, domain, _ := strings.Cut(found.Email, "@")
	for at, address := range append([]string{found.Email}, found.Addresses...) {
		primary := at == 0
		shares := true
		switch sight.addresses {
		case otherAddresses:
			// The only address they have, shows, as the administrator is told there.
			shares = !primary || !slices.ContainsFunc(found.Addresses, func(other string) bool { return other != "" })
		case primaryAddress:
			shares = primary
		case primaryDomain:
			_, its, _ := strings.Cut(address, "@")
			shares = strings.EqualFold(its, domain)
		}
		// Their own, they see whole.
		if address != "" && (shares || found.UserID == sight.viewer) {
			shared = append(shared, address)
		}
	}
	if len(shared) > 0 {
		person.Email, person.Addresses = shared[0], shared[1:]
		person.Proven = found.Proven || shared[0] != found.Email
	}
	return person
}

// people sees accounts, with what they show of themselves.
func (sight Sight) people(ctx context.Context, found []account.Account) ([]Person, error) {
	people, ids := make([]Person, 0, len(found)), make([]string, 0, len(found))
	for _, each := range found {
		people, ids = append(people, sight.see(each)), append(ids, each.UserID)
	}
	profiles, err := sight.directory.shownProfiles(ctx, ids)
	if err != nil {
		return nil, err
	}
	for at := range people {
		people[at].Profile = profiles[people[at].ID]
	}
	return people, nil
}

// read gathers accounts they find, most of them, from the server's pages.
func (sight Sight) read(ctx context.Context, wanted account.AccountsWanted, most int, keep func(account.Account) bool) ([]account.Account, error) {
	accounts := sight.directory.server().Accounts
	if accounts == nil || most <= 0 {
		return nil, nil
	}
	found := []account.Account{}
	for wanted.Most = min(max(most, 50), account.MostAccounts); ; {
		page, err := accounts(ctx, wanted)
		if err != nil {
			return nil, err
		}
		for _, each := range page {
			if keep(each) {
				if found = append(found, each); len(found) == most {
					return found, nil
				}
			}
		}
		if len(page) < wanted.Most {
			return found, nil
		}
		wanted.After = page[len(page)-1].After()
	}
}

// lists says whether an account they find is listed with the organization's
// people, and completes as they type a name: a guest is no part of it.
func (sight Sight) lists(found account.Account) bool {
	return sight.finds(found) && !sight.current.guest(found.UserID, found.Guest)
}
