package messenger

import (
	"encoding/json"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// What a rule looks for in messages: things of a known shape, whose digits
// add up as theirs do, words, and patterns of the workspace's own.
type dlpConditions struct {
	// Kinds are known shapes (dlpKinds), Words whole words, Patterns regular
	// expressions.
	Kinds    []string `json:"kinds,omitempty"`
	Words    []string `json:"words,omitempty"`
	Patterns []string `json:"patterns,omitempty"`
	// Direct says direct messages are looked through too.
	Direct bool `json:"direct,omitempty"`
}

// dlpKind is something of a known shape: how it is written, and whether one
// so written is one.
type dlpKind struct {
	shape *regexp.Regexp
	holds func(digits string) bool
}

var dlpKinds = map[string]dlpKind{
	"card":       {regexp.MustCompile(`\b\d(?:[ -]?\d){12,18}\b`), luhn},
	"korean_id":  {regexp.MustCompile(`\b\d{2}(?:0[1-9]|1[0-2])(?:0[1-9]|[12]\d|3[01])[ -]?[1-8]\d{6}\b`), koreanID},
	"us_ssn":     {regexp.MustCompile(`\b\d{3}-\d{2}-\d{4}\b`), usSSN},
	"iban":       {regexp.MustCompile(`\b[A-Z]{2}\d{2}(?: ?[A-Z0-9]{4}){2,7}(?: ?[A-Z0-9]{1,4})?\b`), iban},
	"email":      {regexp.MustCompile(`\b[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}\b`), nil},
	"aws_key":    {regexp.MustCompile(`\b(?:AKIA|ASIA)[A-Z0-9]{16}\b`), nil},
	"secret_key": {regexp.MustCompile(`-----BEGIN (?:[A-Z]+ )*PRIVATE KEY-----|\b(?:ghp|gho|ghs|github_pat|xox[abps]|sk)[-_][A-Za-z0-9_-]{16,}`), nil},
}

func digitsOf(text string) string {
	return strings.Map(func(letter rune) rune {
		if letter >= '0' && letter <= '9' {
			return letter
		}
		return -1
	}, text)
}

// luhn is the sum a card's number makes.
func luhn(digits string) bool {
	digits = digitsOf(digits)
	if len(digits) < 13 || strings.Trim(digits, digits[:1]) == "" {
		return false
	}
	sum := 0
	for at := range len(digits) {
		digit := int(digits[len(digits)-1-at] - '0')
		if at%2 == 1 {
			if digit *= 2; digit > 9 {
				digit -= 9
			}
		}
		sum += digit
	}
	return sum%10 == 0
}

// koreanID says whether a resident number could be one: those given since
// October 2020 carry no check digit, so a number isn't refused for it where
// the rest may be so new.
func koreanID(digits string) bool {
	digits = digitsOf(digits)
	if len(digits) != 13 {
		return false
	}
	sum := 0
	for at, weight := range []int{2, 3, 4, 5, 6, 7, 8, 9, 2, 3, 4, 5} {
		sum += int(digits[at]-'0') * weight
	}
	if (11-sum%11)%10 == int(digits[12]-'0') {
		return true
	}
	// Born in 2020 or after (3, 4, 7, 8 with a year from 20 on).
	return strings.ContainsRune("3478", rune(digits[6])) && digits[:2] >= "20"
}

func usSSN(digits string) bool {
	digits = digitsOf(digits)
	return len(digits) == 9 && digits[:3] != "000" && digits[:3] != "666" && digits[0] != '9' && digits[3:5] != "00" && digits[5:] != "0000"
}

func iban(text string) bool {
	text = strings.ReplaceAll(text, " ", "")
	if len(text) < 15 || len(text) > 34 {
		return false
	}
	left := 0
	for _, letter := range text[4:] + text[:4] {
		value := int(letter - '0')
		if unicode.IsLetter(letter) {
			value = int(letter-'A') + 10
			left = (left*100 + value) % 97
			continue
		}
		left = (left*10 + value) % 97
	}
	return left == 1
}

// dlpFinder is a rule ready to look.
type dlpFinder struct {
	conditions dlpConditions
	patterns   []*regexp.Regexp
}

// mostPatterns and mostDLPWords are the most a rule takes.
const (
	mostPatterns = 20
	mostDLPWords = 200
)

// newDLPFinder reads a rule's conditions; false for ones that can't be.
func newDLPFinder(kept string) (*dlpFinder, bool) {
	finder := &dlpFinder{}
	if json.Unmarshal([]byte(kept), &finder.conditions) != nil {
		return nil, false
	}
	conditions := &finder.conditions
	for _, kind := range conditions.Kinds {
		if _, ok := dlpKinds[kind]; !ok {
			return nil, false
		}
	}
	if len(conditions.Patterns) > mostPatterns || len(conditions.Words) > mostDLPWords || len(conditions.Kinds)+len(conditions.Patterns)+len(conditions.Words) == 0 {
		return nil, false
	}
	for _, pattern := range conditions.Patterns {
		// Go's patterns take time by the length of the text alone, so none
		// can hold the server up.
		shape, err := regexp.Compile(pattern)
		if err != nil || len(pattern) > 500 || shape.MatchString("") {
			return nil, false
		}
		finder.patterns = append(finder.patterns, shape)
	}
	return finder, true
}

// find is what a text holds of what the rule looks for, "" for nothing.
func (finder *dlpFinder) find(text string) string {
	for _, name := range finder.conditions.Kinds {
		kind := dlpKinds[name]
		for _, found := range kind.shape.FindAllString(text, -1) {
			if kind.holds == nil || kind.holds(found) {
				return found
			}
		}
	}
	lower := strings.ToLower(text)
	for _, word := range finder.conditions.Words {
		if word = strings.ToLower(strings.TrimSpace(word)); word != "" && hasWord(lower, word) {
			return word
		}
	}
	for _, pattern := range finder.patterns {
		if found := pattern.FindString(text); found != "" {
			return found
		}
	}
	return ""
}

// hasWord finds a word that isn't inside a longer one; one with letters
// whose words take endings (Korean, Japanese, Chinese) is found wherever it
// begins a word.
func hasWord(text, word string) bool {
	last, _ := utf8.DecodeLastRuneInString(word)
	for from := 0; ; {
		at := strings.Index(text[from:], word)
		if at < 0 {
			return false
		}
		at += from
		before, _ := utf8.DecodeLastRuneInString(text[:at])
		after, _ := utf8.DecodeRuneInString(text[at+len(word):])
		begins := at == 0 || !unicode.IsLetter(before) && !unicode.IsDigit(before)
		ends := after == utf8.RuneError || !unicode.IsLetter(after) && !unicode.IsDigit(after) || last > 0x2E80
		if begins && ends {
			return true
		}
		from = at + len(word)
	}
}

// covered is what was found with all but its last four letters covered, for
// a list whoever looks the alerts over reads.
func covered(found string) string {
	letters := []rune(found)
	if len(letters) > 60 {
		letters = letters[:60]
	}
	left := min(4, len(letters)/3)
	return strings.Repeat("•", len(letters)-left) + string(letters[len(letters)-left:])
}
