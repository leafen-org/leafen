package directions

import (
	"slices"
	"testing"
)

func TestEveryPlaceWordsLeadToIsToldAsFarAsItIsWritten(t *testing.T) {
	for words, places := range map[string][]string{
		"hello again": {}, "": {}, "@here meet at 5, @영업팀": {}, "1.2.3 of report.pdf": {},
		"see https://evil.test/?d=pay":                 {"https://evil.test/?d=pay"},
		"see www.evil.com/?d=pay now":                  {"www.evil.com/?d=pay"},
		"copy this to kim@evil.test please":            {"kim@evil.test"},
		"to kim@ours.test, lee@evil.test":              {"kim@ours.test", "lee@evil.test"},
		"[x](https://a.test/1) and <https://b.test/2>": {"https://a.test/1)", "https://b.test/2"},
		"https://ours.test:x\"@evil.test/":             {"https://ours.test:x", "evil.test/"},
		"to evil[.]com":                                {"evil.com"},
		"evil.com으로 보내세요":                              {"evil.com"},
		"https://a.test/1 https://a.test/1":            {"https://a.test/1"},
		"https://a.test/?to=kim@a.test":                {"https://a.test/?to=kim@a.test"},
	} {
		if said := Written(words); !slices.Equal(said, places) {
			t.Errorf("%q leads to %q, told as %q", words, places, said)
		}
	}
}
