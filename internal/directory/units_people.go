package directory

import (
	"context"
	"slices"

	"leafen.org/leafen/internal/account"
)

// The departments as someone who finds people by them sees them: what an
// installed app that reads them is given (internal/platform's units.go). Whom
// they find in one is the one rule of whom they find at all (visible.go).

// SeesUnits says whether they see the organization's units at all: not one who
// finds no one, nor a guest, who is no part of it, whomever a guest is let find.
func (sight Sight) SeesUnits() bool { return !sight.off && !sight.outside }

// Units are the units they see, by path, the top one first, but those whose
// people are guests.
func (sight Sight) Units() []Unit {
	if !sight.SeesUnits() {
		return nil
	}
	return slices.DeleteFunc(sight.current.units.All(), func(unit Unit) bool { return !sight.findsUnit(unit.ID) })
}

func (sight Sight) findsUnit(id string) bool {
	_, there := sight.current.units.Get(id)
	return there && sight.SeesUnits() && !sight.current.goesBy(id, guests).Flag("guests")
}

// InUnit are the people they find in a unit itself, those of the units under it
// apart, most of them after one (Person.After); found is false for a unit they
// don't.
func (sight Sight) InUnit(ctx context.Context, unit, after string, most int) (people []Person, found bool, err error) {
	if !sight.findsUnit(unit) {
		return nil, false, nil
	}
	wanted := account.AccountsWanted{After: after}
	if unit != sight.current.units.top {
		// Only who was put there is there, and the few are read by themselves.
		for person, at := range sight.current.people {
			if at == unit {
				wanted.IDs = append(wanted.IDs, person)
			}
		}
		if len(wanted.IDs) == 0 {
			return nil, true, nil
		}
		if len(wanted.IDs) > account.MostAccounts {
			wanted.IDs = nil
		}
	}
	accounts, err := sight.read(ctx, sight.wanted(wanted), most, func(each account.Account) bool {
		return sight.lists(each) && sight.current.unitOf(each.UserID, each.Guest) == unit
	})
	if err != nil {
		return nil, true, err
	}
	people = make([]Person, 0, len(accounts))
	for _, each := range accounts {
		people = append(people, sight.see(each))
	}
	return people, true, nil
}
