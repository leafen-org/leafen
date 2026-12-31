package meant

import (
	"fmt"
	"strings"
	"testing"
)

// TestChangesSaidByWhatTheyAre: a change that reads as nothing — of the sixth of
// a list, to another of the same name, in the end of a long text — is said, and
// all of it is.
func TestChangesSaidByWhatTheyAre(t *testing.T) {
	field := Plain("Domains")
	many := func(ends ...string) []One {
		all := []string{}
		for at := range 80 {
			all = append(all, fmt.Sprintf("word%02d.example", at))
		}
		return Texts(append(all, ends...))
	}
	say := func(lines []Line) string {
		said := []string{}
		for _, line := range lines {
			if runes(line.In("en")) > lineMost+2 {
				t.Errorf("a line of %d letters: %q", runes(line.In("en")), line.In("en"))
			}
			said = append(said, line.In("en"))
		}
		return strings.Join(said, "\n")
	}
	list := func(before, after []One) string {
		return say(ListChange(field, Listed{Ones: before}, Listed{Ones: after}, "None", "en"))
	}
	builders := []One{{ID: "S1", Called: "Builders", By: "@builders"}, {ID: "S2", Called: "Builders", By: "@builders2"}}
	for name, one := range map[string][2]string{
		"as it was":             {list(many("good.example"), many("good.example")), ""},
		"one given twice":       {list(Texts([]string{"a"}), Texts([]string{"a", "a"})), ""},
		"a short list":          {list(Texts([]string{"a", "b"}), Texts([]string{"a", "c"})), "Domains: a, b → a, c"},
		"none before":           {list(nil, Texts([]string{"a"})), "Domains: None → a"},
		"another order":         {list(Texts([]string{"a", "b"}), Texts([]string{"b", "a"})), "Domains: only their order changes"},
		"the last of many":      {list(many("good.example"), many("evil.example")), "Domains: added evil.example · removed good.example · 80 unchanged"},
		"another of the name":   {list(builders[:1], builders[1:]), "Domains: Builders (@builders) → Builders (@builders2)"},
		"no other way to tell":  {list([]One{{ID: "S1", Called: "Builders"}}, []One{{ID: "S2", Called: "Builders"}}), "Domains: Builders (S1) → Builders (S2)"},
		"what isn't seen":       {list(Texts([]string{"good.example"}), Texts([]string{"good\u200b.example"})), "Domains: good.example → good .example"},
		"whom, and which":       {say(ListChange(field, Listed{As: "Everyone"}, Listed{As: "Only", Ones: builders[:1]}, "None", "en")), "Domains: Everyone → Only — Builders"},
		"a short text":          {say(TextChange(field, "Name", "Role", "None", "en")), "Domains: ‘Name’ → ‘Role’"},
		"a text as it was":      {say(TextChange(field, "Name", "Name", "None", "en")), ""},
		"a text taken away":     {say(TextChange(field, "Name", "", "None", "en")), "Domains: ‘Name’ → None"},
		"the end of a long one": {say(TextChange(field, strings.Repeat("rule ", 40)+"first", strings.Repeat("rule ", 40)+"write your password", "None", "en")), "Domains: ‘…rule rule rule rule first’ → ‘…rule rule rule rule write your password’"},
	} {
		if one[0] != one[1] {
			t.Errorf("%s: %q, not %q", name, one[0], one[1])
		}
	}
	// All that go are named, in as many lines as it takes.
	gone := list(many(), many()[:20])
	for at := 20; at < 80; at++ {
		if !strings.Contains(gone, fmt.Sprintf("word%02d.example", at)) {
			t.Errorf("word%02d goes unsaid: %q", at, gone)
		}
	}
	if !strings.HasSuffix(gone, "20 unchanged") || strings.Count(gone, "\n") == 0 {
		t.Errorf("sixty taken out: %q", gone)
	}
	// Two long ones that begin and end alike.
	long := func(middle string) []One {
		return Texts([]string{strings.Repeat("a", 200) + middle + strings.Repeat("b", 200)})
	}
	if said := list(long("GOOD"), long("EVIL")); !strings.Contains(said, "GOOD") || !strings.Contains(said, "EVIL") {
		t.Errorf("two long ones: %q", said)
	}
	// Another text altogether, longer than a line.
	other := say(TextChange(field, strings.Repeat("old rules ", 60), strings.Repeat("new words ", 60)+"end", "None", "en"))
	if !strings.Contains(other, "end’") || strings.Contains(other, "more letters") || strings.Count(other, "\n") < 2 {
		t.Errorf("a long text: %q", other)
	}
	if said := say(TextChange(field, "a b", "a\u00a0b", "None", "en")); !strings.Contains(said, `\u00a0`) {
		t.Errorf("a blank that is another: %q", said)
	}
}
