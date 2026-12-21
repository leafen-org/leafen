package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

// An invitation moves on only from the status it was read in: one whose
// organization an administrator cut off meanwhile stays revoked, and that
// organization stays cut off; what was sent before the cut connects nothing.
func TestAnInvitationCutOffMeanwhileStaysSo(t *testing.T) {
	ctx := context.Background()
	store, err := Open(ctx, filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	at := time.Unix(1_800_000_000, 0)
	const server, team, invite = "SAAAAAAAAAAAAAAAA", "TOTHER00001", "IWAITING01"
	err = store.Write(ctx, func(w *Writer) error {
		org, err := w.Organization("Synthetic", at)
		if err != nil {
			return err
		}
		workspace, err := w.Workspace(org, "Synthetic Team", "synthetic-team", at)
		if err != nil {
			return err
		}
		inviter, err := w.Person("inviter00000001", at)
		if err != nil {
			return err
		}
		// A channel takes the people of its workspaces alone.
		if err := w.JoinOrganization(org, inviter.PK, "member", at); err != nil {
			return err
		}
		if err := w.JoinWorkspace(workspace, inviter.PK, "member", at); err != nil {
			return err
		}
		channel, err := w.Conversation(Conversation{Kind: "public", Org: org, Workspaces: []string{workspace},
			Name: "shared", CreatedBy: inviter.PK, At: at, Members: []int64{inviter.PK}})
		if err != nil {
			return err
		}
		if err := w.KnowServer(RemoteServer{ID: server, Name: "Other", Address: "https://other.invalid", Trust: "trusted", CreatedAt: at.Unix()}); err != nil {
			return err
		}
		// Waiting on an administrator here: met, not connected.
		if err := w.MeetTeam(team, server, "Other company", at); err != nil {
			return err
		}
		return w.AddConnectInvite(ConnectInvite{ID: invite, Conversation: channel.PK, Server: server, Team: team, InvitedBy: inviter.PK,
			Status: "accepted", CreatedAt: at.Unix(), Direction: "outgoing", Secret: Secret{"s"}})
	})
	if err != nil {
		t.Fatal(err)
	}
	// Read as waiting; another administrator cuts the organization off.
	if err := store.Write(ctx, func(w *Writer) error { return w.EndTeam(team, at.Add(time.Minute)) }); err != nil {
		t.Fatal(err)
	}
	// The approval read before the cut is written after it.
	err = store.Write(ctx, func(w *Writer) error {
		if err := w.DecideConnectInvite(invite, "accepted", "approved", "", "", "", at.Add(2*time.Minute)); err != nil {
			return err
		}
		return w.KnowTeam(team, server, "Other company", at.Add(2*time.Minute))
	})
	if !errors.Is(err, ErrMoved) {
		t.Fatalf("approving a revoked invitation = %v, want ErrMoved", err)
	}
	if got, err := store.ConnectInviteByID(ctx, invite); err != nil || got.Status != "revoked" {
		t.Fatalf("invitation after = %q, %v; want revoked", got.Status, err)
	}
	if connected, err := store.TeamOf(ctx, team, server); err != nil || connected {
		t.Fatalf("organization connected again = %v, %v", connected, err)
	}
	// Taken on the other side before the cut, it connects nothing either.
	err = store.Write(ctx, func(w *Writer) error { return w.MadeBeforeCut(server, at.UnixMilli()) })
	if !errors.Is(err, ErrCut) {
		t.Fatalf("sent before the cut = %v, want ErrCut", err)
	}
	if err := store.Write(ctx, func(w *Writer) error { return w.MadeBeforeCut(server, at.Add(time.Hour).UnixMilli()) }); err != nil {
		t.Fatalf("sent after the cut = %v", err)
	}
	// The very second of the cut: just before is before it, just after isn't.
	cut := at.Add(time.Minute)
	err = store.Write(ctx, func(w *Writer) error { return w.MadeBeforeCut(server, cut.UnixMilli()) })
	if !errors.Is(err, ErrCut) {
		t.Fatalf("sent at the cut = %v, want ErrCut", err)
	}
	if err := store.Write(ctx, func(w *Writer) error { return w.MadeBeforeCut(server, cut.Add(time.Millisecond).UnixMilli()) }); err != nil {
		t.Fatalf("sent the same second, after the cut = %v", err)
	}
}
