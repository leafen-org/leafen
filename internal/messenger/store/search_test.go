package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

// A relevant search gives its kept messages whole, in ranked order — a
// message saying the word more often for its length first, equal ones the
// newer first — and a recent one the newest first; neither shows a message
// of a channel its viewer may not read.
func TestSearchRanksRelevantAndKeepsRecent(t *testing.T) {
	ctx := context.Background()
	store, err := Open(ctx, filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	at := time.Unix(1_800_000_000, 0)
	var viewer User
	var open, closed Made
	times := map[string]int64{}
	err = store.Write(ctx, func(w *Writer) error {
		org, err := w.Organization("Synthetic", at)
		if err != nil {
			return err
		}
		workspace, err := w.Workspace(org, "Synthetic Team", "synthetic-team", at)
		if err != nil {
			return err
		}
		if viewer, err = w.Person("viewer000000001", at); err != nil {
			return err
		}
		other, err := w.Person("other0000000002", at)
		if err != nil {
			return err
		}
		// A channel takes the people of its workspaces alone.
		for _, person := range []int64{viewer.PK, other.PK} {
			if err := w.JoinOrganization(org, person, "member", at); err != nil {
				return err
			}
			if err := w.JoinWorkspace(workspace, person, "member", at); err != nil {
				return err
			}
		}
		if open, err = w.Conversation(Conversation{Kind: "public", Org: org, Workspaces: []string{workspace},
			Name: "plans", CreatedBy: other.PK, At: at, Members: []int64{other.PK}}); err != nil {
			return err
		}
		if closed, err = w.Conversation(Conversation{Kind: "private", Org: org, Workspaces: []string{workspace},
			Name: "hidden", CreatedBy: other.PK, At: at, Members: []int64{other.PK}}); err != nil {
			return err
		}
		for index, text := range []string{"budget", "the budget for the long quarter plan and the team", "budget budget plans",
			"lunch today", "budget"} {
			ts, err := w.Post(Message{Conversation: open.PK, User: other.PK, Text: text, Metadata: `{"n":1}`,
				At: at.Add(time.Duration(index) * time.Minute)})
			if err != nil {
				return err
			}
			times[text+string(rune('0'+index))] = ts
		}
		_, err = w.Post(Message{Conversation: closed.PK, User: other.PK, Text: "budget budget budget", At: at.Add(time.Hour)})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	relevant, err := store.Search(ctx, viewer.PK, Query{Words: []string{"budget"}, Order: SearchRelevant, Limit: 3})
	if err != nil {
		t.Fatal(err)
	}
	want := []int64{times["budget budget plans2"], times["budget4"], times["budget0"]}
	if len(relevant) != len(want) {
		t.Fatalf("relevant search kept %d messages, want %d", len(relevant), len(want))
	}
	for index, message := range relevant {
		if message.TS != want[index] {
			t.Fatalf("relevant search's place %d is %q", index, message.Text)
		}
		if message.Conversation != open.PK || message.User == 0 || message.Metadata != `{"n":1}` {
			t.Fatalf("relevant search gave %q without its conversation, sender or metadata", message.Text)
		}
	}
	recent, err := store.Search(ctx, viewer.PK, Query{Words: []string{"budget"}, Order: SearchRecent, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(recent) != 4 || recent[0].TS != times["budget4"] || recent[3].TS != times["budget0"] {
		t.Fatalf("recent search gave %d messages, newest %q", len(recent), recent[0].Text)
	}
}
