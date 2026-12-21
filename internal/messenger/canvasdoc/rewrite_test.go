package canvasdoc

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/reearth/ygo/crdt"
)

// sectionsSaying are a canvas's blocks, one paragraph each, with their IDs.
func sectionsSaying(texts []string) []Node {
	nodes := make([]Node, len(texts))
	for at, text := range texts {
		nodes[at] = Node{Type: Paragraph, Attrs: map[string]any{"id": NewID()}}
		if text != "" {
			nodes[at].Content = []Node{{Type: Text, Text: text}}
		}
	}
	return nodes
}

// shared is a canvas's shared document, its blocks changed and read.
type shared struct{ doc *crdt.Doc }

func sharedOf(t *testing.T, blocks []Node) shared {
	t.Helper()
	state, err := New(Canvas{Title: []Node{{Type: Text, Text: "Synthetic"}}, Blocks: blocks})
	if err != nil {
		t.Fatal(err)
	}
	doc := crdt.New()
	if err := crdt.ApplyUpdateV1(doc, state, nil); err != nil {
		t.Fatal(err)
	}
	return shared{doc}
}

func (canvas shared) change(change Change) (err error) {
	fragment := canvas.doc.GetXmlFragment(Fragment)
	canvas.doc.Transact(func(txn *crdt.Transaction) { err = Apply(fragment, txn, change) })
	return err
}

func (canvas shared) blocks(t *testing.T) []Node {
	t.Helper()
	read, err := Read(crdt.EncodeStateAsUpdateV1(canvas.doc, nil))
	if err != nil {
		t.Fatal(err)
	}
	return read.Blocks
}

// TestRewriting: a canvas written anew says what was written, and keeps as
// many of its sections as read the same, in the same order, whatever repeats
// in it — those kept where the whole table of them, made the plain way,
// keeps them.
func TestRewriting(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	for round := range 600 {
		most, kinds := 9, 5
		if round%20 == 0 {
			most, kinds = 200, 2+random.IntN(20)
		}
		texts := func(least int) []string {
			list := make([]string, least+random.IntN(most))
			for at := range list {
				if kind := random.IntN(kinds); kind > 0 {
					list[at] = "section " + strconv.Itoa(kind)
				}
			}
			return list
		}
		old, now := texts(1), texts(1)
		was := sectionsSaying(old)
		// The longest run the two have in common, and which of was are in it.
		run := make([][]int, len(old)+1)
		for at := range run {
			run[at] = make([]int, len(now)+1)
		}
		for i := len(old) - 1; i >= 0; i-- {
			for j := len(now) - 1; j >= 0; j-- {
				run[i][j] = max(run[i+1][j], run[i][j+1])
				if old[i] == now[j] {
					run[i][j] = run[i+1][j+1] + 1
				}
			}
		}
		change, changed := Rewriting(was, sectionsSaying(now))
		if want := max(len(old), len(now)) - run[0][0]; changed != want {
			t.Fatalf("%v to %v: %d changed, want %d", old, now, changed, want)
		}
		canvas := sharedOf(t, was)
		if err := canvas.change(change); err != nil {
			t.Fatalf("%v to %v: %v", old, now, err)
		}
		got := canvas.blocks(t)
		said, stayed := []string{}, 0
		for _, node := range got {
			said = append(said, strings.TrimSpace(Markdown([]Node{node})))
			if slices.ContainsFunc(was, func(one Node) bool { return one.Attr("id") == node.Attr("id") }) {
				stayed++
			}
		}
		if !slices.Equal(said, now) || stayed != run[0][0] {
			t.Fatalf("%v to %v: says %v, %d stayed, want %d", old, now, said, stayed, run[0][0])
		}
	}
}

// TestRewriteMeanwhile: what someone else put in a canvas while it was
// written anew stays, and a section gone meanwhile refuses the change whole.
func TestRewriteMeanwhile(t *testing.T) {
	was := sectionsSaying([]string{"a", "b", "c", "d"})
	change, _ := Rewriting(was, sectionsSaying([]string{"a", "x", "d"}))
	canvas := sharedOf(t, was)
	if err := canvas.change(Change{Operation: "insert_after", Section: was[1].Attr("id"), Blocks: sectionsSaying([]string{"theirs"})}); err != nil {
		t.Fatal(err)
	}
	if err := canvas.change(change); err != nil {
		t.Fatal(err)
	}
	if got := strings.Fields(Markdown(canvas.blocks(t))); !slices.Equal(got, []string{"a", "x", "theirs", "d"}) {
		t.Fatalf("with theirs: %v", got)
	}
	canvas = sharedOf(t, was)
	if err := canvas.change(Change{Operation: "delete", Section: was[2].Attr("id")}); err != nil {
		t.Fatal(err)
	}
	if err := canvas.change(change); !errors.Is(err, ErrNoSection) {
		t.Fatalf("a section gone meanwhile: %v", err)
	}
	if got := strings.Fields(Markdown(canvas.blocks(t))); !slices.Equal(got, []string{"a", "b", "d"}) {
		t.Fatalf("refused, it says %v", got)
	}
	// Written empty, it keeps a line to write on.
	change, _ = Rewriting(was, nil)
	canvas = sharedOf(t, was)
	if err := canvas.change(change); err != nil || len(canvas.blocks(t)) != 1 {
		t.Fatalf("written empty: %v, %d blocks", err, len(canvas.blocks(t)))
	}
}

// TestRewriteOfLongCanvas: a long canvas is written anew, made and read in
// time that goes with how long it is — each section found and changed from
// the canvas's beginning took hours for this one, and what the two were
// compared in, 600 MB.
func TestRewriteOfLongCanvas(t *testing.T) {
	was := sectionsSaying(make([]string, 300_000))
	texts := make([]string, 1000)
	for at := range texts {
		if at%2 == 0 {
			texts[at] = fmt.Sprintf("section %d", at)
		}
	}
	written := sectionsSaying(texts)
	began := time.Now()
	canvas := sharedOf(t, was)
	change, changed := Rewriting(was, written)
	if err := canvas.change(change); err != nil || changed != 300_000-500 {
		t.Fatalf("%d changed: %v", changed, err)
	}
	if took := time.Since(began); took > 30*time.Second {
		t.Fatalf("took %v", took)
	}
	if got := len(canvas.blocks(t)); got != 1000 {
		t.Fatalf("%d sections", got)
	}
}
