package directory

import (
	"context"
	"errors"
	"slices"
	"strings"

	"leafen.org/leafen/internal/directory/store"
)

// Unit is an organizational unit: its path names every unit from the top
// one down to it ("/Sales/East"), the top one's being "/". The top unit has
// no Parent.
type Unit struct {
	ID, Parent, Name, Description, Path string
}

// Units are an organization's units at one moment. They don't change: read
// them again after a change.
type Units struct {
	byID   map[string]Unit
	byPath map[string]string
	top    string
}

// unitsOf works out each unit's path. The walk up a unit's parents goes to
// the top however deep it is; a loop, which no change makes, ends where it
// closes.
func unitsOf(rows []store.Unit) Units {
	units := Units{byID: map[string]Unit{}, byPath: map[string]string{}}
	for _, row := range rows {
		units.byID[row.ID] = Unit{ID: row.ID, Parent: row.Parent, Name: row.Name, Description: row.Description}
		if row.Parent == "" {
			units.top = row.ID
		}
	}
	for _, row := range rows {
		names := []string{}
		for _, at := range units.upFrom(row.ID) {
			if at != units.top {
				names = append(names, units.byID[at].Name)
			}
		}
		slices.Reverse(names)
		unit := units.byID[row.ID]
		unit.Path = "/" + strings.Join(names, "/")
		units.byID[row.ID] = unit
		if _, taken := units.byPath[unit.Path]; !taken {
			units.byPath[unit.Path] = row.ID
		}
	}
	return units
}

// upFrom is a unit and those above it, up to the top one.
func (units Units) upFrom(id string) []string {
	up, seen := []string{}, map[string]bool{}
	for at := id; at != "" && !seen[at]; at = units.byID[at].Parent {
		if _, known := units.byID[at]; !known {
			break
		}
		seen[at] = true
		up = append(up, at)
	}
	return up
}

// Top is the top unit.
func (units Units) Top() Unit { return units.byID[units.top] }

// All are the units, by path, the top one first.
func (units Units) All() []Unit {
	all := make([]Unit, 0, len(units.byID))
	for _, unit := range units.byID {
		all = append(all, unit)
	}
	slices.SortFunc(all, func(a, b Unit) int { return strings.Compare(a.Path+" "+a.ID, b.Path+" "+b.ID) })
	return all
}

// Get is the unit an ID names.
func (units Units) Get(id string) (Unit, bool) {
	unit, found := units.byID[id]
	return unit, found
}

// Find is the unit a path, or "id:" and its ID as Google's API writes one,
// names.
func (units Units) Find(key string) (Unit, bool) {
	if id, named := strings.CutPrefix(key, "id:"); named {
		return units.Get(id)
	}
	id, found := units.byPath["/"+strings.Trim(key, "/")]
	return units.byID[id], found
}

// UpFrom are a unit's ID and those of the units above it, the top one last.
func (units Units) UpFrom(id string) []string { return units.upFrom(units.known(id)) }

// Under says whether a unit is the other, or somewhere below it.
func (units Units) Under(id, other string) bool {
	return slices.Contains(units.upFrom(id), other)
}

// known is a unit's ID as a service kept it, or the top one's for a unit
// that isn't there.
func (units Units) known(id string) string {
	if _, found := units.byID[id]; found {
		return id
	}
	return units.top
}

// Units are the organization's units.
func (directory *Directory) Units(ctx context.Context) (Units, error) {
	if _, err := directory.Organization(ctx); err != nil {
		return Units{}, err
	}
	current, err := directory.now(ctx)
	if err != nil {
		return Units{}, err
	}
	return current.units, nil
}

// The refusals of a change to the units. Each is said as Google's API says
// it (internal/directory/v1).
var (
	// ErrNoUnit is a unit that isn't there.
	ErrNoUnit = errors.New("directory: no such unit")
	// ErrUnitName is a name no unit may have: empty, or with a slash in it.
	ErrUnitName = errors.New("directory: a unit needs a name, without a slash")
	// ErrParent is a unit that can't go under another: one that isn't
	// there, itself, one below it, or anything at all for the top unit.
	ErrParent = errors.New("directory: a unit can't go there")
	// ErrNameTaken is a name another unit beside it has.
	ErrNameTaken = errors.New("directory: a unit of that name is already there")
	// ErrTopUnit is the top unit asked away.
	ErrTopUnit = errors.New("directory: the top unit stays")
)

// Held is something that can't go for what still needs it: a unit, for
// what is in it, or a custom directory.
type Held struct {
	// Kind is what can't go: "Org unit", "Custom directory", "Target audience".
	Kind string
	// What names what needs it: "users", "org units", or what a service
	// holds there ("shared drives").
	What []string
}

func (held Held) Error() string { return "directory: " + held.Said() }

// Said says it in a sentence: "Org unit contains users, org units and
// shared drives".
func (held Held) Said() string {
	said := held.Kind + " contains "
	if held.Kind != heldUnit {
		said = held.Kind + " is used by "
	}
	for at, what := range held.What {
		switch {
		case at == 0:
		case at == len(held.What)-1:
			said += " and "
		default:
			said += ", "
		}
		said += what
	}
	return said
}

const (
	heldUnit   = "Org unit"
	heldCustom = "Custom directory"
	// heldAudience is a target audience a setting offers.
	heldAudience = "Target audience"
)

// UnitChange is what to change of a unit, nil for what stays.
type UnitChange struct {
	Name, Description, Parent *string
}

func unitName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || strings.Contains(name, "/") {
		return "", ErrUnitName
	}
	return name, nil
}

// taken says whether a unit beside the one given, under a parent, has a
// name: two would have one path.
func (units Units) taken(parent, name, except string) bool {
	for _, unit := range units.byID {
		if unit.Parent == parent && unit.ID != except && strings.EqualFold(unit.Name, name) {
			return true
		}
	}
	return false
}

// AddUnit makes a unit under another.
func (directory *Directory) AddUnit(ctx context.Context, parent, name, description string) (Unit, error) {
	made := store.Unit{ID: newID(), Parent: parent, Description: description, Created: stamp()}
	err := directory.change(ctx, func(current *held) error {
		var err error
		if made.Name, err = unitName(name); err != nil {
			return err
		}
		if _, found := current.units.Get(parent); !found {
			return ErrParent
		}
		if current.units.taken(parent, made.Name, "") {
			return ErrNameTaken
		}
		above, _ := current.units.Get(parent)
		ctx := telling(ctx, Did(orgSettings, "CREATE_ORG_UNIT", "ORG_UNIT_NAME", strings.TrimSuffix(above.Path, "/")+"/"+made.Name))
		return directory.write(ctx, func(data *store.Store) error { return data.AddUnit(ctx, current.organization.ID, made) })
	})
	if err != nil {
		return Unit{}, err
	}
	return directory.unit(ctx, made.ID)
}

// ChangeUnit names, describes or moves a unit, with all below it.
func (directory *Directory) ChangeUnit(ctx context.Context, id string, wanted UnitChange) (Unit, error) {
	err := directory.change(ctx, func(current *held) error {
		unit, found := current.units.Get(id)
		if !found {
			return ErrNoUnit
		}
		row := store.Unit{ID: unit.ID, Parent: unit.Parent, Name: unit.Name, Description: unit.Description}
		if wanted.Name != nil {
			var err error
			if row.Name, err = unitName(*wanted.Name); err != nil {
				return err
			}
		}
		if wanted.Description != nil {
			row.Description = *wanted.Description
		}
		if wanted.Parent != nil {
			if _, found := current.units.Get(*wanted.Parent); !found || id == current.units.top || current.units.Under(*wanted.Parent, id) {
				return ErrParent
			}
			row.Parent = *wanted.Parent
		}
		if (row.Name != unit.Name || row.Parent != unit.Parent) && id != current.units.top && current.units.taken(row.Parent, row.Name, id) {
			return ErrNameTaken
		}
		acts := []Act{}
		if row.Name != unit.Name {
			acts = append(acts, Did(orgSettings, "EDIT_ORG_UNIT_NAME", "ORG_UNIT_NAME", unit.Path, "NEW_VALUE", row.Name))
		}
		if row.Description != unit.Description {
			acts = append(acts, Did(orgSettings, "EDIT_ORG_UNIT_DESCRIPTION", "ORG_UNIT_NAME", unit.Path, "NEW_VALUE", row.Description))
		}
		if row.Parent != unit.Parent {
			above, _ := current.units.Get(row.Parent)
			acts = append(acts, Did(orgSettings, "MOVE_ORG_UNIT", "ORG_UNIT_NAME", unit.Path, "NEW_VALUE", above.Path))
		}
		ctx := telling(ctx, acts...)
		return directory.write(ctx, func(data *store.Store) error { return data.ChangeUnit(ctx, row) })
	})
	if err != nil {
		return Unit{}, err
	}
	return directory.unit(ctx, id)
}

// RemoveUnit removes a unit that holds nothing: no people, no units, and
// nothing of any service's (Service.Holds).
func (directory *Directory) RemoveUnit(ctx context.Context, id string) error {
	return directory.change(ctx, func(current *held) error {
		unit, found := current.units.Get(id)
		if !found {
			return ErrNoUnit
		}
		if id == current.units.top {
			return ErrTopUnit
		}
		holds := Held{Kind: heldUnit}
		for _, unit := range current.people {
			if unit == id {
				holds.What = append(holds.What, "users")
				break
			}
		}
		for _, unit := range current.units.byID {
			if unit.Parent == id {
				holds.What = append(holds.What, "org units")
				break
			}
		}
		for _, service := range directory.servicesNow() {
			if service.Holds == nil {
				continue
			}
			what, err := service.Holds(ctx, id)
			if err != nil {
				return err
			}
			if what != "" {
				holds.What = append(holds.What, what)
			}
		}
		if len(holds.What) > 0 {
			return holds
		}
		ctx := telling(ctx, Did(orgSettings, "REMOVE_ORG_UNIT", "ORG_UNIT_NAME", unit.Path))
		return directory.write(ctx, func(data *store.Store) error { return data.RemoveUnit(ctx, id) })
	})
}

// InUnit runs a service's putting something of its own in a unit — a shared
// drive, say — while the unit can't go from under it; ErrNoUnit for one that
// isn't there.
func (directory *Directory) InUnit(ctx context.Context, id string, put func(context.Context) error) error {
	return directory.change(ctx, func(current *held) error {
		if _, found := current.units.Get(id); !found {
			return ErrNoUnit
		}
		return put(ctx)
	})
}

func (directory *Directory) unit(ctx context.Context, id string) (Unit, error) {
	current, err := directory.now(ctx)
	if err != nil {
		return Unit{}, err
	}
	unit, found := current.units.Get(id)
	if !found {
		return Unit{}, ErrNoUnit
	}
	return unit, nil
}
