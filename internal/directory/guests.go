package directory

import (
	"context"
	"errors"

	"leafen.org/leafen/internal/directory/store"
)

// guests is the setting that makes a unit's people guests: accounts of the
// server that are no part of the organization, as those Google keeps in its
// Workspace Guests unit. The family's services take them for someone
// outside: what the organization's sharing settings say of sharing outside
// holds for them, a share with one warns first, they find no one, and no one
// finds them by their name — who shares with one writes their address.
const guests = "directory.guests"

// guestsUnit is what the unit guests go in is called, made as the first one
// comes; an administrator may name it as they like, for the setting says
// which it is.
const guestsUnit = "Workspace Guests"

func guestSettings() Setting {
	return Setting{Type: guests, UnitsOnly: true, Defaults: Values{"guests": false}}
}

// IsGuest says whether an account of the server is a guest, no part of the
// organization.
func (directory *Directory) IsGuest(ctx context.Context, person string) (bool, error) {
	current, err := directory.now(ctx)
	if err != nil {
		return false, err
	}
	return directory.isGuest(ctx, current, person)
}

// GuestsAmong are those of some accounts of the server who are guests, as
// IsGuest says of each.
func (directory *Directory) GuestsAmong(ctx context.Context, people []string) ([]string, error) {
	current, err := directory.now(ctx)
	if err != nil {
		return nil, err
	}
	outside, err := directory.outsiders(ctx, current, people)
	if err != nil {
		return nil, err
	}
	var among []string
	for _, person := range people {
		if current.guest(person, outside[person]) {
			among = append(among, person)
		}
	}
	return among, nil
}

func (directory *Directory) isGuest(ctx context.Context, current *held, person string) (bool, error) {
	outside, err := directory.outside(ctx, current, person)
	return current.guest(person, outside), err
}

// guest is the one place it is decided who is a guest: by the unit an
// administrator put them in, where one did — who moves a guest to another
// unit makes them one of the organization, and the other way round —, and
// else by the server's word, outside.
func (current *held) guest(person string, outside bool) bool {
	if _, placed := current.people[person]; !placed && outside {
		return true
	}
	return current.goesBy(current.unitOf(person, outside), guests).Flag("guests")
}

// Visitor keeps that an invitation of a service's brought a person from
// outside the organization, which the server hears (Standings) and takes them
// for a guest by, until they are made a member somewhere. It makes the unit
// guests go in the first time, for the administrators to say there what
// guests may.
func (directory *Directory) Visitor(ctx context.Context, person string) error {
	if _, err := directory.unitOfGuests(ctx); err != nil {
		return err
	}
	defer directory.said.forget()
	return directory.change(ctx, func(current *held) error {
		if current.visitors[person] {
			return nil
		}
		return directory.write(ctx, func(data *store.Store) error { return data.Visit(ctx, person) })
	})
}

func (directory *Directory) unitOfGuests(ctx context.Context) (string, error) {
	set, err := directory.Settings(ctx)
	if err != nil {
		return "", err
	}
	for _, each := range set {
		if each.Type == guests && each.Value.Flag("guests") {
			return each.Unit, nil
		}
	}
	units, err := directory.Units(ctx)
	if err != nil {
		return "", err
	}
	unit, named := units.Find("/" + guestsUnit)
	if !named {
		made, err := directory.AddUnit(ctx, units.Top().ID, guestsUnit, "")
		if errors.Is(err, ErrNameTaken) {
			// Someone else's first guest made it just now.
			return directory.unitOfGuests(ctx)
		}
		if err != nil {
			return "", err
		}
		unit = made
	}
	if _, err := directory.Set(ctx, unit.ID, guests, Values{"guests": true}); err != nil {
		return "", err
	}
	// As Google's guests, they find no one of the organization.
	_, err = directory.Set(ctx, unit.ID, visibility, Values{"visibility": visibleNone})
	return unit.ID, err
}
