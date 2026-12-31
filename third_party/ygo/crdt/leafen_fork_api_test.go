package crdt_test

// Tests of the functions Leafen's fork adds to crdt (LEAFEN_UPSTREAM.md),
// through their public API: what each promises its callers.

import (
	"bytes"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/reearth/ygo/crdt"
)

// collectUpdates keeps every update doc commits, in order.
func collectUpdates(doc *crdt.Doc) *[][]byte {
	updates := &[][]byte{}
	doc.OnUpdate(func(update []byte, _ any) {
		*updates = append(*updates, append([]byte(nil), update...))
	})
	return updates
}

func applyTo(t *testing.T, doc *crdt.Doc, update []byte) {
	t.Helper()
	if err := crdt.ApplyUpdateV1(doc, update, nil); err != nil {
		t.Fatal(err)
	}
}

// mentionDoc holds "see alice" in the root text "body", "alice" written as a
// formatted insert with the attribute mention=u1.
func mentionDoc() *crdt.Doc {
	doc := crdt.New(crdt.WithClientID(1))
	text := doc.GetText("body")
	doc.Transact(func(txn *crdt.Transaction) {
		text.Insert(txn, 0, "see ", nil)
		text.Insert(txn, 4, "alice", crdt.Attributes{"mention": "u1"})
	})
	return doc
}

func TestLeafenRewriteTextRunsV1_RewritesTextInPlace(t *testing.T) {
	for _, held := range []bool{true, false} {
		doc := mentionDoc()
		update := crdt.EncodeStateAsUpdateV1(doc, nil)
		// Told by the document holding the text, or by the update alone.
		var told *crdt.Doc
		if held {
			told = doc
		}
		runs := map[string]crdt.TextRun{}
		out, err := crdt.RewriteTextRunsV1(told, update, func(run crdt.TextRun) (string, bool) {
			runs[run.Text] = run
			if run.Attributes["mention"] == "u1" {
				return strings.Repeat("*", len(run.Text)), true
			}
			return "", false
		})
		if err != nil {
			t.Fatal(err)
		}
		mention, plain := runs["alice"], runs["see "]
		if mention.Root != "body" || !reflect.DeepEqual(mention.Attributes, map[string]any{"mention": "u1"}) {
			t.Fatalf("held=%v: the mention's run is %+v", held, mention)
		}
		if plain.Root != "body" || len(plain.Attributes) != 0 {
			t.Fatalf("held=%v: the plain run is %+v", held, plain)
		}
		reader := crdt.New()
		applyTo(t, reader, out)
		if got := reader.GetText("body").ToString(); got != "see *****" {
			t.Fatalf("held=%v: the rewritten update reads %q", held, got)
		}
		// The structs keep their IDs, clocks and lengths.
		if !reflect.DeepEqual(reader.StateVector(), doc.StateVector()) {
			t.Fatalf("held=%v: state vector %v, not %v", held, reader.StateVector(), doc.StateVector())
		}
	}
}

func TestLeafenRewriteTextRunsV1_KeepsLengthsAndAnUnchangedUpdate(t *testing.T) {
	doc := mentionDoc()
	update := crdt.EncodeStateAsUpdateV1(doc, nil)
	for name, rewrite := range map[string]func(crdt.TextRun) (string, bool){
		"another length": func(run crdt.TextRun) (string, bool) { return run.Text + "!", true },
		"no change":      func(run crdt.TextRun) (string, bool) { return run.Text, true },
		"declined":       func(crdt.TextRun) (string, bool) { return "xxxxx", false },
	} {
		out, err := crdt.RewriteTextRunsV1(doc, update, rewrite)
		if err != nil {
			t.Fatal(err)
		}
		if len(out) != len(update) || &out[0] != &update[0] {
			t.Fatalf("%s: the update itself didn't come back", name)
		}
	}
}

// A formatted insert behind text the document held already says neither its
// root in its update nor, once deleted, its characters in the document: the
// root is still told, by the item the document deleted.
func TestLeafenRewriteTextRunsV1_TellsTheRootOfAStringDeletedSince(t *testing.T) {
	doc := crdt.New(crdt.WithClientID(1))
	updates := collectUpdates(doc)
	text := doc.GetText("body")
	doc.Transact(func(txn *crdt.Transaction) { text.Insert(txn, 0, "see ", nil) })
	doc.Transact(func(txn *crdt.Transaction) { text.Insert(txn, 4, "alice", crdt.Attributes{"mention": "u1"}) })
	doc.Transact(func(txn *crdt.Transaction) { text.Delete(txn, 4, 5) })
	inserted := (*updates)[1]
	if !bytes.Contains(inserted, []byte("alice")) {
		t.Fatal("the insert's update doesn't carry its characters")
	}
	seen := []crdt.TextRun{}
	out, err := crdt.RewriteTextRunsV1(doc, inserted, func(run crdt.TextRun) (string, bool) {
		seen = append(seen, run)
		return strings.Repeat("*", len(run.Text)), true
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(seen) != 1 || seen[0].Root != "body" || !reflect.DeepEqual(seen[0].Attributes, map[string]any{"mention": "u1"}) {
		t.Fatalf("the deleted mention's run is %+v", seen)
	}
	if bytes.Contains(out, []byte("alice")) || !bytes.Contains(out, []byte("*****")) {
		t.Fatal("the deleted mention's characters weren't rewritten")
	}
}

// Text put right behind a mention of the same format, or into one, adds no
// format to its update: the document's tells what it is, also before it holds
// the text and once it has deleted it again, as long as the mention stands.
func TestLeafenTextRunsV1_TellsTheFormattingTextWasPutInto(t *testing.T) {
	for name, at := range map[string]int{"behind": 9, "inside": 6} {
		doc := mentionDoc()
		updates := collectUpdates(doc)
		before := crdt.New()
		applyTo(t, before, crdt.EncodeStateAsUpdateV1(doc, nil))
		text := doc.GetText("body")
		doc.Transact(func(txn *crdt.Transaction) { text.Insert(txn, at, "bob", crdt.Attributes{"mention": "u1"}) })
		put := (*updates)[0]
		if bytes.Contains(put, []byte("mention")) {
			t.Fatalf("%s: the update carries the format itself", name)
		}
		read := func(doc *crdt.Doc) crdt.TextRun {
			t.Helper()
			runs, err := crdt.TextRunsV1(doc, put)
			if err != nil || len(runs) != 1 {
				t.Fatalf("%s: %+v %v", name, runs, err)
			}
			return runs[0]
		}
		want := crdt.TextRun{Root: "body", Attributes: map[string]any{"mention": "u1"}, Text: "bob"}
		if run := read(doc); !reflect.DeepEqual(run, want) {
			t.Fatalf("%s, held: %+v", name, run)
		}
		if run := read(before); !reflect.DeepEqual(run, want) {
			t.Fatalf("%s, not held yet: %+v", name, run)
		}
		doc.Transact(func(txn *crdt.Transaction) { text.Delete(txn, at, 3) })
		want.Deleted = true
		if run := read(doc); !reflect.DeepEqual(run, want) {
			t.Fatalf("%s, deleted since: %+v", name, run)
		}
	}
}

// Each format an update puts in is told, one waiting for what comes before it
// as well, and one the update deletes again isn't.
func TestLeafenFormatsV1_TellsTheFormatsAnUpdatePutsIn(t *testing.T) {
	doc := crdt.New()
	text := doc.GetText("body")
	doc.Transact(func(txn *crdt.Transaction) { text.Insert(txn, 0, "a picture", nil) })
	updates := collectUpdates(doc)
	doc.Transact(func(txn *crdt.Transaction) { text.Format(txn, 2, 7, crdt.Attributes{"link": "https://one.example"}) })
	doc.Transact(func(txn *crdt.Transaction) { text.Insert(txn, 0, "plain ", nil) })
	formats := func(update []byte) (told []any) {
		t.Helper()
		if err := crdt.FormatsV1(update, func(key string, value any) {
			if key == "link" && value != nil {
				told = append(told, value)
			}
		}); err != nil {
			t.Fatal(err)
		}
		return told
	}
	if told := formats((*updates)[0]); !reflect.DeepEqual(told, []any{"https://one.example"}) {
		t.Fatalf("put in, without what comes before it: %v", told)
	}
	if told := formats((*updates)[1]); told != nil {
		t.Fatalf("plain words: %v", told)
	}
	doc.Transact(func(txn *crdt.Transaction) { text.Delete(txn, 0, text.Len()) })
	if told := formats(crdt.EncodeStateAsUpdateV1(doc, nil)); told != nil {
		t.Fatalf("deleted again: %v", told)
	}
}

// A string the document split since is told a part at a time, each as it
// stands, and only the parts rewritten change.
func TestLeafenRewriteTextRunsV1_ReadsAStringInThePartsItStandsIn(t *testing.T) {
	doc := crdt.New(crdt.WithClientID(1))
	updates := collectUpdates(doc)
	text := doc.GetText("body")
	doc.Transact(func(txn *crdt.Transaction) { text.Insert(txn, 0, "see alice 😀 now", nil) })
	doc.Transact(func(txn *crdt.Transaction) { text.Format(txn, 4, 5, crdt.Attributes{"mention": "u1"}) })
	doc.Transact(func(txn *crdt.Transaction) { text.Delete(txn, 12, 4) })
	seen := []crdt.TextRun{}
	out, err := crdt.RewriteTextRunsV1(doc, (*updates)[0], func(run crdt.TextRun) (string, bool) {
		seen = append(seen, run)
		return strings.Repeat("*", len(run.Text)), run.Attributes["mention"] != nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(seen) != 4 || seen[0].Text != "see " || seen[1].Text != "alice" || seen[2].Text != " 😀" || seen[3].Text != " now" ||
		seen[1].Attributes["mention"] != "u1" || seen[2].Deleted || !seen[3].Deleted {
		t.Fatalf("the string's parts are %+v", seen)
	}
	if !bytes.Contains(out, []byte("see ***** 😀 now")) {
		t.Fatalf("the rewritten update reads %q", out)
	}
}

func TestLeafenUpdateStandsAloneV1(t *testing.T) {
	doc := mentionDoc()
	updates := collectUpdates(doc)
	if !crdt.UpdateStandsAloneV1(crdt.EncodeStateAsUpdateV1(doc, nil)) {
		t.Fatal("a document's whole state doesn't stand alone")
	}
	// Another writer's first words, whose clock starts at nothing, in the text.
	other := crdt.New(crdt.WithClientID(2))
	applyTo(t, other, crdt.EncodeStateAsUpdateV1(doc, nil))
	theirs := collectUpdates(other)
	other.Transact(func(txn *crdt.Transaction) {
		txn.GetText("body").Insert(txn, 9, "bob", crdt.Attributes{"mention": "u1"})
	})
	doc.Transact(func(txn *crdt.Transaction) { txn.GetText("body").Insert(txn, 9, "carol", nil) })
	for name, update := range map[string][]byte{"another's first words": (*theirs)[0], "words further on": (*updates)[0], "no update": {}, "a cut one": crdt.EncodeStateAsUpdateV1(doc, nil)[:8]} {
		if crdt.UpdateStandsAloneV1(update) {
			t.Fatalf("%s stand alone", name)
		}
	}
	applyTo(t, doc, (*theirs)[0])
	if !crdt.UpdateStandsAloneV1(crdt.EncodeStateAsUpdateV1(doc, nil)) {
		t.Fatal("the whole state of two writers doesn't stand alone")
	}
}

func TestLeafenUpdateRootsV1_NamesTheRootsAnUpdateWrites(t *testing.T) {
	doc := crdt.New(crdt.WithClientID(1))
	updates := collectUpdates(doc)
	doc.Transact(func(txn *crdt.Transaction) {
		txn.GetText("b").Insert(txn, 0, "x", nil)
		txn.GetMap("a").Set(txn, "k", "v")
	})
	doc.Transact(func(txn *crdt.Transaction) { txn.GetText("b").Insert(txn, 1, "y", nil) })
	doc.Transact(func(txn *crdt.Transaction) { txn.GetText("c").Insert(txn, 0, "z", nil) })
	first, follows, later := (*updates)[0], (*updates)[1], (*updates)[2]

	roots := func(held *crdt.Doc, update []byte) []string {
		t.Helper()
		named, err := crdt.UpdateRootsV1(held, update)
		if err != nil {
			t.Fatal(err)
		}
		return named
	}
	if got := roots(nil, first); !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("the first update names %q", got)
	}
	// "y" follows "x": the update alone doesn't place it; a document
	// holding "x" does.
	if got := roots(nil, follows); len(got) != 0 {
		t.Fatalf("an item the update doesn't place is named %q", got)
	}
	holder := crdt.New()
	applyTo(t, holder, first)
	if got := roots(holder, follows); !slices.Equal(got, []string{"b"}) {
		t.Fatalf("with the text it follows held, the update names %q", got)
	}
	// An update a document can't integrate yet, its client's earlier items
	// missing, is still named by where its own structs place it.
	if got := roots(crdt.New(), later); !slices.Equal(got, []string{"c"}) {
		t.Fatalf("an update stored ahead of what it builds on names %q", got)
	}
}

func TestLeafenTransactionChangedKeys(t *testing.T) {
	doc := crdt.New()
	m, untouched := doc.GetMap("m"), doc.GetMap("other")
	doc.Transact(func(txn *crdt.Transaction) {
		m.Set(txn, "keep", 1)
		m.Set(txn, "gone", 2)
		untouched.Set(txn, "x", 3)
	})
	replica := crdt.New()
	replicaMap := replica.GetMap("m")
	applyTo(t, replica, crdt.EncodeStateAsUpdateV1(doc, nil))

	var keys, others, none []string
	doc.OnAfterTransaction(func(txn *crdt.Transaction) {
		keys, others, none = txn.ChangedKeys(m), txn.ChangedKeys(untouched), txn.ChangedKeys(nil)
		slices.Sort(keys)
	})
	updates := collectUpdates(doc)
	doc.Transact(func(txn *crdt.Transaction) {
		m.Set(txn, "new", 4)
		m.Delete(txn, "gone")
	})
	if !slices.Equal(keys, []string{"gone", "new"}) || len(others) != 0 || none != nil {
		t.Fatalf("ChangedKeys answered %q, %q for an untouched map and %q for nil", keys, others, none)
	}

	// An applied update names the keys it wrote and deleted too.
	var applied []string
	replica.OnAfterTransaction(func(txn *crdt.Transaction) {
		applied = txn.ChangedKeys(replicaMap)
		slices.Sort(applied)
	})
	applyTo(t, replica, (*updates)[0])
	if !slices.Equal(applied, []string{"gone", "new"}) {
		t.Fatalf("an applied update names %q", applied)
	}
}

func TestLeafenTransactionChangedRoots(t *testing.T) {
	doc := crdt.New()
	text, list := doc.GetText("t"), doc.GetArray("list")
	nested := crdt.NewMapPrelim()
	doc.Transact(func(txn *crdt.Transaction) {
		text.Insert(txn, 0, "abc", nil)
		list.PushType(txn, nested)
		txn.GetMap("untouched").Set(txn, "k", "v")
	})
	replica := crdt.New()
	applyTo(t, replica, crdt.EncodeStateAsUpdateV1(doc, nil))

	var roots []string
	doc.OnAfterTransaction(func(txn *crdt.Transaction) {
		roots = txn.ChangedRoots()
		slices.Sort(roots)
	})
	updates := collectUpdates(doc)
	// A change inside a nested type names the root holding it.
	doc.Transact(func(txn *crdt.Transaction) { nested.Set(txn, "k", "v") })
	if !slices.Equal(roots, []string{"list"}) {
		t.Fatalf("a nested map's change names %q", roots)
	}
	// A deletion alone names its root too.
	doc.Transact(func(txn *crdt.Transaction) { text.Delete(txn, 0, 1) })
	if !slices.Equal(roots, []string{"t"}) {
		t.Fatalf("a deletion names %q", roots)
	}

	var applied []string
	replica.OnAfterTransaction(func(txn *crdt.Transaction) {
		applied = append(applied, txn.ChangedRoots()...)
	})
	for _, update := range *updates {
		applyTo(t, replica, update)
	}
	slices.Sort(applied)
	if !slices.Equal(applied, []string{"list", "t"}) {
		t.Fatalf("the applied updates name %q", applied)
	}
}

func TestLeafenWithTextRoots_ReportsTextBeforeAnyoneReadsIt(t *testing.T) {
	source := crdt.New()
	source.Transact(func(txn *crdt.Transaction) { txn.GetText("block:1").Insert(txn, 0, "hi", nil) })
	update := crdt.EncodeStateAsUpdateV1(source, nil)

	changes := func(doc *crdt.Doc) []crdt.TextChange {
		var details crdt.UpdateDetails
		unsubscribe := doc.OnUpdateDetails(func(got crdt.UpdateDetails) { details = got })
		defer unsubscribe()
		applyTo(t, doc, update)
		return details.TextChanges
	}
	withRoots := crdt.New(crdt.WithTextRoots(func(name string) bool { return strings.HasPrefix(name, "block:") }))
	if got := changes(withRoots); !reflect.DeepEqual(got, []crdt.TextChange{{Name: "block:1"}}) {
		t.Fatalf("with the text roots named, the update's text changes are %+v", got)
	}
	if got := withRoots.GetText("block:1").ToString(); got != "hi" {
		t.Fatalf("the text root reads %q", got)
	}
	// Without the option, a root nobody has read yet isn't known as text.
	if got := changes(crdt.New()); len(got) != 0 {
		t.Fatalf("without the option, the update's text changes are %+v", got)
	}
}

func TestLeafenEncodeStateAsUpdateV1Shared(t *testing.T) {
	doc := crdt.New()
	text := doc.GetText("t")
	doc.Transact(func(txn *crdt.Transaction) { text.Insert(txn, 0, "a", nil) })
	first, second := crdt.EncodeStateAsUpdateV1Shared(doc), crdt.EncodeStateAsUpdateV1Shared(doc)
	if &first[0] != &second[0] {
		t.Fatal("two calls with no change between encoded twice")
	}
	if !bytes.Equal(first, crdt.EncodeStateAsUpdateV1(doc, nil)) {
		t.Fatal("the shared encoding isn't the whole state's")
	}
	// A sync reply with nothing new leaves the store as it was.
	applyTo(t, doc, crdt.EncodeStateAsUpdateV1(doc, nil))
	if again := crdt.EncodeStateAsUpdateV1Shared(doc); &again[0] != &first[0] {
		t.Fatal("an update the document held already dropped the shared encoding")
	}
	doc.Transact(func(txn *crdt.Transaction) { text.Insert(txn, 1, "b", nil) })
	changed := crdt.EncodeStateAsUpdateV1Shared(doc)
	if bytes.Equal(changed, first) || !bytes.Equal(changed, crdt.EncodeStateAsUpdateV1(doc, nil)) {
		t.Fatal("after a change the shared encoding isn't the new state's")
	}
}

func TestLeafenEncodeChangesSinceV1(t *testing.T) {
	doc := crdt.New(crdt.WithClientID(1))
	text := doc.GetText("t")
	doc.Transact(func(txn *crdt.Transaction) { text.Insert(txn, 0, "abcdef", nil) })
	doc.Transact(func(txn *crdt.Transaction) { text.Delete(txn, 0, 1) })
	atMark := crdt.New()
	applyTo(t, atMark, crdt.EncodeStateAsUpdateV1(doc, nil))
	mark := crdt.MarkChanges(doc)

	// Nothing since the mark: no structs and none of the earlier deletions,
	// which an update against the mark's state vector still carries.
	empty := crdt.EncodeStateAsUpdateV1(crdt.New(), nil)
	if since := crdt.EncodeChangesSinceV1(doc, mark); !bytes.Equal(since, empty) {
		t.Fatalf("with nothing changed, the changes since the mark are %v", since)
	}
	if whole := crdt.EncodeStateAsUpdateV1(doc, mark.StateVector()); bytes.Equal(whole, empty) {
		t.Fatal("the state against the mark's state vector carries no deletions")
	}

	doc.Transact(func(txn *crdt.Transaction) {
		text.Insert(txn, 5, "g", nil)
		text.Delete(txn, 0, 1)
	})
	applyTo(t, atMark, crdt.EncodeChangesSinceV1(doc, mark))
	if got, want := atMark.GetText("t").ToString(), text.ToString(); got != want || want != "cdefg" {
		t.Fatalf("the changes since the mark bring %q, not %q", got, want)
	}
}

func TestLeafenRewriteUpdateV1(t *testing.T) {
	doc := crdt.New(crdt.WithClientID(1))
	m := doc.GetMap("m")
	doc.Transact(func(txn *crdt.Transaction) {
		m.Set(txn, "owner", "alice")
		m.Set(txn, "people", []any{"alice", "bob"})
		m.Set(txn, "roles", map[string]any{"alice": "editor"})
		m.Set(txn, "alice", "a key")
		txn.GetText("t").Insert(txn, 0, "alice", nil)
	})
	out, err := crdt.RewriteUpdateV1(crdt.EncodeStateAsUpdateV1(doc, nil), func(value string) (string, bool) {
		if value == "alice" {
			return "carol", true
		}
		return "", false
	})
	if err != nil {
		t.Fatal(err)
	}
	reader := crdt.New()
	applyTo(t, reader, out)
	got := reader.GetMap("m")
	for key, want := range map[string]any{
		"owner": "carol", "people": []any{"carol", "bob"}, "roles": map[string]any{"carol": "editor"}, "carol": "a key",
	} {
		if value, _ := got.Get(key); !reflect.DeepEqual(value, want) {
			t.Fatalf("%s reads %#v, not %#v", key, value, want)
		}
	}
	if _, kept := got.Get("alice"); kept {
		t.Fatal("the map key alice wasn't rewritten")
	}
	// A text's characters stay; the structs keep their IDs and clocks.
	if text := reader.GetText("t").ToString(); text != "alice" {
		t.Fatalf("the text reads %q", text)
	}
	if !reflect.DeepEqual(reader.StateVector(), doc.StateVector()) {
		t.Fatalf("state vector %v, not %v", reader.StateVector(), doc.StateVector())
	}
}

func TestLeafenRewriteValuesV1(t *testing.T) {
	doc := crdt.New(crdt.WithClientID(1))
	m := doc.GetMap("m")
	var updates [][]byte
	doc.OnUpdate(func(update []byte, _ any) { updates = append(updates, append([]byte(nil), update...)) })
	set := func(key string, value any) {
		doc.Transact(func(txn *crdt.Transaction) { m.Set(txn, key, value) })
	}
	set("a", map[string]any{"title": "secret", "deep": []any{map[string]any{"title": "secret"}}})
	set("b", map[string]any{"title": "open"})
	// Put over an earlier value: the update says nothing of the map it is in.
	set("a", map[string]any{"title": "secret", "again": true})
	doc.Transact(func(txn *crdt.Transaction) {
		txn.GetArray("l").Insert(txn, 0, []any{"x", map[string]any{"title": "secret"}, int64(3)})
		txn.GetText("t").Insert(txn, 0, "secret", nil)
	})
	hide := func(value any) (any, bool) {
		fields, ok := value.(map[string]any)
		if !ok || fields["title"] != "secret" {
			return nil, false
		}
		fields["title"] = "kept"
		return fields, true
	}
	reader := crdt.New()
	for index, update := range updates {
		out, err := crdt.RewriteValuesV1(update, hide)
		if err != nil {
			t.Fatal(err)
		}
		// The one value that isn't changed leaves its update as it was.
		if index == 1 && !bytes.Equal(out, update) {
			t.Fatal("an update nothing changed in came back another")
		}
		applyTo(t, reader, out)
	}
	if got, _ := reader.GetMap("m").Get("a"); !reflect.DeepEqual(got, map[string]any{"title": "kept", "again": true}) {
		t.Fatalf("a reads %#v", got)
	}
	if got := reader.GetArray("l").ToSlice(); !reflect.DeepEqual(got, []any{"x", map[string]any{"title": "kept"}, int64(3)}) {
		t.Fatalf("the list reads %#v", got)
	}
	// A text's characters stay; the copy stands where the document does.
	if text := reader.GetText("t").ToString(); text != "secret" {
		t.Fatalf("the text reads %q", text)
	}
	if !reflect.DeepEqual(reader.StateVector(), doc.StateVector()) {
		t.Fatalf("state vector %v, not %v", reader.StateVector(), doc.StateVector())
	}
	if _, err := crdt.RewriteValuesV1([]byte{1, 2}, hide); err == nil {
		t.Fatal("an update cut short was taken")
	}
}
