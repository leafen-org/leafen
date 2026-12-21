//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	_ "embed"
	"encoding/json"
	"sort"
	"strings"
	"sync"
)

// The words the app draws itself — the menu bar, the tray's menu, the
// right-press menu, the open panel, the update and start-up messages — come
// in the window's
// language, from the same catalogs as the window's own words
// (web/src/locales/<language>/desktopShell.json, gathered into
// shell_words.generated.json by scripts/generate-desktop-shell-words.mjs), so
// the menus speak the window's language. A language
// without them yet, or a word it lacks, says it in English. Until a window has
// said its language, the system's first language counts. What macOS or Windows
// adds to these menus themselves (a Window menu's tiling items, ⌥'s Quit and
// Keep Windows, a message box's Yes and No) is drawn in the system's language.

//go:embed shell_words.generated.json
var shellWordsFile []byte

var shellCatalogs = sync.OnceValue(func() map[string]map[string]string {
	catalogs := map[string]map[string]string{}
	_ = json.Unmarshal(shellWordsFile, &catalogs)
	return catalogs
})

// shellWords are the app's own words in one language.
type shellWords struct {
	// language is the catalog's name, "en" for none of the language's.
	language       string
	words, english map[string]string
}

// wordsFor gives the words in a language the window named, or the system's
// for "".
func wordsFor(language string) shellWords {
	if language == "" {
		language = systemLanguage()
	}
	catalogs := shellCatalogs()
	name := shellCatalogName(language, catalogs)
	return shellWords{language: name, words: catalogs[name], english: catalogs["en"]}
}

// currentWords are the words in the window's language as it last said it.
// It takes the background's lock, so it is never asked while that is held.
func currentWords() shellWords {
	desktopBackground.mu.Lock()
	language := desktopBackground.language
	desktopBackground.mu.Unlock()
	return wordsFor(language)
}

// say gives a word, its values set in by name ("percent", "42").
func (words shellWords) say(key string, values ...string) string {
	text, ok := words.words[key]
	if !ok {
		text, ok = words.english[key]
	}
	if !ok {
		return key
	}
	for index := 0; index+1 < len(values); index += 2 {
		text = strings.ReplaceAll(text, "{{"+values[index]+"}}", values[index+1])
	}
	return text
}

// all gives every word, each in the language or in English, by its key.
func (words shellWords) all() map[string]string {
	said := make(map[string]string, len(words.english))
	for key := range words.english {
		said[key] = words.say(key)
	}
	for key, text := range words.words {
		said[key] = text
	}
	return said
}

// shellCatalogName finds a language's catalog: its whole tag, then the tag
// with its last parts dropped ("zh-Hans-KR" → "zh-Hans", "he-IL" → "he"); a
// language its catalogs tell apart by script or region named without one
// ("zh-TW", "pt") is its only catalog, or Chinese by the region's script;
// else English.
func shellCatalogName(language string, catalogs map[string]map[string]string) string {
	names := make([]string, 0, len(catalogs))
	for name := range catalogs {
		names = append(names, name)
	}
	sort.Strings(names)
	tag := strings.ReplaceAll(strings.TrimSpace(language), "_", "-")
	for part := tag; part != ""; {
		for _, name := range names {
			if strings.EqualFold(name, part) {
				return name
			}
		}
		cut := strings.LastIndex(part, "-")
		if cut < 0 {
			break
		}
		part = part[:cut]
	}
	parts := strings.Split(strings.ToLower(tag), "-")
	if parts[0] == "zh" {
		script := "zh-Hans"
		for _, part := range parts[1:] {
			if part == "tw" || part == "hk" || part == "mo" {
				script = "zh-Hant"
			}
		}
		if _, ok := catalogs[script]; ok {
			return script
		}
	}
	match := ""
	for _, name := range names {
		if strings.EqualFold(strings.SplitN(name, "-", 2)[0], parts[0]) {
			if match != "" {
				return "en"
			}
			match = name
		}
	}
	if match != "" {
		return match
	}
	return "en"
}
