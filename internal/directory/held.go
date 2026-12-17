package directory

import (
	"encoding/json"
	"strings"
	"sync"

	"leafen.org/leafen/internal/directory/store"
)

// held is what the directory holds at one moment, worked out for reading:
// nothing in it changes once it is kept, and a change puts another in its
// place.
type held struct {
	organization store.Organization
	units        Units
	// set are the settings set on units, by unit and type, and setList the
	// same in order.
	set     map[string]map[string]Values
	setList []SetOn
	// byGroup are the settings set on groups, by type, the group that wins
	// first, each with the service's defaults under it, and groupList the
	// same in one list.
	byGroup   map[string][]SetOnGroup
	groupList []SetOnGroup
	domains   []string
	allowed   map[string]bool
	people    map[string]string
	custom    []CustomDirectory
	audiences []TargetAudience
	hidden    map[store.Hidden]bool
	visitors  map[string]bool
	// guests is the unit whose people are guests, "" while there is none.
	guests string

	// by are the settings units go by, worked out as they are asked for.
	by       sync.Map
	defaults map[string]Setting
}

func (current *held) named() Organization {
	return Organization{ID: current.organization.ID, Name: current.organization.Name, Created: current.organization.Created}
}

// hold works contents out for reading, with the settings the services named.
func hold(contents store.Contents, defaults map[string]Setting) *held {
	current := &held{organization: contents.Organization, units: unitsOf(contents.Units), set: map[string]map[string]Values{},
		byGroup: map[string][]SetOnGroup{},
		domains: contents.Domains, allowed: map[string]bool{}, people: contents.People, custom: []CustomDirectory{}, hidden: map[store.Hidden]bool{},
		visitors: map[string]bool{}, defaults: map[string]Setting{}}
	for _, custom := range contents.Custom {
		current.custom = append(current.custom, CustomDirectory{ID: custom.ID, Name: custom.Name, Groups: custom.Groups})
	}
	current.audiences = []TargetAudience{{ID: Everyone, Name: contents.Organization.Name}}
	for _, audience := range contents.Audiences {
		current.audiences = append(current.audiences, TargetAudience{ID: audience.ID, Name: audience.Name, Description: audience.Description, Users: audience.Users, Groups: audience.Groups})
	}
	for _, hidden := range contents.Hidden {
		current.hidden[hidden] = true
	}
	for _, visitor := range contents.Visitors {
		current.visitors[visitor] = true
	}
	for settingType, setting := range defaults {
		current.defaults[settingType] = setting
	}
	for _, setting := range contents.Settings {
		value := Values{}
		// One that can't be read holds nothing: the unit goes by the one above it.
		if json.Unmarshal([]byte(setting.Value), &value) != nil {
			continue
		}
		if current.set[setting.Unit] == nil {
			current.set[setting.Unit] = map[string]Values{}
		}
		current.set[setting.Unit][setting.Type] = value
		current.setList = append(current.setList, SetOn{Unit: setting.Unit, Type: setting.Type, Value: value})
		if current.guests == "" && setting.Type == guests && value.Flag("guests") {
			current.guests = setting.Unit
		}
	}
	for _, setting := range contents.Groups {
		value := Values{}
		// One that can't be read holds nothing: its people go by their units.
		if json.Unmarshal([]byte(setting.Value), &value) != nil {
			continue
		}
		whole := Values{}
		for field, fallback := range current.defaults[setting.Type].Defaults {
			whole[field] = fallback
		}
		for field, given := range value {
			whole[field] = given
		}
		set := SetOnGroup{Group: setting.Group, Type: setting.Type, Value: whole}
		current.byGroup[setting.Type] = append(current.byGroup[setting.Type], set)
		current.groupList = append(current.groupList, set)
	}
	for _, domain := range contents.Domains {
		current.allowed[domain] = true
	}
	return current
}

// unitOf is the unit a person is in: the one an administrator put them in,
// or the top one for one it doesn't know; and where none did, the guests' for
// one the server takes for a guest (outside), while there is one, else the
// top.
func (current *held) unitOf(person string, outside bool) string {
	unit, placed := current.people[person]
	if !placed && outside && current.guests != "" {
		unit = current.guests
	}
	return current.units.known(unit)
}

// goesBy is what a unit goes by for a setting: the nearest unit's up to the
// top that sets it, over the service's defaults.
func (current *held) goesBy(unit, settingType string) Values {
	unit = current.units.known(unit)
	key := unit + " " + settingType
	if worked, ok := current.by.Load(key); ok {
		return worked.(Values)
	}
	worked := Values{}
	for field, value := range current.defaults[settingType].Defaults {
		worked[field] = value
	}
	for _, at := range current.units.upFrom(unit) {
		if set, ok := current.set[at][settingType]; ok {
			for field, value := range set {
				worked[field] = value
			}
			break
		}
	}
	current.by.Store(key, worked)
	return worked
}

// setAbove is the nearest unit up from one that sets a setting, "" for none.
func (current *held) setAbove(unit, settingType string) string {
	for _, at := range current.units.upFrom(current.units.known(unit)) {
		if _, set := current.set[at][settingType]; set {
			return at
		}
	}
	return ""
}

// domainOf is the domain of a mail address or a domain as someone wrote it.
func domainOf(address string) string {
	return strings.ToLower(strings.TrimSpace(address[strings.LastIndex(address, "@")+1:]))
}
