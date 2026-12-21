//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"encoding/json"
	"net/url"
	"os"
	"strings"
)

// The window's tabs are kept beside the app's data for its next start, as the
// row writes them (web/src/lib/windowTabs/kept.ts): addresses, names and where
// each was read, with no code or sign-in among them. A start after a version
// without tabs finds where its window was (windowPlaceFile), which the row
// opens as its one tab.

// windowTabsFile keeps the window's tabs.
const windowTabsFile = "window-tabs.json"

// maxKeptTabs is the most the tabs kept may be: each tab where it was read is
// at most 64 KB.
const maxKeptTabs = 8 << 20

// readKeptTabs reads the tabs kept, "" for none; from a version without
// tabs, where its window was, as one tab.
func readKeptTabs() string {
	if path, err := besideData(windowTabsFile); err == nil {
		if kept, err := os.ReadFile(path); err == nil && len(kept) <= maxKeptTabs && json.Valid(kept) {
			return string(kept)
		}
	}
	place := readKeptWindowPlace()
	if !place.opens() {
		return ""
	}
	// The app's own server may answer elsewhere this time (tabAddress says where).
	origin := "http://localhost"
	if place.Profile != localProfile {
		if origin = menuBarOrigin(place.Profile); origin == "" {
			return ""
		}
	}
	kept, err := json.Marshal(map[string]any{"shown": 0, "tabs": []map[string]any{{
		"address": origin + place.Path, "profile": place.Profile, "user": place.User, "name": "", "icon": "", "pinned": false,
	}}})
	if err != nil {
		return ""
	}
	return string(kept)
}

// writeKeptTabs keeps the tabs, whole or as they were.
func writeKeptTabs(kept string) error {
	path, err := besideData(windowTabsFile)
	if err != nil {
		return err
	}
	temporary := path + ".tmp"
	if err := os.WriteFile(temporary, []byte(kept), 0o600); err != nil {
		return err
	}
	return os.Rename(temporary, path)
}

// windowPlaceFile is where an earlier version, whose window had no tabs, kept
// where it was: the first tab, the first time.
const windowPlaceFile = "window-place.json"

// KeptWindowPlace is that place: a path on a server, that server's name in the
// window's page, the profile the page keeps it under and the account there.
type KeptWindowPlace struct {
	Profile string `json:"profile"`
	Server  string `json:"server"`
	User    string `json:"user"`
	Path    string `json:"path"`
}

// opens says whether the window opens at the place: a whole place of a
// server's, other than its start screen, for an account there.
func (place KeptWindowPlace) opens() bool {
	if place.Profile == "" || place.Server == "" || place.User == "" || len(place.Path) > maxLinkLength ||
		!strings.HasPrefix(place.Path, "/") || strings.HasPrefix(place.Path, "//") {
		return false
	}
	parsed, err := url.Parse(place.Path)
	return err == nil && parsed.Scheme == "" && parsed.Host == "" && parsed.Path != "/"
}

// readKeptWindowPlace reads it; none where nothing says.
func readKeptWindowPlace() KeptWindowPlace {
	place := KeptWindowPlace{}
	path, err := besideData(windowPlaceFile)
	if err != nil {
		return place
	}
	if data, err := os.ReadFile(path); err == nil && json.Unmarshal(data, &place) != nil {
		return KeptWindowPlace{}
	}
	return place
}
