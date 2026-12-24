// Package dlp decides whether a file meets a data protection rule's
// condition: what is written in it, what it is called and what kind it is,
// against texts, word lists, regular expressions and the data types that have
// a shape and check digits of their own. It reads no database and changes
// nothing; the drive (internal/drive/v3) says what is in a file and does what
// the rule asks.
package dlp

import (
	"mime"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Content is what a condition looks at of a file.
type Content struct {
	// Name is the file's, Body its text and Suggestions the changes suggested
	// in it that no one took yet.
	Name, MimeType, Body, Suggestions string
	// Labels are the IDs of the labels on it, and of each choice of theirs
	// as label/field/option.
	Labels []string
}

// Detector is an administrators' own detector: a regular expression, or a
// list of words.
type Detector struct {
	Expression *regexp.Regexp
	Words      []string
}

// NewExpression reads a regular expression as a detector takes one: in RE2's
// words, which take as long as the text is and no longer.
func NewExpression(text string) (*regexp.Regexp, error) {
	if strings.TrimSpace(text) == "" || len(text) > 10000 {
		return nil, ErrCondition{"A regular expression is up to 10,000 characters."}
	}
	expression, err := regexp.Compile(text)
	if err != nil {
		return nil, ErrCondition{"The regular expression can't be read: " + strings.TrimPrefix(err.Error(), "error parsing regexp: ")}
	}
	if expression.MatchString("") {
		return nil, ErrCondition{"The regular expression is met by nothing at all; write what must be there."}
	}
	return expression, nil
}

// Find is something a condition found in a file: the data type or detector's
// name, "" for a text looked for, how many there are, and the first of them
// with all but its ends covered.
type Find struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
	Shown string `json:"shown,omitempty"`
}

// findsMost is how many finds of one test are counted.
const findsMost = 1000

// Matches says whether a file meets a condition, with what was found of what
// it looks for. Detectors are the administrators' own, by name; one that is
// gone is met by nothing.
func (expression Expression) Matches(file Content, detectors map[string]Detector) (bool, []Find) {
	if expression.Test != nil {
		return expression.Test.matches(file, detectors)
	}
	var finds []Find
	switch expression.Op {
	case "not":
		met, _ := expression.Of[0].Matches(file, detectors)
		return !met, nil
	case "or":
		// Every side is asked, so that what was found is told whole.
		any := false
		for _, each := range expression.Of {
			met, more := each.Matches(file, detectors)
			if met {
				any, finds = true, append(finds, more...)
			}
		}
		return any, finds
	}
	for _, each := range expression.Of {
		met, more := each.Matches(file, detectors)
		if !met {
			return false, nil
		}
		finds = append(finds, more...)
	}
	return true, finds
}

func (test Test) matches(file Content, detectors map[string]Detector) (bool, []Find) {
	switch test.Source {
	case "file_type":
		return slices.ContainsFunc(test.Values, func(kind string) bool { return ofType(file, kind) }), nil
	case "file_extension":
		ending := strings.ToLower(strings.TrimPrefix(path.Ext(file.Name), "."))
		return ending != "" && slices.ContainsFunc(test.Values, func(each string) bool { return strings.ToLower(strings.TrimPrefix(each, ".")) == ending }), nil
	case "label":
		return slices.ContainsFunc(test.Values, func(label string) bool { return slices.Contains(file.Labels, label) }), nil
	}
	text := map[string]string{"title": file.Name, "file_name": file.Name, "body": file.Body, "suggestion": file.Suggestions,
		"all_content": file.Name + "\n" + file.Body + "\n" + file.Suggestions}[test.Source]
	wanted := test.Values[0]
	counts := test.counts(text, detectors)
	var found []string
	switch test.Function {
	case "contains":
		found = many(strings.Count(strings.ToLower(text), strings.ToLower(wanted)), wanted)
	case "contains_word":
		found = many(words(text, []string{wanted}), wanted)
	case "starts_with":
		return strings.HasPrefix(strings.ToLower(text), strings.ToLower(wanted)), nil
	case "ends_with":
		return strings.HasSuffix(strings.ToLower(text), strings.ToLower(wanted)), nil
	case "matches_regex_detector":
		if expression := detectors[wanted].Expression; expression != nil {
			for _, at := range expression.FindAllStringIndex(text, findsMost) {
				if counts(at[0], at[1]) {
					found = append(found, text[at[0]:at[1]])
				}
			}
		}
	case "matches_word_list":
		for _, word := range detectors[wanted].Words {
			found = append(found, many(words(text, []string{word}), word)...)
		}
	case "matches_dlp_detector":
		found = dataTypes[wanted].finds(text, test.Likelihood, findsMost, counts)
	}
	unique := map[string]bool{}
	for _, each := range found {
		unique[strings.ToLower(each)] = true
	}
	if len(found) < max(1, test.Matches) || len(unique) < max(1, test.Unique) {
		return false, nil
	}
	name := ""
	if strings.HasPrefix(test.Function, "matches_") {
		name = wanted
	}
	return true, []Find{{Name: name, Count: len(found), Shown: covered(found[0])}}
}

// counts says whether a find at a place of a text counts: what must be near
// it is.
func (test Test) counts(text string, detectors map[string]Detector) func(from, to int) bool {
	if test.Near == "" {
		return func(int, int) bool { return true }
	}
	near := detectors[test.Near].Expression
	return func(from, to int) bool {
		if near == nil {
			return false
		}
		start, end := from, to
		for range test.Before {
			_, size := utf8.DecodeLastRuneInString(text[:start])
			start -= size
		}
		for range test.After {
			_, size := utf8.DecodeRuneInString(text[end:])
			end += size
		}
		return near.MatchString(text[start:from]) || near.MatchString(text[to:end])
	}
}

func many(count int, text string) []string {
	found := make([]string, min(count, findsMost))
	for at := range found {
		found[at] = text
	}
	return found
}

// words counts the words of a list written whole in a text, whatever their
// case: with no letter or number of their own script going on before or
// after. Chinese, Japanese and Korean are written without spaces, or with
// endings on their words, so one of theirs counts wherever it is.
func words(text string, list []string) int {
	text, count := strings.ToLower(text), 0
	for _, word := range list {
		word = strings.ToLower(strings.TrimSpace(word))
		if word == "" {
			continue
		}
		for from := 0; ; {
			at := strings.Index(text[from:], word)
			if at < 0 {
				break
			}
			at += from
			before, _ := utf8.DecodeLastRuneInString(text[:at])
			after, _ := utf8.DecodeRuneInString(text[at+len(word):])
			first, _ := utf8.DecodeRuneInString(word)
			last, _ := utf8.DecodeLastRuneInString(word)
			if !goesOn(before, first) && !goesOn(last, after) {
				count++
			}
			from = at + len(word)
		}
	}
	return count
}

func goesOn(one, next rune) bool {
	letter := func(each rune) bool {
		return each != utf8.RuneError && (unicode.IsLetter(each) || unicode.IsDigit(each)) && !unicode.In(each, unicode.Han, unicode.Hangul, unicode.Hiragana, unicode.Katakana)
	}
	return letter(one) && letter(next)
}

// covered shows a find without giving it away: its first and last two
// characters, and dots for the rest.
func covered(text string) string {
	runes := []rune(strings.TrimSpace(text))
	if len(runes) < 6 {
		return strings.Repeat("•", len(runes))
	}
	return string(runes[:2]) + strings.Repeat("•", min(len(runes)-4, 12)) + string(runes[len(runes)-2:])
}

// families are the kinds of file a condition names at once, by the Policy API's
// words: each by the beginnings of its types.
var families = map[string][]string{
	"document":     {"application/msword", "application/vnd.openxmlformats-officedocument.wordprocessingml", "application/vnd.hancom", "application/x-hwp", "application/haansofthwp", "application/rtf", "application/vnd.oasis.opendocument.text"},
	"spreadsheet":  {"application/vnd.ms-excel", "application/vnd.openxmlformats-officedocument.spreadsheetml", "text/csv", "application/vnd.oasis.opendocument.spreadsheet"},
	"presentation": {"application/vnd.ms-powerpoint", "application/vnd.openxmlformats-officedocument.presentationml", "application/vnd.oasis.opendocument.presentation"},
	"pdf":          {"application/pdf"}, "image": {"image/"}, "video": {"video/"}, "audio": {"audio/"}, "text": {"text/"},
	"archive": {"application/zip", "application/x-7z", "application/x-rar", "application/vnd.rar", "application/x-tar", "application/gzip"},
}

func ofType(file Content, kind string) bool {
	of, _, _ := mime.ParseMediaType(file.MimeType)
	kind = strings.ToLower(kind)
	if starts, known := families[kind]; known {
		return slices.ContainsFunc(starts, func(start string) bool { return strings.HasPrefix(of, start) })
	}
	return of == kind || strings.HasSuffix(kind, "/*") && strings.HasPrefix(of, strings.TrimSuffix(kind, "*"))
}
