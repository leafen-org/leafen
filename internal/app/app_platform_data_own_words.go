package app

import (
	"cmp"
	"strings"
)

// The data of Leafen's own apps is named in English and Korean in their
// setup files; its names in the other languages Leafen speaks come with
// Leafen's translations (appDataOwnWords, scripts/generate-mcp-screen-names.mjs).

// ownWords gives the setup of an app of Leafen's own the names Leafen's
// translations have for it.
func (setup appDataSetup) ownWords(slug string) {
	if len(setup.Steps) > 0 && setup.Steps[0].words != nil {
		setup.Steps[0].words.own = appDataOwnWords[slug]
	}
}

// translated is what the written names become in a language by the app's own
// words, the English one where they lack it: nil where they have none, or
// where two would be one.
func (words *appDataWords) translated(language string) map[string]string {
	own := words.own[language]
	if len(own) == 0 {
		return nil
	}
	written := words.Names["en"]
	if strings.EqualFold(words.Language, "en") {
		written = map[string]string{}
		for _, names := range words.Names {
			for name := range names {
				written[name] = name
			}
		}
	}
	names, taken := make(map[string]string, len(written)), make(map[string]bool, len(written))
	for name, english := range written {
		as := cmp.Or(own[english], english)
		if taken[as] {
			return nil
		}
		names[name], taken[as] = as, true
	}
	return names
}
