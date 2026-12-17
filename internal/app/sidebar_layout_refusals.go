package app

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// What a refused sidebar says to fix (request_refusal.go): the part of it as
// the request names it and what it takes, after "Check the sidebar layout.".

// sidebarLayoutProblem is why a sidebar can't be kept as sent
// (validSidebarLayout).
func sidebarLayoutProblem(layout sidebarLayoutWire) string {
	switch {
	case len(layout.Tabs) > sidebarTabsLimit:
		return fmt.Sprintf("tabs holds %d, over %d", len(layout.Tabs), sidebarTabsLimit)
	case !validSidebarTabName(layout.HomeName):
		return fmt.Sprintf("homeName is over %d characters", sidebarTabNameRunes)
	}
	if problem := firstNonempty(sidebarSectionsProblem("sections", layout.Sections), sidebarShortcutsProblem("shortcuts", layout.Shortcuts)); problem != "" {
		return problem
	}
	ids := map[string]bool{}
	for index, tab := range layout.Tabs {
		at := fmt.Sprintf("tabs[%d]", index)
		if !sidebarTabIDPattern.MatchString(tab.ID) || tab.ID == sidebarHomeTabID || ids[tab.ID] {
			return fmt.Sprintf("%s.id is an ID of its own, up to 64 letters, numbers, underscores and hyphens, each tab's another, and not %s", at, sidebarHomeTabID)
		}
		if !validSidebarTabName(tab.Name) {
			return fmt.Sprintf("%s.name is over %d characters", at, sidebarTabNameRunes)
		}
		if problem := firstNonempty(sidebarSectionsProblem(at+".sections", tab.Sections), sidebarShortcutsProblem(at+".shortcuts", tab.Shortcuts)); problem != "" {
			return problem
		}
		ids[tab.ID] = true
	}
	return "teamspaceOrder and favoriteOrder each list an ID once, none empty"
}

// sidebarSectionIDs are the sections a sidebar lists.
func sidebarSectionIDs() []string {
	ids := make([]string, 0, len(sidebarSectionDefaults)+2)
	for _, section := range sidebarSectionDefaults {
		ids = append(ids, section.ID)
	}
	return append(ids, sidebarSectionTeamspace, sidebarSectionView)
}

// sidebarSectionsProblem is why a list of sections can't be one, or "".
func sidebarSectionsProblem(field string, sections []sidebarLayoutSectionWire) string {
	known := sidebarSectionIDs()
	seen, views := map[string]bool{}, 0
	for index, section := range sections {
		at := fmt.Sprintf("%s[%d]", field, index)
		key, view, teamspace := sidebarLayoutSectionKey(section), section.ID == sidebarSectionView, section.ID == sidebarSectionTeamspace
		switch {
		case !slices.Contains(known, section.ID):
			return fmt.Sprintf("%s.id is one of %s, not %.80q", at, strings.Join(known, ", "), section.ID)
		case view && (section.View == nil || !validSidebarLayoutView(*section.View)):
			return at + ".view names the database view it lists: key, pageId, dataSourceId, viewId, name and openIn"
		case !view && section.View != nil:
			return at + ".view goes with id " + sidebarSectionView
		case teamspace && section.TeamspaceID == "":
			return at + ".teamspaceId is empty: the teamspace whose pages it lists"
		case !teamspace && section.TeamspaceID != "":
			return at + ".teamspaceId goes with id " + sidebarSectionTeamspace
		case seen[key]:
			return at + " is listed before it already"
		case !sidebarSectionLimits[section.Limit]:
			limits := []string{}
			for _, limit := range slices.Sorted(maps.Keys(sidebarSectionLimits)) {
				limits = append(limits, strconv.Itoa(limit))
			}
			return fmt.Sprintf("%s.limit is one of %s, not %d", at, strings.Join(limits, ", "), section.Limit)
		case section.Sort != sidebarSectionSortManual && section.Sort != sidebarSectionSortEdited:
			return fmt.Sprintf("%s.sort is %s or %s, not %.80q", at, sidebarSectionSortManual, sidebarSectionSortEdited, section.Sort)
		}
		seen[key] = true
		if view {
			views++
		}
	}
	if views > sidebarViewsPerTab {
		return fmt.Sprintf("%s lists %d database views, over %d", field, views, sidebarViewsPerTab)
	}
	return ""
}

// sidebarShortcutsProblem is why a list of shortcuts can't be one, or "".
func sidebarShortcutsProblem(field string, shortcuts []sidebarLayoutShortcutWire) string {
	if len(shortcuts) > sidebarShortcutsPerTab {
		return fmt.Sprintf("%s holds %d, over %d", field, len(shortcuts), sidebarShortcutsPerTab)
	}
	for index := range shortcuts {
		if !validSidebarShortcuts(shortcuts[index : index+1]) {
			return fmt.Sprintf("%s[%d] isn't a shortcut: key, an ID of its own, kind (%s) with what that kind opens, name, up to %d characters, and openIn (%s, %s or %s, or left out)",
				field, index, strings.Join([]string{
					sidebarShortcutNewPage, sidebarShortcutPage, sidebarShortcutApp, sidebarShortcutNewDatabasePage, sidebarShortcutSettings,
					sidebarShortcutLibrary, sidebarShortcutDocuments, sidebarShortcutMyTasks, sidebarShortcutNewDatabase,
				}, ", "), sidebarViewNameRunes, sidebarOpenSide, sidebarOpenCenter, sidebarOpenFull)
		}
	}
	if !validSidebarShortcuts(shortcuts) {
		return field + " names a key twice: each shortcut's is its own"
	}
	return ""
}

// sidebarPresetsProblem is why a workspace's presets can't be kept as sent
// (validSidebarPresets).
func sidebarPresetsProblem(presets []sidebarPresetWire) string {
	if len(presets) > sidebarPresetsLimit {
		return fmt.Sprintf("presets holds %d, over %d", len(presets), sidebarPresetsLimit)
	}
	for index, preset := range presets {
		if validSidebarPresets(presets[index : index+1]) {
			continue
		}
		at := fmt.Sprintf("presets[%d]", index)
		if name := strings.TrimSpace(preset.Name); name == "" || !validSidebarTabName(name) {
			return fmt.Sprintf("%s.name is 1 to %d characters", at, sidebarTabNameRunes)
		}
		if problem := firstNonempty(sidebarSectionsProblem(at+".sections", preset.Sections), sidebarShortcutsProblem(at+".shortcuts", preset.Shortcuts)); problem != "" {
			return problem
		}
		return at + ".id is an ID of its own, letters, numbers, underscores and hyphens, and icon a built-in icon's name or left out"
	}
	return "presets names an id twice: each preset's is its own"
}
