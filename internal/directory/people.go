package directory

import (
	"context"
	"fmt"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/directory/store"
)

// UnitOf is the unit a person is in: the top one for one put in none.
func (directory *Directory) UnitOf(ctx context.Context, person string) (string, error) {
	current, err := directory.now(ctx)
	if err != nil {
		return "", err
	}
	outside, err := directory.outside(ctx, current, person)
	return current.unitOf(person, outside), err
}

// UnitOfAccount is UnitOf for an account just read, whose word on whether it
// is a guest it carries.
func (directory *Directory) UnitOfAccount(ctx context.Context, found account.Account) (string, error) {
	current, err := directory.now(ctx)
	if err != nil {
		return "", err
	}
	return current.unitOf(found.UserID, found.Guest), nil
}

// MovePerson puts a person in a unit, the top one too: they stay where an
// administrator said, whatever the server takes them for.
func (directory *Directory) MovePerson(ctx context.Context, person, unit string) error {
	outside := false
	if current, err := directory.now(ctx); err != nil {
		return err
	} else if outside, err = directory.outside(ctx, current, person); err != nil {
		return err
	}
	return directory.change(ctx, func(current *held) error {
		to, found := current.units.Get(unit)
		if !found {
			return ErrNoUnit
		}
		was, _ := current.units.Get(current.unitOf(person, outside))
		if _, placed := current.people[person]; placed && was.ID == unit {
			return nil
		}
		ctx := telling(ctx, Did(userSettings, "MOVE_USER_TO_ORG_UNIT", "USER_EMAIL", directory.personNamed(ctx, person), "ORG_UNIT_NAME", was.Path, "NEW_VALUE", to.Path))
		return directory.write(ctx, func(data *store.Store) error { return data.Place(ctx, current.organization.ID, person, unit) })
	})
}

// Forget lets go of what the directory keeps of a person whose account
// goes: a service calls it as it is told so (account.Departure.Leave), and
// may call it again.
func (directory *Directory) Forget(ctx context.Context, person string) error {
	return directory.change(ctx, func(*held) error {
		return directory.write(ctx, func(data *store.Store) error { return data.Forget(ctx, person) })
	})
}

// Hide keeps a person out of what others find, or lets them be found again:
// Google's includeInGlobalAddressList. They still find themselves.
func (directory *Directory) Hide(ctx context.Context, person string, hide bool) error {
	return directory.hide(ctx, store.Hidden{Kind: store.HiddenPerson, ID: person}, hide)
}

// HideGroup is Hide for one of the company's groups; its members are found
// as before.
func (directory *Directory) HideGroup(ctx context.Context, group string, hide bool) error {
	return directory.hide(ctx, store.Hidden{Kind: store.HiddenGroup, ID: group}, hide)
}

func (directory *Directory) hide(ctx context.Context, what store.Hidden, hide bool) error {
	return directory.change(ctx, func(current *held) error {
		if current.hidden[what] == hide {
			return nil
		}
		act := Did(groupSettings, "CHANGE_DIRECTORY_VISIBILITY", "GROUP_NAME", directory.groupNamed(ctx, what.ID), "NEW_VALUE", fmt.Sprint(!hide))
		if what.Kind == store.HiddenPerson {
			act = Did(userSettings, "CHANGE_DIRECTORY_VISIBILITY", "USER_EMAIL", directory.personNamed(ctx, what.ID), "NEW_VALUE", fmt.Sprint(!hide))
		}
		ctx := telling(ctx, act)
		return directory.write(ctx, func(data *store.Store) error { return data.Hide(ctx, what, hide) })
	})
}

// IsHidden and IsGroupHidden say whether others don't find a person, or a group.
func (directory *Directory) IsHidden(ctx context.Context, person string) (bool, error) {
	current, err := directory.now(ctx)
	if err != nil {
		return false, err
	}
	return current.hidden[store.Hidden{Kind: store.HiddenPerson, ID: person}], nil
}

func (directory *Directory) IsGroupHidden(ctx context.Context, group string) (bool, error) {
	current, err := directory.now(ctx)
	if err != nil {
		return false, err
	}
	return current.hidden[store.Hidden{Kind: store.HiddenGroup, ID: group}], nil
}
