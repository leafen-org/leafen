package directory

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/directory/store"
)

// The administrators' log: what an administrator changed in the admin
// console, or an agent of theirs through its tools — each act by the Reports
// API's name for it where it has one. A change to the organization writes its
// act with it, both or neither; a service tells the directory of what an
// administrator did in its own file (Record): moving someone's files to
// another, bringing back what was deleted. What the server does itself — a
// person's going, an organization carried over — is no administrator's act and
// isn't here.

// Act is one thing done: its name among the Reports API's admin events, the
// group of events it is in, and what it names.
type Act struct {
	Type       string      `json:"type"`
	Name       string      `json:"name"`
	Parameters []Parameter `json:"parameters"`
}

// Parameter is one thing an act names, or a value it gives.
type Parameter struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// The groups of events.
const (
	orgSettings         = "ORG_SETTINGS"
	applicationSettings = "APPLICATION_SETTINGS"
	userSettings        = "USER_SETTINGS"
	groupSettings       = "GROUP_SETTINGS"
	domainSettings      = "DOMAIN_SETTINGS"
	// DriveSettings are what an administrator does with the drive's files.
	DriveSettings = "DOCS_SETTINGS"
)

// Did is an act with its parameters, names and values in turn; one with no
// value is left out.
func Did(group, name string, parameters ...string) Act {
	act := Act{Type: group, Name: name, Parameters: []Parameter{}}
	for at := 0; at+1 < len(parameters); at += 2 {
		if parameters[at+1] != "" {
			act.Parameters = append(act.Parameters, Parameter{Name: parameters[at], Value: parameters[at+1]})
		}
	}
	return act
}

// Who did an event, beside the person: themselves signed in, a key of
// theirs an agent or an app works by, or an app on the platform.
const (
	CallerUser = "USER"
	CallerKey  = "KEY"
)

// eventOf is the event of acts by whom a context's request is; false when
// it is no one's.
func eventOf(ctx context.Context, acts []Act) (store.AdminEvent, bool) {
	who, known := account.FromContext(ctx)
	if !known || len(acts) == 0 {
		return store.AdminEvent{}, false
	}
	event := store.AdminEvent{Time: stamp(), ActorID: who.UserID, ActorName: who.Name, ActorEmail: who.Email, Caller: CallerUser, Address: account.AddressOf(ctx)}
	switch {
	case who.App.ID != "":
		event.Caller = who.App.ID
	case who.Key():
		event.Caller = CallerKey
	}
	encoded, err := json.Marshal(acts)
	if err != nil {
		return store.AdminEvent{}, false
	}
	event.Events = string(encoded)
	return event, true
}

// telling is a context whose change is written with what was done.
func telling(ctx context.Context, acts ...Act) context.Context {
	if event, did := eventOf(ctx, acts); did {
		return store.Telling(ctx, event)
	}
	return ctx
}

// Record tells the log of what an administrator did in a service's own file.
func (directory *Directory) Record(ctx context.Context, acts ...Act) error {
	event, did := eventOf(ctx, acts)
	if !did || ctx.Value(trying{}) != nil {
		return nil
	}
	data, err := directory.file()
	if err != nil {
		return err
	}
	return data.Record(ctx, event)
}

// AdminEvent is an event of the administrators' log.
type AdminEvent struct {
	ID   int64
	Time string
	// ActorID is who did it, with the name and address they had; Caller is
	// CallerUser, CallerKey or the ID of the app that did it for them.
	ActorID, ActorName, ActorEmail, Caller string
	// Address is where they did it from, "" where none was kept
	// (log_addresses.go).
	Address string
	Acts    []Act
}

// EventsWanted narrows the events read (store.EventsWanted), by fields of
// theirs (store.EventFields).
type EventsWanted = store.EventsWanted

const (
	EventName        = store.EventName
	EventDescription = store.EventDescription
	EventActor       = store.EventActor
	EventAddress     = store.EventAddress
	EventTime        = store.EventTime
)

// EventFields are the fields, and how each may be asked for.
var EventFields = store.EventFields

// AdminEvents reads the administrators' log, the newest first.
func (directory *Directory) AdminEvents(ctx context.Context, wanted EventsWanted) ([]AdminEvent, error) {
	data, err := directory.file()
	if err != nil {
		return nil, err
	}
	kept, err := data.AdminEvents(ctx, wanted)
	if err != nil {
		return nil, err
	}
	events := []AdminEvent{}
	for _, each := range kept {
		event := AdminEvent{ID: each.ID, Time: each.Time, ActorID: each.ActorID, ActorName: each.ActorName, ActorEmail: each.ActorEmail, Caller: each.Caller, Address: each.Address}
		if err := json.Unmarshal([]byte(each.Events), &event.Acts); err != nil {
			return nil, fmt.Errorf("directory: the admin event %d: %w", each.ID, err)
		}
		events = append(events, event)
	}
	return events, nil
}

// settingActs are the acts of setting a setting, or taking it off (a nil
// after), where a target names: one for each field that changes, so a line of
// the log says one thing. A service's status is an act of its own.
func settingActs(settingType string, before, after Values, existed bool, target ...string) []Act {
	application, _, _ := strings.Cut(settingType, ".")
	about := append([]string{"APPLICATION_NAME", application}, target...)
	if after == nil {
		if _, status := before[statusField]; status {
			return []Act{Did(orgSettings, "TOGGLE_SERVICE_ENABLED", append([]string{"SERVICE_NAME", application, "NEW_VALUE", "INHERITED"}, target...)...)}
		}
		return []Act{Did(applicationSettings, "DELETE_APPLICATION_SETTING", append([]string{"SETTING_NAME", settingType}, about...)...)}
	}
	if _, status := after[statusField]; status {
		return []Act{Did(orgSettings, "TOGGLE_SERVICE_ENABLED", append([]string{"SERVICE_NAME", application, "NEW_VALUE", fmt.Sprint(after.On())}, target...)...)}
	}
	name := "CREATE_APPLICATION_SETTING"
	if existed {
		name = "CHANGE_APPLICATION_SETTING"
	}
	acts := []Act{}
	for _, field := range fieldsOf(after) {
		if told(before[field]) == told(after[field]) {
			continue
		}
		acts = append(acts, Did(applicationSettings, name, append([]string{"SETTING_NAME", settingType + "." + field,
			"OLD_VALUE", told(before[field]), "NEW_VALUE", told(after[field])}, about...)...))
	}
	if len(acts) == 0 && !existed {
		// Set to what it already went by: held there from now on.
		acts = append(acts, Did(applicationSettings, name, append([]string{"SETTING_NAME", settingType}, about...)...))
	}
	return acts
}

// told is a setting's value as the log writes it.
func told(value any) string {
	if number, is := value.(float64); is {
		return fmt.Sprintf("%.0f", number)
	}
	if value == nil {
		return ""
	}
	if list := (Values{"": value}).List(""); list != nil {
		return strings.Join(list, ", ")
	}
	return fmt.Sprint(value)
}

// groupNamed is what a group is called, its ID for one the server doesn't
// know: the log keeps the name it had.
func (directory *Directory) groupNamed(ctx context.Context, id string) string {
	if read := directory.server().CompanyGroups; read != nil {
		if groups, err := read(ctx); err == nil {
			if at := slices.IndexFunc(groups, func(group account.CompanyGroup) bool { return group.ID == id }); at >= 0 {
				return groups[at].Name
			}
		}
	}
	return id
}

// personNamed is a person's address, or name where they have none, as the
// log keeps it.
func (directory *Directory) personNamed(ctx context.Context, id string) string {
	if read := directory.server().Accounts; read != nil {
		if people, err := read(ctx, account.AccountsWanted{IDs: []string{id}, Most: 1}); err == nil && len(people) > 0 {
			if people[0].Email != "" {
				return people[0].Email
			}
			return people[0].Name
		}
	}
	return id
}
