package messenger

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// boundedRule is a pattern whose length is counted apart from it: a
// repetition bounded inside a pattern of every alphabet's letters is
// compiled into megabytes held from the start whether the messenger is used
// or not, while "+" with the letters counted costs kilobytes and means the
// same.
type boundedRule struct {
	rule *regexp.Regexp
	most int
	// counted is the part the bound is for, the whole when nil.
	counted func(string) string
}

func (b boundedRule) MatchString(value string) bool {
	part := value
	if b.counted != nil {
		part = b.counted(value)
	}
	return utf8.RuneCountInString(part) <= b.most && b.rule.MatchString(value)
}

// beforeSkinTone is an emoji's name without the skin tone after it.
func beforeSkinTone(name string) string {
	base, _, _ := strings.Cut(name, "::skin-tone-")
	return base
}
