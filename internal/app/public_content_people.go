package app

import (
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A published page's people come with it by name and picture, as its
// publish notice says whoever has the link sees the names of those who
// worked on it: a visitor's
// app has no list of people, so a person property, who made or last edited
// a page and who verified it read "알 수 없는 사용자" there (2026-11-29). Only
// the people the read's rows name come, after the property rules took out
// what the visitor may not see, by the profile a comment's author shows
// (public_content_discussions.go) — no address.

// publicGraphPeople is the profiles of the people a published read's rows
// name: whoever made or last edited a row, and of those its values name — a
// value holds whatever ID it was given — the workspace's people, as a mention
// on the page names them (personMentionNames), and those it keeps by name.
func publicGraphPeople(app core.App, workspaceID string, items []graphReadItem) ([]commentActorProfile, error) {
	seen, ids := map[string]bool{}, []string{}
	valued, given := map[string]bool{}, []string{}
	add := func(id string) {
		if id = strings.TrimSpace(id); id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	give := func(id string) {
		if id = strings.TrimSpace(id); id != "" && !valued[id] {
			valued[id] = true
			given = append(given, id)
		}
	}
	for _, item := range items {
		if item.Kind != graphReadKindRow {
			continue
		}
		for _, key := range []string{"createdBy", "lastEditedBy"} {
			if id, ok := item.Value[key].(string); ok {
				add(id)
			}
		}
		values, _ := item.Value["values"].(map[string]any)
		for _, value := range values {
			cell, _ := value.(map[string]any)
			switch cell["type"] {
			case "person":
				for _, id := range peopleInGraphValue(cell) {
					give(id)
				}
			case "verification":
				if verification, ok := cell["value"].(map[string]any); ok {
					if id, ok := verification["verified_by"].(string); ok {
						give(id)
					}
				}
			}
		}
	}
	names, err := personMentionNames(app, workspaceID, given)
	if err != nil {
		return nil, err
	}
	for _, id := range given {
		if names[id] != "" || validImportedPeopleSourceID(id) {
			add(id)
		}
	}
	return readCanonicalActorProfiles(app, ids)
}
