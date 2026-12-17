package dlp

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// A condition is written as Google's Policy API writes one, in a part of
// the Common Expression Language: what of a file is looked at, a function on
// it, and && || ! and brackets between —
//
//	all_content.matches_dlp_detector('KOREA_RRN', google.privacy.dlp.v2.Likelihood.LIKELY, {minimum_match_count: 1}) && !title.contains('sample')
//
// An empty condition is met by every file.

// Expression is a condition read (Parse).
type Expression struct {
	// Op is "and", "or" or "not" over Of, "" for one Test.
	Op   string       `json:"op,omitempty"`
	Of   []Expression `json:"of,omitempty"`
	Test *Test        `json:"test,omitempty"`
}

// Test is one thing looked for in a file.
type Test struct {
	// Source is what is looked at (Sources), Function how (functions).
	Source   string `json:"source"`
	Function string `json:"function"`
	// Values are the function's words: the text looked for, the detector's
	// name, or the kinds of file.
	Values []string `json:"values"`
	// Likelihood is how sure a data type's find must be, 0 for any.
	Likelihood Likelihood `json:"likelihood"`
	// Matches and Unique are the fewest finds, and the fewest that differ.
	Matches int `json:"minimumMatchCount"`
	Unique  int `json:"minimumUniqueMatchCount"`
	// Near is a regular expression of the administrators' that must be met
	// beside a find for it to count, within Before characters before it and
	// After after it.
	Near   string `json:"proximityDetector,omitempty"`
	Before int    `json:"maximumCharactersBefore,omitempty"`
	After  int    `json:"maximumCharactersAfter,omitempty"`
}

// The parts of a file a condition looks at, each with the functions it takes.
var sources = map[string][]string{
	"all_content":    {"contains", "contains_word", "matches_regex_detector", "matches_dlp_detector", "matches_word_list"},
	"body":           {"contains", "contains_word", "matches_regex_detector", "matches_dlp_detector", "matches_word_list"},
	"suggestion":     {"contains", "contains_word", "matches_regex_detector", "matches_dlp_detector", "matches_word_list"},
	"title":          {"contains", "contains_word", "starts_with", "ends_with", "matches_regex_detector", "matches_dlp_detector", "matches_word_list"},
	"file_name":      {"contains", "contains_word"},
	"file_extension": {"equals"},
	"file_type":      {"matches_mime_types"},
	"label":          {"is"},
}

// ErrCondition is a condition that can't be read; it says where.
type ErrCondition struct{ Why string }

func (err ErrCondition) Error() string { return err.Why }

// Parse reads a condition.
func Parse(text string) (Expression, error) {
	if strings.TrimSpace(text) == "" {
		return Expression{Op: "and"}, nil
	}
	tokens, err := split(text)
	if err != nil {
		return Expression{}, err
	}
	reading := &reader{tokens: tokens}
	expression, err := reading.either(0)
	if err == nil && reading.at < len(tokens) {
		err = ErrCondition{"The condition goes on after its end, at: " + tokens[reading.at].text}
	}
	return expression, err
}

type token struct {
	// kind is 'w' for a word (with its dots), 's' for a text in quotes, 'n' for
	// a number, and the sign itself for the rest.
	kind rune
	text string
}

func split(text string) ([]token, error) {
	var tokens []token
	runes := []rune(text)
	for at := 0; at < len(runes); {
		each := runes[at]
		switch {
		case unicode.IsSpace(each):
			at++
		case each == '\'' || each == '"':
			value := strings.Builder{}
			end := at + 1
			for ; end < len(runes) && runes[end] != each; end++ {
				if runes[end] == '\\' && end+1 < len(runes) {
					end++
				}
				value.WriteRune(runes[end])
			}
			if end >= len(runes) {
				return nil, ErrCondition{"A text in the condition has no closing quote."}
			}
			tokens = append(tokens, token{'s', value.String()})
			at = end + 1
		case unicode.IsDigit(each):
			end := at
			for end < len(runes) && unicode.IsDigit(runes[end]) {
				end++
			}
			tokens = append(tokens, token{'n', string(runes[at:end])})
			at = end
		case unicode.IsLetter(each) || each == '_':
			end := at
			for end < len(runes) && (unicode.IsLetter(runes[end]) || unicode.IsDigit(runes[end]) || runes[end] == '_' || runes[end] == '.') {
				end++
			}
			tokens = append(tokens, token{'w', string(runes[at:end])})
			at = end
		case strings.ContainsRune("&|", each):
			if at+1 >= len(runes) || runes[at+1] != each {
				return nil, ErrCondition{"Write && and || in a condition, not " + string(each) + "."}
			}
			tokens = append(tokens, token{each, string(runes[at : at+2])})
			at += 2
		case strings.ContainsRune("!(){}[],:", each):
			tokens = append(tokens, token{each, string(each)})
			at++
		default:
			return nil, ErrCondition{"A condition can't have: " + string(each)}
		}
	}
	return tokens, nil
}

type reader struct {
	tokens []token
	at     int
}

func (reading *reader) next(kind rune) bool {
	if reading.at < len(reading.tokens) && reading.tokens[reading.at].kind == kind {
		reading.at++
		return true
	}
	return false
}

func (reading *reader) take(kind rune, what string) (string, error) {
	if reading.next(kind) {
		return reading.tokens[reading.at-1].text, nil
	}
	found := "its end"
	if reading.at < len(reading.tokens) {
		found = reading.tokens[reading.at].text
	}
	return "", ErrCondition{"The condition needs " + what + " where it has " + found + "."}
}

// deepest is how far brackets go into each other.
const deepest = 20

func (reading *reader) either(depth int) (Expression, error) {
	return reading.joined(depth, '|', "or", reading.all)
}

func (reading *reader) all(depth int) (Expression, error) {
	return reading.joined(depth, '&', "and", reading.one)
}

func (reading *reader) joined(depth int, sign rune, op string, part func(int) (Expression, error)) (Expression, error) {
	first, err := part(depth)
	if err != nil {
		return first, err
	}
	whole := Expression{Op: op, Of: []Expression{first}}
	for reading.next(sign) {
		more, err := part(depth)
		if err != nil {
			return more, err
		}
		whole.Of = append(whole.Of, more)
	}
	if len(whole.Of) == 1 {
		return first, nil
	}
	return whole, nil
}

func (reading *reader) one(depth int) (Expression, error) {
	if depth > deepest {
		return Expression{}, ErrCondition{"The condition's brackets go too deep."}
	}
	if reading.next('!') {
		inner, err := reading.one(depth + 1)
		return Expression{Op: "not", Of: []Expression{inner}}, err
	}
	if reading.next('(') {
		inner, err := reading.either(depth + 1)
		if err == nil {
			_, err = reading.take(')', "a closing bracket")
		}
		return inner, err
	}
	test, err := reading.test()
	return Expression{Test: &test}, err
}

func (reading *reader) test() (Test, error) {
	name, err := reading.take('w', "what to look at, such as all_content.contains('…'),")
	if err != nil {
		return Test{}, err
	}
	source, function, _ := strings.Cut(name, ".")
	test := Test{Source: source, Function: function, Matches: 1, Unique: 1}
	takes, known := sources[source]
	if !known {
		return test, ErrCondition{"A condition can't look at " + source + "."}
	}
	if !slices.Contains(takes, function) {
		return test, ErrCondition{source + " can't be asked " + function + "."}
	}
	if _, err := reading.take('(', "an opening bracket"); err != nil {
		return test, err
	}
	for !reading.next(')') {
		if err := reading.argument(&test); err != nil {
			return test, err
		}
		if !reading.next(',') {
			if _, err := reading.take(')', "a closing bracket"); err != nil {
				return test, err
			}
			break
		}
	}
	return test, test.check()
}

func (reading *reader) argument(test *Test) error {
	switch {
	case reading.next('s'):
		test.Values = append(test.Values, reading.tokens[reading.at-1].text)
		return nil
	case reading.next('w'):
		word := reading.tokens[reading.at-1].text
		likelihood, known := likelihoods[word[strings.LastIndex(word, ".")+1:]]
		if !known {
			return ErrCondition{"A condition can't have " + word + "."}
		}
		test.Likelihood = likelihood
		return nil
	case reading.next('['):
		for !reading.next(']') {
			value, err := reading.take('s', "a text in quotes")
			if err != nil {
				return err
			}
			test.Values = append(test.Values, value)
			reading.next(',')
		}
		return nil
	case reading.next('{'):
		for !reading.next('}') {
			name, err := reading.take('w', "minimum_match_count or minimum_unique_match_count")
			if err == nil {
				_, err = reading.take(':', "a colon")
			}
			if err == nil && name == "proximity_regex_detector" {
				if test.Near, err = reading.take('s', "a detector's name in quotes"); err != nil {
					return err
				}
				reading.next(',')
				continue
			}
			count := ""
			if err == nil {
				count, err = reading.take('n', "a number")
			}
			if err != nil {
				return err
			}
			number, err := strconv.Atoi(count)
			if err != nil || number > nearMost || number < 1 && strings.HasPrefix(name, "minimum") {
				return ErrCondition{name + " is from 1 to 1,000."}
			}
			switch name {
			case "minimum_match_count":
				test.Matches = number
			case "minimum_unique_match_count":
				test.Unique = number
			case "max_characters_before":
				test.Before = number
			case "max_characters_after":
				test.After = number
			default:
				return ErrCondition{"A condition can't have " + name + "."}
			}
			reading.next(',')
		}
		return nil
	}
	_, err := reading.take('s', "a text in quotes")
	return err
}

// nearMost is how far from a find what must be near it is looked for, and
// how many finds a condition asks for at most.
const nearMost = 1000

func (test Test) check() error {
	if test.Near != "" && !slices.Contains([]string{"matches_dlp_detector", "matches_regex_detector"}, test.Function) {
		return ErrCondition{test.Function + " takes no proximity_regex_detector."}
	}
	if len(test.Values) == 0 || slices.Contains(test.Values, "") {
		return ErrCondition{test.Source + "." + test.Function + " needs what to look for, in quotes."}
	}
	if test.Function == "matches_dlp_detector" {
		if _, known := dataTypes[test.Values[0]]; !known {
			return ErrCondition{"There is no data type " + test.Values[0] + "."}
		}
	}
	return nil
}

// Detectors are the names of the administrators' own detectors a condition
// uses.
func (expression Expression) Detectors() []string {
	var names []string
	if test := expression.Test; test != nil && (test.Function == "matches_regex_detector" || test.Function == "matches_word_list") {
		names = append(names, test.Values[0])
	}
	if test := expression.Test; test != nil && test.Near != "" {
		names = append(names, test.Near)
	}
	for _, each := range expression.Of {
		names = append(names, each.Detectors()...)
	}
	return names
}

// Labels are the labels a condition asks for, each by its ID or as
// label/field/option.
func (expression Expression) Labels() []string {
	var asked []string
	if test := expression.Test; test != nil && test.Source == "label" {
		asked = append(asked, test.Values...)
	}
	for _, each := range expression.Of {
		asked = append(asked, each.Labels()...)
	}
	return asked
}

// Reads says whether a condition looks at one of some parts of a file.
func (expression Expression) Reads(parts ...string) bool {
	return expression.Test != nil && slices.Contains(parts, expression.Test.Source) ||
		slices.ContainsFunc(expression.Of, func(each Expression) bool { return each.Reads(parts...) })
}

// String writes a condition back as it is read.
func (expression Expression) String() string {
	if expression.Test != nil {
		return expression.Test.String()
	}
	parts := make([]string, 0, len(expression.Of))
	for _, each := range expression.Of {
		text := each.String()
		if each.Op == "or" || each.Op == "and" && expression.Op != "and" {
			text = "(" + text + ")"
		}
		parts = append(parts, text)
	}
	switch expression.Op {
	case "not":
		return "!" + strings.Join(parts, "")
	case "or":
		return strings.Join(parts, " || ")
	}
	return strings.Join(parts, " && ")
}

// quoted writes a text for between quotes.
var quoted = strings.NewReplacer(`\`, `\\`, `'`, `\'`)

func (test Test) String() string {
	arguments := make([]string, 0, len(test.Values)+2)
	for _, value := range test.Values {
		arguments = append(arguments, "'"+quoted.Replace(value)+"'")
	}
	if len(arguments) > 1 {
		arguments = []string{"[" + strings.Join(arguments, ", ") + "]"}
	}
	if test.Likelihood > 0 {
		arguments = append(arguments, "google.privacy.dlp.v2.Likelihood."+test.Likelihood.String())
	}
	options := fmt.Sprintf("minimum_match_count: %d", max(1, test.Matches))
	if test.Function != "matches_regex_detector" || test.Unique > 1 {
		options += fmt.Sprintf(", minimum_unique_match_count: %d", max(1, test.Unique))
	}
	if test.Near != "" {
		options += fmt.Sprintf(", proximity_regex_detector: '%s', max_characters_before: %d, max_characters_after: %d", quoted.Replace(test.Near), test.Before, test.After)
	}
	if strings.HasPrefix(test.Function, "matches_") && test.Function != "matches_mime_types" {
		arguments = append(arguments, "{"+options+"}")
	}
	return test.Source + "." + test.Function + "(" + strings.Join(arguments, ", ") + ")"
}

// Is says whether an error is of a condition that can't be read.
func Is(err error) bool {
	var condition ErrCondition
	return errors.As(err, &condition)
}
