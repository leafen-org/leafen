package canvasdoc

import (
	"errors"
	"strings"
	"testing"

	"github.com/reearth/ygo/crdt"
)

const everything = `# Headers

## Status **now**

:large_green_circle: On Track with <@U0AAA> in <#C0BBB>, ` + "`<@U0AAA>`" + ` and ~~late~~ [a _link_](https://example.com/a)

- Plan
  - Inner
- Docs

3. third
4. fourth

- [ ] asparagus
- [x] coffee

> quoted words
>
> again

::: {.callout}
Mind this
:::

::: {.layout}
::: {.column}
left
:::
::: {.column}
right
:::
:::

` + "```go\nfmt.Println(\"**hi**\")\n```" + `

---

| Feature | Content |
| --- | --- |
| List | Steps:<br>1. one<br>2. two |
| Text | **bold** a \| b |

![](@U0AAA)

![](F0CCC)

![graph](F0DDD)

![](https://example.com/page)

On ![](slack_date:2026-12-13) we go
`

func mustRead(t *testing.T, source string) []Node {
	t.Helper()
	blocks, err := FromMarkdown(source, Places{})
	if err != nil {
		t.Fatal(err)
	}
	return blocks
}

// What goes in comes out: through the shared document and back to Markdown,
// and the same again read from that.
func TestRoundTrip(t *testing.T) {
	state, err := New(Canvas{Title: []Node{{Type: Text, Text: "Synthetic plan"}}, Blocks: mustRead(t, everything)})
	if err != nil {
		t.Fatal(err)
	}
	canvas, err := Read(state)
	if err != nil {
		t.Fatal(err)
	}
	if got := TitleText(canvas.Title); got != "Synthetic plan" {
		t.Fatalf("title %q", got)
	}
	once := Markdown(canvas.Blocks)
	if twice := Markdown(mustRead(t, once)); twice != once {
		t.Fatalf("read again, the Markdown changed:\n%s\n---\n%s", once, twice)
	}
	for _, want := range []string{"# Headers", "## Status **now**", ":large_green_circle: On Track with <@U0AAA> in <#C0BBB>", "`<@U0AAA>`", "~~late~~",
		"](https://example.com/a)", "- Plan\n  - Inner\n- Docs", "3. third\n4. fourth", "- [ ] asparagus\n- [x] coffee", "> quoted words\n>\n> again",
		"::: {.callout}\nMind this\n:::", "::: {.column}\nleft\n:::", "```go\nfmt.Println(\"**hi**\")\n```", "Steps:<br>1. one<br>2. two", `a \| b`,
		"![](@U0AAA)", "![](F0CCC)", "![graph](F0DDD)", "![](https://example.com/page)", "![](slack_date:2026-12-13)"} {
		if !strings.Contains(once, want) {
			t.Errorf("the Markdown lacks %q:\n%s", want, once)
		}
	}
	if words := Words(canvas.Blocks); !strings.Contains(words, "asparagus") || strings.Contains(words, "**now**") {
		t.Errorf("words %q", words)
	}
}

func TestRefusesWhatACanvasCannotHold(t *testing.T) {
	for source, want := range map[string]string{
		"words\n\n> - a list":                        "line 3: Unsupported block type (List) within block quote",
		"- item\n\n  ```\n  code\n  ```":             "Unsupported block type (CodeBlock) within list item",
		"::: {.callout}\nnever ended":                "line 1: a ::: block that doesn't end",
		"::: {.layout}\nno column\n:::":              "Unsupported block type (Paragraph) within layout",
		"|a|\n|--|\n" + strings.Repeat("|b|\n", 300): "at most 300 cells",
	} {
		_, err := FromMarkdown(source, Places{})
		bad := &BadContent{}
		if !errors.As(err, &bad) || !strings.Contains(bad.Detail, want) {
			t.Errorf("%q: %v, want %q", source, err, want)
		}
	}
	// A ::: inside code is words.
	if blocks := mustRead(t, "```\n::: {.callout}\n```"); len(blocks) != 1 || blocks[0].Type != Code {
		t.Errorf("a fence's ::: read as %+v", blocks)
	}
}

func TestEdits(t *testing.T) {
	state, err := New(Canvas{Blocks: mustRead(t, "# One\n\nwords\n\n- [ ] asparagus\n- [ ] coffee\n\n# Two")})
	if err != nil {
		t.Fatal(err)
	}
	doc := crdt.New()
	if err := crdt.ApplyUpdateV1(doc, state, nil); err != nil {
		t.Fatal(err)
	}
	fragment := doc.GetXmlFragment(Fragment)
	now := func() []Node {
		canvas, err := Read(crdt.EncodeStateAsUpdateV1(doc, nil))
		if err != nil {
			t.Fatal(err)
		}
		return canvas.Blocks
	}
	section := func(words string) string {
		found := Lookup(now(), Criteria{Contains: words})
		if len(found) != 1 {
			t.Fatalf("%q: %d sections", words, len(found))
		}
		return found[0].ID
	}
	change := func(operation, id, source string) error {
		blocks := mustRead(t, source)
		return doc.TransactE(func(txn *crdt.Transaction) error {
			return Apply(fragment, txn, Change{Operation: operation, Section: id, Blocks: blocks})
		})
	}
	must := func(operation, id, source string) {
		t.Helper()
		if err := change(operation, id, source); err != nil {
			t.Fatal(err)
		}
	}
	must("replace", section("asparagus"), "- [x] asparagus")
	must("insert_after", section("coffee"), "- [ ] tea")
	must("insert_before", section("Two"), "between")
	must("insert_after", section("tea"), "after the list")
	must("delete", section("words"), "")
	must("insert_at_start", "", "first")
	must("insert_at_end", "", "last")
	want := "first\n\n# One\n\n- [x] asparagus\n- [ ] coffee\n- [ ] tea\n\nafter the list\n\nbetween\n\n# Two\n\nlast\n"
	if got := Markdown(now()); got != want {
		t.Fatalf("after the edits:\n%s\nwant:\n%s", got, want)
	}
	if err := change("delete", "nothere", ""); !errors.Is(err, ErrNoSection) {
		t.Fatalf("an unknown section: %v", err)
	}
	if err := change("replace", section("coffee"), "plain words"); err == nil {
		t.Fatal("a list's item took a paragraph's place")
	}
	if found := Lookup(now(), Criteria{Types: []string{"any_header"}, Contains: "two"}); len(found) != 1 {
		t.Fatalf("headers with two: %d", len(found))
	}
	for _, words := range []string{"asparagus", "coffee", "tea"} {
		must("delete", section(words), "")
	}
	if got := Markdown(now()); strings.Contains(got, "- ") {
		t.Fatalf("an empty list stayed:\n%s", got)
	}
	must("replace", "", "")
	if blocks := now(); len(blocks) != 1 || blocks[0].Type != Paragraph {
		t.Fatalf("emptied: %+v", blocks)
	}
	line, err := Line("Project **Status** :white_check_mark:", Places{})
	if err != nil {
		t.Fatal(err)
	}
	doc.Transact(func(txn *crdt.Transaction) {
		_ = Apply(fragment, txn, Change{Operation: "rename", Blocks: line})
	})
	canvas, _ := Read(crdt.EncodeStateAsUpdateV1(doc, nil))
	if got := TitleText(canvas.Title); got != "Project Status :white_check_mark:" {
		t.Fatalf("renamed to %q", got)
	}
}
