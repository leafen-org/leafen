package directory

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"

	"leafen.org/leafen/internal/directory/store"
)

// Carried is an organization as a service kept it in tables of its own,
// before the family shared this one: the drive's, which hands it over once
// (leafen-drive/drive/store).
type Carried = store.Contents

// CarriedUnit and CarriedSetting are its units and the settings set on them.
type (
	CarriedUnit    = store.Unit
	CarriedSetting = store.Setting
)

// Take takes in an organization a service kept, whole, and says whether it
// did. It does only while the directory holds nothing anyone set: none yet,
// or the empty one a service of the family had made, whose IDs stay — what
// was set on the carried top unit goes on its own. Otherwise what the
// directory holds wins and nothing is taken.
//
// When it returns taken, what it took is on the disk and was read back the
// same, so the service may let go of its own. Asked again before the
// service did, it finds the organization it took and takes nothing, or
// takes the same.
func (directory *Directory) Take(ctx context.Context, carried Carried) (bool, error) {
	if carried.Organization.ID == "" {
		return false, nil
	}
	directory.changing.Lock()
	defer directory.changing.Unlock()
	data, err := directory.file()
	if err != nil {
		return false, err
	}
	here, err := data.Read(ctx)
	if err != nil {
		return false, err
	}
	if here.Organization.ID != "" && !untouched(here) {
		return false, nil
	}
	wanted := settle(carried, here)
	if err := directory.keep(func(data *store.Store) error { return data.Write(ctx, wanted) }); err != nil {
		return false, err
	}
	taken, err := data.Read(ctx)
	if err != nil {
		return false, err
	}
	if !same(taken, wanted) {
		return false, errors.New("directory: the organization carried over didn't read back the same")
	}
	return true, nil
}

// untouched says whether an organization is as it was made: no one has
// named it, added a unit, set anything or put anyone anywhere.
func untouched(contents store.Contents) bool {
	return contents.Organization.Name == "" && len(contents.Units) == 1 && len(contents.Settings) == 0 &&
		len(contents.Groups) == 0 && len(contents.Domains) == 0 && len(contents.People) == 0
}

// settle is a carried organization as the directory holds it: under the
// IDs of the one already here, if one is, its people in the top unit and
// anyone in a unit it doesn't have left out, as both read as the top one.
func settle(carried, here store.Contents) store.Contents {
	top := carried.Top()
	if top == "" {
		// Every organization has a top unit; one that came without gets one.
		top = newID()
		carried.Units = append(slices.Clone(carried.Units), store.Unit{ID: top, Created: carried.Organization.Created})
	}
	wanted := store.Contents{Organization: carried.Organization, Domains: slices.Clone(carried.Domains), People: map[string]string{},
		Groups: here.Groups, Custom: here.Custom, Hidden: here.Hidden}
	wanted.Organization.Changes = here.Organization.Changes + 1
	newTop := top
	if here.Organization.ID != "" {
		wanted.Organization.ID, newTop = here.Organization.ID, here.Top()
	}
	as := func(unit string) string {
		if unit == top {
			return newTop
		}
		return unit
	}
	has := map[string]bool{}
	for _, unit := range carried.Units {
		unit.ID, unit.Parent = as(unit.ID), as(unit.Parent)
		has[unit.ID] = true
		wanted.Units = append(wanted.Units, unit)
	}
	for _, setting := range carried.Settings {
		if setting.Unit = as(setting.Unit); has[setting.Unit] {
			wanted.Settings = append(wanted.Settings, setting)
		}
	}
	for person, unit := range carried.People {
		if unit = as(unit); unit != newTop && has[unit] {
			wanted.People[person] = unit
		}
	}
	return wanted
}

// same says whether two organizations are the same, whatever order their
// rows came in.
func same(a, b store.Contents) bool {
	return reflect.DeepEqual(inOrder(a), inOrder(b))
}

func inOrder(contents store.Contents) store.Contents {
	contents.Units, contents.Settings, contents.Domains = append([]store.Unit{}, contents.Units...),
		append([]store.Setting{}, contents.Settings...), append([]string{}, contents.Domains...)
	slices.SortFunc(contents.Units, func(a, b store.Unit) int { return strings.Compare(a.ID, b.ID) })
	slices.SortFunc(contents.Settings, func(a, b store.Setting) int {
		return strings.Compare(a.Unit+" "+a.Type, b.Unit+" "+b.Type)
	})
	slices.Sort(contents.Domains)
	return contents
}
