//go:build !leafen_noapps

package app

import (
	"bytes"
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"sort"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// appReviewAgainstInstalled sets what a package's review says against the
// installed version of its app, if one is: the installed version's lines,
// so the review marks what an update adds and drops, and its fingerprint
// as this Leafen reckons it (one stored by an older Leafen differed for the
// very same manifest, 2026-10-16); what installing it does — the very
// package installed changes nothing, and the same version or an earlier
// one is no update; and what another package changes in the app's data
// and in the words agents are given. Of an app not installed now, it says
// how many organizations left people out when it was, and will again.
func appReviewAgainstInstalled(event *core.RequestEvent, review *appPackageReviewWire, packageHash string, manifest appManifest) error {
	installed, err := loadAppInstalls(event.App, "[[app_id]] = {:appId}", dbx.Params{"appId": manifest.ID})
	if err != nil {
		return err
	}
	if len(installed) == 0 {
		review.NarrowBefore, err = appGrantsNarrowBefore(event.App, manifest.ID)
		return err
	}
	_, current, err := loadAppPackage(event.App, installed[0].PackageHash)
	if err != nil {
		return err
	}
	change := appVersionChange(current.Version, manifest.Version)
	if installed[0].PackageHash == packageHash {
		change = "unchanged"
	}
	review.Installed = &appInstalledRefWire{
		InstallID: installed[0].ID, Version: current.Version, PermissionsHash: appPermissionsHash(current),
		Permissions: appPackagePermissions(event.App, installed[0].PackageHash, current), Change: change,
	}
	if change == "unchanged" {
		return nil
	}
	language := appReviewerLanguage(event)
	if review.DataChanges, err = appDataUpdateChanges(event.App, installed[0], packageHash, manifest, language); err != nil {
		return err
	}
	review.AgentChanges = appAgentWordChanges(current, manifest, language)
	return nil
}

// appConsentedChanges are the list a person agreed to, from the version of
// the app whose permissions match their consent, so agreeing again marks what
// is new (2026-11-05: it said only that something changed), and what the
// installed version changes in the words agents are given since, in the
// person's language (appAgentWordChanges). Nil when that version is no
// longer kept.
func appConsentedChanges(app core.App, appID, consented, personID string, installed appManifest) ([]appPermissionWire, []appAgentChangeWire, error) {
	hash, manifest, found, err := appApprovedVersion(app, appID, consented)
	if err != nil || !found {
		return nil, nil, err
	}
	// dropped read: the changes' words only; unread, they are in English
	language, _ := serverTextLanguage(app, personID, nil)
	return appPackagePermissions(app, hash, manifest), appAgentWordChanges(manifest, installed, language), nil
}

// appAgentWordChanges are what installing a package changes in the words
// agents are given as the app's own, against the installed version: the
// actions agents may call — added, dropped, or with another name,
// description or input — the agent's summary and instructions, and its
// resources and prompts. An update that changes them is approved again
// (appPermissionsHash), and its review shows these before and after, so the
// administrator sees what the new approval is for. Words come in the
// reviewer's language, or, where only the words agents read differ (English,
// else the first language), in those.
func appAgentWordChanges(current, next appManifest, language string) []appAgentChangeWire {
	changes := appAgentActionChanges(current, next, language)
	before, after := current.Agent, next.Agent
	if before == nil {
		before = &appManifestAgent{}
	}
	if after == nil {
		after = &appManifestAgent{}
	}
	for _, part := range []struct {
		name          string
		before, after map[string]string
	}{{"summary", before.Summary, after.Summary}, {"instructions", before.Instructions, after.Instructions}} {
		if was, now, changed := appAgentWordPair(part.before, part.after, language); changed {
			change := "change"
			if was == "" {
				change = "add"
			} else if now == "" {
				change = "remove"
			}
			changes = append(changes, appAgentChangeWire{Part: part.name, Change: change, Before: was, After: now})
		}
	}
	changes = append(changes, appAgentKeyedChanges("resource", appAgentResourceWords(before.Resources), appAgentResourceWords(after.Resources))...)
	return append(changes, appAgentKeyedChanges("prompt", appAgentPromptWords(before.Prompts), appAgentPromptWords(after.Prompts))...)
}

// appAgentActionChanges compares the actions agents may call, in the new
// version's order, then those it no longer offers them.
func appAgentActionChanges(current, next appManifest, language string) []appAgentChangeWire {
	offered := func(manifest appManifest) map[string]appManifestAction {
		actions := map[string]appManifestAction{}
		for _, action := range manifest.Actions {
			if action.offeredToAgents() {
				actions[action.Key] = action
			}
		}
		return actions
	}
	was, now := offered(current), offered(next)
	changes := []appAgentChangeWire{}
	for _, action := range next.Actions {
		if !action.offeredToAgents() {
			continue
		}
		name := appLocalText(action.Name, language)
		earlier, found := was[action.Key]
		if !found {
			changes = append(changes, appAgentChangeWire{Part: "action", Key: action.Key, Change: "add", Name: name,
				After: appLocalText(action.Description, language)})
			continue
		}
		if before, after, changed := appAgentWordPair(earlier.Name, action.Name, language); changed {
			changes = append(changes, appAgentChangeWire{Part: "action", Key: action.Key, Change: "change", Name: name, Field: "name", Before: before, After: after})
		}
		if before, after, changed := appAgentWordPair(earlier.Description, action.Description, language); changed {
			changes = append(changes, appAgentChangeWire{Part: "action", Key: action.Key, Change: "change", Name: name, Field: "description", Before: before, After: after})
		}
		if input, changed := appAgentInputChange(earlier.Input, action.Input); changed {
			input.Key, input.Name = action.Key, name
			changes = append(changes, input)
		}
	}
	for _, action := range current.Actions {
		if _, kept := now[action.Key]; action.offeredToAgents() && !kept {
			changes = append(changes, appAgentChangeWire{Part: "action", Key: action.Key, Change: "remove", Name: appLocalText(action.Name, language)})
		}
	}
	return changes
}

// appAgentWordPair is a text before and after when it changed in any
// language, in the reviewer's language or else in the words agents read;
// a change only in a language neither reads isn't one.
func appAgentWordPair(before, after map[string]string, language string) (string, string, bool) {
	if maps.Equal(before, after) {
		return "", "", false
	}
	was, now := appLocalText(before, language), appLocalText(after, language)
	if was == now {
		was, now = appEnglish(before), appEnglish(after)
	}
	return was, now, was != now
}

// appAgentInputChange is how an action's input changed for the agent that
// fills it: the fields it gains and loses, and those whose kind, limits,
// description or being required changed. An input whose fields stay the
// same but whose form otherwise changed is a change with no fields named.
func appAgentInputChange(before, after json.RawMessage) (appAgentChangeWire, bool) {
	if bytes.Equal(bytes.TrimSpace(before), bytes.TrimSpace(after)) {
		return appAgentChangeWire{}, false
	}
	type schema struct {
		Properties map[string]any `json:"properties"`
		Required   []string       `json:"required"`
	}
	read := func(raw json.RawMessage) (schema, any) {
		var fields schema
		var whole any
		if len(bytes.TrimSpace(raw)) > 0 {
			_ = json.Unmarshal(raw, &fields)
			_ = json.Unmarshal(raw, &whole)
		}
		return fields, whole
	}
	was, wasWhole := read(before)
	now, nowWhole := read(after)
	if reflect.DeepEqual(wasWhole, nowWhole) {
		return appAgentChangeWire{}, false
	}
	change := appAgentChangeWire{Part: "action", Change: "change", Field: "input"}
	for _, key := range slices.Sorted(maps.Keys(now.Properties)) {
		earlier, found := was.Properties[key]
		switch {
		case !found:
			change.InputAdded = append(change.InputAdded, key)
		case !reflect.DeepEqual(earlier, now.Properties[key]) || slices.Contains(was.Required, key) != slices.Contains(now.Required, key):
			change.InputChanged = append(change.InputChanged, key)
		}
	}
	for _, key := range slices.Sorted(maps.Keys(was.Properties)) {
		if _, kept := now.Properties[key]; !kept {
			change.InputRemoved = append(change.InputRemoved, key)
		}
	}
	return change, true
}

// appAgentKeyedWords are an agent's resources or prompts by key: the name
// agents read, and what it leads to (a resource's action) or says (a
// prompt's template).
type appAgentKeyedWords struct {
	name, body string
}

func appAgentResourceWords(resources []appManifestResource) map[string]appAgentKeyedWords {
	words := map[string]appAgentKeyedWords{}
	for _, resource := range resources {
		words[resource.Key] = appAgentKeyedWords{name: string(resource.Name), body: resource.Action}
	}
	return words
}

func appAgentPromptWords(prompts []appManifestPrompt) map[string]appAgentKeyedWords {
	words := map[string]appAgentKeyedWords{}
	for _, prompt := range prompts {
		words[prompt.Key] = appAgentKeyedWords{name: string(prompt.Name), body: prompt.Template}
	}
	return words
}

// appAgentKeyedChanges compares resources or prompts by key: added, dropped,
// renamed, or leading to another action or saying another template.
func appAgentKeyedChanges(part string, before, after map[string]appAgentKeyedWords) []appAgentChangeWire {
	body := map[string]string{"resource": "action", "prompt": "template"}[part]
	keys := slices.Collect(maps.Keys(after))
	for key := range before {
		if _, kept := after[key]; !kept {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	changes := []appAgentChangeWire{}
	for _, key := range keys {
		was, wasFound := before[key]
		now, nowFound := after[key]
		switch {
		case !wasFound:
			// A new prompt shows what it says; a new resource only its name.
			added := appAgentChangeWire{Part: part, Key: key, Change: "add", Name: now.name}
			if part == "prompt" {
				added.After = now.body
			}
			changes = append(changes, added)
		case !nowFound:
			changes = append(changes, appAgentChangeWire{Part: part, Key: key, Change: "remove", Name: was.name})
		default:
			if was.name != now.name {
				changes = append(changes, appAgentChangeWire{Part: part, Key: key, Change: "change", Name: now.name, Field: "name", Before: was.name, After: now.name})
			}
			if was.body != now.body {
				changes = append(changes, appAgentChangeWire{Part: part, Key: key, Change: "change", Name: now.name, Field: body, Before: was.body, After: now.body})
			}
		}
	}
	return changes
}
