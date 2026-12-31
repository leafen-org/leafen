package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"maps"
	"net/url"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/bringin"
)

// What came in shut stands in a page by its ID (held_things.go), and stays so
// once someone opens it: opening changes its row alone, so what was copied of
// it opens and shuts with it. Here is what each reader of a page has in its
// place.
//
//   - A run takes an open step as it was, and stops at one that isn't open
//     (stepsToRun).
//   - The API, an agent and an app read an open thing with what it was in its
//     place, beside its ID, and one that isn't open with where it goes
//     (heldSight). Written back as it was read, it is its ID again
//     (held_things_write.go).
//   - A screen is told the ID alone, in the page's document, and asks for the
//     rest (held_things_page.go): a document a browser keeps would go on
//     showing an address shut again since.

// heldMark is how a place that names a held thing is found in stored JSON.
var heldMark = []byte(`"` + heldKey + `"`)

// errHeldStepShut is a run of a step that came in shut and that nobody opened
// yet, or that has nowhere to send.
var errHeldStepShut = errors.New(errorCodeHeldShut)

// heldIDIn is the ID of the thing kept shut that a block's content, a step or
// a file names: as it is stored, or as it was read with what it is beside it.
func heldIDIn(content map[string]any) string {
	id := ""
	switch held := content[heldKey].(type) {
	case string:
		id = held
	case map[string]any:
		id = mapString(held, "id")
	}
	if !heldIDPattern.MatchString(id) {
		return ""
	}
	return id
}

// heldIDsIn adds the IDs a value names, however deep.
func heldIDsIn(value any, ids map[string]struct{}) {
	switch typed := value.(type) {
	case []any:
		for _, item := range typed {
			heldIDsIn(item, ids)
		}
	case map[string]any:
		if id := heldIDIn(typed); id != "" {
			ids[id] = struct{}{}
		}
		for key, item := range typed {
			if key != heldKey {
				heldIDsIn(item, ids)
			}
		}
	}
}

// stepsToRun are a button's or an automation's steps with each that came in
// shut and was opened since as it was, and those that still wait: shut, with
// nowhere to send, or not in the workspace any more. A step in a button that
// one of them puts on a page stays by its ID, as that button is pressed, not
// run, here.
func stepsToRun(app core.App, workspaceID string, raw json.RawMessage) (json.RawMessage, []heldThing, error) {
	if !bytes.Contains(raw, heldMark) {
		return raw, nil, nil
	}
	document := map[string]any{}
	if json.Unmarshal(raw, &document) != nil {
		return raw, nil, nil
	}
	actions, _ := document["actions"].([]any)
	ids := []string{}
	for _, action := range actions {
		if step, _ := action.(map[string]any); heldIDIn(step) != "" {
			ids = append(ids, heldIDIn(step))
		}
	}
	if len(ids) == 0 {
		return raw, nil, nil
	}
	things, err := heldThingsOf(app, workspaceID, ids)
	if err != nil {
		return nil, nil, err
	}
	waiting := []heldThing{}
	for index, action := range actions {
		step, _ := action.(map[string]any)
		id := heldIDIn(step)
		if id == "" {
			continue
		}
		thing, found := things[id]
		opened := map[string]any{}
		if !found {
			thing = heldThing{ID: id, WorkspaceID: workspaceID, What: bringin.HeldSends, State: bringin.HeldGone}
		} else if thing.State == bringin.HeldOpen {
			opened = heldStepOpened(step, thing)
		}
		if len(opened) == 0 {
			waiting = append(waiting, thing)
			continue
		}
		actions[index] = opened
	}
	opened, err := json.Marshal(document)
	return opened, waiting, err
}

// openedStepsToRun is stepsToRun for a run that none may wait in.
func openedStepsToRun(app core.App, workspaceID string, raw json.RawMessage) (json.RawMessage, error) {
	opened, waiting, err := stepsToRun(app, workspaceID, raw)
	if err != nil || len(waiting) == 0 {
		return opened, err
	}
	return nil, heldStepsRefusal(waiting)
}

// heldStepsRefusal is why a button isn't run or an automation turned on: what
// of its steps is shut, or has nowhere to send.
func heldStepsRefusal(waiting []heldThing) error {
	for _, thing := range waiting {
		if thing.State != bringin.HeldShut {
			return refuse(errHeldStepShut, "a step of it says nowhere to send yet: give the step its settings first")
		}
	}
	return refuse(errHeldStepShut, "a step of it came in turned off and sends outside: read the page's held things, and have whoever may change it turn the step on")
}

// heldStepOpened is an open step as it was, under the ID it stands by; none
// for one whose row doesn't hold a step of its kind.
func heldStepOpened(step map[string]any, thing heldThing) map[string]any {
	opened := map[string]any{}
	if json.Unmarshal(thing.Value, &opened) != nil || step["type"] != opened["type"] {
		return nil
	}
	opened["id"] = step["id"]
	delete(opened, heldKey)
	return opened
}

// heldFrameOpened is a block's content with what was taken out of it back in
// its place.
func heldFrameOpened(content map[string]any, thing heldThing) map[string]any {
	opened, taken := maps.Clone(content), map[string]any{}
	if json.Unmarshal(thing.Value, &taken) != nil {
		return content
	}
	delete(opened, heldKey)
	maps.Copy(opened, taken)
	return opened
}

// heldSight tells, in what a page's API reader is given, what of it came in
// shut. The things a page names are read together, once one is met.
type heldSight struct {
	app         core.App
	workspaceID string
	// pageID is a page of the workspace, where that isn't known until it is asked for.
	pageID string
	things map[string]heldThing
	failed error
}

func newHeldSight(app core.App, workspaceID string) *heldSight {
	return &heldSight{app: app, workspaceID: workspaceID, things: map[string]heldThing{}}
}

// learn reads the things value names that weren't yet.
func (sight *heldSight) learn(value any) {
	named := map[string]struct{}{}
	heldIDsIn(value, named)
	asked := []string{}
	for id := range named {
		if _, known := sight.things[id]; !known {
			asked = append(asked, id)
		}
	}
	if len(asked) == 0 || sight.failed != nil {
		return
	}
	if sight.workspaceID == "" {
		if _, err := queryRow(sight.app.DB().NewQuery(`SELECT [[workspace]] FROM {{leafen_pages}} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": sight.pageID}), &sight.workspaceID); err != nil {
			sight.failed = err
			return
		}
	}
	things, err := heldThingsOf(sight.app, sight.workspaceID, asked)
	if err != nil {
		sight.failed = err
		return
	}
	for _, id := range asked {
		thing, found := things[id]
		if !found {
			thing = heldThing{ID: id, State: bringin.HeldGone}
		}
		sight.things[id] = thing
	}
}

// content puts a block's content as its reader is given it, and says whether
// it names anything that came in shut: an open thing as it was, with its ID
// beside it, and another with where it goes — the whole address to who may
// change the page (edits), the site's name alone to anyone else.
func (sight *heldSight) content(content map[string]any, edits bool) bool {
	if sight == nil {
		return false
	}
	sight.learn(content)
	return sight.within(content, edits)
}

func (sight *heldSight) within(value any, edits bool) bool {
	told := false
	switch typed := value.(type) {
	case []any:
		for _, item := range typed {
			told = sight.within(item, edits) || told
		}
	case map[string]any:
		for key, item := range typed {
			if key != heldKey {
				told = sight.within(item, edits) || told
			}
		}
		id := heldIDIn(typed)
		if id == "" {
			return told
		}
		told = true
		thing, known := sight.things[id]
		if !known {
			typed[heldKey] = map[string]any{"id": id, "to": []string{}, "state": bringin.HeldShut}
			return told
		}
		if thing.State == bringin.HeldOpen {
			opened := map[string]any(nil)
			if thing.What == bringin.HeldSends {
				if edits {
					opened = heldStepOpened(typed, thing)
				}
			} else {
				opened = heldFrameOpened(typed, thing)
			}
			maps.Copy(typed, opened)
		}
		to := thing.To
		if !edits {
			to = heldSites(to)
		}
		typed[heldKey] = map[string]any{"id": id, "to": append([]string{}, to...), "state": string(thing.State)}
	}
	return told
}

// raw is content for JSON as it is kept.
func (sight *heldSight) raw(raw json.RawMessage, edits bool) json.RawMessage {
	if sight == nil || !bytes.Contains(raw, heldMark) {
		return raw
	}
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return raw
	}
	sight.learn(value)
	if !sight.within(value, edits) {
		return raw
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return raw
	}
	return encoded
}

// heldSites are the names of the sites addresses are of, each once: what
// someone who may not change a page is told of where a thing in it goes.
func heldSites(addresses []string) []string {
	sites := []string{}
	for _, address := range addresses {
		site := ""
		if parsed, err := url.Parse(strings.TrimSpace(address)); err == nil {
			site = strings.ToLower(parsed.Hostname())
		}
		if site == "" {
			if _, host, mail := strings.Cut(address, "@"); mail {
				site = strings.ToLower(strings.TrimSpace(host))
			}
		}
		if site != "" && !slices.Contains(sites, site) {
			sites = append(sites, site)
		}
	}
	return sites
}
