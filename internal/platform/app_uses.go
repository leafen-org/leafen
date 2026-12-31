package platform

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"

	"leafen.org/leafen/internal/account"
)

// One app runs another's actions (docs/platform-apps.md "leafen_call:
// another app's actions"): the app that calls names the other by its id and
// the actions it runs there (uses.apps), and the app called names those of
// its actions it opens to other apps and what each does (forApps) — any it
// doesn't name stays closed. Neither reads the other's data: an action's
// input and its answer are all that passes. The administrator lets the calls
// as they install the app (links.go), and each person their own in the one
// window they let an app in (uses.go).

// usesPart is what an app uses as the person at it (the manifest's uses):
// the server's services by name, and under "apps" other apps' actions.
type usesPart struct {
	Services account.AppAccess
	// Apps are the actions it runs of other apps, by each app's id.
	Apps map[string][]string
}

// usesApps is the name other apps go under among the services in uses.
const usesApps = "apps"

// IsZero leaves uses out of the manifest as it is kept, for an app that uses nothing.
func (uses usesPart) IsZero() bool { return len(uses.Services) == 0 && len(uses.Apps) == 0 }

func (uses usesPart) MarshalJSON() ([]byte, error) {
	whole := map[string]any{}
	for service, may := range uses.Services {
		whole[service] = may
	}
	if len(uses.Apps) > 0 {
		whole[usesApps] = uses.Apps
	}
	return json.Marshal(whole)
}

func (uses *usesPart) UnmarshalJSON(raw []byte) error {
	parts, read := map[string]json.RawMessage{}, usesPart{Services: account.AppAccess{}}
	if json.Unmarshal(raw, &parts) != nil {
		return errors.New(`uses must be services by name, each "read" or "change", and other apps' actions under "apps"`)
	}
	for name, value := range parts {
		if name == usesApps {
			if json.Unmarshal(value, &read.Apps) != nil {
				return errors.New(`uses.apps must name each app by its id with the actions it runs there: {"com.example.stock": ["levels"]}`)
			}
			continue
		}
		may := account.AppMay("")
		if json.Unmarshal(value, &may) != nil {
			return fmt.Errorf(`uses[%q] must be "read" or "change"`, name)
		}
		read.Services[name] = may
	}
	*uses = read
	return nil
}

// most is the most a person may have let an app of this manifest do: what
// they let it is held to that as a version installs (account.Apps.Keep).
func (uses usesPart) most() account.AppAccess {
	access := account.AppAccess{}
	for service, may := range uses.Services {
		access[service] = may
	}
	for app, actions := range uses.Apps {
		for _, action := range actions {
			access[app+"/"+action] = account.AppChanges
		}
	}
	return access
}

// runs says whether the manifest names an action of another app's to run.
func (uses usesPart) runs(app, action string) bool { return slices.Contains(uses.Apps[app], action) }

// openedAction is an action an app opens to other apps, and what it does.
type openedAction struct {
	Action string `json:"action"`
	// Does is doesRead for one of the app's reads, doesChange for one that
	// changes something, doesFinal for one whose change can't be undone.
	Does string `json:"does"`
	// Name is what people call it, by language: the administrator and each
	// person read what other apps do here by these.
	Name map[string]string `json:"name"`
}

const (
	doesRead   = "read"
	doesChange = "change"
	doesFinal  = "final"
)

// weight orders what actions do: one let to do so much isn't let do more.
var doesWeight = map[string]int{doesRead: 1, doesChange: 2, doesFinal: 3}

// may is what a person lets an app do by letting it run the action.
func (opened openedAction) may() account.AppMay {
	if opened.Does == doesRead {
		return account.AppReads
	}
	return account.AppChanges
}

// opened is an action as the app opens it to other apps, false for one it doesn't.
func (manifest Manifest) opened(action string) (openedAction, bool) {
	at := slices.IndexFunc(manifest.ForApps, func(each openedAction) bool { return each.Action == action })
	if at < 0 {
		return openedAction{}, false
	}
	return manifest.ForApps[at], true
}

// maxAppsUsed is how many other apps one app runs actions of.
const maxAppsUsed = 20

// checkApps holds what an app runs of others, and opens to them, to the rules.
func (manifest Manifest) checkApps() error {
	if len(manifest.Uses.Apps) > maxAppsUsed {
		return fmt.Errorf("uses.apps may name at most %d apps", maxAppsUsed)
	}
	for _, app := range sortedKeys(manifest.Uses.Apps) {
		actions := manifest.Uses.Apps[app]
		switch {
		case !idPattern.MatchString(app) || len(app) > 100:
			return fmt.Errorf("uses.apps names an app by its id, such as com.example.stock, not %q", app)
		case app == manifest.ID:
			return errors.New("uses.apps names other apps: an app runs its own functions itself")
		case len(actions) == 0 || len(actions) > maxActions:
			return fmt.Errorf("uses.apps[%q] must name 1–%d of its actions", app, maxActions)
		}
		for index, action := range actions {
			if !actionPattern.MatchString(action) || slices.Contains(actions[:index], action) {
				return fmt.Errorf("uses.apps[%q] %q must be an action's name, given once", app, action)
			}
		}
	}
	for index, each := range manifest.ForApps {
		if !slices.Contains(manifest.Actions, each.Action) ||
			slices.ContainsFunc(manifest.ForApps[:index], func(other openedAction) bool { return other.Action == each.Action }) {
			return fmt.Errorf("forApps %q must be one of the actions, given once", each.Action)
		}
		if err := manifest.checkDoes("forApps "+each.Action, each.Action, each.Does); err != nil {
			return err
		}
		if err := checkNames("forApps "+each.Action, each.Name); err != nil {
			return err
		}
	}
	return nil
}

// checkDoes holds what an action is said to do, to other apps or to a
// person's agent, to the words for it and to reads.
func (manifest Manifest) checkDoes(where, action, does string) error {
	if doesWeight[does] == 0 {
		return fmt.Errorf(`%s does must be "read", "change" or "final" (a change that can't be undone)`, where)
	}
	if manifest.actionReads(action) != (does == doesRead) {
		return fmt.Errorf(`%s does "read" exactly where the action is one of reads, which Leafen holds to reading`, where)
	}
	return nil
}

func sortedKeys[Value any](from map[string]Value) []string {
	keys := make([]string, 0, len(from))
	for key := range from {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
