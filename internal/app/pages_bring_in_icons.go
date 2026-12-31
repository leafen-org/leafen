package app

import (
	"regexp"
	"strings"

	"leafen.org/leafen/internal/bringin"
)

// An icon is a picture, and stands before a page's name wherever the page is
// named: in the sidebar, in a search, and in what an agent reads of it. No
// screen puts words there, but a file written by hand may, and they would be
// read as the page's own by whoever nobody asked. So what someone shared brings
// one emoji, one of Leafen's own icons, a picture that came with it or one of
// another site, which the door holds like any other — and anything else in an
// icon's place comes in as no icon.

// broughtIconID is a file's or a workspace emoji's ID, as an icon names one.
var broughtIconID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// plainBroughtIcons leaves every icon a line has, however deep, only if it is one.
func plainBroughtIcons(value any) {
	switch typed := value.(type) {
	case []any:
		for _, one := range typed {
			plainBroughtIcons(one)
		}
	case map[string]any:
		if icon, there := typed["icon"].(string); there && !isBroughtIcon(icon, mapString(typed, "iconType")) {
			typed["icon"] = ""
			if _, said := typed["iconType"]; said {
				typed["iconType"] = graphDataSourceIconNone
			}
		}
		for name, one := range typed {
			if !broughtOthersFields[name] {
				plainBroughtIcons(one)
			}
		}
	}
}

func isBroughtIcon(icon, kind string) bool {
	if marked, file := strings.CutPrefix(icon, workspaceImportArchiveFileMarkerPrefix); file {
		return broughtIconID.MatchString(marked)
	}
	switch kind {
	case "image", "custom_emoji":
		if broughtIconID.MatchString(icon) {
			return true
		}
	}
	_, workspaceEmoji := databaseTemplateCustomEmojiID(icon)
	return icon == "" || workspaceEmoji || notionSingleEmoji(icon) || validNativeIconValue(icon) || bringin.Outside(icon)
}
