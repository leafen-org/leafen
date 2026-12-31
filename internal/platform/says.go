package platform

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/text/feature/plural"
	"golang.org/x/text/language"

	"leafen.org/leafen/internal/appwords"
)

// An app's own words, said by its worker by their name: {"say":
// "mail.booked", "values": {…}} in a mail or a notice is read from the files
// its screen has its words in (ui/locales), in the language of whom it goes
// to — which the worker needn't know, and of some never learns. A word is
// chosen as the screen's words() chooses it (sdk/platform/ui/leafen.js): the
// language's file, English's where that lacks it, and the plural form the
// language takes for a number named count.

// locale is one of an app's files of words.
type locale struct {
	language string
	words    map[string]any
}

// localeIn reads an app's words in the language of Leafen's a tag names, false where it has none.
func (service *Service) localeIn(ctx context.Context, app *installed, tag string) (locale, bool, error) {
	name := appwords.LanguageOf(tag)
	if name == "" {
		return locale{}, false, nil
	}
	file, found, err := service.file(ctx, app.manifest.Slug, localesFolder+name+".json")
	if err != nil || !found {
		return locale{}, false, err
	}
	words := map[string]any{}
	if json.Unmarshal(file, &words) != nil {
		return locale{}, false, nil
	}
	return locale{name, words}, true, nil
}

// word is the word at a name, in the plural form its count takes; false for none.
func (from locale) word(name string, values map[string]any) (string, bool) {
	names := []string{name}
	if count, counts := values["count"].(float64); counts {
		names = []string{name + "_" + pluralForm(from.language, count), name + "_other", name}
	}
	for _, each := range names {
		node := any(from.words)
		for _, part := range strings.Split(each, ".") {
			table, _ := node.(map[string]any)
			node = table[part]
		}
		if word, is := node.(string); is {
			return word, true
		}
	}
	return "", false
}

// pluralForm is the form a language takes for a number, as Intl.PluralRules names it.
func pluralForm(tag string, number float64) string {
	read, err := language.Parse(tag)
	if err != nil {
		read = language.English
	}
	whole, fraction, _ := strings.Cut(strings.TrimPrefix(numberText(number), "-"), ".")
	digits := make([]byte, 0, len(whole)+len(fraction))
	for _, digit := range whole + fraction {
		if digit < '0' || digit > '9' {
			return "other"
		}
		digits = append(digits, byte(digit-'0'))
	}
	switch plural.Cardinal.MatchDigits(read, digits, len(whole), len(fraction)) {
	case plural.Zero:
		return "zero"
	case plural.One:
		return "one"
	case plural.Two:
		return "two"
	case plural.Few:
		return "few"
	case plural.Many:
		return "many"
	}
	return "other"
}

func numberText(number float64) string { return strconv.FormatFloat(number, 'f', -1, 64) }

var valuePlace = regexp.MustCompile(`\{\{\s*([\w.]+)\s*\}\}`)

// filled is a word with its {{name}} places filled, once: what a value holds
// is never read as a place. A text people wrote (keptText) and what is filled
// in right beside it stand a space apart, so that nothing someone else gives
// becomes the end of an address in it; a value that is empty stands nowhere.
func filled(word string, values map[string]any) string {
	out, end, beside, wasKept := strings.Builder{}, 0, false, false
	for _, place := range valuePlace.FindAllStringSubmatchIndex(word, -1) {
		text, kept := word[place[0]:place[1]], false
		switch value := values[word[place[2]:place[3]]].(type) {
		case string:
			text = value
		case float64:
			text = numberText(value)
		case keptText:
			text, kept = string(value), true
		}
		if place[0] > end {
			beside = false
		}
		out.WriteString(word[end:place[0]])
		end = place[1]
		if text == "" {
			continue
		}
		if beside && (kept || wasKept) {
			out.WriteByte(' ')
		}
		out.WriteString(text)
		beside, wasKept = true, kept
	}
	return out.String() + word[end:]
}

// said are the parts of the words an app says by their name — a mail's
// subject and text — in a language, and the language they are in, with the
// dates in them as reader has theirs. fixed are the parts no value may fill: a
// language whose word has a place there reads English, which the package was
// checked for.
func (service *Service) said(ctx context.Context, app *installed, tag string, reader dateReader, asked saidAsked, fixed string, parts ...string) (map[string]string, string, error) {
	own, held, err := service.localeIn(ctx, app, tag)
	if err != nil {
		return nil, "", err
	}
	english, _, err := service.localeIn(ctx, app, "en")
	if err != nil {
		return nil, "", err
	}
	in, words := "en", map[string]string{}
	for _, part := range parts {
		name := asked.Say + "." + part
		word, found, spoken := "", false, "en"
		if held {
			if word, found = own.word(name, asked.Values); found && part == fixed && valuePlace.MatchString(word) {
				found = false
			}
			if found {
				in, spoken = own.language, own.language
			}
		}
		if !found {
			word, found = english.word(name, asked.Values)
		}
		if !found {
			file := localesFolder + "en.json"
			raw, _, err := service.file(ctx, app.manifest.Slug, file)
			if err != nil {
				return nil, "", err
			}
			return nil, "", saysNo(reasonRequest, "the app has no words %s: %s", name, appwords.Why(file, raw, asked.Say, parts...))
		}
		if part == fixed {
			words[part] = word
			continue
		}
		// A date is in the language of the words it stands in.
		words[part] = filled(word, dated(asked.Values, reader, spoken, part == "subject" || part == "title"))
	}
	return words, in, nil
}

// saidShort is words filled in for a line that has room for so many letters: on
// one line, whatever a value held, and cut where the values made it longer.
func saidShort(text string, most int) string {
	letters := []rune(oneLine(text))
	if len(letters) <= most {
		return string(letters)
	}
	return strings.TrimSpace(string(letters[:most-1])) + "…"
}
