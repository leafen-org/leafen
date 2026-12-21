package crdt

// The store's kept delete set and the document's kept encoding (Leafen fork,
// LEAFEN_UPSTREAM.md) hold what walking the store would give, whatever a
// transaction did to it.

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"reflect"
	"testing"
)

func checkKeptState(t *testing.T, doc *Doc, step string) {
	t.Helper()
	shared := EncodeStateAsUpdateV1Shared(doc)
	doc.mu.Lock()
	kept, built := doc.store.deleteSet(), buildDeleteSet(doc.store)
	encoded := withParked(doc, nil, encodeV1Locked(doc, nil, built), encodeStructStoreV1, MergeUpdatesV1)
	doc.mu.Unlock()
	if !reflect.DeepEqual(kept.clients, built.clients) {
		t.Fatalf("%s: the kept delete set is %v, the store's %v", step, kept.clients, built.clients)
	}
	if !bytes.Equal(shared, encoded) {
		t.Fatalf("%s: the kept encoding has %d bytes, the store's %d", step, len(shared), len(encoded))
	}
}

// editAtRandom makes one transaction of a few edits: a text typed into, cut
// and formatted, a map whose values are written over, and nested types made,
// filled and deleted with what they hold.
func editAtRandom(doc *Doc, random *rand.Rand) {
	text, values, list := doc.GetText("text"), doc.GetMap("map"), doc.GetArray("list")
	doc.Transact(func(txn *Transaction) {
		for range 1 + random.IntN(3) {
			switch random.IntN(7) {
			case 0, 1:
				text.Insert(txn, random.IntN(text.Len()+1), "typed"[:1+random.IntN(4)], nil)
			case 2, 3:
				if length := text.Len(); length > 0 {
					at := random.IntN(length)
					text.Delete(txn, at, 1+random.IntN(min(4, length-at)))
				}
			case 4:
				if length := text.Len(); length > 1 {
					text.Format(txn, random.IntN(length-1), 1, Attributes{"bold": true})
				}
			case 5:
				values.Set(txn, fmt.Sprint("k", random.IntN(3)), random.IntN(100))
			case 6:
				if length := list.Len(); length > 3 {
					list.Delete(txn, random.IntN(length), 1)
				} else {
					inner := NewMapPrelim()
					inner.Set(nil, "held", "word")
					list.InsertType(txn, random.IntN(length+1), inner)
					inner.Set(txn, "also", random.IntN(100))
				}
			}
		}
	})
}

func TestLeafenKeptStateFollowsTheStore(t *testing.T) {
	for _, collects := range []bool{true, false} {
		for seed := range uint64(6) {
			random := rand.New(rand.NewPCG(seed, 9))
			docs := []*Doc{New(WithClientID(1), WithGC(collects)), New(WithClientID(2), WithGC(collects))}
			// What each document committed and the other hasn't taken yet, which
			// it takes out of order, so some waits for what it builds on.
			waiting := [2][][]byte{}
			for index, doc := range docs {
				doc.OnUpdate(func(update []byte, origin any) {
					if origin == nil {
						waiting[1-index] = append(waiting[1-index], update)
					}
				})
			}
			for step := range 250 {
				at := random.IntN(2)
				doc, name := docs[at], fmt.Sprintf("gc=%v seed %d step %d", collects, seed, step)
				if updates := waiting[at]; len(updates) > 0 && random.IntN(2) == 0 {
					take := random.IntN(len(updates))
					if err := ApplyUpdateV1(doc, updates[take], "other"); err != nil {
						t.Fatalf("%s: %v", name, err)
					}
					waiting[at] = append(updates[:take:take], updates[take+1:]...)
				} else {
					editAtRandom(doc, random)
				}
				checkKeptState(t, doc, name)
				if step%60 == 59 {
					RunGC(doc)
					checkKeptState(t, doc, name+", collected")
				}
			}
		}
	}
}

// A commit that brings nothing keeps the encoding for the next peer; every
// change of what the state holds drops it.
func TestLeafenSharedStateIsKeptWhileNothingChanges(t *testing.T) {
	source := New(WithClientID(1))
	var updates [][]byte
	source.OnUpdate(func(update []byte, _ any) { updates = append(updates, update) })
	for _, word := range []string{"one ", "two ", "three"} {
		source.Transact(func(txn *Transaction) {
			text := txn.GetText("text")
			text.Insert(txn, text.Len(), word, nil)
		})
	}
	doc := New(WithClientID(2))
	apply := func(update []byte) {
		t.Helper()
		if err := ApplyUpdateV1(doc, update, nil); err != nil {
			t.Fatal(err)
		}
	}
	apply(updates[0])
	first := EncodeStateAsUpdateV1Shared(doc)
	apply(updates[0])
	if again := EncodeStateAsUpdateV1Shared(doc); &again[0] != &first[0] {
		t.Fatal("an update the document holds dropped the kept encoding")
	}
	apply(updates[2]) // waits for the second
	checkKeptState(t, doc, "parked")
	doc.SetParkedOutOfState(true)
	checkKeptState(t, doc, "parked, out of the state")
	doc.SetParkedOutOfState(false)
	checkKeptState(t, doc, "parked, in the state")
	apply(updates[1])
	checkKeptState(t, doc, "filled")
	if got := doc.GetText("text").ToString(); got != "one two three" {
		t.Fatalf("the document reads %q", got)
	}
}
