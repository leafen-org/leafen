package messenger

import (
	"context"
	"errors"
	"regexp"
	"slices"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// themeNames are the messenger's themes, as its screens draw them
// (messenger-web/src/themes-dark.css and themes-light.css): purple, Slack's
// own colors; Slack's other single colors under the messenger's own names —
// orange, yellow, green, teal, pink, gray and indigo; navy, the
// messenger's own; Slack's two vision-assist themes, blue-yellow and
// red-green, and its two-color themes ("fun and new" and "updated
// classics", themes-paired-*.css), also under the messenger's own names.
// Who sees which: the
// theme a person chose (users.prefs.set "theme", kept on their account, so
// every device of theirs draws it), else the one an administrator chose for
// the workspace (admin.settings.set "theme"), else gray
// (messenger-web/src/palette.ts DEFAULT_THEME). "" is none chosen, and no
// window asks anyone to choose. A theme is only ever added to the list, so
// every one kept stays one the screens draw.
var themeNames = []string{
	"purple", "orange", "yellow", "green", "teal", "pink", "gray", "indigo", "navy", "blue-yellow", "red-green",
	"plum", "suit", "wine", "pine", "jam", "kelp", "moss", "cherry", "celadon", "citron", "maple", "dusk",
	"cocoa", "inkwell", "tweed", "glacier", "deep-sea", "strawberry",
}

func themeName(value string) bool { return value == "" || slices.Contains(themeNames, value) }

// customTheme is a theme of one's own colors, as Slack's 사용자 지정 테마: a
// person's alone (users.prefs.set "theme"), never a workspace's. Its colors
// are the pref custom_theme — the sidebar's, the chosen row's, the presence
// dot's and the counts', as #RRGGBB with commas, as Slack's theme strings —
// with theme_gradient (the window's ground mixes in the chosen row's color,
// "" off) and theme_darker_sidebar (a light mode's sidebar stays dark, ""
// on); the screens make every other color from them
// (messenger-web/src/ownColors.ts).
const customTheme = "custom"

var customColors = regexp.MustCompile(`^#[0-9A-Fa-f]{6}(,#[0-9A-Fa-f]{6}){3}$`)

// ownTheme is a theme a person may choose for themselves.
func ownTheme(value string) bool { return value == customTheme || themeName(value) }

func init() {
	prefRules["custom_theme"] = func(value string) bool { return value == "" || customColors.MatchString(value) }
	prefRules["theme_gradient"] = trueOrFalse
	prefRules["theme_darker_sidebar"] = trueOrFalse
}

// usersThemeGet answers the theme the caller's screens are drawn in: their
// own, else their workspace's, "" where neither chose one. A page asks it
// before it draws anything (shared-web/classic/first-look.js), and the start
// screen ahead of the messenger's first opening, so it is told alone, and
// telling it brings no one into the messenger as their other calls do
// (people.caller): one who never came has none.
func (w *web) usersThemeGet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	data := w.people.service.Data()
	if data == nil {
		return nil, slackapi.Refuse("service_unavailable")
	}
	user, err := data.UserOfAccount(ctx, call.Person.UserID)
	if errors.Is(err, store.ErrNotFound) {
		return slackapi.Result{"theme": ""}, nil
	}
	if err != nil {
		return nil, err
	}
	own, err := data.Prefs(ctx, user.PK)
	if err == nil && own["theme"] == customTheme && own["custom_theme"] != "" {
		// One's own colors come along, as the screens keep them
		// (messenger-web/src/ownColors.ts keptText): a first picture in a new
		// browser is drawn in them, not in gray until they are read.
		return slackapi.Result{"theme": customTheme, "custom": own["custom_theme"] + "|" + keptFlag(own["theme_gradient"] == "true") + keptFlag(own["theme_darker_sidebar"] != "false")}, nil
	}
	if err != nil || own["theme"] != "" {
		return slackapi.Result{"theme": own["theme"]}, err
	}
	workspaces, err := data.MemberOf(ctx, user.PK)
	if err != nil || len(workspaces) == 0 {
		return slackapi.Result{"theme": ""}, err
	}
	set, err := settingsOf(ctx, data, workspaces[0].ID)
	return slackapi.Result{"theme": set.Theme}, err
}

// keptFlag is a choice as the screens keep it: "1" on, "0" off.
func keptFlag(on bool) string {
	if on {
		return "1"
	}
	return "0"
}
