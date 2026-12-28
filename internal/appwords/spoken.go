package appwords

import (
	"iter"
	"maps"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/text/language"
)

// canonical writes a tag as a browser does: an old code by its new one (iw is
// he), one of a language's own parts by the language (cmn is zh).
const canonical = language.Default | language.Macro | language.Legacy

// spoken are Leafen's languages and the varieties of them, by their tags in lower case.
var spoken = func() map[string]string {
	named := map[string]string{}
	for _, code := range Languages {
		named[strings.ToLower(code)] = code
	}
	for tag, code := range varieties {
		named[strings.ToLower(tag)] = code
	}
	return named
}()

// LanguageOf is the language of Leafen's a tag names, by its code: its own
// (ko-KR is ko), the one it is a variety of (nn is nb, pt-AO pt-PT, zh-TW
// zh-Hant), or "" for one Leafen doesn't speak, however close another of
// Leafen's is. The screens read a tag by the same rule from the same list
// (shared-web/src/languages.ts, contracts/auth-wire.json languageVarieties),
// so what the server writes a person, and what it tells an app of them, is in
// the language of the screen before them.
func LanguageOf(tag string) string {
	tag = strings.ReplaceAll(strings.TrimSpace(tag), "_", "-")
	if parsed, err := canonical.Parse(tag); err == nil {
		tag = parsed.String()
	}
	for tag = strings.ToLower(tag); tag != ""; tag = tag[:max(strings.LastIndex(tag, "-"), 0)] {
		if code, known := spoken[tag]; known {
			return code
		}
	}
	return ""
}

// LanguageAsked is the language of Leafen's an Accept-Language header asks
// for: the first Leafen speaks by the header's weights, as a browser's
// screens read its list, English for a header naming only languages it
// doesn't, "" for one naming none.
func LanguageAsked(accept string) string {
	asked, weight, named := "", 0.0, false
	for _, part := range strings.Split(accept, ",") {
		tag, parameters, _ := strings.Cut(strings.TrimSpace(part), ";")
		tag = strings.TrimSpace(tag)
		if tag == "" || tag == "*" {
			continue
		}
		quality := 1.0
		if value, ok := strings.CutPrefix(strings.TrimSpace(parameters), "q="); ok {
			parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			if err != nil || parsed > 1 {
				continue
			}
			quality = parsed
		}
		if quality <= 0 {
			continue
		}
		named = true
		if quality > weight {
			if code := LanguageOf(tag); code != "" {
				asked, weight = code, quality
			}
		}
	}
	if asked == "" && named {
		return "en"
	}
	return asked
}

// localesFolder is where an app keeps its screen's words, a file for each language.
const localesFolder = "ui/locales/"

// SpokenBy are the languages an app speaks, in order: those its screen has
// words in, by the paths of its package's files, and those it is named in. sure
// is false where it says none of itself: no words, and a name in English
// alone, which is what an app that says no more is called by anywhere.
func SpokenBy(paths iter.Seq[string], names map[string]string) (languages []string, sure bool) {
	languages = slices.Collect(maps.Keys(names))
	for _, named := range languages {
		sure = sure || LanguageOf(named) != "en"
	}
	for path := range paths {
		file, kept := strings.CutPrefix(path, localesFolder)
		if code, words := strings.CutSuffix(file, ".json"); kept && words && slices.Contains(Languages, code) {
			languages, sure = append(languages, code), true
		}
	}
	slices.Sort(languages)
	return slices.Compact(languages), sure
}
