package messenger

import "slices"

// themeNames are the messenger's themes, as its screens draw them
// (messenger-web/src/themes-dark.css and themes-light.css): purple, Slack's
// own colors; Slack's other single colors under the messenger's own names —
// orange, yellow, green, teal, pink, gray and indigo; navy, the
// messenger's own; and Slack's two vision-assist themes, blue-yellow and
// red-green, also under the messenger's own names. Who sees which: the
// theme a person chose (users.prefs.set "theme", kept on their account, so
// every device of theirs draws it), else the one an administrator chose for
// the workspace (admin.settings.set "theme"), else gray
// (messenger-web/src/palette.ts DEFAULT_THEME). "" is none chosen, and no
// window asks anyone to choose. A theme is only ever added to the list, so
// every one kept stays one the screens draw.
var themeNames = []string{"purple", "orange", "yellow", "green", "teal", "pink", "gray", "indigo", "navy", "blue-yellow", "red-green"}

func themeName(value string) bool { return value == "" || slices.Contains(themeNames, value) }
