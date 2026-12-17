package store

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// talk is a file with one workspace, a viewer, two others and an open
// channel, for a test that fills it.
func talk(t *testing.T) (store *Store, workspace Workspace, people []User, open Made, at time.Time) {
	t.Helper()
	ctx := context.Background()
	store, err := Open(ctx, filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	at = time.Unix(1_800_000_000, 0)
	if err := store.Write(ctx, func(w *Writer) error {
		org, err := w.Organization("Synthetic", at)
		if err != nil {
			return err
		}
		id, err := w.Workspace(org, "Synthetic Team", "synthetic-team", at)
		if err != nil {
			return err
		}
		workspace = Workspace{ID: id, Org: org}
		members := []int64{}
		for _, account := range []string{"viewer000000001", "other0000000002", "third0000000003"} {
			person, err := w.Person(account, at)
			if err != nil {
				return err
			}
			if err := w.JoinOrganization(org, person.PK, "member", at); err != nil {
				return err
			}
			if err := w.JoinWorkspace(id, person.PK, "member", at); err != nil {
				return err
			}
			people, members = append(people, person), append(members, person.PK)
		}
		open, err = w.Conversation(Conversation{Kind: "public", Org: org, Workspaces: []string{id}, Name: "plans", CreatedBy: members[0], At: at, Members: members})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return store, workspace, people, open, at
}

func plan(t *testing.T, store *Store, query string, args ...any) string {
	t.Helper()
	rows, err := store.db.Query(`EXPLAIN QUERY PLAN `+query, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	steps := []string{}
	for rows.Next() {
		var id, parent, unused int
		var step string
		if err := rows.Scan(&id, &parent, &unused, &step); err != nil {
			t.Fatal(err)
		}
		steps = append(steps, step)
	}
	return strings.Join(steps, "\n")
}

// What happens at one place reads that place alone: none of these walks a
// table, or everything of a person or a channel, however much is kept.
func TestPlacesAreReadByTheirIndexes(t *testing.T) {
	store, workspace, _, _, _ := talk(t)
	for _, one := range []struct {
		query string
		args  []any
		index string
	}{
		{sentBefore, []any{1, 1, 5}, "messages_writer"},
		{sentBeforeInThread, []any{1, 2, 5, 1}, "messages_thread"},
		{directMessagesQuery, []any{1, workspace.Org, 5, 5, 10}, "conversation_members_user"},
		{`SELECT t.id FROM todos AS t WHERE t.status = 'open' AND t.due_at IS NOT NULL AND t.reminded_for IS NOT t.due_at AND t.due_at <= ?`, []any{5}, "todos_due"},
		{`UPDATE activity SET read_at = 1 WHERE user = 1 AND key = 'x' AND key != ''`, nil, "activity_key"},
		{`SELECT 1 FROM ` + browseWriter + ` AND m.deleted_at IS NULL ORDER BY m.ts DESC LIMIT 20`, []any{1, 1}, "messages_writer"},
		{`SELECT 1 FROM ` + browseSender + ` AND m.deleted_at IS NULL ORDER BY m.ts DESC LIMIT 20`, []any{1, "[1]"}, "messages_sender"},
		{`SELECT 1 FROM ` + browsePlace(true) + ` AND m.deleted_at IS NULL AND m.marks != 0 ORDER BY m.ts DESC LIMIT 20`, []any{1}, "messages_marked"},
		{mentionsQuery, []any{1, 1, "<@U1>", "[]"}, "messages_marked"},
	} {
		got := plan(t, store, one.query, one.args...)
		for _, step := range strings.Split(got, "\n") {
			if strings.HasPrefix(step, "SCAN") && !strings.Contains(step, "json_each") && !strings.Contains(step, "page") && !strings.Contains(step, "CONSTANT") {
				t.Errorf("%s\nwalks: %s", one.query, got)
			}
		}
		if !strings.Contains(got, one.index) || strings.Contains(one.query, "ORDER BY m.ts") && strings.Contains(got, "TEMP B-TREE FOR ORDER BY") {
			t.Errorf("%s\nreads by: %s", one.query, got)
		}
	}
}

// A search reads to the end: a phrase that stands only in the oldest of
// thousands of messages with its words is found, and the pages of a
// relevant one hold every match once.
func TestSearchReadsToTheEnd(t *testing.T) {
	ctx := context.Background()
	store, _, people, open, at := talk(t)
	const many = RelevantWindow + 500
	if err := store.Write(ctx, func(w *Writer) error {
		if _, err := w.Post(Message{Conversation: open.PK, User: people[1].PK, Text: "지난 주간 보고 올립니다", At: at}); err != nil {
			return err
		}
		for i := range many {
			if _, err := w.Post(Message{Conversation: open.PK, User: people[1].PK, Text: fmt.Sprintf("보고 %d, 주간 회의", i), At: at.Add(time.Duration(i+1) * time.Second)}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, order := range []string{SearchRelevant, SearchRecent} {
		page, err := store.SearchPage(ctx, people[0].PK, Query{Phrases: []string{"주간 보고"}, Order: order, Limit: 20, Count: true})
		if err != nil || len(page.Messages) != 1 || page.Total != 1 || page.More {
			t.Fatalf("%s: the phrase found %d, %d in all, %v", order, len(page.Messages), page.Total, err)
		}
	}
	seen := map[int64]bool{}
	for offset := 0; ; offset += 500 {
		page, err := store.SearchPage(ctx, people[0].PK, Query{Words: []string{"보고"}, Order: SearchRelevant, Limit: 500, Offset: offset, Count: true})
		if err != nil {
			t.Fatal(err)
		}
		if !page.More || page.Total < SearchCountMost {
			t.Fatalf("at %d it counts %d, more %v", offset, page.Total, page.More)
		}
		for _, message := range page.Messages {
			if seen[message.TS] {
				t.Fatalf("at %d a message came twice", offset)
			}
			seen[message.TS] = true
		}
		if len(page.Messages) < 500 {
			break
		}
	}
	if len(seen) != many+1 {
		t.Fatalf("the pages held %d messages of %d", len(seen), many+1)
	}
}

// A search of modifiers alone finds by them, newest first or oldest first,
// and leaves out what it is told to.
func TestSearchWithoutWords(t *testing.T) {
	ctx := context.Background()
	store, _, people, open, at := talk(t)
	if err := store.Write(ctx, func(w *Writer) error {
		for i, text := range []string{"회의 준비", "점심", "<https://example.com|자료>", "회의록", "퇴근"} {
			if _, err := w.Post(Message{Conversation: open.PK, User: people[1+i%2].PK, Text: text, At: at.Add(time.Duration(i*20) * 24 * time.Hour)}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	texts := func(query Query) string {
		t.Helper()
		query.Limit, query.Count = 20, true
		page, err := store.SearchPage(ctx, people[0].PK, query)
		if err != nil {
			t.Fatal(err)
		}
		found := []string{}
		for _, message := range page.Messages {
			found = append(found, message.Text)
		}
		if page.Total != len(found) || page.More {
			t.Fatalf("%+v counts %d, more %v, of %v", query, page.Total, page.More, found)
		}
		return strings.Join(found, " / ")
	}
	second, third := []int64{people[1].PK}, []int64{people[2].PK}
	for _, one := range []struct {
		query Query
		want  string
	}{
		{Query{From: second}, "퇴근 / <https://example.com|자료> / 회의 준비"},
		{Query{From: second, Without: []string{"회의"}}, "퇴근 / <https://example.com|자료>"},
		{Query{From: second, In: []int64{open.PK}, Oldest: true}, "회의 준비 / <https://example.com|자료> / 퇴근"},
		{Query{From: append(second, third...)}, "퇴근 / 회의록 / <https://example.com|자료> / 점심 / 회의 준비"},
		{Query{In: []int64{open.PK}, After: at.Add(50 * 24 * time.Hour).UnixMicro()}, "퇴근 / 회의록"},
		{Query{Has: MarkLink}, "<https://example.com|자료>"},
		{Query{After: at.Add(10 * 24 * time.Hour).UnixMicro()}, "퇴근 / 회의록 / <https://example.com|자료> / 점심"},
		{Query{Before: at.Add(50 * 24 * time.Hour).UnixMicro(), Oldest: true}, "회의 준비 / 점심 / <https://example.com|자료>"},
		{Query{Without: []string{"회의"}}, ""},
	} {
		if got := texts(one.query); got != one.want {
			t.Errorf("%+v\nfound %s\nwant  %s", one.query, got, one.want)
		}
	}
}
