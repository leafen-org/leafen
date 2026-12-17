package store

import (
	"context"
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"testing"
	"time"
)

// TestMessagesActivityCounts: each message is counted as read by those who
// read up to it but its writer, by what they last came from — the same as
// counting them one by one —, and five thousand people beside a hundred
// messages are read once.
func TestMessagesActivityCounts(t *testing.T) {
	ctx := context.Background()
	store, err := Open(ctx, filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	const crowd, said = 5000, 100
	at, random := time.Unix(1_800_000_000, 0), rand.New(rand.NewPCG(3, 4))
	var open Made
	people, stamps, writers := []int64{}, []int64{}, []int64{}
	kinds, reads := map[int64]int{}, map[int64]int64{}
	err = store.Write(ctx, func(w *Writer) error {
		org, err := w.Organization("Synthetic", at)
		if err != nil {
			return err
		}
		workspace, err := w.Workspace(org, "Synthetic Team", "synthetic-team", at)
		if err != nil {
			return err
		}
		for n := range crowd {
			person, err := w.Person(fmt.Sprintf("person%09d", n), at)
			if err != nil {
				return err
			}
			// A channel takes the people of its workspaces alone.
			if err := w.JoinOrganization(org, person.PK, "member", at); err != nil {
				return err
			}
			if err := w.JoinWorkspace(workspace, person.PK, "member", at); err != nil {
				return err
			}
			people = append(people, person.PK)
		}
		if open, err = w.Conversation(Conversation{Kind: "public", Org: org, Workspaces: []string{workspace}, Name: "plans", CreatedBy: people[0], At: at, Members: people}); err != nil {
			return err
		}
		for n := range said {
			writer := people[random.IntN(20)]
			ts, err := w.Post(Message{Conversation: open.PK, User: writer, Text: "x", At: at.Add(time.Duration(n) * time.Minute)})
			if err != nil {
				return err
			}
			stamps, writers = append(stamps, ts), append(writers, writer)
		}
		for _, user := range people {
			// Their last day says what they come from, not the one before it.
			reads[user], kinds[user] = 0, []int{0, ClientDesktop, ClientAndroid, ClientIOS, ClientDesktop | ClientIOS}[random.IntN(5)]
			if read := random.IntN(said + 1); read > 0 {
				reads[user] = stamps[read-1] + int64(random.IntN(2))
			}
			if _, err := w.exec(`UPDATE conversation_members SET last_read = ? WHERE conversation = ? AND user = ?`, reads[user], open.PK, user); err != nil {
				return err
			}
			for day, clients := range []int{ClientDesktop, kinds[user]} {
				if _, err := w.exec(`INSERT INTO daily_clients (day, user, clients, last_at) VALUES (?, ?, ?, 0)`, 1_000_000+day, user, clients); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	began := time.Now()
	found, err := store.MessagesActivity(ctx, open.PK, 0, stamps[said-1], 0, said)
	if err != nil || len(found) != said {
		t.Fatalf("%d of them: %v", len(found), err)
	}
	if took := time.Since(began); took > 5*time.Second {
		t.Errorf("took %v", took)
	}
	for n, one := range found {
		from := said - 1 - n
		want := MessageActivity{TS: stamps[from]}
		for _, user := range people {
			if user == writers[from] || reads[user] < stamps[from] {
				continue
			}
			want.Views++
			if kinds[user]&ClientDesktop != 0 {
				want.Desktop++
			} else if kinds[user] != 0 {
				want.Mobile++
			}
		}
		if one != want {
			t.Fatalf("message %d: %+v, want %+v", from, one, want)
		}
	}
}
