package messenger

import (
	"strings"
	"testing"

	"leafen.org/leafen/internal/messenger/store"
)

// A message says a keyword as words of their own, case aside, and the first
// automated message in the workspace's order answers; a long message with
// many keywords costs its own words, not keywords times its length.
func TestAutoIndex(t *testing.T) {
	many := []string{}
	for a := 'a'; a <= 'z'; a++ {
		for b := 'a'; b <= 'z'; b++ {
			many = append(many, string([]rune{a, b, 'q'}))
		}
	}
	index := newAutoIndex([]store.AutoReply{
		{ID: "many", Keywords: many, Replies: []string{"many"}},
		{ID: "wifi", Keywords: []string{"Wi-Fi password", "와이파이"}, Replies: []string{"wifi"}},
		{ID: "late", Keywords: []string{"password"}, Replies: []string{"late"}},
	})
	for text, want := range map[string]string{
		"what's the wi-fi PASSWORD?": "wifi",
		"와이파이 알려 주세요":                "wifi",
		"my password":                "late",
		"passwords":                  "",
		"zzq please":                 "many",
		"wi password fi":             "late",
	} {
		got, said := index.first(text)
		if (want == "") == said || said && got.ID != want {
			t.Errorf("%q: %v %v, not %q", text, got.ID, said, want)
		}
	}
	long := strings.Repeat("password 비밀번호 ", 4000)
	if got, _ := index.first(long); got.ID != "wifi" && got.ID != "late" {
		t.Fatalf("a long message: %v", got.ID)
	}
}
