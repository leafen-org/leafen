package store

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// Finding one conversation, listing the readable ones and saying who reads one
// keep to one rule: for members, guests, frontline members, people who left and
// people deactivated, over channels of their workspace and another's, private
// ones, the organization's shared channel and direct messages, each
// conversation is found exactly when it is in the readable set, and its readers
// are exactly those who find it — and finding one looks it up by key, building
// no set of every conversation.
func TestFindingAConversationKeepsTheReadableRule(t *testing.T) {
	ctx := context.Background()
	store, err := Open(ctx, filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	at := time.Unix(1_800_000_000, 0)
	var org string
	people, accounts := map[string]User{}, map[string]string{}
	made := map[string]Made{}
	err = store.Write(ctx, func(w *Writer) error {
		if org, err = w.Organization("Synthetic", at); err != nil {
			return err
		}
		home, err := w.Workspace(org, "Synthetic Home", "synthetic-home", at)
		if err != nil {
			return err
		}
		away, err := w.Workspace(org, "Synthetic Away", "synthetic-away", at)
		if err != nil {
			return err
		}
		for index, name := range []string{"member", "guest", "left", "deactivated", "outsider", "other", "frontline"} {
			accounts[name] = "synthetic" + string(rune('a'+index)) + "0000000001"
			person, err := w.Person(accounts[name], at)
			if err != nil {
				return err
			}
			people[name] = person
		}
		for _, name := range []string{"member", "left", "deactivated", "other", "frontline"} {
			if err := w.JoinOrganization(org, people[name].PK, "member", at); err != nil {
				return err
			}
			if err := w.JoinWorkspace(home, people[name].PK, "member", at); err != nil {
				return err
			}
		}
		if err := errors.Join(w.SetFrontlineOn(org, true), w.SetFrontline(org, people["frontline"].PK, true)); err != nil {
			return err
		}
		if err := w.JoinWorkspace(home, people["guest"].PK, "multi_channel_guest", at); err != nil {
			return err
		}
		if err := w.JoinWorkspace(away, people["other"].PK, "member", at); err != nil {
			return err
		}
		other := people["other"].PK
		for name, conversation := range map[string]Conversation{
			"home-public":   {Kind: "public", Workspaces: []string{home}, Name: "home-public", Members: []int64{other}},
			"away-public":   {Kind: "public", Workspaces: []string{away}, Name: "away-public", Members: []int64{other}},
			"home-private":  {Kind: "private", Workspaces: []string{home}, Name: "home-private", Members: []int64{other}},
			"guest-private": {Kind: "private", Workspaces: []string{home}, Name: "guest-private", Members: []int64{other, people["guest"].PK}},
			"org-wide":      {Kind: "public", Workspaces: []string{away}, Name: "org-wide", Members: []int64{other}},
			"dm":            {Kind: "im", Members: []int64{other, people["member"].PK}},
			"group":         {Kind: "mpim", Members: []int64{other, people["left"].PK, people["guest"].PK}},
		} {
			conversation.Org, conversation.CreatedBy, conversation.At = org, other, at
			if made[name], err = w.Conversation(conversation); err != nil {
				return err
			}
		}
		if _, err := w.tx.ExecContext(ctx, `UPDATE conversations SET org_wide = 1 WHERE pk = ?`, made["org-wide"].PK); err != nil {
			return err
		}
		if _, err := w.tx.ExecContext(ctx, `UPDATE workspace_members SET left_at = ? WHERE user = ?`, at.Unix(), people["left"].PK); err != nil {
			return err
		}
		_, err = w.tx.ExecContext(ctx, `UPDATE org_members SET deactivated_at = ? WHERE user = ?`, at.Unix(), people["deactivated"].PK)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	workspace := Workspace{Org: org}
	reads := map[string]map[string]bool{}
	for who, person := range people {
		set, err := store.readable(ctx, person.PK)
		if err != nil {
			t.Fatal(err)
		}
		inSet := map[int64]bool{}
		for _, pk := range set {
			inSet[pk] = true
		}
		reads[who] = map[string]bool{}
		for name, conversation := range made {
			_, err := store.ConversationByID(ctx, person.PK, workspace, conversation.ID)
			found := err == nil
			if err != nil && !errors.Is(err, ErrNotFound) {
				t.Fatal(err)
			}
			if found != inSet[conversation.PK] {
				t.Fatalf("%s finding %s: found %v, in the readable set %v", who, name, found, inSet[conversation.PK])
			}
			reads[who][name] = found
		}
	}
	for name, conversation := range made {
		readers, err := store.Readers(ctx, conversation.PK)
		if err != nil {
			t.Fatal(err)
		}
		for who := range people {
			if reader := slices.Contains(readers, accounts[who]); reader != reads[who][name] {
				t.Fatalf("%s is among the readers of %s: %v, finds it: %v", who, name, reader, reads[who][name])
			}
		}
	}
	// The rule itself, for the people it tells apart.
	for _, want := range []struct {
		who, conversation string
		reads             bool
	}{
		{"member", "home-public", true}, {"member", "away-public", false}, {"member", "home-private", false},
		{"member", "org-wide", true}, {"member", "dm", true}, {"member", "group", false},
		{"guest", "home-public", false}, {"guest", "guest-private", true}, {"guest", "org-wide", false}, {"guest", "group", true},
		{"frontline", "home-public", false}, {"frontline", "org-wide", false},
		{"left", "home-public", false}, {"left", "org-wide", true}, {"left", "group", true},
		{"deactivated", "home-public", true}, {"deactivated", "org-wide", false},
		{"outsider", "home-public", false}, {"outsider", "org-wide", false},
	} {
		if reads[want.who][want.conversation] != want.reads {
			t.Fatalf("%s reads %s: %v, want %v", want.who, want.conversation, reads[want.who][want.conversation], want.reads)
		}
	}

	// Finding one is a look-up by key: no scan of a table, no set made first.
	rows, err := store.db.QueryContext(ctx, `EXPLAIN QUERY PLAN `+conversationByIDQuery+readableCheck("?1"), people["member"].PK, made["home-public"].ID, org)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	for _, step := range plan {
		if strings.HasPrefix(step, "SCAN") || strings.Contains(step, "MATERIALIZE") || strings.Contains(step, "TEMP") || strings.Contains(step, "COMPOUND") {
			t.Fatalf("finding a conversation does %q:\n%s", step, strings.Join(plan, "\n"))
		}
	}
}
