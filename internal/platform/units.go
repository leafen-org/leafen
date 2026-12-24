package platform

import (
	"context"
	"encoding/json"
	"errors"

	"leafen.org/leafen/internal/appengine"
	"leafen.org/leafen/internal/directory"
)

// The drive's departments, for an app that reads them (the manifest's units):
// their names and who is in them, to begin its own organization from. They
// are the drive's alone, and only read: an app makes and keeps the
// organization it works by itself.

// unitsRead is all the manifest's units may say.
const unitsRead = "read"

func (manifest Manifest) checkUnits() error {
	if manifest.Units != "" && manifest.Units != unitsRead {
		return errors.New(`units must be "read"`)
	}
	return nil
}

// unitsAsked is what a worker sends leafen_units: nothing, for the
// departments; one of them, for the people in it, from after on.
type unitsAsked struct {
	Unit  string `json:"unit"`
	After string `json:"after"`
}

// unitLine is a department as leafen_units answers it, {"units": […]}:
// Parent is the one it is in, "" for the top.
type unitLine struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Parent string `json:"parent"`
}

// unitPeople are a department's own people, those of the ones under it
// apart: Next is what to ask with as after for more, "" at the end.
type unitPeople struct {
	People []personLine `json:"people"`
	Next   string       `json:"next"`
}

// personLine is a person as an app is told of them, by their ID and name
// alone: never an address, a title or a photo.
type personLine struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func readUnits(payload []byte) (unitsAsked, error) {
	asked := unitsAsked{}
	if len(payload) > 0 && json.Unmarshal(payload, &asked) != nil || len(asked.Unit) > 200 || len(asked.After) > 500 || asked.Unit == "" && asked.After != "" {
		return asked, saysNo(reasonRequest, `leafen_units takes {}, or {"unit": "…", "after": "…"}`)
	}
	return asked, nil
}

// unitPageMost is how many of a department's people one call answers.
const unitPageMost = 500

// units is the host function leafen_units for one run.
func (service *Service) units(run performance) appengine.HostFunc {
	return func(ctx context.Context, payload []byte) ([]byte, error) {
		asked, err := readUnits(payload)
		if err != nil {
			return nil, err
		}
		if service.peopleFrom.directory != nil {
			// A server whose drive no one has opened yet has its one department all the same.
			if _, err := service.peopleFrom.directory.Organization(ctx); err != nil {
				return nil, err
			}
		}
		sight, err := service.findsFor(ctx, run)
		if err != nil {
			return nil, err
		}
		if asked.Unit == "" {
			return service.unitLines(ctx, run, sight)
		}
		return service.unitPage(ctx, sight, asked)
	}
}

// unitLines are the departments a run finds, the top one, which is the whole
// organization, called what the organization is.
func (service *Service) unitLines(ctx context.Context, run performance, sight directory.Sight) ([]byte, error) {
	lines := []unitLine{}
	for _, unit := range sight.Units() {
		line := unitLine{ID: unit.ID, Name: unit.Name, Parent: unit.Parent}
		if unit.Parent == "" {
			name, err := service.peopleFrom.directory.OrganizationName(ctx, run.person.UserID)
			if err != nil {
				return nil, err
			}
			line.Name = name
		}
		lines = append(lines, line)
	}
	return json.Marshal(map[string]any{"units": lines})
}

// unitPage are a department's people a run finds, a page of them. One who sees
// no departments is told of no one, whatever they ask for.
func (service *Service) unitPage(ctx context.Context, sight directory.Sight, asked unitsAsked) ([]byte, error) {
	page, after := unitPeople{People: []personLine{}}, ""
	if !sight.SeesUnits() {
		return json.Marshal(page)
	}
	if asked.After != "" {
		read, given := service.openAfter(asked.After)
		if !given {
			return nil, saysNo(reasonRequest, "after is the next of the answer before")
		}
		after = read
	}
	found, there, err := sight.InUnit(ctx, asked.Unit, after, unitPageMost)
	switch {
	case err != nil:
		return nil, err
	case !there:
		return nil, saysNo(reasonGone, "there is no such department now")
	}
	for _, person := range found {
		page.People = append(page.People, personLine{ID: person.ID, Name: person.Name})
	}
	if len(found) == unitPageMost {
		if page.Next, err = service.sealAfter(found[len(found)-1].After()); err != nil {
			return nil, err
		}
	}
	return json.Marshal(page)
}
