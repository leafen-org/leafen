package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"slices"
)

// What a new version of an app asks beyond the one its administrator let, for
// one that comes by itself (self_update.go). A manifest's part either says
// what the app is and how it works within itself (freeParts) or lets it reach
// past itself, take more of the server or hand something over: such a part may
// only be as it was, or less. The list is of the parts that are free, never of
// those that count — one a later Leafen adds to the manifest counts until it
// is named here. The administrator reads what a version asks in one list,
// which has a line for each part that counts (asked.go).

// runSeconds is how long a run of an app's worker may take where its manifest names no time (timeoutSeconds).
const runSeconds = 10

// freeParts are the manifest's parts a new version changes as it likes: its
// words, its screen, its worker and their files, and its own data, of which a
// copy is kept before its steps run (store.go). What it opens to other apps
// counts where one uses it (othersLose). A place of its own for its files,
// what it does later by itself and how long its rooms are kept reach no
// further than the app, and a place of its guests' too opens nothing to them;
// neither does saying other websites may hold its screen, till the
// administrator names one (embed_sites.go). What of it goes to other servers
// by a link (share) goes by a press of those who manage it, and comes in while
// the app reaches nothing (sealed_runs.go).
// One of a part's own is named with it (realtime.keep).
var freeParts = map[string]bool{
	"schema": true, "id": true, "slug": true, "version": true, "minLeafen": true, "name": true, "description": true, "developer": true,
	"icon": true, "license": true, "changes": true, "why": true, "devices": true, "screen": true, "worker": true, "actions": true, "reads": true,
	"storage": true, "forApps": true, "files": true, "jobs": true, "optional": true, "share": true, "realtime.keep": true, "guests.places": true, "guests.embed": true,
}

// wordParts are what the other parts say in words alone, or how a thing they
// had is drawn and called: another word, or another height, asks nothing. What
// an app says an action does (agent.actions.does) is its word on itself: it
// lets an agent do no more.
var wordParts = map[string]bool{
	"name": true, "about": true, "help": true, "keywords": true, "input": true, "names": true, "does": true,
	"height": true, "defaultHeight": true, "entry": true, "screen": true,
}

// asksMore says whether a version's manifest asks more than another's.
func asksMore(next, now Manifest) bool {
	return !asksWithin(asksOf(next), asksOf(now))
}

// asksOf are a manifest's parts that count, as JSON reads them.
func asksOf(manifest Manifest) map[string]any {
	// What a run gets where the manifest names nothing is what it asks.
	manifest.MemoryMB = manifest.memoryMB()
	if manifest.TimeoutSeconds == 0 {
		manifest.TimeoutSeconds = runSeconds
	}
	raw, _ := json.Marshal(manifest)
	parts := map[string]any{}
	_ = json.Unmarshal(raw, &parts)
	for part := range freeParts {
		_ = takePart(parts, part)
	}
	return parts
}

// asksWithin says whether what a part asks is no more than what another did:
// nothing, or the same; of a number no more; to read where it was to change;
// of an object each of its parts, and of a list each thing one the other had
// just so — a changed one may do more, whichever of its parts changed.
func asksWithin(next, now any) bool {
	switch next := next.(type) {
	case nil:
		return true
	case bool:
		return !next || now == true
	case float64:
		was, number := now.(float64)
		return next == 0 || number && next <= was
	case string:
		return next == "" || next == now || next == "read" && now == "change" || next == mailPeople && now == mailAnyone
	case map[string]any:
		was, had := now.(map[string]any)
		for part, asked := range next {
			// Of a part it didn't have at all, its words say it is there now.
			if (!had || !wordParts[part]) && !asksWithin(asked, was[part]) {
				return false
			}
		}
		return true
	case []any:
		if now == true {
			// Anywhere holds each of the places listed (network.outside).
			return true
		}
		was, _ := now.([]any)
		return !slices.ContainsFunc(next, func(each any) bool {
			return !slices.ContainsFunc(was, func(other any) bool { return reflect.DeepEqual(wordless(each), wordless(other)) })
		})
	}
	return false
}

// wordless is a thing in a list without its words.
func wordless(thing any) any {
	switch thing := thing.(type) {
	case map[string]any:
		kept := map[string]any{}
		for part, value := range thing {
			if !wordParts[part] {
				kept[part] = wordless(value)
			}
		}
		return kept
	case []any:
		kept := make([]any, len(thing))
		for index, value := range thing {
			kept[index] = wordless(value)
		}
		return kept
	}
	return thing
}

// changesTables says whether a version changes the tables an app keeps in
// people's pages (tables.go): a table's setup file that isn't as it was.
func (service *Service) changesTables(ctx context.Context, app *installed, pack Package) (bool, error) {
	for _, table := range pack.Manifest.Tables {
		was, found, err := service.file(ctx, app.manifest.Slug, table.File)
		if err != nil {
			return false, err
		}
		if !found || !bytes.Equal(was, pack.Files[table.File]) {
			return true, nil
		}
	}
	return false, nil
}

// othersLose says whether another installed app that runs an action of this
// one's, as the administrator let it, would find it closed, doing more than
// they let, or open where it was closed.
func (service *Service) othersLose(ctx context.Context, app *installed, next Manifest) (bool, error) {
	links, err := readLinks(ctx, service.records(), `callee_id = ? AND let = 1`, app.manifest.ID)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(links, func(each link) bool {
		caller := service.appByID(each.Caller)
		if caller == nil || !caller.manifest.Uses.runs(each.Callee, each.Action) {
			return false
		}
		was, opens := app.manifest.opened(each.Action)
		will, stays := next.opened(each.Action)
		return opens != stays || doesWeight[will.Does] > doesWeight[was.Does]
	}), nil
}
