package messenger

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"leafen.org/leafen/internal/messenger/canvasdoc"
)

// sectionsSaying are a canvas's blocks, one paragraph each.
func sectionsSaying(t *testing.T, texts []string) []canvasdoc.Node {
	t.Helper()
	nodes, err := canvasdoc.FromMarkdown(strings.Join(texts, "\n\n"), placesOf("http://leafen.test"))
	if err != nil || len(nodes) != len(texts) {
		t.Fatalf("%d paragraphs from %d: %v", len(nodes), len(texts), err)
	}
	nodes = canvasdoc.Fresh(nodes)
	for _, node := range nodes {
		node.Attrs["id"] = canvasdoc.NewID()
	}
	return nodes
}

// TestSectionChanges: the edits make the written canvas of the old one and
// touch no more of it than they must, whatever repeats in it.
func TestSectionChanges(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	texts := func() []string {
		list := []string{}
		for range 1 + random.IntN(9) {
			list = append(list, "section "+string(rune('a'+random.IntN(5))))
		}
		return list
	}
	for range 400 {
		old, now := texts(), texts()
		changes, changed := sectionChanges(sectionsSaying(t, old), sectionsSaying(t, now))
		// The longest common run, the plain way.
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
		if want := max(len(old), len(now)) - run[0][0]; changed != want || len(changes) != len(old)+len(now)-2*run[0][0] {
			t.Fatalf("%v to %v: %d changed by %d edits, want %d", old, now, changed, len(changes), want)
		}
	}
	// The edits put on the old one, by hand.
	was := sectionsSaying(t, []string{"one", "two", "three", "two", "four"})
	changes, _ := sectionChanges(was, sectionsSaying(t, []string{"zero", "one", "three", "new", "two", "five"}))
	type section struct{ id, text string }
	canvas := []section{}
	text := func(node canvasdoc.Node) string { return strings.TrimSpace(canvasdoc.Markdown([]canvasdoc.Node{node})) }
	for _, node := range was {
		canvas = append(canvas, section{node.Attr("id"), text(node)})
	}
	for _, change := range changes {
		at := slices.IndexFunc(canvas, func(one section) bool { return one.id == change.Section })
		switch change.Operation {
		case "delete":
			canvas = slices.Delete(canvas, at, at+1)
		case "insert_at_start", "insert_after":
			canvas = slices.Insert(canvas, at+1, section{change.Blocks[0].Attr("id"), text(change.Blocks[0])})
		default:
			t.Fatalf("an edit of %q", change.Operation)
		}
	}
	said := []string{}
	for _, one := range canvas {
		said = append(said, one.text)
	}
	if got := strings.Join(said, "|"); got != "zero|one|three|new|two|five" {
		t.Fatalf("the edits make %s", got)
	}
}

// TestSectionChangesOfLongCanvas: one section changed is the work of one,
// however long the canvas is — a whole comparison of these took minutes.
func TestSectionChangesOfLongCanvas(t *testing.T) {
	texts := func(count, changed int) []string {
		list := []string{}
		for at := range count {
			list = append(list, fmt.Sprintf("section %d", at))
		}
		if changed >= 0 {
			list[changed] = "another"
		}
		return list
	}
	was, written := sectionsSaying(t, texts(5000, -1)), sectionsSaying(t, texts(1000, 500))
	began := time.Now()
	if changes, changed := sectionChanges(was, written); changed != 4001 || len(changes) != 4002 {
		t.Fatalf("%d changed by %d edits", changed, len(changes))
	}
	if took := time.Since(began); took > 5*time.Second {
		t.Fatalf("took %v", took)
	}
}
