package store

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The "sent" list is one row a place, read a page at a time to its end:
// a person who wrote three thousand messages in one channel and one in
// each of two others sees all three places; a hundred and twenty places
// come over the pages each once; a deleted newest message gives its place
// the one before it, and a place with none left goes; places written
// before the list kept them are filled in as the file upgrades.
func TestSentListsEveryPlaceToTheEnd(t *testing.T) {
	ctx := context.Background()
	store, err := Open(ctx, filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	at := time.Unix(1_800_000_000, 0)
	var me User
	channels := map[string]Made{}
	var parent int64
	err = store.Write(ctx, func(w *Writer) error {
		org, err := w.Organization("Synthetic", at)
		if err != nil {
			return err
		}
		workspace, err := w.Workspace(org, "Synthetic Team", "synthetic-team", at)
		if err != nil {
			return err
		}
		if me, err = w.Person("synthetic0000001", at); err != nil {
			return err
		}
		// A channel takes the people of its workspaces alone.
		if err := w.JoinOrganization(org, me.PK, "member", at); err != nil {
			return err
		}
		if err := w.JoinWorkspace(workspace, me.PK, "member", at); err != nil {
			return err
		}
		for index := 0; index < 120; index++ {
			name := "place-" + string(rune('a'+index/26)) + string(rune('a'+index%26))
			made, err := w.Conversation(Conversation{Kind: "public", Org: org, Workspaces: []string{workspace}, Name: name,
				CreatedBy: me.PK, At: at, Members: []int64{me.PK}})
			if err != nil {
				return err
			}
			channels[name] = made
		}
		busy := channels["place-aa"].PK
		for index := 0; index < 3000; index++ {
			ts, err := w.Post(Message{Conversation: busy, User: me.PK, Text: "busy", At: at.Add(time.Duration(index) * time.Second)})
			if err != nil {
				return err
			}
			if index == 0 {
				parent = ts
			}
		}
		// A reply that stays in its thread is a place of its own.
		if _, err := w.Post(Message{Conversation: busy, User: me.PK, ThreadTS: parent, Text: "in the thread", At: at.Add(time.Hour)}); err != nil {
			return err
		}
		for _, name := range []string{"place-ab", "place-ac"} {
			if _, err := w.Post(Message{Conversation: channels[name].PK, User: me.PK, Text: name, At: at.Add(-time.Hour)}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	pages := func(limit int) []string {
		var places []string
		var after SentCursor
		for {
			page, next, err := store.Sent(ctx, me.PK, after, limit)
			if err != nil {
				t.Fatal(err)
			}
			for _, message := range page {
				places = append(places, message.Text)
			}
			if next.TS == 0 {
				return places
			}
			after = next
		}
	}
	if got := strings.Join(pages(50), ","); got != "in the thread,busy,place-ab,place-ac" && got != "in the thread,busy,place-ac,place-ab" {
		t.Fatalf("three places and a thread: %s", got)
	}

	// A hundred and twenty places, a page of seven at a time.
	err = store.Write(ctx, func(w *Writer) error {
		index := 0
		for name, made := range channels {
			if name == "place-aa" || name == "place-ab" || name == "place-ac" {
				continue
			}
			if _, err := w.Post(Message{Conversation: made.PK, User: me.PK, Text: name, At: at.Add(time.Duration(2*3600+index) * time.Second)}); err != nil {
				return err
			}
			index++
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	all := pages(7)
	seen := map[string]bool{}
	for _, place := range all {
		if seen[place] {
			t.Fatalf("%s came twice: %v", place, all)
		}
		seen[place] = true
	}
	if len(all) != 121 {
		t.Fatalf("%d places over the pages, want 121 (120 channels and a thread)", len(all))
	}

	// Deleting a place's newest gives it the one before; its last, it goes.
	var busyNewest int64
	if err := store.db.QueryRowContext(ctx, `SELECT latest_ts FROM sent_places WHERE user = ? AND conversation = ? AND thread_ts = 0`,
		me.PK, channels["place-aa"].PK).Scan(&busyNewest); err != nil {
		t.Fatal(err)
	}
	err = store.Write(ctx, func(w *Writer) error {
		if err := w.Delete(channels["place-aa"].PK, busyNewest, at); err != nil {
			return err
		}
		var only int64
		if err := w.row(`SELECT latest_ts FROM sent_places WHERE user = ? AND conversation = ?`, me.PK, channels["place-ab"].PK).Scan(&only); err != nil {
			return err
		}
		return w.Delete(channels["place-ab"].PK, only, at)
	})
	if err != nil {
		t.Fatal(err)
	}
	var before int64
	if err := store.db.QueryRowContext(ctx, `SELECT latest_ts FROM sent_places WHERE user = ? AND conversation = ? AND thread_ts = 0`,
		me.PK, channels["place-aa"].PK).Scan(&before); err != nil || before >= busyNewest {
		t.Fatalf("the busy place after its newest went: %d (was %d), %v", before, busyNewest, err)
	}
	if len(pages(50)) != 120 {
		t.Fatalf("a place with nothing left stayed")
	}

	// Places written before the list kept them come back as the file upgrades.
	if _, err := store.db.ExecContext(ctx, `DELETE FROM sent_places`); err != nil {
		t.Fatal(err)
	}
	fill := stepSentPlaces[strings.Index(stepSentPlaces, "INSERT INTO sent_places"):]
	if _, err := store.db.ExecContext(ctx, fill); err != nil {
		t.Fatal(err)
	}
	if got := pages(50); len(got) != 120 {
		t.Fatalf("filled in: %d places", len(got))
	}
}
