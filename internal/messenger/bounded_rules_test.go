package messenger

import (
	"strings"
	"testing"
)

// The rules counted apart take and refuse what their bounded patterns did.
func TestBoundedRules(t *testing.T) {
	for _, one := range []struct {
		rule  boundedRule
		value string
		ok    bool
	}{
		{emojiRule, "thumbsup", true},
		{emojiRule, "thumbsup::skin-tone-3", true},
		{emojiRule, "엄지", true},
		{emojiRule, strings.Repeat("a", 100), true},
		{emojiRule, strings.Repeat("a", 100) + "::skin-tone-2", true},
		{emojiRule, strings.Repeat("a", 101), false},
		{emojiRule, "", false},
		{emojiRule, "Upper", false},
		{emojiRule, "a::skin-tone-7", false},
		{handleForm, "design-team", true},
		{handleForm, "디자인", true},
		{handleForm, strings.Repeat("가", 80), true},
		{handleForm, strings.Repeat("가", 81), false},
		{handleForm, "-leading", false},
		{handleForm, "", false},
		{ownEmoji, "Party_Parrot", true},
		{ownEmoji, strings.Repeat("é", 100), true},
		{ownEmoji, strings.Repeat("é", 101), false},
		{ownEmoji, "no spaces", false},
		{ownEmoji, "", false},
	} {
		if got := one.rule.MatchString(one.value); got != one.ok {
			t.Errorf("%q: %v, wanted %v", one.value, got, one.ok)
		}
	}
}
