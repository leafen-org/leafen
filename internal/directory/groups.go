package directory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"leafen.org/leafen/internal/directory/store"
)

// Settings on groups: an administrator may set a service's setting on one of
// the company's groups too (account.Checks.CompanyGroups), and it wins over
// what the units of the group's people set, as Google's groups do. Of the
// groups a person is in, the one placed highest for that setting goes, whole:
// groups' values are never put together. A service's status goes another way,
// as Google's access groups do: a group only turns a service on, so one of a
// person's groups with it on is enough, and no place matters.
//
// The groups are the server's. One it no longer has holds for no one, since
// no one is in it; who reads the settings leaves it out.

// SetOnGroup is a setting set on a group: the fields the group holds, which
// are all of them.
type SetOnGroup struct {
	Group, Type string
	Value       Values
}

// ErrNoSuchGroup is a group a setting isn't set on, among those put in an
// order; every group it is set on is named there once.
var ErrNoSuchGroup = errors.New("directory: name each group the setting is set on once, and no other")

// GroupSettings are the settings set on groups, by type, the group that wins
// first.
func (directory *Directory) GroupSettings(ctx context.Context) ([]SetOnGroup, error) {
	current, err := directory.now(ctx)
	if err != nil {
		return nil, err
	}
	return current.groupList, nil
}

// SetForGroup sets a setting on a group: the fields given over what the
// group holds, or, for one it isn't set on yet, over what the top unit goes
// by; such a group goes after every other the setting is set on. Whether the
// company has the group is the caller's to check. It answers the whole.
func (directory *Directory) SetForGroup(ctx context.Context, group, settingType string, given Values) (Values, error) {
	setting, known := directory.setting(settingType)
	if !known {
		return nil, Invalid{"Unknown setting type: settings/" + settingType}
	}
	if err := setting.check(given); err != nil {
		return nil, err
	}
	if setting.TopOnly {
		return nil, Invalid{settingType + " holds for the whole organization: it is set on the top org unit."}
	}
	if setting.UnitsOnly {
		return nil, Invalid{settingType + " is set on org units alone, not on groups."}
	}
	whole := Values{}
	err := directory.change(ctx, func(current *held) error {
		base := current.goesBy("", settingType)
		held, existed := current.onGroup(group, settingType)
		if existed {
			base = held
		}
		for field, value := range base {
			whole[field] = value
		}
		for field, value := range given {
			whole[field] = value
		}
		if setting.OnlyOn && !whole.On() {
			return Invalid{"A group only turns a service on; to take that back, take the setting off the group."}
		}
		if setting.Check != nil {
			if err := setting.Check(whole); err != nil {
				return err
			}
		}
		encoded, err := json.Marshal(whole)
		if err != nil {
			return fmt.Errorf("directory: setting %s: %w", settingType, err)
		}
		ctx := telling(ctx, settingActs(settingType, base, whole, existed, "GROUP_NAME", directory.groupNamed(ctx, group))...)
		return directory.write(ctx, func(data *store.Store) error {
			return data.SetOnGroup(ctx, store.GroupSetting{Type: settingType, Group: group, Value: string(encoded), Updated: stamp()})
		})
	})
	if err != nil {
		return nil, err
	}
	return whole, nil
}

// ClearForGroup takes a setting off a group; ErrNotSet for one it isn't set on.
func (directory *Directory) ClearForGroup(ctx context.Context, group, settingType string) error {
	return directory.change(ctx, func(current *held) error {
		value, set := current.onGroup(group, settingType)
		if !set {
			return ErrNotSet
		}
		ctx := telling(ctx, settingActs(settingType, value, nil, true, "GROUP_NAME", directory.groupNamed(ctx, group))...)
		return directory.write(ctx, func(data *store.Store) error { return data.ClearOnGroup(ctx, group, settingType) })
	})
}

// PlaceGroups puts the groups a setting is set on in an order, the one that
// wins first. Groups the company no longer has may be left out: they go last.
func (directory *Directory) PlaceGroups(ctx context.Context, settingType string, groups []string, there func(group string) bool) error {
	return directory.change(ctx, func(current *held) error {
		placed, left := slices.Clone(groups), []string{}
		for _, set := range current.byGroup[settingType] {
			if slices.Contains(groups, set.Group) {
				continue
			}
			if there(set.Group) {
				return ErrNoSuchGroup
			}
			left = append(left, set.Group)
		}
		slices.Sort(placed)
		if len(slices.Compact(placed)) != len(groups) || len(groups)+len(left) != len(current.byGroup[settingType]) {
			return ErrNoSuchGroup
		}
		names := []string{}
		for _, group := range groups {
			names = append(names, directory.groupNamed(ctx, group))
		}
		ctx := telling(ctx, Did(applicationSettings, "REORDER_GROUP_BASED_POLICIES_EVENT", "SETTING_NAME", settingType, "GROUP_PRIORITIES", strings.Join(names, ", ")))
		return directory.write(ctx, func(data *store.Store) error {
			return data.PlaceGroups(ctx, settingType, append(slices.Clone(groups), left...))
		})
	})
}

// onGroup is what a group holds for a setting, false for one it isn't set on.
func (current *held) onGroup(group, settingType string) (Values, bool) {
	for _, set := range current.byGroup[settingType] {
		if set.Group == group {
			return set.Value, true
		}
	}
	return nil, false
}

// Source is where what a person goes by for a setting is set: on a group, or
// on a unit; neither for a service's default.
type Source struct{ Group, Unit string }

// goesFor is what a person goes by for a setting, and where that is set:
// what one of their groups sets, else what their unit goes by. The server is
// asked for their groups only where the setting is set on some.
func (directory *Directory) goesFor(ctx context.Context, current *held, person, settingType string) (Values, Source, error) {
	outside, err := directory.outside(ctx, current, person)
	if err != nil {
		return nil, Source{}, err
	}
	unit := current.unitOf(person, outside)
	values := current.goesBy(unit, settingType)
	source := Source{Unit: current.setAbove(unit, settingType)}
	set := current.byGroup[settingType]
	if len(set) == 0 || current.defaults[settingType].OnlyOn && values.On() {
		return values, source, nil
	}
	read := directory.server().InCompanyGroups
	if read == nil {
		return values, source, nil
	}
	in, err := read(ctx, person)
	if err != nil {
		return nil, source, err
	}
	for _, each := range set {
		if slices.Contains(in, each.Group) {
			return each.Value, Source{Group: each.Group}, nil
		}
	}
	return values, source, nil
}

// SettingSource is what a person goes by for a setting, as SettingFor
// answers, and where that is set.
func (directory *Directory) SettingSource(ctx context.Context, person, settingType string) (Values, Source, error) {
	current, err := directory.now(ctx)
	if err != nil {
		return nil, Source{}, err
	}
	return directory.goesFor(ctx, current, person, settingType)
}
